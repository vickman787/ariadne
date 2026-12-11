# Ariadne web app

Plain static HTML/CSS/JS. No build step, no bundler, no framework. Open
`index.html` directly from a file:// URL or serve the folder with any
static server (Caddy, GitHub Pages, `python -m http.server`).

## Configuration

Edit `config.js`:

```js
export const RPC_ENDPOINT = 'https://onyx.rpc.onbloc.xyz:443';
// (alternative: 'https://rpc.onyx.testnets.gno.land:443' — same chain_id onyx-1)
export const REALM = 'gno.land/r/<deployer>/ariadne';
export const CHAIN_ID = 'onyx-1';
```

Both values are read at runtime; no rebuild needed.

## Pages

- `index.html` — Explore: hero, stats strip, "New versions" and "Most
  imported" cards, CLI CTA band.
- `package.html?path=<pkg>` — Package detail: kind/family/version
  chips, outdated notice, Imports table (each import looked up via
  `GetFamily` to colour its status chip), Imported by (paged),
  Version family side card, Follow button.
- `watchlist.html` — Realm check (calls `Check(path)` and renders the
  table from the returned JSON) and the Following table when a wallet
  is connected.
- `graph.html?path=<pkg>` — Simple three-column SVG graph: imports on
  the left, focused node in the centre, importers on the right, edges
  as cubic Béziers. Outdated nodes get the accent fill + border. Click
  a node to see its "Open package" shortcut.

## Wallet

Follow / Unfollow use Adena (`window.adena`) if installed. When Adena
is not present the buttons still render but fail with a message on
click; the reader can still browse every other screen.
