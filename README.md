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

## Try it now (no install, 2 minutes)

Everything below runs against the deployed instance on Onyx testnet.

1. **Web app:** https://ariadne.verdiktlabs.site
   Stats, new versions, most imported, package pages, graph, watchlist.
   (The web app's "Most imported" hides the standard library; the realm
   page below counts it too.)
2. **Realm on Onyx (gnoweb):**
   https://onyx.testnets.gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne
3. **A package page on chain:**
   https://onyx.testnets.gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne:pkg/gno.land/p/g14h2gg3epk9g5n3xyl0xehnky0tpcv53avgphfp/realmpulse/v2
4. **A version family (the first one Ariadne saw move v0 → v1):**
   https://onyx.testnets.gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne:family/gno.land/p/g13qmfvtf64l6qr36k3jda7g27pzqerlf7sdx0m2/errand
5. **Check a package's imports against the registry:**
   https://onyx.testnets.gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne:check/gno.land/p/g13qmfvtf64l6qr36k3jda7g27pzqerlf7sdx0m2/errand/v1

## What ships

| Piece | Lives in | Highlights |
|---|---|---|
| Realm | `realm/ariadne/` | `avl.Tree` storage, idempotent `Upsert` with stale-edge removal, five Markdown Render routes (home / pkg / check / family / following), eight JSON reads for the CLI + web, `Follow` / `Unfollow` with a dual index for cheap lookups |
| Crawler | `crawler/` | Static Go binary; `vm/qpaths` + `vm/qfile`, `go/parser` imports, deterministic sha256 so unchanged packages are skipped, dry-run submitter, 10-minute internal loop, survives per-package Upsert failures without aborting the whole run |
| CLI | `cli/` | `ariadne check [dir]` reads `gnomod.toml` + `.gno` files, consults the realm per-import, prints a coloured table, flags stale entries in `~/.config/gno/pkg/mod/`, exits 1 if anything is behind. `ariadne refresh <path>` deletes a cached copy (refuses anything outside GNOHOME). |
| Web | `web/` | Four static HTML pages (Explore, Package, Watchlist, Graph), design tokens as CSS variables, Adena for Follow/Unfollow, no build step |
| VPS | `deploy/vps/` | Dockerfile + Compose for Ubuntu ARM64 + Docker + Caddy: private network, no public ports, hardened container, shared-Caddy integration documented in `Caddyfile.snippet` |

## Links

