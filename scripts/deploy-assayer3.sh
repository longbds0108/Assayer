#!/usr/bin/env bash
# Deploy the commit-reveal board (gno/r/assayer3/board) under the Assayer
# namespace, on Onyx or on mainnet. It imports pager/v0, which is already on
# both chains at gno.land/p/<ns>/pager/v0; nothing else is uploaded.
#
#   PLAN=1 scripts/deploy-assayer3.sh onyx          # print the commands only
#   PLAN=1 scripts/deploy-assayer3.sh mainnet
#   scripts/deploy-assayer3.sh onyx <gnokey-key>    # simulate, ask, broadcast
#
# Package paths are permanent: if gno.land/r/<ns>/assayer3/board is already
# on the chain the script stops, and a changed board needs a new path
# (BOARD_NAME=assayer4/board). On mainnet the package then waits for its
# review (GPAS, https://gpas.gno.land/?path=<path>) before it is callable;
# the storage deposit is charged when it is enabled.
#
# Measured on a local gnodev (gno v1.8.0, 2026-12-12) with the same bytes
# under a namespace of the same length: addpkg used 77,621,731 gas and
# 75,045 bytes of storage (7.5045 GNOT at 100 ugnot/byte, the price on both
# chains). Gas wanted 120M and max deposit 10 GNOT leave room for that.
# Non-interactive: KEY_PASSWORD=<pw> (piped to gnokey) and YES=1.
set -euo pipefail

NET="${1:-}"
KEY="${2:-}"
PLAN="${PLAN:-}"
NS="${NS:-g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex}"
BOARD_NAME="${BOARD_NAME:-assayer3/board}"
case "$NET" in
mainnet | gnoland-1) REMOTE="${REMOTE:-https://rpc.gno.land:443}" CHAINID="${CHAINID:-gnoland-1}" ;;
onyx | testnet | onyx-1) REMOTE="${REMOTE:-https://rpc.onyx.testnets.gno.land:443}" CHAINID="${CHAINID:-onyx-1}" ;;
*) sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
[[ -n "$KEY" || -n "$PLAN" ]] || { echo "pass a gnokey key name, or PLAN=1 to print the commands"; exit 2; }
[[ -n "$KEY" ]] || KEY="<key>"
GAS_WANTED="${GAS_WANTED:-120000000}"
GAS_FEE="${GAS_FEE:-150000ugnot}" # 1 ugnot per 1000 gas on both chains
DEPOSIT="${DEPOSIT:-10000000ugnot}"
PATH_ON_CHAIN="gno.land/r/$NS/$BOARD_NAME"
HOME_ARGS=()
[[ -n "${GNOKEY_HOME:-}" ]] && HOME_ARGS=(-home "$GNOKEY_HOME")

root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Stage: the board's .gno files (no tests), with the local paths rewritten
# to the namespace. The README goes along so gnoweb shows it.
dir="$work/board"
mkdir -p "$dir"
cp "$root/gno/r/assayer3/board/"*.gno "$root/gno/r/assayer3/board/gnomod.toml" "$dir/"
cp "$root/gno/r/assayer3/board/README.md" "$dir/" 2>/dev/null || true
rm -f "$dir/"*_test.gno
for f in "$dir"/*; do
	sed -i.bak \
		-e "s#gno.land/r/assayer3/board#$PATH_ON_CHAIN#g" \
		-e "s#\"/r/assayer3/board\"#\"/r/$NS/$BOARD_NAME\"#g" \
		-e "s#gno.land/p/assayer/#gno.land/p/$NS/#g" "$f"
	rm -f "$f.bak"
done
grep -q "module = \"$PATH_ON_CHAIN\"" "$dir/gnomod.toml" || { echo "staging failed: $dir/gnomod.toml"; exit 1; }

qfile() { # <pkgpath>: true when the chain has it
	local data
	data=$(printf '%s' "$1" | base64 | tr -d '\n')
	curl -fsS --retry 3 --max-time 60 -H 'Content-Type: application/json' \
		-d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"abci_query\",\"params\":{\"path\":\"vm/qfile\",\"data\":\"$data\"}}" "$REMOTE" |
		python3 -c 'import json,sys; sys.exit(0 if json.load(sys.stdin)["result"]["response"]["ResponseBase"].get("Data") else 1)'
}

args=(maketx addpkg -pkgpath "$PATH_ON_CHAIN" -pkgdir "$dir" -gas-fee "$GAS_FEE" -gas-wanted "$GAS_WANTED" -max-deposit "$DEPOSIT")
echo "== addpkg $PATH_ON_CHAIN on $CHAINID ($REMOTE)"
echo "   files: $(cd "$dir" && ls | tr '\n' ' ')"
if [[ -n "$PLAN" ]]; then
	echo "# simulate first (nothing is sent):"
	printf 'gnokey'; printf ' %q' "${args[@]}" -broadcast -simulate only -chainid "$CHAINID" -remote "$REMOTE" "$KEY"; echo
	echo "# then broadcast:"
	printf 'gnokey'; printf ' %q' "${args[@]}" -broadcast -chainid "$CHAINID" -remote "$REMOTE" "$KEY"; echo
	echo "# the staged copy is deleted when this script exits; run the script without PLAN to deploy."
	exit 0
fi
got=$(curl -fsS "$REMOTE/status" | sed -n 's/.*"network": *"\([^"]*\)".*/\1/p' | head -1)
[[ "$got" == "$CHAINID" ]] || { echo "$REMOTE says chain '$got', expected $CHAINID"; exit 1; }
qfile "gno.land/p/$NS/pager/v0" || { echo "gno.land/p/$NS/pager/v0 is not callable on $CHAINID; the board imports it"; exit 1; }
if qfile "$PATH_ON_CHAIN"; then echo "$PATH_ON_CHAIN is already on $CHAINID: nothing to do (paths are permanent)"; exit 0; fi

run() {
	local sim="$1"
	if [[ -n "${KEY_PASSWORD+x}" ]]; then
		printf '%s\n' "$KEY_PASSWORD" | gnokey "${args[@]}" ${HOME_ARGS[@]+"${HOME_ARGS[@]}"} -insecure-password-stdin \
			-broadcast -simulate "$sim" -chainid "$CHAINID" -remote "$REMOTE" "$KEY"
	else
		gnokey "${args[@]}" ${HOME_ARGS[@]+"${HOME_ARGS[@]}"} -broadcast -simulate "$sim" -chainid "$CHAINID" -remote "$REMOTE" "$KEY"
	fi
}
run only
if [[ "${YES:-}" != "1" ]]; then
	read -r -p "Broadcast for real on $CHAINID? [y/N] " ok
	[[ "$ok" == "y" || "$ok" == "Y" ]] || { echo "stopped"; exit 1; }
fi
run skip
echo
echo "Board: $PATH_ON_CHAIN"
[[ "$CHAINID" == gnoland-1 ]] && echo "Review: https://gpas.gno.land/?path=$PATH_ON_CHAIN (callable once enabled)"
echo "Check: scripts/check-mainnet.sh, or curl the board's api/stats"
