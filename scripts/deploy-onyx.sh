#!/usr/bin/env bash
# Deploy Assayer's on-chain packages (pager, guard, board) to the testnet under
# your namespace. Simulates every package first, then asks before broadcasting.
#
#   scripts/deploy-onyx.sh <namespace> <gnokey-key> [remote] [chainid]
#
# <namespace> is your g1… address: every account owns gno.land/r/<g1addr>/…
# with nothing to register (a name like gno.land/r/<name>/… must be
# registered on chain first). Get testnet GNOT at https://faucet.gno.land;
# the three packages lock roughly 5 GNOT of storage deposit (100 ugnot/byte).
#   scripts/deploy-onyx.sh g1abc…xyz mykey
#
# Afterwards:
#   assayer serve -testnet-board gno.land/r/<namespace>/<BOARD_NAME>
#   export ASSAYER_BOARD=gno.land/r/<namespace>/board   # for assayer submit
set -euo pipefail

NS="${1:?namespace (registered name or g1 address)}"
KEY="${2:?gnokey key name}"
REMOTE="${3:-https://rpc.latest.testnets.gno.land:443}"
# The testnet chain ID changes with each testnet: ask the node.
CHAINID="${4:-$(curl -fsS "$REMOTE/status" | sed -n 's/.*"network": *"\([^"]*\)".*/\1/p' | head -1)}"
[ -n "$CHAINID" ] || { echo "could not read the chain id from $REMOTE/status; pass it as the 4th argument"; exit 1; }
echo "remote $REMOTE, chain $CHAINID"
BOARD_NAME="${BOARD_NAME:-board}" # realms are immutable: a new version needs a new path, e.g. v2/board (the last element must stay "board")
ONLY="${ONLY:-}"                  # e.g. ONLY=board to skip packages already deployed
GAS_WANTED="${GAS_WANTED:-50000000}" # board needs ~32M; 5M is known to run out of gas on Onyx
GAS_FEE="${GAS_FEE:-100000ugnot}" # >= 1 ugnot per 1000 gas
# Non-interactive use: GNOKEY_HOME=<keybase dir>, KEY_PASSWORD=<pw> (piped
# with -insecure-password-stdin), YES=1 to broadcast without asking.
HOME_ARGS=()
[ -n "${GNOKEY_HOME:-}" ] && HOME_ARGS=(-home "$GNOKEY_HOME")

root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

stage() { # <src dir> <old module> <new module>
	local dst="$work/$(basename "$3" | tr / _)-$RANDOM"
	mkdir -p "$dst"
	cp "$1"/*.gno "$1"/gnomod.toml "$dst"/
	cp "$1"/README.md "$dst"/ 2>/dev/null || true
	for f in "$dst"/*.gno "$dst"/gnomod.toml; do
		sed -i.bak \
			-e "s#gno.land/r/assayer/board#gno.land/r/$NS/$BOARD_NAME#g" \
			-e "s#gno.land/p/assayer/#gno.land/p/$NS/#g" \
			-e "s#gno.land/r/assayer/#gno.land/r/$NS/#g" \
			-e "s#\"/r/assayer/board\"#\"/r/$NS/$BOARD_NAME\"#g" "$f"
		rm -f "$f.bak"
	done
	echo "$dst"
}

pager_dir=$(stage "$root/gno/p/assayer/pager/v0" gno.land/p/assayer/pager/v0 "gno.land/p/$NS/pager/v0")
guard_dir=$(stage "$root/gno/p/assayer/guard/v0" gno.land/p/assayer/guard/v0 "gno.land/p/$NS/guard/v0")
board_dir=$(stage "$root/gno/r/assayer/board" gno.land/r/assayer/board "gno.land/r/$NS/$BOARD_NAME")

addpkg() { # <pkgpath> <dir> <simulate>
	echo "== $1 ($3)"
	if [ -n "${KEY_PASSWORD+x}" ]; then
		printf '%s\n' "$KEY_PASSWORD" | gnokey maketx addpkg -pkgpath "$1" -pkgdir "$2" \
			-gas-fee "$GAS_FEE" -gas-wanted "$GAS_WANTED" "${HOME_ARGS[@]}" -insecure-password-stdin \
			-broadcast -simulate "$3" -chainid "$CHAINID" -remote "$REMOTE" "$KEY"
	else
		gnokey maketx addpkg -pkgpath "$1" -pkgdir "$2" \
			-gas-fee "$GAS_FEE" -gas-wanted "$GAS_WANTED" "${HOME_ARGS[@]}" \
			-broadcast -simulate "$3" -chainid "$CHAINID" -remote "$REMOTE" "$KEY"
	fi
}

pkgs=("gno.land/p/$NS/pager/v0|$pager_dir" "gno.land/p/$NS/guard/v0|$guard_dir" "gno.land/r/$NS/$BOARD_NAME|$board_dir")
if [ "$ONLY" = "board" ]; then pkgs=("gno.land/r/$NS/$BOARD_NAME|$board_dir"); fi

# pager must exist on chain before board can be simulated, so simulate and
# deploy in order, confirming each one.
for entry in "${pkgs[@]}"; do
	path="${entry%%|*}" dir="${entry##*|}"
	addpkg "$path" "$dir" only
	if [ "${YES:-}" != "1" ]; then
		read -r -p "Broadcast $path for real? [y/N] " ok
		[[ "$ok" == "y" || "$ok" == "Y" ]] || { echo "stopped"; exit 1; }
	fi
	addpkg "$path" "$dir" skip
done

echo
echo "Done. Use your board with:"
echo "  export ASSAYER_BOARD=gno.land/r/$NS/$BOARD_NAME"
echo "  assayer submit report.json -exec -key $KEY"
