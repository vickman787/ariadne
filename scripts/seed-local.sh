#!/usr/bin/env bash
# POSIX wrapper that mirrors scripts/seed-local.ps1.
# The script assumes gnodev is already running and that gnokey has the
# "test1" key imported from gnodev's dev mnemonic. See seed-local.ps1
# for the full prereqs.

set -euo pipefail

REALM='gno.land/r/ariadne'
CHAINID='dev'
REMOTE='http://127.0.0.1:26657'
KEY='test1'
GAS_FEE='1000000ugnot'
GAS_WANT='20000000'

call() {
	local fn=$1; shift
	local args=()
	for a in "$@"; do args+=(-args "$a"); done
	gnokey maketx call \
		-pkgpath "$REALM" \
		-func "$fn" \
		-gas-fee "$GAS_FEE" \
		-gas-wanted "$GAS_WANT" \
		-chainid "$CHAINID" \
		-remote "$REMOTE" \
		-broadcast \
		-send '' \
		"${args[@]}" \
		"$KEY"
}

addr=$(gnokey list | awk '/addr:/{print $2}' | head -n1)
if [[ -z "$addr" ]]; then
	echo "could not read test1 address; is gnokey configured?" >&2
	exit 1
fi
echo "Indexer will be: $addr"

call SetIndexer "$addr"
call SetSyncedBlock 7

call Upsert 'gno.land/p/nt/avl/v0'   'package' ''                            "$addr" 1
call Upsert 'gno.land/p/nt/avl/v1'   'package' 'gno.land/p/nt/seqid/v0'      "$addr" 2
call Upsert 'gno.land/p/nt/avl/v2'   'package' ''                            "$addr" 3
call Upsert 'gno.land/p/nt/ufmt/v0'  'package' ''                            "$addr" 4
call Upsert 'gno.land/p/nt/seqid/v0' 'package' ''                            "$addr" 5
call Upsert 'gno.land/p/nt/seqid/v1' 'package' ''                            "$addr" 6
call Upsert 'gno.land/r/me/app/v1'   'realm'   'gno.land/p/nt/avl/v1,gno.land/p/nt/ufmt/v0,chain' "$addr" 7

echo
echo "Seed complete. Visit the Render routes at:"
echo "  http://127.0.0.1:8888/r/ariadne:"
echo "  http://127.0.0.1:8888/r/ariadne:pkg/gno.land/r/me/app/v1"
echo "  http://127.0.0.1:8888/r/ariadne:check/gno.land/r/me/app/v1"
echo "  http://127.0.0.1:8888/r/ariadne:family/gno.land/p/nt/avl"
