# Ariadne

![Ariadne](assets/mark.svg)

**Dependency and version tracker for gno.land.** Ariadne records what
every realm and package imports, who imports it, and when a newer
version of a package family ships — so you can upgrade before
something breaks.

> Hackathon submission for the Gnome Tavern Hackathon
> (Gno.land x DoraHacks).

## The problem

- **Package discovery.** Gno's onboarding audit lists it as an open
  problem — you learn a package's path from reading someone else's
  realm, not from any index.
- **Versioning.** Families use `/vN` suffixes, but nothing tells you
  which `/vN` is newest, or which realms are still on an older one.
- **Stale local cache.** The `gno` tool caches on-chain dependencies
  under `~/.config/gno/pkg/mod/` and never revalidates them; when a
  package is updated on chain, every local build stays on the old
  copy until the directory is deleted by hand.

Ariadne makes all three visible.

## Judge walkthrough in 5 minutes

Pre-filled with the hackathon realm path once it ships; today the
walkthrough works verbatim against a local `gnodev`.

```powershell
# 1. Build and test (90 s)
scripts\test-realm.ps1 -v            # 26 realm tests, all PASS
cd crawler ; go test ./...           # 8 crawler tests, all PASS
cd ..\cli  ; go test ./...           # 7 CLI tests, all PASS
```

```powershell
# 2. See every Render route without starting gnodev (10 s)
scripts\test-realm.ps1 -v -run TestRenderSample
# dumps the Markdown for "", pkg/..., check/..., family/...
```

```powershell
# 3. Boot a local chain + seed fixtures (2 min)
cd "$env:USERPROFILE\src\gno\examples\gno.land\r\ariadne" ; gnodev
# in another terminal:
gnokey add -recover test1              # paste the gnodev mnemonic
scripts\seed-local.ps1                 # 6 packages + 1 realm upserted
# then browse:
#   http://127.0.0.1:8888/r/ariadne:
#   http://127.0.0.1:8888/r/ariadne:pkg/gno.land/r/me/app/v1
#   http://127.0.0.1:8888/r/ariadne:check/gno.land/r/me/app/v1
#   http://127.0.0.1:8888/r/ariadne:family/gno.land/p/nt/avl
```

```powershell
# 4. The CLI (30 s)
cd cli ; go build -o ariadne.exe .
.\ariadne.exe check . -realm gno.land/r/ariadne -remote http://127.0.0.1:26657
# ✓ / ✗ table; exit code 1 when anything is behind — CI-friendly.
```

```powershell
# 5. The static web app (30 s)
cd ..\web ; python -m http.server 8080
# open http://127.0.0.1:8080/ — stats, New versions, Most imported,
# Package detail, Watchlist/Check, Dependency graph.
```

## What ships

| Piece | Lives in | Highlights |
|---|---|---|
| Realm | `realm/ariadne/` | `avl.Tree` storage, idempotent `Upsert` with stale-edge removal, five Markdown Render routes (home / pkg / check / family / following), eight JSON reads for the CLI + web, `Follow` / `Unfollow` with a dual index for cheap lookups |
| Crawler | `crawler/` | Static Go binary; `vm/qpaths` + `vm/qfile`, `go/parser` imports, deterministic sha256 so unchanged packages are skipped, dry-run submitter, 10-minute internal loop |
| CLI | `cli/` | `ariadne check [dir]` reads `gnomod.toml` + `.gno` files, consults the realm per-import, prints a coloured table, flags stale entries in `~/.config/gno/pkg/mod/`, exits 1 if anything is behind. `ariadne refresh <path>` deletes a cached copy (refuses anything outside GNOHOME). |
| Web | `web/` | Four static HTML pages (Explore, Package, Watchlist, Graph), design tokens from `ARIADNE_SPEC.md` §7.2 as CSS variables, Adena for Follow/Unfollow, no build step |
| VPS | `deploy/vps/` | Dockerfile + Compose for the same Ubuntu/ARM64 host that runs Styx: private network, no public ports, hardened container, shared Caddy integration documented in `Caddyfile.snippet` |

## Links

