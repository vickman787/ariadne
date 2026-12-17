# Ariadne — Build Notes

Findings and lessons collected while building Ariadne (Gno dependency / version
tracker) for the Gnome Tavern Hackathon. These are the things that were not
obvious from the docs and that cost real time to work out, so a future
contributor (or future-us) does not have to rediscover them.

Scope: everything from the first testnet realm deploy through mainnet
migration, indexer automation, and the public demo.

---

## 1. Gno realm economics

### Testnet vs. mainnet are not the same order of magnitude
- Testnet (portal loop / staging): an `Upsert` costs ~60–80K ugnot.
- Mainnet (`gnoland-1`): the same call costs ~700K ugnot — roughly **10×**.
- A full catch-up over ~1000 import paths would therefore need ~700 GNOT.
  That is far more than a typical hackathon faucet drop, so the indexer has to
  be **budget-driven** rather than free-running.

### `max-deposit` is not optional on writes
A realm write that stores new data under `gno.land/r/...` requires a storage
deposit. Without `-max-deposit <ugnot>` on the `maketx call`, mainnet rejects
the tx with a storage-deposit error even when the gas is fine. We size it to
cover worst-case per-tx state growth, not average.

### Gas-wanted ≠ gas-used
`SetSyncedBlock(2352259)` used 4,274,937 gas; we routinely wanted 5M. A tight
`-gas-wanted` on a cold path will revert late in execution and burn the fee
with nothing to show. Over-provision gas, under-provision deposit.

---

## 2. Indexer auth gating

The realm exposes `SetIndexer(addr)` so only one wallet can call `Upsert`. Two
things we learned the hard way:

- The **deployer** calls `SetIndexer` once from its own keypair; the indexer
  then uses its own key for every subsequent write. Confusing the two keys
  gets you `ariadne: not indexer` on the first crawler tick, which looks like
  a config bug but is actually an on-chain ACL miss.
- `SetSyncedBlock` is purely cosmetic (it drives the dashboard's “last synced”
  tile) but it goes through the same ACL, so the indexer wallet must be the
  one to call it. Calling it from the deployer wallet silently no-ops in a
  way that is hard to spot.

---

## 3. Running `gnokey` out of a container

The crawler is a container; its key material lives on the host at
`/opt/ariadne/private/gno`. To fire an ad-hoc `gnokey` call with the same
identity the crawler uses:

```
docker run --rm -i \
  -v /opt/ariadne/private/gno:/home/ariadne/.config/gno \
  --user ariadne \
  --entrypoint gnokey ariadne-crawler:latest \
  maketx call ...
```

Gotchas:
- The mount target must be `/home/ariadne/.config/gno`, not `/root/...`. With
  the wrong path, gnokey reports `Key ariadne-indexer not found` even though
  the file is there — it is looking in the current user's home.
- `--user ariadne` matters: running as root changes the resolved home and
  reintroduces the same bug.
- `-insecure-password-stdin` is the only non-interactive way to feed the key
  password. Echoing it into the container stdin works; piping it via
  `docker exec` tends to lose the trailing newline.

---

## 4. Shepherd: the balance-driven on/off loop

A single-shot crawler on a 700K-ugnot-per-upsert chain burns a 30M top-up in
~40 writes, then dies with `insufficient funds`. Keeping it alive 24/7 is
wasteful; babysitting it manually does not scale. We ended up with a tiny
systemd timer (`ariadne-shepherd.timer`, every 5 min) that:

1. Reads the indexer balance via `abci_query bank/balances/<addr>`.
2. If balance ≥ 5M ugnot and the container is not running → start it.
3. If balance < 1M ugnot and the container is running → stop it.

Findings:
- The two thresholds (5M start, 1M stop) must not overlap, otherwise the
  shepherd oscillates on the boundary tick.
- **Send top-ups below the start threshold** when you want to run a manual
  action (like `SetSyncedBlock`) without the shepherd racing you. A 3M
  transfer stays below 5M, so the shepherd leaves the container down long
  enough to land the manual tx.
- The exit code for a container that stopped itself cleanly (out of fuel) is
  143 (SIGTERM from our shutdown handler). Treat 143 as expected, not an
  alert.

---

## 5. Crawler state durability

