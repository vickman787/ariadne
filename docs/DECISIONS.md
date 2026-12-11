# Decisions

A running log of choices made while building Ariadne and what motivated them.
Each entry has a date, a decision, and the alternative(s) considered.

## 2026-12-11 — Known limits of the deployed realm version

The realm at `gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne`
is immutable; a change means a new realm path and a full re-index. The
items below are therefore patched in the web app for the hackathon and
scheduled for the next realm version.

- **"Most imported" counts stdlib.** The realm's `collectMostImported`
  walks every import edge, including standard-library paths (`strings`,
  `strconv`, `errors`, …). The web app filters these client-side with
  `isStdlib`, so the two surfaces disagree. Fix for next realm version:
  skip `isStdlib(path)` inside `collectMostImported`.
- **Check view counts stdlib in "imports behind".** A `check/<path>`
  route reports `N of M imports behind` where M includes stdlib
  imports that the registry does not track and that cannot be behind
  by construction. Fix: split the count into
  `N of (M − stdlib) gno.land imports behind · stdlib skipped`.
- **"Block" is seen-at, not published-at.** `Upsert` is called with
  the crawler's current chain height, so every package indexed during
  a catch-up run shares the same block number. A real publish-height
  lookup needs a tx-indexer (`MsgAddPackage` for that path); the web
  app relabels the column as "Seen at block" in the meantime.

## 2026-12-06 — Project bootstrap

- **Hackathon:** Gnome Tavern Hackathon (Gno.land x DoraHacks).
  Submissions close 2026-12-18 01:00 UTC.
- **Target chain:** Onyx testnet, chain id `onyx-1`.
- **Realm path pattern:** `gno.land/r/<deployer-address>/ariadne` (or a
  registered namespace if one is available at deploy time).
- **Registry storage:** `avl.Tree` everywhere — maps are refused for
  collections that grow, per the spec.
- **Trust model:** off-chain crawler pushes into the realm with a single
  indexer key. Anyone can re-run the open-source crawler.
- **Web stack (stretch):** static HTML/CSS/JS, no build step, Adena wallet
  for Follow/Unfollow only.

## 2026-12-06 — Toolchain versions

Installed on the dev machine:

