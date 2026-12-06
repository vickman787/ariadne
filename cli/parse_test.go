package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadLocalPackage(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "gnomod.toml"),
		[]byte("module = \"gno.land/r/me/app/v1\"\ngno = \"0.9\"\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "app.gno"),
		[]byte(`package app

import (
	"strings"
	"gno.land/p/nt/avl/v1"
)

var _ = strings.ToUpper
`), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "app_test.gno"),
		[]byte("package app\nimport \"testing\"\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0o644))

	mod, imports, files, err := readLocalPackage(dir)
	if err != nil {
		t.Fatal(err)
	}
	if mod != "gno.land/r/me/app/v1" {
		t.Errorf("module = %q", mod)
	}
	if len(imports) != 2 || imports[0] != "gno.land/p/nt/avl/v1" || imports[1] != "strings" {
		t.Errorf("imports = %v", imports)
	}
	if _, ok := files["app_test.gno"]; !ok {
		t.Errorf("app_test.gno should still appear in files map (for cache compare)")
	}
}

func TestParseModulePath(t *testing.T) {
	cases := map[string]string{
		`module = "gno.land/r/x"`:                 "gno.land/r/x",
		`module  =  "gno.land/r/y"  # comment`:    "gno.land/r/y",
		`gno = "0.9"`:                             "",
		``:                                        "",
		"module = \"x\"\ngno = \"0.9\"\n":          "x",
	}
	for in, want := range cases {
		if got := parseModulePath(in); got != want {
			t.Errorf("parseModulePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseVersionAndStdlibParity(t *testing.T) {
	cases := []struct {
		in  string
		fam string
		ver int
	}{
		{"gno.land/p/nt/avl/v0", "gno.land/p/nt/avl", 0},
		{"gno.land/p/nt/avl/v10", "gno.land/p/nt/avl", 10},
		{"gno.land/p/nt/avl", "gno.land/p/nt/avl", -1},
		{"gno.land/p/nt/avl/v01", "gno.land/p/nt/avl/v01", -1},
		{"strings", "strings", -1},
	}
	for _, c := range cases {
		fam, v := ParseVersion(c.in)
		if fam != c.fam || v != c.ver {
			t.Errorf("ParseVersion(%q) = (%q,%d), want (%q,%d)", c.in, fam, v, c.fam, c.ver)
		}
	}
	if !IsStdlib("strings") || IsStdlib("gno.land/p/nt/avl/v1") {
		t.Errorf("IsStdlib branches wrong")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
