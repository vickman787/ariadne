// ariadne is the command-line companion to the Ariadne realm. It
// reads a local realm/package directory, asks the on-chain realm
// what the latest version of each import is, and prints a table. It
// also detects stale entries in the local `gno` module cache
// (`~/.config/gno/pkg/mod/...`) and offers to refresh them.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
)

const (
	defaultRealm  = "gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne"
	defaultRemote = "https://rpc.onyx.testnets.gno.land:443"
)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "check":
		os.Exit(cmdCheck(os.Args[2:]))
	case "refresh":
		os.Exit(cmdRefresh(os.Args[2:]))
	case "-h", "--help", "help":
		usage(os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "ariadne: unknown command %q\n\n", os.Args[1])
		usage(os.Stderr)
		os.Exit(2)
	}
}

func usage(w *os.File) {
	fmt.Fprintln(w, `ariadne — dependency / version checker for gno.land realms

Usage:
    ariadne check [dir]          check a realm against the on-chain registry
    ariadne refresh <pkg-path>   delete a cached copy so gno refetches it

Flags for `+"`check`"+`:
    -realm path       Ariadne realm path (default `+defaultRealm+`)
    -remote url       Tendermint RPC endpoint (default `+defaultRemote+`)
    -json             machine-readable output; exit 0 even when imports are behind
    -no-color         never emit ANSI colors
    -no-cache         skip the local-cache mismatch check

Flags for `+"`refresh`"+`:
    -y                skip the confirmation prompt`)
}

func cmdCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	realm := fs.String("realm", defaultRealm, "ariadne realm path")
	remote := fs.String("remote", defaultRemote, "Tendermint RPC endpoint")
	asJSON := fs.Bool("json", false, "machine-readable output")
	noColor := fs.Bool("no-color", false, "disable ANSI colors")
	noCache := fs.Bool("no-cache", false, "skip local-cache mismatch check")
	fs.Parse(args)

	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}

	isTTY := false
	if fi, err := os.Stdout.Stat(); err == nil {
		isTTY = (fi.Mode() & os.ModeCharDevice) != 0
	}
	useColor := !*noColor && isTTY && !*asJSON

	cli := newRPCClient(*remote)
	behind, err := runCheck(os.Stdout, *realm, dir, cli, *asJSON, !useColor, *noCache)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ariadne check: %v\n", err)
		return 1
	}
	if behind > 0 && !*asJSON {
		return 1
	}
	return 0
}

func cmdRefresh(args []string) int {
	fs := flag.NewFlagSet("refresh", flag.ExitOnError)
	yes := fs.Bool("y", false, "skip confirmation")
	fs.Parse(args)
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: ariadne refresh <pkg-path>")
		return 2
	}
	reader := bufio.NewReader(os.Stdin)
	err := refreshCache(fs.Arg(0), *yes, func(p string) (string, error) {
		fmt.Fprint(os.Stdout, p)
		return reader.ReadString('\n')
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "ariadne refresh: %v\n", err)
		return 1
	}
	fmt.Fprintf(os.Stdout, "removed cached copy of %s\n", fs.Arg(0))
	return 0
}
