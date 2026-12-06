package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// checkResult is the per-import row the CLI renders.
type checkResult struct {
	Path   string `json:"path"`
	Family string `json:"family,omitempty"`
	Ver    int    `json:"version"`
	Latest int    `json:"latest"`
	Behind bool   `json:"behind"`
	Via    string `json:"via"`
	Stdlib bool   `json:"stdlib,omitempty"`
}

// checkReport is what -json prints.
type checkReport struct {
	Realm   string         `json:"realm"`
	Total   int            `json:"total"`
	Behind  int            `json:"behind"`
	Imports []checkResult  `json:"imports"`
	Cache   []cacheMismatch `json:"cache,omitempty"`
}

// runCheck implements `ariadne check [dir]`. It reads the local dir,
// consults the realm for every gno.land import's family, and prints
// the result in table form (or JSON with -json). Exit code 1 if
// anything is behind so CI jobs can gate on it.
func runCheck(w io.Writer, realm, dir string, cli *rpcClient, jsonOut, noColor bool, skipCache bool) (behind int, err error) {
	modulePath, imports, files, err := readLocalPackage(dir)
	if err != nil {
		return 0, err
	}

	report := checkReport{Realm: modulePath}
	for _, imp := range imports {
		r := checkResult{Path: imp, Via: "direct"}
		if IsStdlib(imp) {
			r.Stdlib = true
			r.Ver, r.Latest = -1, -1
			report.Imports = append(report.Imports, r)
			continue
		}
		fam, ver := ParseVersion(imp)
		r.Family = fam
		r.Ver = ver
		r.Latest = ver
		raw, lErr := cli.QEval(realm, fmt.Sprintf("GetFamily(%q)", fam))
		if lErr != nil {
			return 0, fmt.Errorf("GetFamily(%s): %w", fam, lErr)
		}
		if jsonStr := unquoteQEval(raw); jsonStr != "" && jsonStr != "null" {
			var fam struct {
				Latest int `json:"latest"`
			}
			if jErr := json.Unmarshal([]byte(jsonStr), &fam); jErr == nil {
				r.Latest = fam.Latest
				if ver >= 0 && fam.Latest > ver {
					r.Behind = true
					report.Behind++
				}
			}
		}
		report.Imports = append(report.Imports, r)
	}
	report.Total = len(report.Imports)

	if !skipCache {
		report.Cache = detectStaleCache(cli, files, imports, modulePath)
	}

	if jsonOut {
		return report.Behind, writeJSON(w, report)
	}
	writeTable(w, report, noColor)
	return report.Behind, nil
}

// unquoteQEval strips vm/qeval's envelope. qeval returns values in the
// form `("<json>" string)` (for a string-returning function). We look
// for the outer parens and the typed literal and extract the inner
// string, unescaping any doubled quotes.
func unquoteQEval(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, " string)")
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSpace(s)
	// now s is a Go string literal: "..."
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unq, err := jsonUnquote(s)
		if err == nil {
			return unq
		}
	}
	return s
}

// jsonUnquote uses the Go stdlib's encoding/json to unescape a double-
// quoted string literal — qeval's quoting rules are the same.
func jsonUnquote(s string) (string, error) {
	var out string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return "", err
	}
	return out, nil
}

// --- rendering ------------------------------------------------------------

const (
	cRed    = "\x1b[31m"
	cGreen  = "\x1b[32m"
	cAmber  = "\x1b[33m"
	cGrey   = "\x1b[90m"
	cReset  = "\x1b[0m"
	cBold   = "\x1b[1m"
)

func writeTable(w io.Writer, r checkReport, noColor bool) {
	c := func(code, s string) string {
		if noColor {
			return s
		}
		return code + s + cReset
	}
	fmt.Fprintf(w, "ariadne 0.1 · checking %s\n\n", c(cBold, r.Realm))

	// width of the path column
	width := 0
	for _, e := range r.Imports {
		if len(e.Path) > width {
			width = len(e.Path)
		}
	}
	if width < 10 {
		width = 10
	}
	for _, e := range r.Imports {
		marker := c(cGreen, "  ✓")
		status := c(cGrey, "latest")
		switch {
		case e.Stdlib:
			marker = c(cGrey, "  ·")
			status = c(cGrey, "stdlib")
		case e.Behind:
			marker = c(cRed, "  ✗")
			status = c(cRed, fmt.Sprintf("v%d available", e.Latest))
		case e.Ver < 0:
			marker = c(cAmber, "  !")
			status = c(cAmber, "unversioned")
		}
		fmt.Fprintf(w, "%s %-*s  %s\n", marker, width, e.Path, status)
	}
	fmt.Fprintln(w)
	if r.Behind == 0 {
		fmt.Fprintln(w, c(cGreen, "all imports up to date"))
	} else {
		fmt.Fprintf(w, "%s imports behind\n", c(cRed, fmt.Sprintf("%d of %d", r.Behind, r.Total)))
	}
	if len(r.Cache) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, c(cAmber, "Local cache"))
		for _, cm := range r.Cache {
			fmt.Fprintf(w, "  %s %s cached copy differs from the on-chain source\n", c(cAmber, "!"), cm.Path)
			fmt.Fprintf(w, "    fix: ariadne refresh %s\n", cm.Path)
		}
	}
}

func writeJSON(w io.Writer, r checkReport) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