The crawler used to keep per-tick progress in memory and only persist on
clean shutdown. On a mid-tick kill (OOM, shepherd stop, VPS reboot) we lost
the whole tick. Fix (commit `4cf90f3`): flush state to disk every N upserts.
The cost is negligible; the benefit is that a 30M burn never evaporates with
nothing recorded.

General rule: anything that consumes money per step must checkpoint per step.

---

## 6. RPC endpoint reality

- The documented mainnet RPC (`rpc.gno.land:443`) is correct, but under load
  it occasionally returns 5xx or times out. We lived with this for a day
  before adding a fallback list (`RPC_FALLBACKS` in [web/config.js](web/config.js))
  that the web app tries in order.
- Onbloc's Onyx mirror was a reliable testnet fallback; it does not cover
  mainnet realms in the same way, so the mainnet fallback list is deliberately
  empty for now rather than filled with endpoints that would silently return
  stale data.
- `abci_query` reads for registry Stats go through the same host, so a flaky
  RPC shows up as a frozen dashboard even when the chain is advancing. Users
  blame the indexer; the fix is on the read side.

---

## 7. `vm/qeval` as a read path

To render dashboard tiles without indexing locally, the web app calls
`abci_query` with path `vm/qeval` and a base64-encoded `<pkgpath>.Stats()`
expression. This is officially a developer tool and the docs do not promise
stability, but in practice it has been stable across the hackathon window.

Caveat: the returned payload is a Gno-formatted string, not JSON. We parse it
on the client. If the realm ever changes `Stats()`'s shape, the dashboard
breaks silently — worth a schema-version tag on the realm side in a future
pass.

---

## 8. DoraHacks BUIDL submission

- The Details field accepts markdown but renders inconsistently; keep the
  two mandated mainnet lines at the very top in plain text:
  - `Mainnet deployment link: <url>`
  - `Mainnet realm or package path: <path>`
- Edits are saved via a “Successfully updated Build.” toast. If the toast
  does not fire, the edit did not land — reload before assuming it did.

---

## 9. Security guardrails that paid off

- The deployer's and indexer's keys never left the VPS. Every `gnokey` call
  that needed a password ran on the VPS itself with
  `-insecure-password-stdin`; no key material in CI, env files committed, or
  chat logs.
- `.env` lives in `/opt/ariadne/private/env` and is `.gitignore`d. A
  `.testnet-onyx.bak2` sibling preserved the testnet config during the
  mainnet cutover so we could roll back in minutes if the realm never went
  live.
- The VPS hosts two other hackathons' agents in parallel. All Ariadne
  systemd units, paths and container names are prefixed `ariadne-` so a
  neighbouring project's cleanup script cannot touch them by accident.

---

## 10. Things we would do differently

1. **Pre-compute an upsert budget.** Knowing day 1 that mainnet is 10× would
   have changed the realm's data model — we would have batched multiple
   imports into one tx and saved most of the fuel.
2. **Schema-version `Stats()`.** The dashboard parser is pinned to today's
   shape; a `version` field in the return would let us evolve the realm
   without breaking live reads.
3. **A single structured log line per upsert.** Half of the mid-build
   debugging was correlating container stdout with on-chain tx hashes by
   hand. One JSON line per write would have made this a grep.
4. **Monitor the RPC, not the realm.** The dashboard's “last synced” tile is
   a chain-side value; a separate client-side heartbeat on the RPC would have
   told us immediately when RPC flakiness, not indexer drought, was the
   problem.

---

## Appendix: key mainnet tx hashes

| What | Tx hash | Height |
|---|---|---|
| `SetIndexer(indexer_addr)` | `D9FK0rmCAtZpN74BQJF7xPUDzu11AwY/xpViaEqbNf8=` | 2298611 |
| First `SetSyncedBlock(2298693)` | — | 2298693 |
| Second `SetSyncedBlock(2322483)` | — | 2322483 |
| 30M top-up (Dec 17) | `Ox67/yf4ZYxIjJ0z5v4jW+keNavuc5OujYvkONNS15k=` | 2352249 |
| Final `SetSyncedBlock(2352259)` | `shCXHnmUdUkcBdNMpIlPiJ037D3JTwjQh0JtMbJIjcE=` | 2352260 |

Realm: `gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne`
Chain: `gnoland-1`
