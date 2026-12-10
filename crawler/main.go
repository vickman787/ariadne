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
	"sort"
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

// A package whose Upsert fails is retried only every failureBackoffTicks
// ticks (while the source hash is unchanged). This stops one permanently
// broken package from burning gas on every tick. The hash changing or a
// successful run resets the counter.
const failureBackoffTicks = 6

// During a long catch-up tick (hundreds of upserts), st.save() runs
// every N successful upserts. If the container is killed mid-loop (OOM,
// shepherd stop on low balance, chain glitch), whatever succeeded up
// to the most recent flush is still on disk and will be skipped next
// tick instead of re-paid. save() is atomic (write to .tmp + rename).
const stateFlushEvery = 10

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
	st.TickCount++
	submitted, unchanged, skipped, failed, discovered, err := syncPackages(paths, fetch, sub, st, height, *flagLimit, *flagFromBlock)
	if err != nil {
		return err
	}
	// Auto-discovery: some packages (notably genesis ones like
	// gno.land/p/nt/avl/v0) are imported by many realms but are not
	// returned by vm/qpaths on the user realms. Any non-stdlib import
	// we've seen but can't find in state gets one extra crawl pass this
	// tick. We do NOT recurse on *their* imports — the next tick picks
	// those up — so discovery is bounded.
	if len(discovered) > 0 && *flagLimit == 0 {
		log.Printf("auto-discovery: trying %d imports not listed by vm/qpaths", len(discovered))
		ds, du, dsk, df, _, derr := syncPackages(discovered, fetch, sub, st, height, 0, *flagFromBlock)
		if derr != nil {
			// Discovery failing shouldn't mask a successful main pass.
			log.Printf("auto-discovery: %v", derr)
		}
		submitted += ds
		unchanged += du
		skipped += dsk
		failed += df
	}

	st.LastSyncedBlock = height
	// Save state BEFORE touching SetSyncedBlock: if that on-chain call
	// fails (gas, not-indexer, RPC flake), the local checkpoint still
	// records which packages we successfully upserted, so the next tick
	// doesn't re-submit every package and burn gas.
	if saveErr := st.save(); saveErr != nil {
		log.Printf("state save failed: %v", saveErr)
	}
	syncedBlockOK := true
	if setErr := sub.SetSyncedBlock(height); setErr != nil {
		// Log and continue — we do NOT want a SetSyncedBlock error to
		// abort the run, because the state is already saved and the
		// realm's "Last synced" is best-effort.
		log.Printf("SetSyncedBlock failed: %v", setErr)
		syncedBlockOK = false
	}

	log.Printf("submitted=%d unchanged=%d skipped=%d failed=%d synced=%v state=%s",
		submitted, unchanged, skipped, failed, syncedBlockOK, st.Path)
	if dry != nil {
		fmt.Fprint(os.Stdout, dry.String())
	}
	if *flagHealthz != "" {
		if err := os.MkdirAll(filepath.Dir(*flagHealthz), 0o755); err == nil {
			_ = os.WriteFile(*flagHealthz,
				[]byte(fmt.Sprintf("ok block=%d submitted=%d unchanged=%d skipped=%d failed=%d synced=%v\n",
					height, submitted, unchanged, skipped, failed, syncedBlockOK)),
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
//     and the loop continues. The failure is recorded in state with a
//     retry-tick counter so a permanently broken package is retried only
//     once every failureBackoffTicks (while its source hash is unchanged).
//   - "unchanged" (hash matches a successful prior upsert) is counted
//     separately from "skipped" (validation / fetch / backoff skips), so a
//     steady-state tick where nothing has changed does NOT look like "all
//     failed" even if a few known-bad packages are deferred by backoff.
//   - The run only returns an error when submitted==0 && unchanged==0 &&
//     failed>0: that pattern means every attempted Upsert failed and there
//     is no healthy baseline — almost always a config problem (wrong
//     -remote, wrong -chain-id, key isn't the indexer).
func syncPackages(
	paths []string,
	fetch func(path string) (map[string]string, error),
	sub submitter,
	st *state,
	height int64,
	limit int,
	fromBlock int64,
) (submitted, unchanged, skipped, failed int, discovered []string, err error) {
	// Set of paths already in this run, so discovery doesn't re-queue
	// things the main pass is about to touch.
	inRun := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		inRun[p] = struct{}{}
	}
	discoveredSet := map[string]struct{}{}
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
			// Known-good and unchanged — nothing to do.
			if prev.Failures == 0 {
				unchanged++
				continue
			}
			// Known-bad with the SAME hash — back off. Retry only once
			// every failureBackoffTicks (about once an hour at 10 min
			// ticks). Still counted as "unchanged" so the run doesn't
			// look like "all failed".
			if st.TickCount-prev.LastFailTick < failureBackoffTicks {
				unchanged++
				continue
			}
			// else fall through and retry it.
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

		// Collect non-stdlib imports that we've never seen as a package.
		// They'll be crawled in a second pass by run(), so that packages
		// like gno.land/p/nt/avl/v0 (imported by many realms but not
		// listed by vm/qpaths on user realms) still get indexed.
		for _, imp := range imports {
			if !isDiscoverable(imp) {
				continue
			}
			if _, already := inRun[imp]; already {
				continue
			}
			if _, inState := st.Packages[imp]; inState {
				continue
			}
			discoveredSet[imp] = struct{}{}
		}

		if fromBlock > 0 && height < fromBlock {
			skipped++
			continue
		}

		deployer := "" // discovering the deployer needs tx-indexer; left blank in M3
		if uerr := sub.Upsert(p, derivedKind(p), strings.Join(imports, ","), deployer, height); uerr != nil {
			log.Printf("upsert failed %s: %v", p, uerr)
			failed++
			// Remember the failure so backoff kicks in on the next tick.
			// Hash is stored so a code change (new hash) retries immediately.
			entry := prev
			if entry == nil {
				entry = &stateEntry{}
			}
			entry.Hash = hash
			entry.Block = height
			entry.Failures++
			entry.LastFailTick = st.TickCount
			st.Packages[p] = entry
			continue
		}
		st.Packages[p] = &stateEntry{Hash: hash, Block: height}
		submitted++
		// Incremental flush so progress survives a mid-tick kill.
		// Cheap for small state files and atomic (tmp + rename).
		if stateFlushEvery > 0 && submitted%stateFlushEvery == 0 {
			if saveErr := st.save(); saveErr != nil {
				log.Printf("incremental state save failed: %v", saveErr)
			}
		}
	}

	if submitted == 0 && unchanged == 0 && failed > 0 {
		err = fmt.Errorf("all %d upserts failed and no package was in a known-good state: check -remote, -chain-id and that the key is the realm's indexer", failed)
	}
	discovered = make([]string, 0, len(discoveredSet))
	for p := range discoveredSet {
		discovered = append(discovered, p)
	}
	sort.Strings(discovered)
	return
}

// isDiscoverable says whether an import path is one the crawler should
// attempt to crawl on its own. Stdlib paths (no dot in the first path
// segment: "strings", "crypto/sha256") are owned by gno itself and are
// never upserted. A gno.land/... path is fair game.
func isDiscoverable(path string) bool {
	if path == "" {
		return false
	}
	first := path
	if slash := strings.IndexByte(path, '/'); slash >= 0 {
		first = path[:slash]
	}
	return strings.Contains(first, ".")
}
