#!/usr/bin/env bash
# Put Assayer on Gno.land mainnet (gnoland-1) as a copy of what runs on the
# Onyx testnet: the same packages at the same paths, byte for byte, and the
# same five board reports, so report N means the same thing on both chains.
#
#   scripts/deploy-mainnet.sh <gnokey-key>      # simulate each step, ask, broadcast
#   PLAN=1 scripts/deploy-mainnet.sh            # print the plan and the commands only
#   ONLY=reports scripts/deploy-mainnet.sh <key>  # step 2 only, once the board is enabled
#
# Mainnet parks every new package until its review (GPAS) enables it: addpkg
# reports success, but the package is not callable until then. Follow it at
# https://gpas.gno.land/?path=<package path>. Run ONLY=reports after the
# board shows as enabled; running step 1 again would upload the packages again.
#
# The key must be the one for g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex: a g1
# namespace accepts packages only from its own address, and the board reports
# name it as their submitter.
#
# Steps, each simulated before it is broadcast:
#   1. addpkg pager/v0, guard/v0, slowboard, leakyvault, fastboard, assayer2/board,
#      read from Onyx with `assayer fetch` (the chain's [addpkg] block is
#      dropped from gnomod.toml; the .gno files are untouched, so every source
#      hash stays the same).
#   2. board.Submit for reports 1 to 5, rebuilt from the Onyx board's JSON and
#      checked against each report's resultHash before anything is sent.
#
# Cost, from the storage the same packages use on Onyx today (vm/qstorage):
# about 22.2 GNOT of storage deposit, plus 0.1 GNOT of gas fee per step.
# Non-interactive: KEY_PASSWORD=<pw> (piped to gnokey) and YES=1.
set -euo pipefail

NS=g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex
BOARD="gno.land/r/$NS/assayer2/board"
FROM="${FROM:-https://rpc.onyx.testnets.gno.land:443}"
REMOTE="${REMOTE:-https://rpc.gno.land:443}"
CHAINID="${CHAINID:-gnoland-1}"
# Local copies of the testnet packages (<rel>/) and reports (reports/<id>.json), used
# instead of reading the testnet when present.
MIRROR="${MIRROR:-$HOME/.cache/assayer/mainnet-mirror}"
GAS_FEE="${GAS_FEE:-100000ugnot}" # mainnet asks 1 ugnot per 1000 gas (auth/gasprice)
KEY="${1:-}"
PLAN="${PLAN:-}"
[[ -n "$KEY" || -n "$PLAN" ]] || { sed -n '2,24p' "$0" | sed 's/^# \{0,1\}//'; exit 2; }
[[ -n "$KEY" ]] || KEY="<key>"
HOME_ARGS=()
[[ -n "${GNOKEY_HOME:-}" ]] && HOME_ARGS=(-home "$GNOKEY_HOME")

root="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$root/bin/assayer"
[[ -x "$BIN" ]] || (cd "$root" && make build >/dev/null)
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

say() { printf '\n== %s\n' "$*"; }

# qrender <rpc> <pkgpath:path>: a realm's Render output, over JSON-RPC.
qrender() {
	local data
	data=$(printf '%s' "$2" | base64 | tr -d '\n')
	curl -fsS --retry 4 --retry-all-errors --max-time 60 -H 'Content-Type: application/json' \
		-d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"abci_query\",\"params\":{\"path\":\"vm/qrender\",\"data\":\"$data\"}}" "$1" |
		python3 -c 'import json,sys,base64
r = json.load(sys.stdin)["result"]["response"]["ResponseBase"]
if not r.get("Data"): sys.exit("query failed: " + (r.get("Log") or "")[:200])
sys.stdout.write(base64.b64decode(r["Data"]).decode())'
}

# deployed <rpc> <pkgpath>: true when the chain has the package.
deployed() {
	local data
	data=$(printf '%s' "$2" | base64 | tr -d '\n')
	curl -fsS --retry 4 --retry-all-errors --max-time 60 -H 'Content-Type: application/json' \
		-d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"abci_query\",\"params\":{\"path\":\"vm/qfile\",\"data\":\"$data\"}}" "$1" |
		python3 -c 'import json,sys; sys.exit(0 if json.load(sys.stdin)["result"]["response"]["ResponseBase"].get("Data") else 1)'
}

# run <simulate> <gnokey args…>: one gnokey transaction.
run() {
	local sim="$1"; shift
	if [[ -n "${KEY_PASSWORD+x}" ]]; then
		printf '%s\n' "$KEY_PASSWORD" | gnokey "$@" ${HOME_ARGS[@]+"${HOME_ARGS[@]}"} -insecure-password-stdin \
			-broadcast -simulate "$sim" -chainid "$CHAINID" -remote "$REMOTE" "$KEY"
	else
		gnokey "$@" ${HOME_ARGS[@]+"${HOME_ARGS[@]}"} -broadcast -simulate "$sim" -chainid "$CHAINID" -remote "$REMOTE" "$KEY"
	fi
}

# step <label> <gnokey args…>: simulate, ask, broadcast (or print, with PLAN=1).
step() {
	local label="$1"; shift
	say "$label"
	if [[ -n "$PLAN" ]]; then
		printf 'gnokey'; printf ' %q' "$@" -broadcast -chainid "$CHAINID" -remote "$REMOTE" "$KEY"; echo
		return
	fi
	run only "$@"
	if [[ "${YES:-}" != "1" ]]; then
		read -r -p "Broadcast for real on $CHAINID? [y/N] " ok
		[[ "$ok" == "y" || "$ok" == "Y" ]] || { echo "stopped"; exit 1; }
	fi
	run skip "$@"
}

