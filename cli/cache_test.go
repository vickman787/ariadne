package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashFilesDeterministic(t *testing.T) {
	a := map[string]string{"a.gno": "package foo\n"}
	b := map[string]string{"a.gno": "package foo\n"}
	c := map[string]string{"a.gno": "package bar\n"}
	if hashFiles(a) != hashFiles(b) {
		t.Errorf("same content, different hash")
	}
	if hashFiles(a) == hashFiles(c) {
		t.Errorf("different content, same hash")
	}
}

func TestGnoHomeEnvOverride(t *testing.T) {
	t.Setenv("GNOHOME", "C:\\custom\\gno")
	t.Setenv("GNO_HOME", "")
	got, err := gnoHome()
	if err != nil {
		t.Fatal(err)
	}
	if got != "C:\\custom\\gno" {
		t.Errorf("gnoHome = %q, want override", got)
	}
}

func TestModCacheDir(t *testing.T) {
	t.Setenv("GNOHOME", filepath.Join("C:", "tmp", "gno"))
	t.Setenv("GNO_HOME", "")
	dir, err := modCacheDir("gno.land/p/nt/avl/v1")
	if err != nil {
		t.Fatal(err)
	}
	wantParts := []string{"gno", "pkg", "mod", "gno.land", "p", "nt", "avl", "v1"}
	for _, p := range wantParts {
		if !strings.Contains(dir, p) {
			t.Errorf("modCacheDir missing %q in %q", p, dir)
		}
	}
}

func TestRefreshCacheRefusesOutsideHome(t *testing.T) {
	// GNOHOME points into a temp dir; the path argument tries to escape it.
	t.Setenv("GNOHOME", t.TempDir())
	t.Setenv("GNO_HOME", "")
	err := refreshCache("../../../etc", true, nil)
	if err == nil {
		t.Fatalf("refresh with path outside GNOHOME should refuse")
	}
}

func TestRefreshCacheRemovesDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GNOHOME", home)
	t.Setenv("GNO_HOME", "")

	dir := filepath.Join(home, "pkg", "mod", "gno.land", "p", "nt", "x", "v0")
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "x.gno"), []byte("package x\n"), 0o644))

	if err := refreshCache("gno.land/p/nt/x/v0", true, nil); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("dir still exists: err=%v", err)
	}
}

func TestRefreshCachePromptsWhenNotYes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GNOHOME", home)
	t.Setenv("GNO_HOME", "")
	dir := filepath.Join(home, "pkg", "mod", "gno.land", "p", "q", "v0")
	must(t, os.MkdirAll(dir, 0o755))

	// answers "n"
	err := refreshCache("gno.land/p/q/v0", false, func(_ string) (string, error) {
		return "n\n", nil
	})
	if err == nil || err.Error() != "aborted" {
		t.Fatalf("expected aborted, got %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("dir should still exist after no-op refresh, got %v", err)
	}
}
