#!/usr/bin/env bash
# Re-run a report from the Assayer board with the exact engine it names, and
# optionally confirm it on chain from your own wallet.
#
#   scripts/reproduce.sh <report-id>              # re-run and compare (mainnet board)
#   scripts/reproduce.sh <report-id> <gnokey-key> # and attest it if identical
#   scripts/reproduce.sh <report-id> -net onyx    # the same board on the Onyx testnet
#   scripts/reproduce.sh <report-id> [<gnokey-key>] -dir <source>
#                                                 # for a report on code that is not
#                                                 # deployed on that chain (on mainnet:
#                                                 # reports 4 and 5, arobi-whisper)
#
# Needs: git, Go 1.22+, and this repository cloned with its history. If gno
# v1.8.0 (the version Onyx runs) is not installed, it is fetched and built into
# ~/.cache/assayer (or $ASSAYER_CACHE). Nothing outside that folder is changed.
#
# The board accepts a confirmation only when your re-run hashes to the same
# result as the published one, and never from the wallet that published it.
set -euo pipefail

ID="${1:-}"
if [[ -z "$ID" ]]; then
  sed -n '2,18p' "$0" | sed 's/^# \{0,1\}//'
  exit 2
fi
shift
KEY=""
if [[ $# -gt 0 && "$1" != -* ]]; then KEY="$1"; shift; fi
# -net mainnet|onyx is read here (the engine a report names may predate the
# flag) and handed on as ASSAYER_REMOTE / ASSAYER_CHAINID; the rest goes to verify.
NET="${ASSAYER_NET:-mainnet}"
EXTRA=()
while [[ $# -gt 0 ]]; do
  if [[ "$1" == "-net" && $# -gt 1 ]]; then NET="$2"; shift 2; else EXTRA+=("$1"); shift; fi
done
case "$NET" in
  mainnet|gnoland-1) net_rpc="https://rpc.gno.land:443" net_id="gnoland-1" ;;
  onyx|testnet|onyx-1) net_rpc="https://rpc.onyx.testnets.gno.land:443" net_id="onyx-1" ;;
  *) echo "reproduce: unknown network '$NET' (mainnet or onyx)" >&2; exit 2 ;;
esac
# An explicit ASSAYER_REMOTE (e.g. a local node) wins; its chain id is read from the node.
if [[ -z "${ASSAYER_REMOTE:-}" ]]; then export ASSAYER_REMOTE="$net_rpc" ASSAYER_CHAINID="${ASSAYER_CHAINID:-$net_id}"; fi

BOARD="${ASSAYER_BOARD:-gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CACHE="${ASSAYER_CACHE:-$HOME/.cache/assayer}"
GNO_VERSION="v1.8.0"
mkdir -p "$CACHE/bin"

say() { printf '\033[1m%s\033[0m\n' "$*" >&2; }
die() { printf 'reproduce: %s\n' "$*" >&2; exit 1; }
command -v git >/dev/null || die "git is required"
command -v go >/dev/null || die "Go 1.22+ is required (https://go.dev/dl/)"

# gno v1.8.0: the binary and its standard library (GNOROOT).
GNOSRC="$CACHE/gno-$GNO_VERSION"
if [[ -z "${GNOROOT:-}" || ! -d "${GNOROOT:-}/gnovm" ]] || ! command -v gno >/dev/null; then
  if [[ ! -x "$CACHE/bin/gno" || ! -d "$GNOSRC/gnovm" ]]; then
    say "Installing gno $GNO_VERSION into $CACHE (once, a few minutes)…"
    [[ -d "$GNOSRC/.git" ]] || git clone -q --depth 1 --branch "$GNO_VERSION" https://github.com/gnolang/gno.git "$GNOSRC"
    (cd "$GNOSRC" && GOBIN="$CACHE/bin" go install ./gnovm/cmd/gno ./gno.land/cmd/gnokey)
  fi
  export GNOROOT="$GNOSRC"
  export PATH="$CACHE/bin:$PATH"
fi

# Which engine does the report name, and which commit builds it?
say "Reading report $ID from $BOARD on $ASSAYER_REMOTE…"
(cd "$ROOT/cli" && go build -o "$CACHE/assayer-current" ./cmd/assayer)
ENGINE="$("$CACHE/assayer-current" verify "$ID" -board "$BOARD" -engine)" ||
  die "could not read report $ID on $ASSAYER_REMOTE. On mainnet the board answers once its package review enables it (https://gpas.gno.land/?path=$BOARD); -net onyx reads the testnet copy."
COMMIT="$(awk -F'\t' -v e="$ENGINE" '$1 == e { print $2 }' "$ROOT/docs/engines.tsv")"
[[ -n "$COMMIT" ]] || die "engine $ENGINE is not in docs/engines.tsv; pull the latest main"

# Build that engine from its commit (cached per engine).
BIN="$CACHE/assayer-$ENGINE"
if [[ ! -x "$BIN" ]]; then
  say "Building engine $ENGINE from commit $COMMIT…"
  SRC="$CACHE/src-$COMMIT"
  mkdir -p "$SRC"
  git -C "$ROOT" archive "$COMMIT" cli | tar -x -C "$SRC" || die "commit $COMMIT not found: clone the repository with its history"
  (cd "$SRC/cli" && go build -o "$BIN" ./cmd/assayer)
fi

# Re-run; with a key, confirm on chain when the result is identical.
ARGS=(verify "$ID" -board "$BOARD" ${EXTRA[@]+"${EXTRA[@]}"})
if [[ -n "$KEY" ]]; then
  ARGS+=(-confirm -exec -key "$KEY")
fi
say "Re-running report $ID with engine $ENGINE (gno $GNO_VERSION)…"
exec "$BIN" "${ARGS[@]}"