say "From $FROM to $REMOTE ($CHAINID)"
if [[ -z "$PLAN" ]]; then
	got=$(curl -fsS "$REMOTE/status" | sed -n 's/.*"network": *"\([^"]*\)".*/\1/p' | head -1)
	[[ "$got" == "$CHAINID" ]] || { echo "$REMOTE says chain '$got', expected $CHAINID"; exit 1; }
fi

# 1. Packages, in dependency order (the board imports pager).
pkgs=("p/$NS/pager/v0" "p/$NS/guard/v0" "r/$NS/slowboard" "r/$NS/leakyvault" "r/$NS/fastboard" "r/$NS/assayer2/board")
[[ "${ONLY:-}" == "reports" ]] && pkgs=()
for rel in ${pkgs[@]+"${pkgs[@]}"}; do
	path="gno.land/$rel"
	ws="$work/$(echo "$rel" | tr / _)"
	if [[ -f "$MIRROR/$rel/gnomod.toml" ]]; then
		# A local copy prepared earlier (the testnet RPC is often slow).
		mkdir -p "$ws/$rel" && cp "$MIRROR/$rel"/* "$ws/$rel"/
	else
		ok=""
		for try in 1 2 3 4; do
			"$BIN" fetch "$path" "$ws" -remote "$FROM" >/dev/null 2>&1 && { ok=1; break; }
		done
		if [[ -z "$ok" ]]; then
			say "could not read $path from $FROM: skipped (run again later to add it)"
			continue
		fi
	fi
	dir="$ws/$rel"
	# Drop the [addpkg] block the chain wrote (creator, height, deposit).
	sed -i.bak '/^\[addpkg\]/,$d' "$dir/gnomod.toml" && rm -f "$dir/gnomod.toml.bak"
	if [[ "$rel" == */assayer2/board ]]; then deposit=25000000ugnot; gas=95000000; else deposit=5000000ugnot; gas=60000000; fi
	if [[ -z "$PLAN" ]] && deployed "$REMOTE" "$path"; then
		say "$path is already on $CHAINID: skipped"
		continue
	fi
	step "addpkg $path ($(ls "$dir" | tr '\n' ' '))" maketx addpkg -pkgpath "$path" -pkgdir "$dir" \
		-gas-fee "$GAS_FEE" -gas-wanted "$gas" -max-deposit "$deposit"
done

# 2. Reports 1 to 5, in order, so the ids match the testnet's.
for id in 1 2 3 4 5; do
	if [[ -z "$PLAN" ]]; then
		if ! stats=$(qrender "$REMOTE" "$BOARD:api/stats" 2>/dev/null); then
			say "The board is not callable on $CHAINID yet: it is waiting for its review."
			echo "Status: https://gpas.gno.land/?path=$BOARD"
			echo "When it says enabled, run: ONLY=reports scripts/deploy-mainnet.sh $KEY"
			exit 1
		fi
		have=$(printf '%s' "$stats" | python3 -c 'import json,sys; print(json.load(sys.stdin)["reports"])')
		if (( have >= id )); then say "report $id is already on $CHAINID: skipped"; continue; fi
		(( have == id - 1 )) || { echo "the mainnet board has $have reports; expected $((id - 1))"; exit 1; }
	fi
	if [[ -f "$MIRROR/reports/$id.json" ]]; then cp "$MIRROR/reports/$id.json" "$work/r$id.json"
	else qrender "$FROM" "$BOARD:api/report/$id" >"$work/r$id.json"; fi
	# pkgpath, sourceHash, tool, scores, funcs, findings, workload: one per line (NUL-separated).
	python3 - "$work/r$id.json" >"$work/a$id" <<'PY'
import hashlib, json, sys
r = json.load(open(sys.argv[1]))
s = r["scores"]
scores = ",".join(str(s[k]) for k in ("overall", "security", "state", "cost", "quality"))
funcs = ";".join("|".join(str(f[k]) for k in ("name", "class", "maxN", "gasAtMaxN", "gasPerItem", "storageBytes")) for f in r.get("funcs") or [])
finds = ";".join("|".join(str(f[k]) for k in ("rule", "severity", "file", "line")) for f in r.get("findings") or [])
if hashlib.sha256(f"{scores}\n{funcs}\n{finds}".encode()).hexdigest() != r["resultHash"]:
    sys.exit(f"report {r['id']}: the rebuilt arguments do not hash to its resultHash; nothing sent")
sys.stdout.write("\0".join([r["pkgpath"], r["sourceHash"], r["tool"], scores, funcs, finds, r["workload"]]))
PY
	args=()
	while IFS= read -r -d '' a; do args+=("$a"); done < <(cat "$work/a$id"; printf '\0')
	call=(maketx call -pkgpath "$BOARD" -func Submit -gas-fee "$GAS_FEE" -gas-wanted 80000000 -max-deposit 5000000ugnot)
	for a in "${args[@]}"; do call+=(-args "$a"); done
	step "report $id: ${args[0]} (resultHash $(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["resultHash"][:16])' "$work/r$id.json")…)" "${call[@]}"
done

say "Done"
echo "Board:   https://gno.land/r/$NS/assayer2/board"
echo "App:     https://longbds0108.github.io/Assayer/  (Mainnet is the default network)"
echo "Re-run:  ASSAYER_REMOTE=$REMOTE scripts/reproduce.sh 2"
