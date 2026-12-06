// Crawler keeps the Ariadne realm in sync with what's deployed on a
// gno.land chain (Onyx by default). For every package it finds, it
// fetches the source over vm/qfile, parses imports with go/parser, and
// pushes an Upsert call onto the chain through gnokey. Unchanged
// packages are skipped via a local content-hash state file.
//
// The crawler never reads or writes a mnemonic. The indexer key must
// already exist in the host's gnokey home; this process only invokes
// `gnokey maketx call` against it.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Flags are documented in the -h output and in docs/DECISIONS.md.
var (
	flagRemote    = flag.String("remote", "http://127.0.0.1:26657", "Tendermint RPC endpoint")
	flagChainID   = flag.String("chain-id", "dev", "gno chain id (e.g. onyx-1)")
	flagRealm     = flag.String("realm", "gno.land/r/ariadne", "Ariadne realm path on the target chain")
	flagKey       = flag.String("key", "ariadne-indexer", "gnokey key name to sign Upsert transactions")
	flagKeyPass   = flag.String("key-pass", "", "password for the key (if interactive input is unavailable)")
	flagPrefix    = flag.String("prefix", "gno.land/", "path prefix to crawl; passed to vm/qpaths")
	flagFromBlock = flag.Int64("from-block", 0, "only submit Upsert for packages whose observed block is >= this value (0 = no filter)")
	flagStatePath = flag.String("state", "crawler/state.json", "local checkpoint file")
	flagDryRun    = flag.Bool("dry-run", false, "print the gnokey calls that would be made, change nothing")
	flagGasFee    = flag.String("gas-fee", "1000000ugnot", "fee per Upsert transaction")
	flagGasWanted = flag.String("gas-wanted", "20000000", "gas-wanted per Upsert transaction")
	flagLimit     = flag.Int("limit", 0, "stop after this many packages (0 = unlimited)")
	flagInterval  = flag.Duration("interval", 0, "if > 0, keep running: sleep this long between syncs")
	flagHealthz   = flag.String("healthz", "", "optional path to write a plaintext healthz file after each successful sync")
)

func main() {
	flag.Parse()
	if *flagInterval <= 0 {
		if err := run(); err != nil {
			log.Fatalf("ariadne-crawler: %v", err)
		}
		return
	}
	// Long-lived mode (how the Docker service stays up). We log and
	// swallow transient errors so a down RPC doesn't crash the container
	// — systemd / Docker restart loops are a worse recovery than just
	// waiting for the next tick.
	for {
		if err := run(); err != nil {
			log.Printf("sync failed: %v", err)
		}
		time.Sleep(*flagInterval)
	}
}

func run() error {
	cli := newRPCClient(*flagRemote)

	height, err := cli.Status()
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}
	log.Printf("remote %s at block #%d", *flagRemote, height)

	st, err := loadState(*flagStatePath)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}

	paths, err := listPackages(cli, *flagPrefix)
	if err != nil {
		return err
	}
	log.Printf("vm/qpaths %q returned %d paths", *flagPrefix, len(paths))

	var sub submitter
	var dry *dryRunSubmitter
	if *flagDryRun {
		dry = &dryRunSubmitter{}
		sub = dry
	} else {
		sub = &gnokeySubmitter{
			Realm:   *flagRealm,
			ChainID: *flagChainID,
			Remote:  *flagRemote,
			KeyName: *flagKey,
			KeyPass: *flagKeyPass,
			GasFee:  *flagGasFee,
			GasWant: *flagGasWanted,
		}
	}

	submitted, skipped := 0, 0
	for i, p := range paths {
		if *flagLimit > 0 && i >= *flagLimit {
			break
		}
		if !strings.HasPrefix(p, "gno.land/") {
			skipped++
			continue
		}
		files, err := fetchPackageFiles(cli, p)
		if err != nil {
			log.Printf("skip %s: %v", p, err)
			skipped++
			continue
		}
		hash := hashFiles(files)
		prev, seen := st.Packages[p]
		if seen && prev.Hash == hash {
			skipped++
			continue
		}

		imports, err := parseImports(files)
		if err != nil {
			log.Printf("skip %s: %v", p, err)
			skipped++
			continue
		}

		if *flagFromBlock > 0 && height < *flagFromBlock {
			skipped++
			continue
		}

		deployer := "" // discovering the deployer needs tx-indexer; left blank in M3
		err = sub.Upsert(p, derivedKind(p), strings.Join(imports, ","), deployer, height)
		if err != nil {
			return fmt.Errorf("Upsert %s: %w", p, err)
		}
		st.Packages[p] = &stateEntry{Hash: hash, Block: height}
		submitted++
	}

	st.LastSyncedBlock = height
	if err := sub.SetSyncedBlock(height); err != nil {
		return fmt.Errorf("SetSyncedBlock: %w", err)
	}
	if err := st.save(); err != nil {
		return fmt.Errorf("state save: %w", err)
	}

	log.Printf("submitted=%d skipped=%d state=%s", submitted, skipped, st.Path)
	if dry != nil {
		fmt.Fprint(os.Stdout, dry.String())
	}
	if *flagHealthz != "" {
		if err := os.MkdirAll(filepath.Dir(*flagHealthz), 0o755); err == nil {
			_ = os.WriteFile(*flagHealthz,
				[]byte(fmt.Sprintf("ok block=%d submitted=%d skipped=%d\n", height, submitted, skipped)),
				0o644)
		}
	}
	return nil
}
