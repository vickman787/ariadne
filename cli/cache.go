package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// gnoHome mirrors gno.land/gnovm/pkg/gnoenv.HomeDir: GNOHOME env wins,
// then the deprecated GNO_HOME, then os.UserConfigDir()/"gno" (which
// is %APPDATA%\gno on Windows and ~/.config/gno on Linux).
func gnoHome() (string, error) {
	if d := os.Getenv("GNOHOME"); d != "" {
		return d, nil
	}
	if d := os.Getenv("GNO_HOME"); d != "" {
		return d, nil
	}
	ucd, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("UserConfigDir: %w", err)
	}
	return filepath.Join(ucd, "gno"), nil
}

// modCacheDir returns the directory in which gno caches source for an
// import path, matching gno's own layout (<gnohome>/pkg/mod/<path>
// with slashes kept as forward slashes on Linux and native separators
// on Windows — we use filepath.Join so this is correct on both).
func modCacheDir(path string) (string, error) {
	home, err := gnoHome()
	if err != nil {
		return "", err
	}
	parts := strings.Split(path, "/")
	return filepath.Join(append([]string{home, "pkg", "mod"}, parts...)...), nil
}

type cacheMismatch struct {
	Path     string `json:"path"`
	LocalDir string `json:"localDir"`
	Reason   string `json:"reason"`
}

// detectStaleCache compares each gno.land import (that is not the
// realm being checked itself) against the local mod cache. Mismatch
// is reported when a .gno file is present locally but its sha256
// differs from the on-chain source. Missing files, extra files, and
// renamed files all flip the hash so they all surface.
//
// The caller passes `files` (the realm's own files) so we can skip
// comparing the realm to itself; `imports` is the already-filtered
// import list.
func detectStaleCache(cli *rpcClient, _ map[string]string, imports []string, selfPath string) []cacheMismatch {
	var out []cacheMismatch
	seen := map[string]bool{}
	for _, imp := range imports {
		if IsStdlib(imp) || imp == selfPath {
			continue
		}
		if !strings.HasPrefix(imp, "gno.land/") {
			continue
		}
		if seen[imp] {
			continue
		}
		seen[imp] = true

		dir, err := modCacheDir(imp)
		if err != nil {
			continue
		}
		localFiles, err := readLocalGnoFiles(dir)
		if err != nil {
			// not cached locally — not a mismatch, just nothing to compare
			continue
		}
		if len(localFiles) == 0 {
			continue
		}
		onChain, err := fetchOnChainFiles(cli, imp)
		if err != nil {
			out = append(out, cacheMismatch{Path: imp, LocalDir: dir, Reason: "cannot read on-chain: " + err.Error()})
			continue
		}
		if hashFiles(localFiles) != hashFiles(onChain) {
			out = append(out, cacheMismatch{Path: imp, LocalDir: dir, Reason: "content differs from on-chain source"})
		}
	}
	return out
}

// readLocalGnoFiles returns the map of .gno file contents in dir.
// Returns an os.PathError when dir does not exist (treat as "not
// cached" at the call site).
func readLocalGnoFiles(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".gno") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out[e.Name()] = string(b)
	}
	return out, nil
}

func fetchOnChainFiles(cli *rpcClient, pkg string) (map[string]string, error) {
	raw, err := cli.QFile(pkg)
	if err != nil {
		return nil, err
	}
	names := strings.Split(strings.TrimSpace(string(raw)), "\n")
	out := map[string]string{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || !strings.HasSuffix(n, ".gno") {
			continue
		}
		body, err := cli.QFile(pkg + "/" + n)
		if err != nil {
			return nil, err
		}
		out[n] = string(body)
	}
	return out, nil
}

// hashFiles is the same deterministic sha256 the crawler uses: sorted
// filename + 0x00 + body + 0x00.
func hashFiles(files map[string]string) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write([]byte(files[n]))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// refreshCache removes an import's local cache directory so the next
// `gno` build pulls a fresh copy. yes==true skips the confirmation
// prompt; passing a reader that returns anything but "y\n" refuses.
func refreshCache(path string, yes bool, prompt func(string) (string, error)) error {
	if path == "" {
		return errors.New("refresh: empty path")
	}
	dir, err := modCacheDir(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("nothing to remove at %s", dir)
	}
	if !yes {
		if prompt == nil {
			return errors.New("refresh: refuse to delete without -y and with no prompt reader")
		}
		ans, err := prompt(fmt.Sprintf("Delete %s? [y/N] ", dir))
		if err != nil {
			return err
		}
		if strings.TrimSpace(strings.ToLower(ans)) != "y" {
			return errors.New("aborted")
		}
	}
	// safety belt: refuse to remove anything outside the gno home
	home, _ := gnoHome()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	homeAbs, _ := filepath.Abs(home)
	if !strings.HasPrefix(abs+string(filepath.Separator), homeAbs+string(filepath.Separator)) {
		return fmt.Errorf("refresh: %s is outside %s", abs, homeAbs)
	}
	return os.RemoveAll(dir)
}

// _ = runtime: keeps the import live on platforms where it is only
// used through build tags. (Currently we don't branch on GOOS, but
// leaving the import pattern in place avoids churn when we do.)
var _ = runtime.GOOS
