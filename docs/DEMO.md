# Demo video script — 2 minutes

Target length 2:00. Recorded against a local `gnodev` with
`scripts/seed-local.ps1` already run, so every Render route has
something to show. Record at 1920×1080, mono font IBM Plex Mono, dark
terminal + light browser.

Beats below are cues for the voice-over; keep sentences short, no
jargon the judges did not ask for.

---

## 0:00 — the pain  _(25 s)_

Screen: a realm's source in a VS Code tab, `import "gno.land/p/nt/avl/v1"`.
Beside it, the terminal shows:

```
gnokey query vm/qfile gno.land/p/nt/avl
# returns the file list for v0 only
```

Voice: _"When gno pulls a dependency, there is nothing that tells you
which version is newest. The `gno` tool keeps a local copy under
`.gno/pkg/mod`, never revalidates it, and gives you no way to see
who else imports what. Three different flavours of the same problem:
you don't know what's out there, you don't know what's current, and
you don't know what you're running."_

## 0:25 — the realm page in gnoweb  _(30 s)_

Open `http://127.0.0.1:8888/r/ariadne:` in a browser.

- Point at the stats strip: packages, import links, families, last
  synced block.
- Click into "New versions". `gno.land/p/nt/avl v1 → v2`. Dependents
  count. Block number.
- Click a path. Package detail: outdated notice, imports table with
  green/red chips, imported-by list, version family side-card.

Voice: _"This is the realm itself, no server, no JavaScript. Every
box on this page is a `Render()` route written in gno. The red
notice is one lookup against the family index — the realm already
knows there is a newer version."_

## 0:55 — check route and CLI  _(35 s)_

In the browser, open `:check/gno.land/r/me/app/v1`. Point at the
summary: "2 of 3 imports behind". Point at the row where `via` says
"through `gno.land/p/nt/avl/v1`" — that's the transitive hop.

Switch to the terminal:

```
ariadne check ./myrealm
```

Point at the table: red ✗ next to behind imports, the "available"
column, the "stale cache" footer with a `fix: ariadne refresh …`
line.

Voice: _"Same check from the command line. CI gates on exit code 1.
The last two lines are the bit no one else does — the local module
cache is compared against on-chain source by hash. If someone bumped
a package since you last built, you find out before you deploy, not
after."_

## 1:30 — how it works + trust model  _(20 s)_

Diagram on screen (section 2 of the spec). Voice points at each
piece:

- _"Off-chain crawler reads the chain, parses `.gno` imports with
  `go/parser`, pushes an `Upsert` into the realm."_
- _"Realm panics on `Upsert` from any address other than the one the
  deployer set via `SetIndexer`. That is the single trust anchor."_
- _"Anyone can run this same crawler and compare results. The code
  is MIT, the state is on chain."_

## 1:50 — roadmap  _(10 s)_

A short slide:

- Alert bot — the realm already emits events; this is a
  straightforward subscriber.
- Deeper graph — current page draws one hop; multi-hop is the
  obvious next step.
- A GitHub Action wrapping `ariadne check` for pull requests.

Close on the Ariadne mark + "Not affiliated with Gno.land".
