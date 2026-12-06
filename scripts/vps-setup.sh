#!/usr/bin/env bash
# Prepare the Ariadne VPS layout on the existing Ubuntu/ARM64 + Docker
# host that already runs Janus / Styx (same host, same Caddy container,
# different private network and loopback port).
#
# Idempotent: re-running after you've already run it only fixes
# anything that's drifted.
#
# Does NOT install Docker (the host already has it per the Styx
# preparation notes) and does NOT touch Caddy. It only creates the
# Ariadne directories under /opt/ariadne, seeds the env file from the
# template, and sets ownership. Keys and env values stay yours.

set -euo pipefail

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
	echo "Run as root: sudo bash scripts/vps-setup.sh" >&2
	exit 1
fi

OPERATOR="${SUDO_USER:-}"
if [[ -z "$OPERATOR" || "$OPERATOR" == "root" ]]; then
	echo "Run via sudo from a non-root user so ownership on /opt/ariadne is correct." >&2
	exit 1
fi

if ! command -v docker >/dev/null 2>&1; then
	echo "docker not on PATH; Styx's preparation docs say this host already has it." >&2
	exit 1
fi

OWNER_UID=$(id -u "$OPERATOR")
OWNER_GID=$(id -g "$OPERATOR")

echo "==> /opt/ariadne/{data,private/.gnokey,releases}"
install -d -o "$OPERATOR" -g "$OPERATOR" -m 0755 /opt/ariadne
install -d -o "$OPERATOR" -g "$OPERATOR" -m 0755 /opt/ariadne/data
install -d -o "$OPERATOR" -g "$OPERATOR" -m 0700 /opt/ariadne/private
install -d -o "$OPERATOR" -g "$OPERATOR" -m 0700 /opt/ariadne/private/.gnokey
install -d -o "$OPERATOR" -g "$OPERATOR" -m 0755 /opt/ariadne/releases

# UID/GID inside the container is 1000 — if the operator happens to be
# a different numeric user, chown the bind mounts so the container can
# write. (Styx docs expect 1000; most single-operator VPSes are that.)
if [[ "$OWNER_UID" != "1000" || "$OWNER_GID" != "1000" ]]; then
	echo "   operator is $OWNER_UID:$OWNER_GID — remapping /opt/ariadne/data + .gnokey to 1000:1000 for the container"
	chown -R 1000:1000 /opt/ariadne/data /opt/ariadne/private/.gnokey
fi

echo "==> env file"
if [[ ! -f /opt/ariadne/private/env ]]; then
	REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
	install -o "$OPERATOR" -g "$OPERATOR" -m 0600 \
		"$REPO_ROOT/deploy/vps/env.example" /opt/ariadne/private/env
	echo "   wrote /opt/ariadne/private/env from template — EDIT IT before `docker compose up`."
fi

cat <<'DONE'

Setup complete. Finish by hand, in order:

  1. Create the indexer key inside the bind-mounted gnokey home:
       docker run --rm -it \
         -v /opt/ariadne/private/.gnokey:/home/ariadne/.gnokey \
         ariadne-crawler:latest \
         --entrypoint gnokey add ariadne-indexer

     (You will need to `docker compose build` first — see step 3.)
     gnokey prints a mnemonic. Save it offline; it is the only copy.

  2. Edit /opt/ariadne/private/env and fill in:
       ARIADNE_REALM     — the realm path you deployed to
       ARIADNE_KEY_PASS  — the password you chose in step 1

  3. Fund the key (printed by `docker run ... gnokey list`) via
     https://faucet.gno.land.

  4. On the deployer machine, authorize this address:
       gnokey maketx call \
         -pkgpath gno.land/r/<deployer-address>/ariadne \
         -func SetIndexer -args <ariadne-indexer-address> \
         -gas-fee 1000000ugnot -gas-wanted 5000000 \
         -chainid onyx-1 -remote https://rpc.gno.land:443 \
         -broadcast -send "" ariadne-dev

  5. Build and start the container (from the repo root on the VPS):
       docker compose -f deploy/vps/compose.yaml build
       docker compose -f deploy/vps/compose.yaml up -d
       docker logs -f ariadne-crawler

  6. Verify:
       cat /opt/ariadne/data/healthz     # "ok block=<n> ..."
       cat /opt/ariadne/data/state.json  # lastSyncedBlock, hashes
DONE