- Go: `go1.27.4 windows/amd64` (installed via `winget install GoLang.Go`).
- gno source: `github.com/gnolang/gno` at commit
  `4c8ca191a08e1d8d794cac73b6c879e72a492ce0`
  (Dec 4 2026, "fix(tm2,gno.land,gnovm): p2p, block sync, VM and gnoweb
  fixes from v1.8.1 (#6577)"). The repo has no tags; the nearest release
  mentioned in the commit subject is **v1.8.1**.
- Binaries, built with `go install` from that tree into
  `%USERPROFILE%\go\bin`: `gno`, `gnokey`, `gnoland`, `gnoweb`, `gnodev`
  (the last one lives in `contribs/gnodev`).

Rebuild recipe (also documented in the README once M4 lands):

```
winget install --id GoLang.Go -e
git clone --depth 1 https://github.com/gnolang/gno %USERPROFILE%\src\gno
cd %USERPROFILE%\src\gno
go install ./gnovm/cmd/gno ./gno.land/cmd/gnokey ./gno.land/cmd/gnoland ./gno.land/cmd/gnoweb
cd contribs\gnodev
go install .
```

## 2026-12-06 — Gno realm syntax, as observed in current examples

Read from `examples/gno.land/r/demo/counter`,
`examples/gno.land/r/nt/grc20reg/v0`,
`examples/gno.land/r/demo/defi/atomicswap`, and the `avl` package.

- `gnomod.toml` has two keys: `module = "gno.land/r/<ns>/<name>"` and
  `gno = "0.9"`. Ariadne's realm uses the same shape.
- **Crossing functions** declare a `realm` as the first parameter named
  `cur`: `func Foo(cur realm, …)`. Callers that themselves hold a `cur`
  cross into it with `Foo(cross(cur), …)`. Tests use `Foo(cross(cur), …)`
  and the test signature itself takes `cur realm, t *testing.T` when it
  calls crossing functions.
- **Non-crossing** realm-parameter functions use the shape
  `func Foo(_ int, rlm realm, …)` so the realm parameter is in a later
  position — a realm parameter in position 0 must be named `cur` and is
  always crossing.
- **Caller identity**:
  - `cur.Previous().Address()` returns the address of the direct caller.
  - `cur.Previous().PkgPath()` returns the caller's realm/package path.
  - `cur.Previous().IsUserCall()` is true when the direct caller is a
    signing user (not another realm).
  - The older `std.GetOrigCaller` / `std.PreviousRealm` APIs no longer
    appear in these examples.
- `address` is a built-in type (not `std.Address`).
- Chain-side effects like events come from `import "chain"`:
  `chain.Emit(name, k, v, …)`.
- Standard library imports used: `"strings"`, `"strconv"`, `"testing"`,
  `"chain"`.
- `avl.Tree` API matches the spec: `NewTree`, `Set`, `Get`, `Has`,
  `Remove`, `Iterate(start, end, cb)`, `IterateByOffset(offset, count,
  cb)`, `Size`. The callback signature is `func(key string, value any)
  bool` (return true to stop).
- Rendering a page still uses `func Render(path string) string` returning
  Markdown. `gno.land/p/nt/mux/v0` is the idiomatic router.

**Ariadne consequences (all applied):**

- Admin functions (`SetIndexer`, `Upsert`, `SetSyncedBlock`) are
  crossing functions (`func X(cur realm, …)`) with caller checks via
  `cur.Previous().Address()`. In tests, cross-realm aborts are
  caught with `uassert.AbortsWithMessage` rather than `recover()`;
  recover only catches same-realm panics.
- `Follow` / `Unfollow` are crossing functions; the follower address
  is `cur.Previous().Address()`. Both are open to any valid address.
- Reads (`GetPackage`, `ImportedBy`, `Check`, `Stats`, `NewVersions`,
  `MostImported`, `GetFamily`, `Followers`, `Following`) have no
  `realm` parameter and return JSON strings.
- Paths are plain `string`; addresses use the builtin `address` type.

## 2026-12-07 — CLI stale-cache: hash both sides with the same recipe

The CLI's "local cache differs from on-chain source" check and the
crawler's "has this package changed since last run?" check both hash
a package's files the same way: filenames sorted ascending, then
`sha256( each `${name}\0${body}\0` )`. Keeping one recipe in two
modules (not shared) was a deliberate call — the modules stay free
of each other's dependency trees, and the recipe is small enough
that a drift would be caught immediately (both ship their own tests).

If the two ever disagree, the CLI will report every cached dep as
"differs", which is a loud failure mode rather than a silent one.

## 2026-12-07 — Realm deployed to Onyx

- Chain: `onyx-1`.
- RPC: `https://rpc.onyx.testnets.gno.land:443`.
- Deployer: `g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg`.
- Realm path: `gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne`.
- `addpkg` tx: `Z/Wp4UvBGZUewPO7AqjET3VQdRx84GS1d17aUGKR0Mw=` at block
  `1677137`.
- Gas used: 79_745_966 of 100_000_000 wanted; fee 1_000_000 ugnot.

`SetIndexer` still to be broadcast once the crawler's address is in
hand. Until then the realm accepts no `Upsert` calls (by design) and
every Render route shows the empty-state Markdown.

## 2026-12-06 — Crawler data source: to be decided at milestone 3

The spec lists three options for discovering deployed packages:

1. the `tx-indexer` GraphQL endpoint (query `MsgAddPackage` transactions
   starting from the last synced block);
2. a node query that lists package paths (e.g. `vm/qpaths`, if the
   installed version exposes it);
3. a seed list file of known paths.

The choice is deferred to milestone 3, when the installed node version is
known. The pick and the reason will be recorded here.
