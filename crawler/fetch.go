package main

import (
	"fmt"
	"strings"
)

// listPackages queries vm/qpaths for every package under a prefix.
// The node returns newline-separated paths; empty lines are dropped.
// A prefix of "gno.land/r/" lists realms, "gno.land/p/" lists packages,
// "gno.land/" lists both.
func listPackages(c *rpcClient, prefix string) ([]string, error) {
	data, err := c.ABCIQuery("vm/qpaths", []byte(prefix))
	if err != nil {
		return nil, fmt.Errorf("vm/qpaths %s: %w", prefix, err)
	}
	text := string(data)
	raw := strings.Split(text, "\n")
	paths := make([]string, 0, len(raw))
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		paths = append(paths, p)
	}
	return paths, nil
}

// fetchPackageFiles pulls every .gno source file for one package path.
//
// Protocol: calling vm/qfile on a package path returns a newline-
// separated list of file names in that package; calling it on
// "<pkgpath>/<file>" returns the raw bytes of that file.
func fetchPackageFiles(c *rpcClient, pkgPath string) (map[string]string, error) {
	listRaw, err := c.ABCIQuery("vm/qfile", []byte(pkgPath))
	if err != nil {
		return nil, fmt.Errorf("vm/qfile %s: %w", pkgPath, err)
	}
	names := strings.Split(strings.TrimSpace(string(listRaw)), "\n")
	out := map[string]string{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || !strings.HasSuffix(n, ".gno") {
			continue
		}
		body, err := c.ABCIQuery("vm/qfile", []byte(pkgPath+"/"+n))
		if err != nil {
			return nil, fmt.Errorf("vm/qfile %s/%s: %w", pkgPath, n, err)
		}
		out[n] = string(body)
	}
	return out, nil
}
