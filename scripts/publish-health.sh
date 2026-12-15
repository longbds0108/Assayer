#!/usr/bin/env bash
# Print the commands that publish the Realm health reports to the board on
# mainnet (or Onyx), for the realms whose deployed bytes are the ones that
# were audited. Nothing is sent: run the printed commands yourself.
#
#   scripts/publish-health.sh [mainnet|onyx] [gnokey-key]
#
# For each realm in scripts/batch/realms.tsv it fetches the deployed code
# from the chosen network and compares its sha256 with the report's:
#   same bytes   -> `assayer submit docs/health/<realm>/report.json`
#   other bytes  -> audit the deployed bytes first (static rules), then submit
#                   that report; the docs/health report is about other code
#   not deployed -> skipped
# The board must be callable first (on mainnet: enabled by its review).
set -uo pipefail

NET="${1:-mainnet}"
KEY="${2:-<key>}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/bin/assayer"
case "$NET" in
mainnet) RPC=https://rpc.gno.land:443 ;;
onyx) RPC=https://rpc.onyx.testnets.gno.land:443 ;;
*) echo "network: mainnet or onyx" >&2; exit 2 ;;
esac
(cd "$ROOT" && make -s build) || exit 1
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

same=0 other=0 absent=0
echo "# Realm health reports for the $NET board. Each submit simulates first, then broadcasts."
while IFS=$'\t' read -r path _ _; do
  [[ -z "$path" || "$path" == \#* ]] && continue
  slug="$(echo "${path#gno.land/r/}" | tr / _)"
  want="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["sourceHash"])' "$ROOT/docs/health/$slug/report.json")"
  line="$("$BIN" fetch "$path" "$work/$slug" -remote "$RPC" 2>/dev/null | head -1)"
  got="$(printf '%s' "$line" | grep -oE 'sha256 [0-9a-f]{64}' | cut -c8-)"
  if [[ -z "$got" ]]; then
    echo "# $path: not deployed on $NET (skipped)"
    absent=$((absent + 1))
  elif [[ "$got" == "$want" ]]; then
    echo "# $path: same bytes as audited (${got:0:12})"
    echo "bin/assayer submit docs/health/$slug/report.json -net $NET -gas-wanted 120000000 -gas-fee 150000ugnot -key $KEY -exec"
    same=$((same + 1))
  else
    echo "# $path: $NET has other bytes (${got:0:12}, audited ${want:0:12}); audit what is deployed, then submit that"
    echo "bin/assayer audit $path -net $NET -out /tmp/assayer-health/$slug"
    echo "bin/assayer submit /tmp/assayer-health/$slug/report.json -net $NET -gas-wanted 120000000 -gas-fee 150000ugnot -key $KEY -exec"
    other=$((other + 1))
  fi
done <"$ROOT/scripts/batch/realms.tsv"
echo "# $same with the same bytes, $other with other bytes, $absent not deployed on $NET"
