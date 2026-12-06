package main

import (
	"reflect"
	"testing"
)

func TestParseImports(t *testing.T) {
	files := map[string]string{
		"tree.gno": `package foo

import (
	"strings"
	"gno.land/p/nt/avl/v0"
)

var x = strings.ToUpper("hi")
`,
		"other.gno": `package foo

import (
	"strings"
	"chain"
)
`,
		// _test.gno must be ignored
		"tree_test.gno": `package foo
import "testing"
`,
		// _filetest.gno must be ignored
		"docs_filetest.gno": `package foo
import "fmt"
`,
		// non-.gno files must be ignored
		"README.md": "# hi\n",
	}
	got, err := parseImports(files)
	if err != nil {
		t.Fatalf("parseImports: %v", err)
	}
	want := []string{"chain", "gno.land/p/nt/avl/v0", "strings"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("imports = %v, want %v", got, want)
	}
}

func TestParseImportsBadSyntax(t *testing.T) {
	files := map[string]string{
		"bad.gno": "package foo\nimport \"strings\n", // unterminated string
	}
	if _, err := parseImports(files); err == nil {
		t.Fatalf("parseImports(bad) returned nil error")
	}
}

func TestParseVersionParity(t *testing.T) {
	// Crawler-side parity with the realm's parseVersion, same cases as
	// realm/ariadne/versions_test.gno. If the two ever drift, dry-run
	// will tell a different story from the realm.
	cases := []struct {
		in      string
		fam     string
		version int
	}{
		{"gno.land/p/nt/avl/v0", "gno.land/p/nt/avl", 0},
		{"gno.land/p/nt/avl/v1", "gno.land/p/nt/avl", 1},
		{"gno.land/p/nt/avl/v10", "gno.land/p/nt/avl", 10},
		{"gno.land/p/nt/avl", "gno.land/p/nt/avl", -1},
		{"gno.land/p/nt/version", "gno.land/p/nt/version", -1},
		{"gno.land/p/nt/avl/v", "gno.land/p/nt/avl/v", -1},
		{"gno.land/p/nt/avl/v01", "gno.land/p/nt/avl/v01", -1},
		{"strings", "strings", -1},
	}
	for _, c := range cases {
		fam, v := ParseVersion(c.in)
		if fam != c.fam || v != c.version {
			t.Errorf("ParseVersion(%q) = (%q,%d), want (%q,%d)",
				c.in, fam, v, c.fam, c.version)
		}
	}
}

func TestIsStdlib(t *testing.T) {
	cases := []struct {
		in string
		is bool
	}{
		{"strings", true},
		{"chain", true},
		{"encoding/json", true},
		{"gno.land/p/nt/avl/v1", false},
	}
	for _, c := range cases {
		if got := IsStdlib(c.in); got != c.is {
			t.Errorf("IsStdlib(%q) = %v, want %v", c.in, got, c.is)
		}
	}
}
