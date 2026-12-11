#!/usr/bin/env bash
# Ariadne daily health check: log chain head, LastSyncedBlock, gap, balance.
# Writes a single line per run to /opt/ariadne/data/health.log. Prints a
# WARN line when the gap is large or the indexer balance is thin.
set -euo pipefail

INDEXER=${INDEXER:-g1czj4ga2av8e92prtnv3a0zmah8wylluwdqj86w}
REALM=${REALM:-gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne}
RPC=${RPC:-https://onyx.rpc.onbloc.xyz:443}
RPC_FALLBACK=${RPC_FALLBACK:-https://rpc.onyx.testnets.gno.land:443}
# Rough cost of one upsert — gas fee is currently 1M, +storage ~1M.
UPSERT_COST=${UPSERT_COST:-2000000}
# Warn if indexer can't cover this many upserts.
MIN_UPSERTS=${MIN_UPSERTS:-50}
# Warn if the chain has moved this many blocks past the last sync.
GAP_WARN=${GAP_WARN:-500}
LOG=${LOG:-/opt/ariadne/data/health.log}

ts() { date -u +%Y-%m-%dT%H:%M:%SZ; }

# fetch_rpc hits RPC then RPC_FALLBACK; prints body on success, "" on fail.
fetch_rpc() {
    local body="$1"
    for url in "$RPC" "$RPC_FALLBACK"; do
        out=$(curl -fsS --max-time 10 "$url" -H 'Content-Type: application/json' -d "$body" 2>/dev/null) || continue
        echo "$out"; return 0
    done
    return 1
}

tip=""
for url in "$RPC" "$RPC_FALLBACK"; do
    t=$(curl -fsS --max-time 10 "$url/status" 2>/dev/null \
        | python3 -c 'import sys,json; print(json.load(sys.stdin)["result"]["sync_info"]["latest_block_height"])' 2>/dev/null) || continue
    [[ -n "$t" ]] && { tip="$t"; break; }
done

bal=$(fetch_rpc "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"abci_query\",\"params\":{\"path\":\"auth/accounts/$INDEXER\"}}" \
    | python3 -c 'import sys,json,base64,re
try:
    d=json.load(sys.stdin)
    r=d["result"]["response"]["ResponseBase"]
    txt=base64.b64decode(r.get("Data","") or "").decode() if r.get("Data") else ""
    m=re.search(r"\"coins\": \"(\d+)ugnot\"", txt)
    print(m.group(1) if m else "0")
except Exception:
    print("0")' 2>/dev/null || echo "0")

qeval_data=$(printf '%s.LastSyncedBlock()' "$REALM" | base64 -w0)
synced=$(fetch_rpc "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"abci_query\",\"params\":{\"path\":\"vm/qeval\",\"data\":\"$qeval_data\"}}" \
    | python3 -c 'import sys,json,base64,re
try:
    d=json.load(sys.stdin)
    r=d["result"]["response"]["ResponseBase"]
    txt=base64.b64decode(r.get("Data","") or "").decode() if r.get("Data") else ""
    m=re.search(r"\((\d+) int64\)", txt)
    print(m.group(1) if m else "0")
except Exception:
    print("0")' 2>/dev/null || echo "0")

if [[ -z "$tip" || -z "$bal" || -z "$synced" ]]; then
    echo "[$(ts)] ERROR rpc unreachable (tip=$tip bal=$bal synced=$synced)" >> "$LOG"
    exit 0
fi

gap=$(( tip - synced ))
affordable=$(( bal / UPSERT_COST ))

level=OK
reasons=()
if (( gap > GAP_WARN )); then
    level=WARN
    reasons+=("gap=${gap}>${GAP_WARN}")
fi
if (( affordable < MIN_UPSERTS )); then
    level=WARN
    reasons+=("balance covers ${affordable} upserts <${MIN_UPSERTS}")
fi

line="[$(ts)] $level tip=$tip synced=$synced gap=$gap balance=${bal}ugnot affordable_upserts=$affordable"
if ((${#reasons[@]})); then
    line+=" — ${reasons[*]}"
fi
echo "$line" >> "$LOG"

# Optional Telegram notification on WARN. Set TELEGRAM_TOKEN and
# TELEGRAM_CHAT in /etc/default/ariadne-health to enable.
if [[ "$level" == "WARN" && -n "${TELEGRAM_TOKEN:-}" && -n "${TELEGRAM_CHAT:-}" ]]; then
    curl -fsS --max-time 10 \
        "https://api.telegram.org/bot${TELEGRAM_TOKEN}/sendMessage" \
        --data-urlencode "chat_id=${TELEGRAM_CHAT}" \
        --data-urlencode "text=Ariadne WARN: $line" >/dev/null 2>&1 || true
fi
