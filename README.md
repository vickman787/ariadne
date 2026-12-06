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

- Realm on Onyx testnet: _not deployed yet (milestone 4)_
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

_Instructions added at milestone 4._ The short version will be:

1. Install Go and the gno toolchain (see `docs/DECISIONS.md`).
2. `./scripts/seed-local.sh` — start a local `gnodev` and push fixtures.
3. Open `http://127.0.0.1:8888/r/<addr>/ariadne` in a browser.

## Tests

- Realm tests: `cd realm/ariadne && gno test ./...`
- Go tests: `go test ./...`

Counts will be reported here once the modules exist.

## Roadmap

- Milestone 0 Setup — _in progress_
- Milestone 1 Realm core
- Milestone 2 Render pages
- Milestone 3 Crawler
- Milestone 4 Deploy to Onyx (MVP complete)
- Milestone 5 CLI
- Milestone 6 Follow/Unfollow
- Milestone 7 Web app
- Milestone 8 Submission

## License

MIT, see `LICENSE`.

## Disclaimer

Not affiliated with Gno.land.
