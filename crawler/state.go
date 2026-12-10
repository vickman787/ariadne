package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// state is the crawler's local checkpoint: per-package content hash
// and the last block height at which the hash was observed. Re-visiting
// a package whose hash has not changed skips the Upsert transaction,
// so re-running against a fully synced chain is cheap.
type state struct {
	LastSyncedBlock int64                  `json:"lastSyncedBlock"`
	TickCount       int64                  `json:"tickCount"`
	Packages        map[string]*stateEntry `json:"packages"`
	Path            string                 `json:"-"`
}

type stateEntry struct {
	Hash         string `json:"hash"`                   // sha256 of the canonicalised source
	Block        int64  `json:"block"`                  // block observed at
	Failures     int    `json:"failures,omitempty"`     // consecutive failed upserts for this hash
	LastFailTick int64  `json:"lastFailTick,omitempty"` // state.TickCount when the last failure happened
}

func loadState(path string) (*state, error) {
	s := &state{Path: path, Packages: map[string]*stateEntry{}}
	buf, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(buf, s); err != nil {
		return nil, err
	}
	if s.Packages == nil {
		s.Packages = map[string]*stateEntry{}
	}
	s.Path = path
	return s, nil
}

func (s *state) save() error {
	if s.Path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}

// hashFiles produces a deterministic sha256 over the package's files:
// filenames sorted, each followed by its byte length and its bytes.
// A re-run with the same content and same filenames yields the same
// hash; renaming or editing any file flips it.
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
		body := files[n]
		h.Write([]byte(body))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// derivedKind returns the string the realm expects for Kind: "realm"
// for paths under gno.land/r/, "package" for gno.land/p/, otherwise
// "package" by default (stdlib is never upserted, so this fallback
// should not be reached in practice).
func derivedKind(pkgPath string) string {
	if strings.HasPrefix(pkgPath, "gno.land/r/") {
		return "realm"
	}
	return "package"
}
