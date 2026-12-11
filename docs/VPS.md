# VPS setup (Ubuntu ARM64, Docker, shared Caddy)

This document targets an Ubuntu ARM64 VPS with Docker + Compose
installed and a single Caddy container owning ports 80/443. Ariadne
joins such a host as another containerised app — isolated private
network, no shared ports with anything else running there.

Ariadne's on-chain realm needs no server to render — `gnoweb` on the
public gnoland node does that. The VPS is for the off-chain pieces:

1. **Crawler on a 10-minute interval** (this milestone). Reads the
   chain, pushes Upserts into the realm with the indexer key. Runs as
   one long-lived container; the 10-minute cadence is an internal
   loop, not a cron.
2. **Static web app** (milestone 7) added as a sibling service on the
   same private network, proxied by the existing Caddy.
3. **Alert bot** (milestone 6, optional).

This document covers (1).

## Trust boundary

The crawler is the **only writer** to the Ariadne realm. Its private
key lives at `/opt/ariadne/private/.gnokey/keys.db` (owned by the
container's UID 1000, mode 600) and nowhere else. Until the deployer
calls `SetIndexer` with this key's address, the realm refuses every
Upsert — that is the chain-side kill switch, not a Docker setting.

The indexer key has **no funds and no powers beyond `Upsert` and
`SetSyncedBlock`** on the Ariadne realm. Losing it costs you nothing
beyond the ability to crawl until the deployer swaps `SetIndexer` to a
new address.

Never paste the indexer key's mnemonic anywhere online.

## Step-by-step

### 1. Clone and bootstrap

```
ssh you@vps
git clone <your-fork-of-ariadne> ~/ariadne
cd ~/ariadne
sudo bash scripts/vps-setup.sh
```

That creates:

```
/opt/ariadne/
  data/            owned 1000:1000, 0755 — state.json, healthz
  private/         owned you:you, 0700
    env            copied from deploy/vps/env.example, mode 0600
    .gnokey/       owned 1000:1000, 0700 — keys.db goes here
  releases/        future builds
```

No key is created yet and no container is started. Docker is **not**
installed by this script; the host is assumed to have it already. If
it doesn't, install it the way that host expects (apt / snap /
Docker's convenience script).

### 2. Build the image

```
docker compose -f deploy/vps/compose.yaml build
```

The Dockerfile is a multi-stage Go build (alpine → scratch-style
alpine runtime) that produces two static binaries: the Ariadne crawler
and a fresh `gnokey` from the gnolang/gno repo. The crawler shells out
to `gnokey` to sign Upsert transactions; keeping the binary inside the
image means operators never install Go on the host.

### 3. Create the indexer key inside the bind-mounted gnokey home

```
docker run --rm -it \
  -v /opt/ariadne/private/.gnokey:/home/ariadne/.gnokey \
  --entrypoint gnokey \
  ariadne-crawler:latest \
  add ariadne-indexer
```

`gnokey` asks for a password and prints a 24-word mnemonic. Write the
mnemonic down offline. The on-disk copy lives inside the bind mount at
`/opt/ariadne/private/.gnokey/keys.db` (mode 600, UID 1000).

### 4. Fund the indexer key

Get its address:

```
docker run --rm \
  -v /opt/ariadne/private/.gnokey:/home/ariadne/.gnokey \
  --entrypoint gnokey ariadne-crawler:latest \
  list
```

Paste that address into <https://faucet.gno.land> (choose Onyx for the
hackathon).

### 5. Tell the realm who the indexer is

From the deployer machine (not the VPS), call `SetIndexer`:

```
gnokey maketx call \
    -pkgpath "gno.land/r/<deployer-address>/ariadne" \
    -func SetIndexer \
    -args "<indexer-address-from-step-4>" \
    -gas-fee 1000000ugnot -gas-wanted 5000000 \
    -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 \
    -broadcast -send "" ariadne-dev
```

Until this lands, the crawler's calls panic with `ariadne: not
indexer` — that is the realm refusing writes, as intended.

### 6. Fill the env file

```
sudoedit /opt/ariadne/private/env
```

Set `ARIADNE_REALM` to the realm you deployed and `ARIADNE_KEY_PASS`
to the password from step 3. Permissions stay 0600, owned by the
operator user (not root, not UID 1000; Compose reads the env file on
the host before handing values to the container).

### 7. Start the crawler

```
docker compose -f deploy/vps/compose.yaml up -d
docker logs -f ariadne-crawler
```

The container keeps itself alive via `-interval=10m`. Each sync:
`vm/qpaths` → `vm/qfile` → parse → `gnokey maketx call Upsert` per
changed package → `SetSyncedBlock` → write `/opt/ariadne/data/healthz`.

### 8. Healthz

```
cat /opt/ariadne/data/healthz
# ok block=1452903 submitted=3 skipped=118
```

When milestone 7 lands, the shared Caddy container will reverse-proxy
`ariadne.<your-domain>` into the `ariadne_private` network and surface
this file as `/healthz` over HTTPS (see
`deploy/vps/Caddyfile.snippet`). For milestone 4 the file is read
directly on the host.

### 9. Daily health probe

A systemd timer reports chain head, `LastSyncedBlock`, gap and indexer
balance once a day:

```
sudo install -m 755 deploy/vps/systemd/ariadne-health.sh /usr/local/bin/ariadne-health.sh
sudo install -m 644 deploy/vps/systemd/ariadne-health.service /etc/systemd/system/
sudo install -m 644 deploy/vps/systemd/ariadne-health.timer /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now ariadne-health.timer
```

Writes one line per run to `/opt/ariadne/data/health.log`:

```
[2026-12-11T17:10:21Z] WARN tip=1786706 synced=1786481 gap=225 balance=2188400ugnot affordable_upserts=1 — balance covers 1 upserts <50
```

Logs `WARN` when the gap is over 500 blocks or the indexer can cover
fewer than 50 upserts. Set `TELEGRAM_TOKEN` / `TELEGRAM_CHAT` in
`/etc/default/ariadne-health` to also get a Telegram message on WARN.

## Troubleshooting

- **`ariadne: not indexer`** — step 5 wasn't run, or `ARIADNE_REALM`
  points at the wrong deployer address.
- **Container exits immediately** — `docker logs ariadne-crawler`
  shows the missing env var; Compose's `${VAR:?...}` form fails fast
  if the env file is incomplete.
- **Container up but no on-chain writes** — check `-gas-fee` /
  `-gas-wanted`; Onyx occasionally bumps the minimum.
- **Need a fresh crawl** — stop the container, `rm
  /opt/ariadne/data/state.json`, start it again.
- **Operator UID is not 1000** — `vps-setup.sh` detects that and
  re-chowns the bind mounts to 1000:1000 so the container can write;
  the operator still owns the env file at the host level.
