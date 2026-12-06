package main

import (
	"path/filepath"
	"testing"
)

func TestHashFilesDeterministic(t *testing.T) {
	a := map[string]string{"a.gno": "package foo\n", "b.gno": "package foo\nimport \"strings\"\n"}
	b := map[string]string{"b.gno": "package foo\nimport \"strings\"\n", "a.gno": "package foo\n"}
	ha := hashFiles(a)
	hb := hashFiles(b)
	if ha != hb {
		t.Errorf("hash depends on map order: %s vs %s", ha, hb)
	}
	c := map[string]string{"a.gno": "package foo\n", "b.gno": "package bar\n"}
	if hashFiles(c) == ha {
		t.Errorf("different content produced same hash")
	}
}

func TestDerivedKind(t *testing.T) {
	cases := map[string]string{
		"gno.land/r/demo/counter": "realm",
		"gno.land/r/me/app/v1":    "realm",
		"gno.land/p/nt/avl/v0":    "package",
	}
	for in, want := range cases {
		if got := derivedKind(in); got != want {
			t.Errorf("derivedKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "state.json")
	s, err := loadState(p)
	if err != nil {
		t.Fatalf("loadState empty: %v", err)
	}
	s.LastSyncedBlock = 42
	s.Packages["gno.land/p/x/v0"] = &stateEntry{Hash: "abc", Block: 10}
	if err := s.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	back, err := loadState(p)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if back.LastSyncedBlock != 42 {
		t.Errorf("LastSyncedBlock = %d", back.LastSyncedBlock)
	}
	e := back.Packages["gno.land/p/x/v0"]
	if e == nil || e.Hash != "abc" || e.Block != 10 {
		t.Errorf("round-trip entry: %+v", e)
	}
}
