#!/usr/bin/env bash
# Check Assayer on Gno.land mainnet against the Onyx testnet. Read-only: no key,
# nothing sent.
#
#   scripts/check-mainnet.sh
#
# Prints, for each package, whether mainnet has enabled it (vm/qpkgmeta_json:
# "live", or "inert" while its package review is pending), the deployer's
# balance, the board's report count, and for each report on mainnet whether its
# resultHash, source hash, package and tool equal the Onyx report with the same id.
# Exits 0 when every package is live and reports 1 to 5 are on mainnet and match Onyx.
#
# The Onyx reports are read from the testnet, or from the local copies that
# scripts/deploy-mainnet.sh uses ($MIRROR/reports/<id>.json) when it is down.
set -euo pipefail

NS=g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex
BOARD="gno.land/r/$NS/assayer2/board"
REMOTE="${REMOTE:-https://rpc.gno.land:443}"
ONYX="${ONYX:-https://rpc.onyx.testnets.gno.land:443}"
MIRROR="${MIRROR:-$HOME/.cache/assayer/mainnet-mirror}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# abci <rpc> <path> <data>: the query's Data, decoded; fails on an error answer.
abci() {
	local data
	data=$(printf '%s' "$3" | base64 | tr -d '\n')
	curl -fsS --retry 3 --retry-all-errors --max-time 45 -H 'Content-Type: application/json' \
		-d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"abci_query\",\"params\":{\"path\":\"$2\",\"data\":\"$data\"}}" "$1" |
		python3 -c 'import json,sys,base64
r = json.load(sys.stdin)["result"]["response"]["ResponseBase"]
if not r.get("Data"): sys.exit(1)
sys.stdout.write(base64.b64decode(r["Data"]).decode())'
}

ok=1
echo "Mainnet $REMOTE ($(curl -fsS --max-time 20 "$REMOTE/status" | sed -n 's/.*"network": *"\([^"]*\)".*/\1/p' | head -1))"
echo
echo "Packages"
for rel in p/$NS/pager/v0 p/$NS/guard/v0 r/$NS/slowboard r/$NS/leakyvault r/$NS/fastboard r/$NS/assayer2/board; do
	if meta=$(abci "$REMOTE" vm/qpkgmeta_json "gno.land/$rel" 2>/dev/null); then
		line=$(printf '%s' "$meta" | python3 -c 'import json,sys
m = json.load(sys.stdin)
line = "%-6s  height %s" % (m.get("status", "?"), m.get("height", "?"))
print(line + ("  (%s)" % m["reason"] if m.get("reason") else ""))')
	else
		line="absent"
	fi
	printf '  %-24s %s\n' "${rel#*/$NS/}" "$line"
	[[ "$line" == live* ]] || ok=0
done
bal=$(abci "$REMOTE" "bank/balances/$NS" "" 2>/dev/null || echo '"?"')
echo "  deployer balance        $bal"

echo
if ! stats=$(abci "$REMOTE" vm/qrender "$BOARD:api/stats" 2>/dev/null); then
	echo "Board: not callable yet (https://gpas.gno.land/?path=$BOARD)"
	exit 1
fi
n=$(printf '%s' "$stats" | python3 -c 'import json,sys; print(json.load(sys.stdin)["reports"])')
echo "Board: $n report(s) on mainnet"
if ((n < 5)); then
	ok=0
	echo "  reports 1 to 5 (the Onyx copies) are not all on mainnet yet: ONLY=reports scripts/deploy-mainnet.sh <key>"
fi
for ((id = 1; id <= n; id++)); do
	if ((id > 5)); then # later reports (Realm health, new audits) are not copies of Onyx's
		abci "$REMOTE" vm/qrender "$BOARD:api/report/$id" | python3 -c "import json,sys; m=json.load(sys.stdin); print('  #%s %s  overall %s  attested %s' % (m['id'], m['pkgpath'], m['scores']['overall'], m.get('confirmations', 0)))"
		continue
	fi
	abci "$REMOTE" vm/qrender "$BOARD:api/report/$id" >"$work/m$id.json"
	if ! abci "$ONYX" vm/qrender "$BOARD:api/report/$id" >"$work/o$id.json" 2>/dev/null; then
		if [[ -f "$MIRROR/reports/$id.json" ]]; then cp "$MIRROR/reports/$id.json" "$work/o$id.json"; else : >"$work/o$id.json"; fi
	fi
	if ! python3 - "$work/m$id.json" "$work/o$id.json" <<'PY'; then ok=0; fi
import json, sys
m = json.load(open(sys.argv[1]))
try:
    o = json.load(open(sys.argv[2]))
except ValueError:
    o = {}
same = [k for k in ("pkgpath", "sourceHash", "tool", "resultHash") if o and m.get(k) == o.get(k)]
match = len(same) == 4
name = m["pkgpath"].split("/")[-1]
print(f"  #{m['id']} {name:12} resultHash {m['resultHash'][:16]}  attested {m.get('confirmations', 0)}  "
      + ("same as Onyx" if match else "DIFFERS from Onyx: " + ", ".join(k for k in ("pkgpath", "sourceHash", "tool", "resultHash") if k not in same) if o else "no Onyx copy to compare"))
sys.exit(0 if match else 1)
PY
done
echo
[[ $ok == 1 ]] && echo "All packages live; reports 1 to 5 on mainnet match Onyx." || echo "Not complete yet (see above)."
[[ $ok == 1 ]]
