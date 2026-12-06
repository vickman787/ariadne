package main

import (
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// parseImports returns the unique, sorted set of import paths across
// every .gno file in files. _test.gno and _filetest.gno files are
// skipped per the spec. Unparseable files produce an error so the
// caller can decide whether to retry or skip the package; individual
// parse failures are not silently dropped.
//
// files maps base filename ("tree.gno") to its contents.
func parseImports(files map[string]string) ([]string, error) {
	set := map[string]struct{}{}
	fset := token.NewFileSet()
	for name, src := range files {
		if !strings.HasSuffix(name, ".gno") {
			continue
		}
		if strings.HasSuffix(name, "_test.gno") || strings.HasSuffix(name, "_filetest.gno") {
			continue
		}
		f, err := parser.ParseFile(fset, name, src, parser.ImportsOnly)
		if err != nil {
			return nil, &parseError{file: name, err: err}
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			set[path] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

type parseError struct {
	file string
	err  error
}

func (e *parseError) Error() string { return "parse " + e.file + ": " + e.err.Error() }

// ParseVersion mirrors the realm's parseVersion function byte-for-byte
// so a crawler dry-run and the realm's own storage agree on
// family/version for every indexed path. If this ever drifts, the
// crawler's estimate of "which family does this path belong to" will
// disagree with the on-chain view; a dedicated test enforces parity.
func ParseVersion(path string) (string, int) {
	i := strings.LastIndexByte(path, '/')
	if i < 0 {
		return path, -1
	}
	seg := path[i+1:]
	if len(seg) < 2 || seg[0] != 'v' {
		return path, -1
	}
	digits := seg[1:]
	if len(digits) > 1 && digits[0] == '0' {
		return path, -1
	}
	n := 0
	for _, c := range digits {
		if c < '0' || c > '9' {
			return path, -1
		}
		n = n*10 + int(c-'0')
	}
	return path[:i], n
}

// IsStdlib mirrors the realm's isStdlib helper.
func IsStdlib(imp string) bool {
	i := strings.IndexByte(imp, '/')
	first := imp
	if i >= 0 {
		first = imp[:i]
	}
	return !strings.Contains(first, ".")
}
