package main

import (
	"fmt"
	"strings"
	"testing"
)

// failingSubmitter fails Upsert for any path in failOn; every other
// path succeeds. SetSyncedBlock returns setErr (nil by default).
type failingSubmitter struct {
	failOn   map[string]bool
	setErr   error
	upserts  []string // paths actually submitted
	setCalls []int64  // SetSyncedBlock arguments
}

func (f *failingSubmitter) Upsert(path, kind, importsCSV, deployer string, block int64) error {
	if f.failOn[path] {
		return fmt.Errorf("simulated gnokey failure for %s", path)
	}
	f.upserts = append(f.upserts, path)
	return nil
}

func (f *failingSubmitter) SetSyncedBlock(h int64) error {
	f.setCalls = append(f.setCalls, h)
	return f.setErr
}

// fakeFetch returns a canned file map per path.
func fakeFetch(files map[string]map[string]string) func(string) (map[string]string, error) {
	return func(p string) (map[string]string, error) {
		if m, ok := files[p]; ok {
			return m, nil
		}
		return nil, fmt.Errorf("unknown path %s", p)
	}
}

func TestSyncPackages_OneFailureKeepsGoing(t *testing.T) {
	paths := []string{
		"gno.land/p/a/mod/v0",
		"gno.land/p/b/mod/v0", // this one will fail
		"gno.land/p/c/mod/v0",
	}
	files := map[string]map[string]string{
		"gno.land/p/a/mod/v0": {"a.gno": "package mod\nimport \"strings\"\nfunc A(){ _=strings.ToUpper(\"x\") }\n"},
		"gno.land/p/b/mod/v0": {"b.gno": "package mod\nimport \"strconv\"\nfunc B(){ _=strconv.Itoa(1) }\n"},
		"gno.land/p/c/mod/v0": {"c.gno": "package mod\nimport \"strings\"\nfunc C(){ _=strings.ToLower(\"y\") }\n"},
	}
	sub := &failingSubmitter{failOn: map[string]bool{"gno.land/p/b/mod/v0": true}}
	st := &state{Packages: map[string]*stateEntry{}, TickCount: 1}

	submitted, unchanged, skipped, failed, _, err := syncPackages(paths, fakeFetch(files), sub, st, 100, 0, 0)
	if err != nil {
		t.Fatalf("unexpected top-level error: %v", err)
	}
	if submitted != 2 {
		t.Errorf("submitted = %d, want 2", submitted)
	}
	if failed != 1 {
		t.Errorf("failed = %d, want 1", failed)
	}
	if unchanged != 0 || skipped != 0 {
		t.Errorf("unchanged/skipped = %d/%d, want 0/0", unchanged, skipped)
	}
	// Good packages are remembered as healthy (Failures == 0).
	for _, p := range []string{"gno.land/p/a/mod/v0", "gno.land/p/c/mod/v0"} {
		e, ok := st.Packages[p]
		if !ok {
			t.Errorf("state should remember %s", p)
			continue
		}
		if e.Failures != 0 {
			t.Errorf("%s: Failures = %d, want 0", p, e.Failures)
		}
	}
	// The failed one IS remembered now — with Failures=1 and LastFailTick set —
	// so backoff can skip it on the next few ticks.
	bad, ok := st.Packages["gno.land/p/b/mod/v0"]
	if !ok {
		t.Fatal("state should remember the failed p/b/mod/v0 so it can back off")
	}
	if bad.Failures != 1 {
		t.Errorf("failed package: Failures = %d, want 1", bad.Failures)
	}
	if bad.LastFailTick != st.TickCount {
		t.Errorf("failed package: LastFailTick = %d, want %d", bad.LastFailTick, st.TickCount)
	}
}

func TestSyncPackages_AllFailuresReturnError(t *testing.T) {
	paths := []string{
		"gno.land/p/a/mod/v0",
		"gno.land/p/b/mod/v0",
	}
	files := map[string]map[string]string{
		"gno.land/p/a/mod/v0": {"a.gno": "package mod\n"},
		"gno.land/p/b/mod/v0": {"b.gno": "package mod\n"},
	}
	sub := &failingSubmitter{failOn: map[string]bool{
		"gno.land/p/a/mod/v0": true,
		"gno.land/p/b/mod/v0": true,
	}}
	st := &state{Packages: map[string]*stateEntry{}, TickCount: 1}

	_, _, _, failed, _, err := syncPackages(paths, fakeFetch(files), sub, st, 100, 0, 0)
	if err == nil {
		t.Fatal("expected error when every upsert fails with no healthy baseline")
	}
	if failed != 2 {
		t.Errorf("failed = %d, want 2", failed)
	}
	if !strings.Contains(err.Error(), "all 2 upserts failed") {
		t.Errorf("error message missing hint, got: %v", err)
	}
}

