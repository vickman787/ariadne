#!/usr/bin/env bash
# Deploy the Ariadne realm to a gno.land chain (Onyx by default).
#
# This script never reads a mnemonic or a password. The deployer key
# must already exist in your local gnokey home. The script will
# prompt gnokey for the key password on stdin.
#
# Usage:
#   scripts/deploy.sh                      # deploy to Onyx with defaults
#   KEY=mykey scripts/deploy.sh            # use a different key name
#   REMOTE=... CHAIN_ID=... scripts/deploy.sh
#
# Env:
#   KEY        gnokey key name to sign addpkg (default: ariadne-dev)
#   REMOTE     Tendermint RPC endpoint        (default: https://rpc.onyx.testnets.gno.land:443)
#   CHAIN_ID   gno chain id                   (default: onyx-1)
#   REALM_SUB  realm path suffix after the deployer address
#              (default: ariadne; final path = gno.land/r/<addr>/<REALM_SUB>)
#   GAS_FEE    (default: 1000000ugnot)
#   GAS_WANT   (default: 50000000; addpkg is heavier than a call)

set -euo pipefail

KEY="${KEY:-ariadne-dev}"
REMOTE="${REMOTE:-https://rpc.onyx.testnets.gno.land:443}"
CHAIN_ID="${CHAIN_ID:-onyx-1}"
REALM_SUB="${REALM_SUB:-ariadne}"
GAS_FEE="${GAS_FEE:-1000000ugnot}"
GAS_WANT="${GAS_WANT:-50000000}"

if ! command -v gnokey >/dev/null 2>&1; then
	echo "deploy.sh: gnokey not on PATH" >&2
	exit 1
fi

ADDR=$(gnokey list | awk -v k="$KEY" '
	$0 ~ ("^"k"$") || $0 ~ ("^"k" ") || $0 ~ ("name: "k"$") { want=1; next }
	want && /addr:/ { print $2; exit }
	want && /^[a-z0-9]+\s/ { want=0 }
')
if [[ -z "$ADDR" ]]; then
	# Fallback: gnokey list formats vary across versions; try the newer
	# "N. <name> (...) addr:..." form.
	ADDR=$(gnokey list | awk -v k="$KEY" '
		$0 ~ k { line=NR }
		NR==line+1 { for (i=1;i<=NF;i++) if ($i ~ /^g1/) { print $i; exit } }
	')
fi
if [[ -z "$ADDR" || "$ADDR" != g1* ]]; then
	echo "deploy.sh: could not read address for key \"$KEY\" from \`gnokey list\`." >&2
	echo "           Create it first with: gnokey add $KEY" >&2
	exit 1
fi

REALM_PATH="gno.land/r/${ADDR}/${REALM_SUB}"
echo "key:      $KEY ($ADDR)"
echo "remote:   $REMOTE"
echo "chain:    $CHAIN_ID"
echo "realm:    $REALM_PATH"

PKGDIR="$(cd "$(dirname "$0")/../realm/ariadne" && pwd)"

# Rewrite module path to include the deployer address, in a temp copy
# (never modify the repo). addpkg needs the module path to equal the
# path it's being published at.
WORKDIR=$(mktemp -d)
trap 'rm -rf "$WORKDIR"' EXIT
cp -R "$PKGDIR"/* "$WORKDIR/"
cat > "$WORKDIR/gnomod.toml" <<EOF
module = "$REALM_PATH"
gno = "0.9"
EOF

gnokey maketx addpkg \
	-pkgpath "$REALM_PATH" \
	-pkgdir "$WORKDIR" \
	-gas-fee "$GAS_FEE" \
	-gas-wanted "$GAS_WANT" \
	-chainid "$CHAIN_ID" \
	-remote "$REMOTE" \
	-broadcast \
	-send "" \
	"$KEY"

echo
echo "Realm deployed."
echo "Next: set the indexer address and (optionally) initial synced block."
echo "  gnokey maketx call \\"
echo "    -pkgpath \"$REALM_PATH\" \\"
echo "    -func SetIndexer \\"
echo "    -args \"<indexer-address>\" \\"
echo "    -gas-fee $GAS_FEE -gas-wanted 5000000 \\"
echo "    -chainid \"$CHAIN_ID\" -remote \"$REMOTE\" -broadcast -send \"\" $KEY"
echo
echo "Record the realm path in docs/DECISIONS.md and README.md."