- Realm on Onyx testnet:
  [`gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne`](https://gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne)
  (deployed at block 1677137, tx `Z/Wp4UvBGZUewPO7AqjET3VQdRx84GS1d17aUGKR0Mw=`).
- Web app: fill in once deployed (static files under `web/`).
- Repository: this folder.
- Spec: `ARIADNE_SPEC.md`.
- Demo video script: `docs/DEMO.md`.
- Decisions log: `docs/DECISIONS.md`.
- VPS runbook: `docs/VPS.md`.

## How it works

```
         ┌──────────────┐  reads chain   ┌──────────────────────┐
         │  crawler (Go) │ ─────────────▶ │ gno.land node / RPC  │
         │  off-chain    │                └──────────────────────┘
         └──────┬───────┘
                │ gnokey maketx call (indexer key)
                ▼
         ┌──────────────────────────┐  Render()  ┌──────────────┐
         │  realm  r/<addr>/ariadne │ ─────────▶ │   gnoweb     │
         │  registry + graph + subs │            └──────────────┘
         └──────┬───────────────────┘
                │ vm/qeval, vm/qfile
          ┌─────┴─────┐
          ▼           ▼
    ┌───────────┐  ┌──────────────┐
    │ CLI (Go)  │  │ web app      │
    │           │  │  + Adena     │
    └───────────┘  └──────────────┘
```

**Trust model.** A realm cannot read other packages' source by itself,
so the crawler pushes the data. Only the single address passed to
`SetIndexer` (the deployer) may write graph data; every other
`Upsert` panics with `ariadne: not indexer`. Anyone can re-run this
open-source crawler and compare results. `Follow` and `Unfollow` are
open to every valid address.

## Run it locally

1. Install Go (`winget install GoLang.Go`), clone `github.com/gnolang/gno`,
   `go install` the five tools (`gno`, `gnokey`, `gnoland`, `gnoweb`,
   `gnodev`). Exact commands in `docs/DECISIONS.md`.
2. `scripts\test-realm.ps1 -v` — mirrors `realm/ariadne/` into the
   local gno examples tree (dev-side gno mangles Windows path
   separators when fetching sibling packages over RPC) and runs the
   full test suite.
3. Start `gnodev` in `%USERPROFILE%\src\gno\examples\gno.land\r\ariadne\`
   and run `gnokey add -recover test1` with the dev mnemonic gnodev
   prints at startup.
4. `scripts\seed-local.ps1` — pushes the fixture graph; routes above
   now have something to show.

## Deploy to Onyx

Claude never sees mnemonics or passwords — every `gnokey` command is
yours to run.

1. `gnokey add ariadne-dev` and write the mnemonic down offline.
2. Fund the key at <https://faucet.gno.land> (choose Onyx).
3. `scripts\deploy.ps1` — rewrites `gnomod.toml` to
   `gno.land/r/<your-addr>/ariadne` in a temp directory, then runs
   `gnokey maketx addpkg`.
4. On the VPS (Ubuntu/ARM64 + Docker + shared Caddy, same host as
   Styx), follow `docs/VPS.md`: it brings up the crawler as a
   10-minute self-scheduling container with the indexer key in a
   bind mount.
5. From the deployer machine, authorise the VPS address:

   ```powershell
   gnokey maketx call `
     -pkgpath "gno.land/r/<deployer-address>/ariadne" `
     -func SetIndexer -args "<vps-indexer-address>" `
     -gas-fee 1000000ugnot -gas-wanted 5000000 `
     -chainid onyx-1 -remote https://rpc.gno.land:443 `
     -broadcast -send "" ariadne-dev
   ```

## Tests

- **Realm — 26 passing.** `scripts\test-realm.ps1 -v` (uses `gno test
  .` under the hood). Covers version parsing edge cases, Upsert
  idempotency and stale-edge removal, permission failures, Check
  transitive logic and depth limit, input validation, every Render
  route (home, pkg, check, family, following, unknown-pkg,
  unknown-family), Follow/Unfollow idempotency, Followers pagination,
  and a `TestRenderSample` that dumps every route's Markdown for a
  human eyeball.
- **Crawler — 8 passing.** `cd crawler && go test ./...`: parseImports
  (happy + skips + bad syntax), `ParseVersion` parity with the realm
  (same 8 cases), `IsStdlib`, deterministic `hashFiles`,
  `derivedKind`, state round-trip, dry-run recorder.
- **CLI — 7 passing.** `cd cli && go test ./...`: local-dir read,
  module-path extraction (with trailing-comment handling), version
  parity, GNOHOME override, mod-cache layout, refresh deletes a dir
  and refuses paths outside GNOHOME, refresh prompt rejects an "n"
  answer.

Total: **41 passing**.

## Scope, limits, roadmap

**Shipped (MVP + stretch):**

- Realm core (M1), Render routes (M2), crawler (M3), deploy scripts
  and VPS deployment (M4), CLI with stale-cache detection (M5),
  Follow/Unfollow (M6), static web app (M7).

**Not shipped:**

- Alert bot (M6 optional) — the realm emits `Follow` / `Unfollow` and
  `PackageUpserted` chain events, so the bot is a straightforward
  tx-indexer subscriber; not built this round.
- Live deployment on Onyx + crawler seed — the signing steps live on
  the user's own machine and are the last thing before submission.

**Known limits.**

- `ariadne check` depends on the realm having indexed the imports it
  looks up; a brand-new release that the crawler has not seen yet
  shows as "unknown" rather than "up to date".
- The graph page draws one hop in each direction; a deeper walk is
  readable only up to ~30 nodes and is left for a future iteration.
- `vm/qpaths` on a very large chain returns every path in one blob;
  when that hits the node's response cap, the crawler will need to
  page by prefix.

## License

MIT. See `LICENSE`.

## Disclaimer

Not affiliated with Gno.land.