- **Web app:** https://ariadne.verdiktlabs.site
- **Realm on Onyx testnet:**
  [`gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne`](https://onyx.testnets.gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne)
  (deployed at block 1,677,137, tx `Z/Wp4UvBGZUewPO7AqjET3VQdRx84GS1d17aUGKR0Mw=`).
- **Docs page:** https://ariadne.verdiktlabs.site/docs.html
- **Demo video:** https://youtu.be/4qOlho0norw
- **Decisions log:** `docs/DECISIONS.md`
- **VPS runbook:** `docs/VPS.md`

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

Everything below works against either a local `gnodev` or the live
Onyx realm, your choice via `-remote` / `-realm`.

### bash (macOS / Linux)

```bash
# 1. Build and test
scripts/dev.sh                             # runs gno test + go test
cd crawler && go test ./...                # crawler tests
cd ../cli  && go test ./...                # CLI tests
```

```bash
# 2. Boot a local chain + seed fixtures (optional, 2 min)
cd $HOME/src/gno/examples/gno.land/r/ariadne && gnodev
# in another terminal:
gnokey add -recover test1              # paste the gnodev mnemonic
scripts/seed-local.sh                  # 6 packages + 1 realm upserted
#   http://127.0.0.1:8888/r/ariadne:
#   http://127.0.0.1:8888/r/ariadne:pkg/gno.land/r/me/app/v1
```

```bash
# 3. The CLI — point it at the live realm and check this repo
cd cli && go build -o ariadne .
./ariadne check .   # defaults to the live Onyx realm + RPC
```

### PowerShell (Windows)

```powershell
# 1. Build and test
scripts\test-realm.ps1 -v            # realm tests
cd crawler ; go test ./...           # crawler tests
cd ..\cli  ; go test ./...           # CLI tests
```

```powershell
# 2. The static web app (reads the live Onyx realm by default)
cd ..\web ; python -m http.server 8080
# open http://127.0.0.1:8080/
```

## Deploy to Onyx

You run every `gnokey` command yourself; no key material is stored in
this repo.

1. `gnokey add ariadne-dev` and write the mnemonic down offline.
2. Fund the key at <https://faucet.gno.land> (choose Onyx).
3. `scripts\deploy.ps1` — rewrites `gnomod.toml` to
   `gno.land/r/<your-addr>/ariadne` in a temp directory, then runs
   `gnokey maketx addpkg`.
4. On the VPS (Ubuntu ARM64 + Docker + shared Caddy), follow
   `docs/VPS.md`: it brings up the crawler as a long-lived
   self-scheduling container with the indexer key in a bind mount.
5. From the deployer machine, authorise the VPS address:

   ```powershell
   gnokey maketx call `
     -pkgpath "gno.land/r/<deployer-address>/ariadne" `
     -func SetIndexer -args "<vps-indexer-address>" `
     -gas-fee 1000000ugnot -gas-wanted 5000000 `
     -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 `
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
- **Crawler — 18 passing.** `cd crawler && go test ./...`: parseImports
  (happy + skips + bad syntax), `ParseVersion` parity with the realm
  (same 8 cases), `IsStdlib`, deterministic `hashFiles`, `derivedKind`,
  state round-trip, dry-run recorder, and `syncPackages` behaviour
  (one failure keeps going; a failing package alongside unchanged ones
  is not treated as "all failed"; a permanently failing package is
  retried only once every N ticks; backoff expires and retries; auto-
  discovers non-stdlib imports not listed by `vm/qpaths`; discovery
  de-dupes against the main pass and state; incremental state flush
  every N upserts so a mid-tick kill doesn't lose progress; all-fail
  returns an error; over-length path skipped; over-import package
  skipped).
- **CLI — 7 passing.** `cd cli && go test ./...`: local-dir read,
  module-path extraction (with trailing-comment handling), version
  parity, GNOHOME override, mod-cache layout, refresh deletes a dir
  and refuses paths outside GNOHOME, refresh prompt rejects an "n"
  answer.

Total: **51 passing**.

## Scope, limits, roadmap

**Shipped (MVP + stretch):**

- Realm core (M1), Render routes (M2), crawler (M3), deploy scripts
  and VPS deployment (M4), CLI with stale-cache detection (M5),
  Follow/Unfollow (M6), static web app (M7).

**Not shipped:**

- Alert bot (M6 optional) — the realm emits `Follow` / `Unfollow` and
  `PackageUpserted` chain events, so the bot is a straightforward
  tx-indexer subscriber; not built this round.

**Known limits.**

- `ariadne check` depends on the realm having indexed the imports it
  looks up; a brand-new release that the crawler has not seen yet
  shows as "unknown" rather than "up to date".
- The deployer field on each package is blank. Finding a package's
  original deployer needs a tx-indexer (roadmap), not the on-chain VM
  the crawler reads today.
- "Seen at block" is the height at which the crawler last recorded
  a package, not its original deploy height; during catch-up the same
  number appears on everything it indexes in that run. It is updated
  when the package's source hash changes (not every tick). A real
  publish-height lookup needs a tx-indexer; roadmap.
- The index is only as current as the crawler's last run; the home
  page shows the "Last synced" height.
- The graph page draws one hop in each direction; a deeper walk is
  readable only up to ~30 nodes and is left for a future iteration.
- `vm/qpaths` on a very large chain returns every path in one blob;
  when that hits the node's response cap, the crawler will need to
  page by prefix.
- The realm's own on-chain Render for "Most imported" still counts
  stdlib paths; the web app filters them out client-side.

## License

MIT. See `LICENSE`.

## Disclaimer

Not affiliated with Gno.land.
