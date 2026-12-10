package main

import (
	"fmt"
	"strings"
	"testing"
)

// failingSubmitter fails Upsert for any path in failOn; every other
// path and SetSyncedBlock succeed.
type failingSubmitter struct {
	failOn   map[string]bool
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
	return nil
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
	st := &state{Packages: map[string]*stateEntry{}}

	submitted, skipped, failed, err := syncPackages(paths, fakeFetch(files), sub, st, 100, 0, 0)
	if err != nil {
		t.Fatalf("unexpected top-level error: %v", err)
	}
	if submitted != 2 {
		t.Errorf("submitted = %d, want 2", submitted)
	}
	if failed != 1 {
		t.Errorf("failed = %d, want 1", failed)
	}
	if skipped != 0 {
		t.Errorf("skipped = %d, want 0", skipped)
	}
	// The two good packages should be remembered so they aren't re-sent.
	if _, ok := st.Packages["gno.land/p/a/mod/v0"]; !ok {
		t.Error("state should remember p/a/mod/v0")
	}
	if _, ok := st.Packages["gno.land/p/c/mod/v0"]; !ok {
		t.Error("state should remember p/c/mod/v0")
	}
	// The failed one must NOT be in state, so the next run retries it.
	if _, ok := st.Packages["gno.land/p/b/mod/v0"]; ok {
		t.Error("state must NOT remember the failed p/b/mod/v0 — it should be retried")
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
	st := &state{Packages: map[string]*stateEntry{}}

	_, _, failed, err := syncPackages(paths, fakeFetch(files), sub, st, 100, 0, 0)
	if err == nil {
		t.Fatal("expected error when every upsert fails")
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

	submitted, skipped, failed, err := syncPackages(paths, fakeFetch(nil), sub, st, 1, 0, 0)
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

	submitted, skipped, _, err := syncPackages(paths, fakeFetch(files), sub, st, 1, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if submitted != 0 || skipped != 1 {
		t.Errorf("want 0 submitted / 1 skipped, got submitted=%d skipped=%d", submitted, skipped)
	}
}
