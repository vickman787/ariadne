# Ariadne

![Ariadne](assets/mark.svg)

**Dependency and version tracker for gno.land.** Ariadne records which
packages and realms each package imports, who imports it, and when a newer
version of a package family is published.

> Status: milestone 0 (setup). The realm, crawler, CLI and web app are built
> in the milestones listed in `ARIADNE_SPEC.md` (section 9).

## The problem

Gno's own onboarding audit lists package discovery and versioning as open
problems, and the gno tool caches on-chain dependencies locally without ever
revalidating them. Ariadne makes all three visible:

- what every published package imports (and transitively);
- who imports it (reverse index);
- when a newer `/vN` of a package family ships.

## Links

- Realm on Onyx testnet: `gno.land/r/<deployer-address>/ariadne`
  — fill the address in once `scripts/deploy.ps1` has run, and link
  gnoweb at `https://gno.land/r/<addr>/ariadne:`.
- Web app: _not built yet (milestone 7)_
- Repository: this folder

## Judge walkthrough in 5 minutes

_To be written at milestone 8._

## How it works

See `ARIADNE_SPEC.md` section 2 for the architecture diagram and section 4
for the realm data model. In short: an off-chain Go crawler reads the
tx-indexer / RPC and pushes `(path, imports, deployer, block)` into the
`r/<addr>/ariadne` realm with the indexer key. The realm renders the UI
through `Render()` and exposes JSON reads for the CLI and web app.

## Trust model

The realm cannot read other packages' source by itself, so the crawler
pushes the data. Only the configured indexer address may write graph data.
Anyone can re-run this open-source crawler and compare results.
Follow/Unfollow are open to every address.

## Run it locally

1. Install Go and the gno toolchain (see `docs/DECISIONS.md` for the
   exact rebuild recipe). On Windows use winget: `winget install --id
   GoLang.Go -e`; clone `github.com/gnolang/gno`; `go install` the
   five tools.
2. Run the realm tests: `scripts\test-realm.ps1 -v`. The script
   mirrors `realm/ariadne/` into the local gno examples tree because
   `gno test` from outside that tree currently mangles Windows path
   separators when fetching sibling packages.
3. Start `gnodev` in `%USERPROFILE%\src\gno\examples\gno.land\r\ariadne\`,
   import its dev `test1` key with `gnokey add -recover test1`
   (paste the gnodev mnemonic from its startup output), then run
   `scripts\seed-local.ps1` to push fixture data.
4. Open `http://127.0.0.1:8888/r/ariadne:` in a browser.

## Deploy to Onyx

Deploys sign a real transaction on the testnet. Claude never sees the
mnemonic — every `gnokey` command is yours to run.

1. Create a hackathon key: `gnokey add ariadne-dev`. Write the
   mnemonic down offline.
2. Fund it at <https://faucet.gno.land> (choose Onyx). Verify with
   `gnokey query auth/accounts/<addr> -remote https://rpc.gno.land:443`.
3. Deploy the realm:

   ```powershell
   scripts\deploy.ps1
   ```

   The script rewrites `gnomod.toml` in a temp directory so the module
   path matches `gno.land/r/<your-addr>/ariadne`, then invokes
   `gnokey maketx addpkg` against Onyx. Record the resulting path in
   `docs/DECISIONS.md` and in this README's "Links" section above.

4. On the VPS, follow `docs/VPS.md`: it brings up the crawler as a
   10-minute systemd timer with the indexer key living only in that
   host's `gnokey` home.

5. From the deployer machine, authorize the VPS address:

   ```powershell
   gnokey maketx call `
     -pkgpath "gno.land/r/<deployer-address>/ariadne" `
     -func SetIndexer -args "<vps-indexer-address>" `
     -gas-fee 1000000ugnot -gas-wanted 5000000 `
     -chainid onyx-1 -remote https://rpc.gno.land:443 `
     -broadcast -send "" ariadne-dev
   ```

## Tests

- Realm tests (22 passing): `scripts\test-realm.ps1 -v`. Same tests
  can be run with `gno test .` from inside the mirrored copy under
  the gno examples tree.
- Crawler tests (8 passing): `cd crawler; go test ./...`.

## Roadmap

- Milestone 0 Setup — **done**
- Milestone 1 Realm core — **done**
- Milestone 2 Render pages — **done**
- Milestone 3 Crawler — **done**
- Milestone 4 Deploy to Onyx — **deploy scripts ready; user runs
  the signing steps** (MVP complete once `SetIndexer` lands)
- Milestone 5 CLI
- Milestone 6 Follow/Unfollow
- Milestone 7 Web app
- Milestone 8 Submission

## License

MIT, see `LICENSE`.

## Disclaimer

Not affiliated with Gno.land.
