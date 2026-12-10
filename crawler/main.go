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

// Mirror of the realm's hard limits (realm/ariadne/registry.gno). Kept
// local so the crawler can reject known-bad inputs without spending gas.
const (
	maxPackagePathLenLocal = 256
	maxImportsLocal        = 64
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

	fetch := func(path string) (map[string]string, error) {
		return fetchPackageFiles(cli, path)
	}
	submitted, skipped, failed, err := syncPackages(paths, fetch, sub, st, height, *flagLimit, *flagFromBlock)
	if err != nil {
		return err
	}

	st.LastSyncedBlock = height
	if err := sub.SetSyncedBlock(height); err != nil {
		return fmt.Errorf("SetSyncedBlock: %w", err)
	}
	if err := st.save(); err != nil {
		return fmt.Errorf("state save: %w", err)
	}

	log.Printf("submitted=%d skipped=%d failed=%d state=%s", submitted, skipped, failed, st.Path)
	if dry != nil {
		fmt.Fprint(os.Stdout, dry.String())
	}
	if *flagHealthz != "" {
		if err := os.MkdirAll(filepath.Dir(*flagHealthz), 0o755); err == nil {
			_ = os.WriteFile(*flagHealthz,
				[]byte(fmt.Sprintf("ok block=%d submitted=%d skipped=%d failed=%d\n", height, submitted, skipped, failed)),
				0o644)
		}
	}
	return nil
}

// syncPackages drives the per-package Upsert loop against a submitter.
// Split out of run() so it can be tested without an RPC client.
//
// Resilience rules:
//   - A single failed Upsert does not abort the run; it is logged, counted
//     and the loop continues. The package is NOT written to state, so it
//     is retried on the next tick.
//   - If every attempted Upsert fails (nothing submitted, nothing skipped
//     by validation), that is almost always a config problem and returns
//     an error so SetSyncedBlock is NOT called on a dead chain.
func syncPackages(
	paths []string,
	fetch func(path string) (map[string]string, error),
	sub submitter,
	st *state,
	height int64,
	limit int,
	fromBlock int64,
) (submitted, skipped, failed int, err error) {
	for i, p := range paths {
		if limit > 0 && i >= limit {
			break
		}
		if !strings.HasPrefix(p, "gno.land/") {
			skipped++
			continue
		}
		// Pre-validate against the realm's hard limits
		// (realm/ariadne/registry.gno) so known-bad inputs never spend gas.
		if len(p) > maxPackagePathLenLocal {
			log.Printf("skip %s: path length %d exceeds %d", p, len(p), maxPackagePathLenLocal)
			skipped++
			continue
		}
		files, ferr := fetch(p)
		if ferr != nil {
			log.Printf("skip %s: %v", p, ferr)
			skipped++
			continue
		}
		hash := hashFiles(files)
		prev, seen := st.Packages[p]
		if seen && prev.Hash == hash {
			skipped++
			continue
		}

		imports, perr := parseImports(files)
		if perr != nil {
			log.Printf("skip %s: %v", p, perr)
			skipped++
			continue
		}
		if len(imports) > maxImportsLocal {
			log.Printf("skip %s: %d imports exceeds realm limit %d", p, len(imports), maxImportsLocal)
			skipped++
			continue
		}

		if fromBlock > 0 && height < fromBlock {
			skipped++
			continue
		}

		deployer := "" // discovering the deployer needs tx-indexer; left blank in M3
		if uerr := sub.Upsert(p, derivedKind(p), strings.Join(imports, ","), deployer, height); uerr != nil {
			log.Printf("upsert failed %s: %v", p, uerr)
			failed++
			continue
		}
		st.Packages[p] = &stateEntry{Hash: hash, Block: height}
		submitted++
	}

	if submitted == 0 && failed > 0 {
		err = fmt.Errorf("all %d upserts failed: check -remote, -chain-id and that the key is the realm's indexer", failed)
	}
	return
}
