#!/usr/bin/env bash
# Idempotent VPS setup for Ariadne. Targets Ubuntu 22.04 / 24.04 (the
# commands are plain apt/systemd; most Debian-family distros will work
# unchanged). Everything is safe to re-run; it only writes files that
# are missing or stale.
#
# The script installs:
#   - Go (from the Ubuntu archive, overridden by a newer tarball if
#     APT's version is too old)
#   - the gno toolchain (gno, gnokey, gnoland, gnoweb, gnodev) built
#     from source into the ariadne user's $HOME/go/bin
#   - a build of ./crawler into /opt/ariadne/bin/ariadne-crawler
#   - the systemd service + timer under deploy/systemd/
#
# What the script does NOT do:
#   - create the indexer key (you run `gnokey add ariadne-indexer`
#     yourself, then paste the password into /etc/ariadne/env)
#   - broadcast any transaction
#   - open firewall ports
#
# Run as root (sudo). Rerun safely after editing the systemd files.

set -euo pipefail

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
	echo "Run as root: sudo bash scripts/vps-setup.sh" >&2
	exit 1
fi

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ARIADNE_USER="${ARIADNE_USER:-ariadne}"
ARIADNE_HOME="/home/${ARIADNE_USER}"
ARIADNE_ROOT="/opt/ariadne"
STATE_DIR="/var/lib/ariadne"
ENV_DIR="/etc/ariadne"
GO_VERSION="${GO_VERSION:-1.22.9}"

echo "==> installing system packages"
apt-get update
apt-get install -y --no-install-recommends \
	ca-certificates curl git build-essential

echo "==> ensuring Go ${GO_VERSION}"
if ! command -v go >/dev/null 2>&1 || ! go version | grep -q " go1\\."; then
	tmp=$(mktemp -d)
	curl -fsSL -o "$tmp/go.tar.gz" "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz"
	rm -rf /usr/local/go
	tar -C /usr/local -xzf "$tmp/go.tar.gz"
	rm -rf "$tmp"
fi
# Make go visible to all users via /etc/profile.d, and to this script.
cat > /etc/profile.d/go.sh <<'EOF'
export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"
EOF
chmod 0644 /etc/profile.d/go.sh
export PATH="/usr/local/go/bin:$PATH"
go version

echo "==> creating user ${ARIADNE_USER}"
if ! id -u "$ARIADNE_USER" >/dev/null 2>&1; then
	useradd --system --create-home --home-dir "$ARIADNE_HOME" --shell /usr/sbin/nologin "$ARIADNE_USER"
fi

echo "==> cloning gno source (if missing) and building tools into ${ARIADNE_HOME}/go/bin"
sudo -u "$ARIADNE_USER" env PATH="/usr/local/go/bin:$PATH" bash <<EOSU
set -euo pipefail
mkdir -p "\$HOME/src"
if [[ ! -d "\$HOME/src/gno" ]]; then
	git clone --depth 1 https://github.com/gnolang/gno "\$HOME/src/gno"
fi
cd "\$HOME/src/gno"
go install ./gnovm/cmd/gno ./gno.land/cmd/gnokey ./gno.land/cmd/gnoland ./gno.land/cmd/gnoweb
cd contribs/gnodev && go install .
EOSU

echo "==> building the crawler"
mkdir -p "${ARIADNE_ROOT}/bin"
cp -R "${REPO_ROOT}/." "${ARIADNE_ROOT}/src"
chown -R "${ARIADNE_USER}:${ARIADNE_USER}" "${ARIADNE_ROOT}"
sudo -u "$ARIADNE_USER" env PATH="/usr/local/go/bin:$PATH" bash -c "cd ${ARIADNE_ROOT}/src/crawler && go build -o ${ARIADNE_ROOT}/bin/ariadne-crawler ."

echo "==> state directory"
install -d -o "$ARIADNE_USER" -g "$ARIADNE_USER" -m 0755 "$STATE_DIR"

echo "==> env file"
install -d -m 0750 -o root -g "$ARIADNE_USER" "$ENV_DIR"
if [[ ! -f "$ENV_DIR/env" ]]; then
	install -m 0640 -o root -g "$ARIADNE_USER" "${REPO_ROOT}/deploy/systemd/env.example" "$ENV_DIR/env"
	echo "   wrote $ENV_DIR/env from template — EDIT IT before enabling the timer."
fi

echo "==> installing systemd units"
install -m 0644 "${REPO_ROOT}/deploy/systemd/ariadne-crawler.service" /etc/systemd/system/
install -m 0644 "${REPO_ROOT}/deploy/systemd/ariadne-crawler.timer"   /etc/systemd/system/
systemctl daemon-reload

cat <<'DONE'

Setup complete. Finish these steps by hand, in order:

  1. Create the indexer key (you choose the password):
       sudo -iu ariadne gnokey add ariadne-indexer

  2. Edit /etc/ariadne/env and set:
       ARIADNE_REALM   — the full realm path you deployed to
       ARIADNE_KEY_PASS — the password from step 1
     Permissions on that file stay 0640 (root:ariadne).

  3. Fund the key (printed by `gnokey list`) at https://faucet.gno.land.

  4. Call SetIndexer from the deployer's machine so the chain knows
     this key is the writer. The realm will refuse writes until then.

  5. Enable + start the timer:
       sudo systemctl enable --now ariadne-crawler.timer
       sudo systemctl status ariadne-crawler.timer
       journalctl -u ariadne-crawler -f
DONE
