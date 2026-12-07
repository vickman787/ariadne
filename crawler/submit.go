package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// submitter is the interface the crawler uses to push an Upsert onto
// the chain. Having an interface lets the dry-run mode substitute a
// recorder without changing the orchestration code.
type submitter interface {
	Upsert(path, kind, importsCSV, deployer string, block int64) error
	SetSyncedBlock(h int64) error
}

// gnokeySubmitter shells out to the `gnokey maketx call` command. The
// indexer key name lives on the host running the crawler; this process
// never sees a mnemonic.
type gnokeySubmitter struct {
	Realm    string
	ChainID  string
	Remote   string
	KeyName  string
	GasFee   string
	GasWant  string
	KeyPass  string // only read when non-empty; piped on stdin
	Bin      string // "gnokey" by default
}

func (s *gnokeySubmitter) bin() string {
	if s.Bin == "" {
		return "gnokey"
	}
	return s.Bin
}

func (s *gnokeySubmitter) run(fn string, args []string) error {
	cmdArgs := []string{
		"maketx", "call",
		"-pkgpath", s.Realm,
		"-func", fn,
		"-gas-fee", s.GasFee,
		"-gas-wanted", s.GasWant,
		"-chainid", s.ChainID,
		"-remote", s.Remote,
		"-broadcast",
		"-send", "",
	}
	if s.KeyPass != "" {
		cmdArgs = append(cmdArgs, "-insecure-password-stdin")
	}
	for _, a := range args {
		cmdArgs = append(cmdArgs, "-args", a)
	}
	cmdArgs = append(cmdArgs, s.KeyName)
	cmd := exec.Command(s.bin(), cmdArgs...)
	if s.KeyPass != "" {
		cmd.Stdin = strings.NewReader(s.KeyPass + "\n")
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w\nstderr: %s", s.bin(), fn, err, errb.String())
	}
	return nil
}

func (s *gnokeySubmitter) Upsert(path, kind, importsCSV, deployer string, block int64) error {
	return s.run("Upsert", []string{path, kind, importsCSV, deployer, strconv.FormatInt(block, 10)})
}

func (s *gnokeySubmitter) SetSyncedBlock(h int64) error {
	return s.run("SetSyncedBlock", []string{strconv.FormatInt(h, 10)})
}

// dryRunSubmitter records every call it would have made. Used for the
// -dry-run flag and in tests.
type dryRunSubmitter struct {
	Calls []dryCall
}

type dryCall struct {
	Fn   string
	Args []string
}

func (d *dryRunSubmitter) Upsert(path, kind, importsCSV, deployer string, block int64) error {
	d.Calls = append(d.Calls, dryCall{
		Fn:   "Upsert",
		Args: []string{path, kind, importsCSV, deployer, strconv.FormatInt(block, 10)},
	})
	return nil
}

func (d *dryRunSubmitter) SetSyncedBlock(h int64) error {
	d.Calls = append(d.Calls, dryCall{
		Fn:   "SetSyncedBlock",
		Args: []string{strconv.FormatInt(h, 10)},
	})
	return nil
}

func (d *dryRunSubmitter) String() string {
	var b strings.Builder
	for _, c := range d.Calls {
		b.WriteString(c.Fn)
		b.WriteByte('(')
		for i, a := range c.Args {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.Quote(a))
		}
		b.WriteString(")\n")
	}
	return b.String()
}
