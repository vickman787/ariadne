package main

import (
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// readLocalPackage reads a realm/package directory the way `gno test`
// does: every *.gno file except *_test.gno / *_filetest.gno, plus
// gnomod.toml for the module path. Returns a sorted import list and
// the module path.
func readLocalPackage(dir string) (modulePath string, imports []string, files map[string]string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", nil, nil, err
	}
	files = map[string]string{}
	var modBody string
	fset := token.NewFileSet()
	set := map[string]struct{}{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		full := filepath.Join(dir, name)
		if name == "gnomod.toml" {
			b, rErr := os.ReadFile(full)
			if rErr != nil {
				return "", nil, nil, rErr
			}
			modBody = string(b)
			continue
		}
		if !strings.HasSuffix(name, ".gno") {
			continue
		}
		b, rErr := os.ReadFile(full)
		if rErr != nil {
			return "", nil, nil, rErr
		}
		files[name] = string(b)
		if strings.HasSuffix(name, "_test.gno") || strings.HasSuffix(name, "_filetest.gno") {
			continue
		}
		f, pErr := parser.ParseFile(fset, name, b, parser.ImportsOnly)
		if pErr != nil {
			return "", nil, nil, pErr
		}
		for _, imp := range f.Imports {
			p, uErr := strconv.Unquote(imp.Path.Value)
			if uErr != nil {
				continue
			}
			set[p] = struct{}{}
		}
	}
	for p := range set {
		imports = append(imports, p)
	}
	sort.Strings(imports)
	modulePath = parseModulePath(modBody)
	if modulePath == "" {
		return "", nil, nil, errors.New("no `module = \"...\"` line in gnomod.toml")
	}
	return modulePath, imports, files, nil
}

// parseModulePath extracts the quoted string on a `module = "..."` line
// from gnomod.toml. gnomod.toml is a tiny subset of TOML; a dependency
// on an external TOML parser is not worth it for one line.
func parseModulePath(body string) string {
	for _, line := range strings.Split(body, "\n") {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "module") {
			continue
		}
		eq := strings.IndexByte(s, '=')
		if eq < 0 {
			continue
		}
		v := strings.TrimSpace(s[eq+1:])
		// strip a trailing `# comment` outside the quoted string
		if len(v) > 0 && v[0] == '"' {
			if end := strings.IndexByte(v[1:], '"'); end >= 0 {
				return v[1 : 1+end]
			}
		}
	}
	return ""
}

// ParseVersion / IsStdlib mirror the realm's helpers — same rules,
// same edge cases. Kept here (rather than importing a shared pkg) so
// the CLI module stays standalone.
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

func IsStdlib(imp string) bool {
	i := strings.IndexByte(imp, '/')
	first := imp
	if i >= 0 {
		first = imp[:i]
	}
	return !strings.Contains(first, ".")
}
