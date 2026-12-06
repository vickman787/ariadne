# VPS setup

Ariadne's on-chain realm needs no server to render — `gnoweb` on the
public gnoland node already does that. The VPS is for the off-chain
pieces:

1. **Crawler on a 10-minute timer** (milestone 4). Reads the chain,
   pushes Upserts into the realm with the indexer key.
2. **Static web app** (milestone 7) served by Caddy with automatic
   HTTPS.
3. **Alert bot** (milestone 6, optional).

This document covers (1). Steps (2) and (3) are added in their own
milestones.

## Assumptions

- VPS runs **Ubuntu 22.04 or 24.04**, 1 vCPU / 1 GiB RAM / 10 GiB disk
  is enough. Any Debian-family distro should work; adjust the apt
  commands otherwise.
- You can SSH in as a sudo-capable user.
- The realm is already deployed on the target chain (section "Deploy"
  of `README.md`), and you have the deployer address.
- You have no domain yet, or you have one but DNS is not set up. Caddy
  configuration lands in milestone 7.

## Trust boundary

The crawler is the **only** writer to the Ariadne realm. Its private
key lives on the VPS and nowhere else. The crawler's address must be
set on the realm with `SetIndexer` from the deployer key; until that
call lands, the crawler cannot write anything, which fails safe.

The indexer key has **no funds and no powers beyond `Upsert` and
`SetSyncedBlock`** on the Ariadne realm. Losing it costs you the
ability to crawl until a new `SetIndexer` runs; it does not drain
anything.

Never paste the indexer key's mnemonic into chat with Claude or any
other assistant.

## Step-by-step

### 1. Clone and bootstrap

```
ssh you@vps
git clone https://github.com/<you>/ariadne /tmp/ariadne
sudo bash /tmp/ariadne/scripts/vps-setup.sh
```

The script:

- installs Go and build tooling from apt;
- clones the gno repo into `~ariadne/src/gno` and builds `gno`,
  `gnokey`, `gnoland`, `gnoweb`, `gnodev` into `~ariadne/go/bin`;
- copies the Ariadne repo into `/opt/ariadne/src`, builds the crawler
  into `/opt/ariadne/bin/ariadne-crawler`;
- creates `/var/lib/ariadne` for the state file;
- installs the systemd service and timer under
  `/etc/systemd/system/`.

It does NOT touch any key or broadcast any transaction.

### 2. Create the indexer key

```
sudo -iu ariadne gnokey add ariadne-indexer
```

`gnokey` asks for a password and prints a 24-word mnemonic. Write the
mnemonic down offline; this is the only copy that exists on paper. The
on-disk copy lives at `~ariadne/.gnokey/keys.db` (mode 0600).

### 3. Fund the indexer key

Get its address from

```
sudo -iu ariadne gnokey list
```

Paste that address into <https://faucet.gno.land> (choose the chain
you deployed to — Onyx for the hackathon). Wait until `gnokey query
auth/accounts/<addr>` shows a non-zero balance.

### 4. Tell the realm who the indexer is

From the deployer machine (not the VPS), call `SetIndexer`:

```
gnokey maketx call \
	-pkgpath "gno.land/r/<deployer-address>/ariadne" \
	-func SetIndexer \
	-args "<indexer-address-from-step-3>" \
	-gas-fee 1000000ugnot -gas-wanted 5000000 \
	-chainid onyx-1 -remote https://rpc.gno.land:443 \
	-broadcast -send "" ariadne-dev
```

Until this lands, the crawler's calls panic with `ariadne: not
indexer` — that is the realm refusing writes, as intended.

### 5. Fill the env file

```
sudo nano /etc/ariadne/env
```

Set `ARIADNE_REALM` to the realm you deployed, and `ARIADNE_KEY_PASS`
to the password you chose in step 2. Save. The file mode stays 0640,
owned `root:ariadne`.

### 6. Enable the timer

```
sudo systemctl enable --now ariadne-crawler.timer
sudo systemctl list-timers ariadne-crawler.timer
```

Watch the first run:

```
journalctl -u ariadne-crawler -f
```

The service is a `oneshot` — each firing is its own run; the timer
schedules the next. First run happens 2 minutes after boot or
`--now`; steady-state is every 10 minutes.

### 7. (Optional) healthz

The service writes `state.json` to `/var/lib/ariadne/state.json`. Its
`lastSyncedBlock` is an easy readiness signal. A plain nginx or Caddy
site can serve that file as `/healthz` once the web app arrives in
milestone 7; for now, `cat /var/lib/ariadne/state.json | jq
.lastSyncedBlock` on the VPS works for a manual check.

## Troubleshooting

- **Crawler panics with `ariadne: not indexer`** — step 4 wasn't run,
  or the address in `/etc/ariadne/env` doesn't match what you set.
- **`gnokey` prompts for password despite `-key-pass`** — some gnokey
  versions still ignore the flag for mnemonic unlock; fall back to
  piping the password on stdin (the systemd unit does this for you via
  `ARIADNE_KEY_PASS`).
- **Timer runs but nothing lands on chain** — check gas (`-gas-fee`
  and `-gas-wanted` in the env file); Onyx occasionally bumps the
  minimum.
- **Service wrote the state but you want a fresh crawl** — delete
  `/var/lib/ariadne/state.json` and restart the timer.
