# Decisions

A running log of choices made while building Ariadne and what motivated them.
Each entry has a date, a decision, and the alternative(s) considered.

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

## 2026-12-06 — Toolchain: version check pending

The spec (section 1 rule 1) says to verify the gno toolchain before writing
realm code because gno changes often. On the dev machine (Windows), neither
`go` nor `gno` is installed yet, so the exact versions are recorded as:

- Go: _TBD — fill after install_
- gno: _TBD — fill after install_
- `gnokey`: _TBD — fill after install_
- `gnodev`: _TBD — fill after install_

Will be filled by the first milestone 0 commit after the toolchain is
installed. When they are known, this section should also record:

- whether realm functions use the `cross` / crossing syntax (and the exact
  form used in current `examples/gno.land/r/**`);
- whether `std.PreviousRealm()` / `std.CurrentRealm()` is used for caller
  identity (vs. the older `std.GetOrigCaller` / `std.GetCallerAt`);
- the shape of `gnomod.toml` in current examples;
- the exact `gnokey maketx` flags accepted by the installed version.

## 2026-12-06 — Crawler data source: to be decided at milestone 3

The spec lists three options for discovering deployed packages:

1. the `tx-indexer` GraphQL endpoint (query `MsgAddPackage` transactions
   starting from the last synced block);
2. a node query that lists package paths (e.g. `vm/qpaths`, if the
   installed version exposes it);
3. a seed list file of known paths.

The choice is deferred to milestone 3, when the installed node version is
known. The pick and the reason will be recorded here.
