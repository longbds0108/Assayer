#!/usr/bin/env bash
# Runs one engine on evaluation samples and writes its findings, the same way
# every <sample>-engine-<hash>.txt here was made.
#
#   docs/evaluation/run.sh <assayer-binary> <sample>...
#   docs/evaluation/run.sh bin/assayer A B C D
#
# Each realm listed in realms.tsv is fetched once into ~/.cache/assayer/eval
# (the deployed bytes, with assayer fetch) and must still hash to the recorded
# prefix. Output: docs/evaluation/<sample>-engine-<engine hash>.txt, one
# "== <path>" header per realm and one line per security, state or cost
# finding of `assayer lint -json`.
set -euo pipefail

BIN="${1:?usage: run.sh <assayer-binary> <sample>...}"; shift
[[ $# -gt 0 ]] || { echo "name at least one sample" >&2; exit 2; }
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"
CACHE="${ASSAYER_CACHE:-$HOME/.cache/assayer}/eval"
FETCH="$ROOT/bin/assayer"
mkdir -p "$CACHE"

# The engine hash the binary reports.
TMP="$(mktemp -d "${TMPDIR:-/tmp}/assayer-eval.XXXXXX")"
"$BIN" audit "$ROOT/demo/r/fastboard" -gas none -out "$TMP" >/dev/null 2>&1
ENGINE="$(python3 -c "import json,re,sys; print(re.search(r'engine:([0-9a-f]+)', json.load(open(sys.argv[1]))['tool']).group(1))" "$TMP/report.json")"
echo "engine $ENGINE"

for SAMPLE in "$@"; do
  OUT="$HERE/$SAMPLE-engine-$ENGINE.txt"
  : >"$OUT"
  while IFS=$'\t' read -r s path prefix; do
    [[ "$s" == "$SAMPLE" ]] || continue
    rel="${path#gno.land/r/}"
    ws="$CACHE/$(echo "$rel" | tr / _)"
    if [[ ! -d "$ws/r/$rel" ]]; then
      out="$("$FETCH" fetch "$path" "$ws")"   # no `| head`: it would cut the fetch short
      line="${out%%$'\n'*}"
      case "$line" in *"sha256 $prefix"*) ;; *) echo "hash changed for $path: $line" >&2; exit 1 ;; esac
    fi
    echo "== $rel" >>"$OUT"
    "$BIN" lint "$ws/r/$rel" -json | python3 -c '
import json, sys
d = json.load(sys.stdin)
for f in (d if isinstance(d, list) else d.get("findings", [])):
    if f["rule"][3] in "STG":
        print(" ", f["rule"], f.get("severity"), f["file"] + ":" + str(f["line"]), f["message"][:150])' >>"$OUT"
  done < <(grep -v '^#' "$HERE/realms.tsv")
  echo "$SAMPLE: $(grep -c 'AS-' "$OUT") findings -> $(basename "$OUT")"
done
