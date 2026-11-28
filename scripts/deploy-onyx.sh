#!/usr/bin/env bash
# Deploy Assayer's on-chain packages (pager, guard, board) to Onyx under your
# namespace. Simulates every package first, then asks before broadcasting.
#
#   scripts/deploy-onyx.sh <namespace> <gnokey-key> [remote] [chainid]
#
# <namespace> is your registered name or your g1… address (Onyx accepts
# gno.land/r/<g1address>/… for anyone). Example:
#   scripts/deploy-onyx.sh g1abc…xyz mykey
#
# Afterwards point the CLI at your board:
#   export ASSAYER_BOARD=gno.land/r/<namespace>/board
set -euo pipefail

NS="${1:?namespace (registered name or g1 address)}"
KEY="${2:?gnokey key name}"
REMOTE="${3:-https://rpc.onyx.testnets.gno.land:443}"
CHAINID="${4:-onyx-1}"
GAS_WANTED="${GAS_WANTED:-30000000}" # 5M is known to run out of gas on Onyx
GAS_FEE="${GAS_FEE:-1000000ugnot}"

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
			-e "s#gno.land/p/assayer/#gno.land/p/$NS/#g" \
			-e "s#gno.land/r/assayer/#gno.land/r/$NS/#g" \
			-e "s#\"/r/assayer/board\"#\"/r/$NS/board\"#g" "$f"
		rm -f "$f.bak"
	done
	echo "$dst"
}

pager_dir=$(stage "$root/gno/p/assayer/pager/v0" gno.land/p/assayer/pager/v0 "gno.land/p/$NS/pager/v0")
guard_dir=$(stage "$root/gno/p/assayer/guard/v0" gno.land/p/assayer/guard/v0 "gno.land/p/$NS/guard/v0")
board_dir=$(stage "$root/gno/r/assayer/board" gno.land/r/assayer/board "gno.land/r/$NS/board")

addpkg() { # <pkgpath> <dir> <simulate>
	echo "== $1 ($3)"
	gnokey maketx addpkg -pkgpath "$1" -pkgdir "$2" \
		-gas-fee "$GAS_FEE" -gas-wanted "$GAS_WANTED" \
		-broadcast -simulate "$3" -chainid "$CHAINID" -remote "$REMOTE" "$KEY"
}

pkgs=("gno.land/p/$NS/pager/v0|$pager_dir" "gno.land/p/$NS/guard/v0|$guard_dir" "gno.land/r/$NS/board|$board_dir")

# pager must exist on chain before board can be simulated, so simulate and
# deploy in order, confirming each one.
for entry in "${pkgs[@]}"; do
	path="${entry%%|*}" dir="${entry##*|}"
	addpkg "$path" "$dir" only
	read -r -p "Broadcast $path for real? [y/N] " ok
	[[ "$ok" == "y" || "$ok" == "Y" ]] || { echo "stopped"; exit 1; }
	addpkg "$path" "$dir" skip
done

echo
echo "Done. Use your board with:"
echo "  export ASSAYER_BOARD=gno.land/r/$NS/board"
echo "  assayer submit report.json -exec -key $KEY"