func TestSyncPackages_SkipsOverLengthPath(t *testing.T) {
	long := "gno.land/p/" + strings.Repeat("a", maxPackagePathLenLocal) + "/v0"
	paths := []string{long}
	sub := &failingSubmitter{failOn: map[string]bool{}}
	st := &state{Packages: map[string]*stateEntry{}}

	submitted, _, skipped, failed, _, err := syncPackages(paths, fakeFetch(nil), sub, st, 1, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if submitted != 0 || failed != 0 || skipped != 1 {
		t.Errorf("want 0/0/1, got submitted=%d failed=%d skipped=%d", submitted, failed, skipped)
	}
}

func TestSyncPackages_SkipsOverImportLimit(t *testing.T) {
	// Build a file with maxImportsLocal+1 unique imports to trip the guard.
	var imports strings.Builder
	imports.WriteString("package mod\nimport (\n")
	for i := 0; i <= maxImportsLocal; i++ {
		fmt.Fprintf(&imports, "\t_ %q\n", fmt.Sprintf("gno.land/p/x%d/mod/v0", i))
	}
	imports.WriteString(")\n")

	paths := []string{"gno.land/p/big/mod/v0"}
	files := map[string]map[string]string{
		"gno.land/p/big/mod/v0": {"big.gno": imports.String()},
	}
	sub := &failingSubmitter{failOn: map[string]bool{}}
	st := &state{Packages: map[string]*stateEntry{}}

	submitted, _, skipped, _, _, err := syncPackages(paths, fakeFetch(files), sub, st, 1, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if submitted != 0 || skipped != 1 {
		t.Errorf("want 0 submitted / 1 skipped, got submitted=%d skipped=%d", submitted, skipped)
	}
}

// Round-2 fixes.

// TestSyncPackages_UnchangedPlusFailureIsNotAllFailed:
// A steady-state tick where most packages are unchanged and one known-bad
// package is retried and fails must NOT return an error (its failure
// alone would otherwise look like "all failed" and skip SetSyncedBlock
// every tick).
func TestSyncPackages_UnchangedPlusFailureIsNotAllFailed(t *testing.T) {
	good := "gno.land/p/good/mod/v0"
	bad := "gno.land/p/bad/mod/v0"
	paths := []string{good, bad}
	files := map[string]map[string]string{
		good: {"g.gno": "package mod\n"},
		bad:  {"b.gno": "package mod\n"},
	}
	sub := &failingSubmitter{failOn: map[string]bool{bad: true}}
	// Prior state: good is already upserted (hash matches), bad has no
	// prior entry so backoff doesn't suppress it — it will be retried
	// and fail.
	goodHash := hashFiles(files[good])
	st := &state{
		Packages:  map[string]*stateEntry{good: {Hash: goodHash, Block: 99}},
		TickCount: 7, // past the failureBackoffTicks window
	}

	submitted, unchanged, _, failed, _, err := syncPackages(paths, fakeFetch(files), sub, st, 100, 0, 0)
	if err != nil {
		t.Fatalf("one failing package alongside an unchanged one must not return error, got: %v", err)
	}
	if unchanged != 1 {
		t.Errorf("unchanged = %d, want 1", unchanged)
	}
	if failed != 1 {
		t.Errorf("failed = %d, want 1", failed)
	}
	if submitted != 0 {
		t.Errorf("submitted = %d, want 0", submitted)
	}
}

// TestSyncPackages_PermanentlyFailingPackageBacksOff:
// After a failure, the next tick (TickCount incremented, same hash)
// must skip that package under backoff — no retry, counted as unchanged.
func TestSyncPackages_PermanentlyFailingPackageBacksOff(t *testing.T) {
	bad := "gno.land/p/bad/mod/v0"
	files := map[string]map[string]string{
		bad: {"b.gno": "package mod\n"},
	}
	sub := &failingSubmitter{failOn: map[string]bool{bad: true}}

	// Tick 1: fresh failure. We also seed a "good" prior so the all-failed
	// error rule doesn't fire; this test is about the followup tick.
	good := "gno.land/p/good/mod/v0"
	files[good] = map[string]string{"g.gno": "package mod\n"}
	goodHash := hashFiles(files[good])
	st := &state{
		Packages:  map[string]*stateEntry{good: {Hash: goodHash, Block: 99}},
		TickCount: 1,
	}
	_, _, _, failed1, _, err := syncPackages([]string{good, bad}, fakeFetch(files), sub, st, 100, 0, 0)
	if err != nil {
		t.Fatalf("tick 1 unexpected error: %v", err)
	}
	if failed1 != 1 {
		t.Fatalf("tick 1 failed = %d, want 1", failed1)
	}
	entry := st.Packages[bad]
	if entry == nil || entry.Failures != 1 || entry.LastFailTick != 1 {
		t.Fatalf("tick 1 did not record failure: %+v", entry)
	}

	// Tick 2: Upsert should NOT be called for bad; the prior Upsert
	// attempts list is length 1 (the good package).
	callsBefore := len(sub.upserts)
	st.TickCount = 2
	submitted, unchanged, _, failed2, _, err := syncPackages([]string{good, bad}, fakeFetch(files), sub, st, 101, 0, 0)
	if err != nil {
		t.Fatalf("tick 2 unexpected error: %v", err)
	}
	if failed2 != 0 {
		t.Errorf("tick 2 failed = %d, want 0 (should be under backoff)", failed2)
	}
	if submitted != 0 {
		t.Errorf("tick 2 submitted = %d, want 0", submitted)
	}
	if unchanged != 2 {
		t.Errorf("tick 2 unchanged = %d, want 2 (good + bad under backoff)", unchanged)
	}
	if len(sub.upserts) != callsBefore {
		t.Errorf("tick 2 should not have called Upsert for the bad package; delta = %d",
			len(sub.upserts)-callsBefore)
	}
}

// TestSyncPackages_BackoffExpiresRetries: once failureBackoffTicks have
// passed, the bad package is retried.
func TestSyncPackages_BackoffExpiresRetries(t *testing.T) {
	bad := "gno.land/p/bad/mod/v0"
	files := map[string]map[string]string{
		bad: {"b.gno": "package mod\n"},
	}
	badHash := hashFiles(files[bad])
	sub := &failingSubmitter{failOn: map[string]bool{bad: true}}
	st := &state{
		Packages: map[string]*stateEntry{
			bad: {Hash: badHash, Block: 99, Failures: 1, LastFailTick: 1},
		},
		TickCount: 1 + failureBackoffTicks, // exactly at the boundary
	}
	_, _, _, failed, _, err := syncPackages([]string{bad}, fakeFetch(files), sub, st, 110, 0, 0)
	// Only path fails and no healthy baseline -> error. We only care
	// that it tried.
	if err == nil {
		t.Fatal("expected all-failed error when the only path is retried and still fails")
	}
	if failed != 1 {
		t.Errorf("failed = %d, want 1 (retry happened)", failed)
	}
	entry := st.Packages[bad]
	if entry.Failures != 2 {
		t.Errorf("Failures = %d, want 2 after a retry", entry.Failures)
	}
	if entry.LastFailTick != st.TickCount {
		t.Errorf("LastFailTick = %d, want %d", entry.LastFailTick, st.TickCount)
	}
}

// TestSyncPackages_DiscoversNonStdlibImports: a package whose imports
// include a non-stdlib path that is neither in the run's paths list
// nor in state is returned in `discovered` so run() can crawl it on a
// second pass. Stdlib imports are NOT discovered.
func TestSyncPackages_DiscoversNonStdlibImports(t *testing.T) {
	root := "gno.land/p/root/mod/v0"
	files := map[string]map[string]string{
		root: {"r.gno": `package mod
import (
	"strings"
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/ufmt/v0"
)
var _ = strings.ToUpper("x")
var _ = avl.Tree{}
var _ = ufmt.Sprintf("%s","x")
`},
	}
	sub := &failingSubmitter{failOn: map[string]bool{}}
	st := &state{Packages: map[string]*stateEntry{}, TickCount: 1}
	submitted, _, _, _, discovered, err := syncPackages([]string{root}, fakeFetch(files), sub, st, 10, 0, 0)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if submitted != 1 {
		t.Fatalf("submitted = %d, want 1", submitted)
	}
	want := map[string]bool{
		"gno.land/p/nt/avl/v0":  true,
		"gno.land/p/nt/ufmt/v0": true,
	}
	if len(discovered) != 2 {
		t.Errorf("discovered = %v, want 2 entries", discovered)
	}
	for _, d := range discovered {
		if !want[d] {
			t.Errorf("unexpected discovered path: %s", d)
		}
		if d == "strings" {
			t.Errorf("stdlib %q must not be discoverable", d)
		}
	}
}

// TestSyncPackages_IncrementalSave: during a long run with many successful
// upserts, state must be flushed to disk every stateFlushEvery packages
// (not only at the very end), so a mid-tick kill doesn't lose progress.
func TestSyncPackages_IncrementalSave(t *testing.T) {
	// Build N = stateFlushEvery*2 + 1 unique packages.
	n := stateFlushEvery*2 + 1
	paths := make([]string, 0, n)
	files := map[string]map[string]string{}
	for i := 0; i < n; i++ {
		p := fmt.Sprintf("gno.land/p/x%d/mod/v0", i)
		paths = append(paths, p)
		files[p] = map[string]string{"m.gno": "package mod\n"}
	}

	dir := t.TempDir()
	statePath := dir + "/state.json"
	st := &state{Path: statePath, Packages: map[string]*stateEntry{}, TickCount: 1}
	sub := &failingSubmitter{failOn: map[string]bool{}}

	submitted, _, _, _, _, err := syncPackages(paths, fakeFetch(files), sub, st, 100, 0, 0)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if submitted != n {
		t.Fatalf("submitted = %d, want %d", submitted, n)
	}

	// After the loop finished, the on-disk file reflects every success
	// because the final flush happens at the top-level save() in run().
	// The syncPackages contract we assert here is that incremental flushes
	// land on disk during the loop, so re-reading the file mid-loop would
	// see at least stateFlushEvery packages present. We approximate that
	// by re-reading now and confirming >= stateFlushEvery entries exist
	// — all of them written by the in-loop flushes, not a post-loop save().
	reloaded, lerr := loadState(statePath)
	if lerr != nil {
		t.Fatalf("loadState: %v", lerr)
	}
	if len(reloaded.Packages) < stateFlushEvery {
		t.Errorf("on-disk state has %d entries, want >= %d (incremental flushes should have landed)",
			len(reloaded.Packages), stateFlushEvery)
	}
}

// TestSyncPackages_DiscoveryDeDupes: an import that is already in state
// or already in the run's paths list is NOT returned in discovered,
// so run() won't crawl it twice.
func TestSyncPackages_DiscoveryDeDupes(t *testing.T) {
	root := "gno.land/p/root/mod/v0"
	already := "gno.land/p/already/mod/v0"  // in state
	inPaths := "gno.land/p/inpaths/mod/v0"  // in the run's paths list
	fresh := "gno.land/p/fresh/mod/v0"       // should be discovered
	files := map[string]map[string]string{
		root: {"r.gno": `package mod
import (
	"gno.land/p/already/mod/v0"
	"gno.land/p/inpaths/mod/v0"
	"gno.land/p/fresh/mod/v0"
)
var _ = already.X
var _ = inpaths.X
var _ = fresh.X
`},
		inPaths: {"i.gno": "package mod\nvar X = 1\n"},
	}
	sub := &failingSubmitter{failOn: map[string]bool{}}
	alreadyHash := hashFiles(files[root]) // any stable hash — just need presence in state
	st := &state{
		Packages: map[string]*stateEntry{
			already: {Hash: alreadyHash, Block: 1},
		},
		TickCount: 1,
	}
	_, _, _, _, discovered, err := syncPackages([]string{root, inPaths}, fakeFetch(files), sub, st, 10, 0, 0)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(discovered) != 1 || discovered[0] != fresh {
		t.Errorf("discovered = %v, want [%s]", discovered, fresh)
	}
}
