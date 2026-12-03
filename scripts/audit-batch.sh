#!/usr/bin/env bash
# Audits popular realms deployed on Onyx and saves the results as static JSON
# for the web app's "Realm health" page.
#
#   scripts/audit-batch.sh
#
# For each realm in scripts/batch/realms.tsv:
#   1. fetch the deployed bytes from Onyx (assayer fetch; prints the sha256);
#   2. audit them, measuring gas offline when the realm has a bench config in
#      scripts/batch/ (gno test, deterministic), static rules only otherwise;
#   3. keep docs/health/<realm>/report.{json,md}.
# Then it writes cli/internal/server/web/health.json, which the app reads.
# A realm without a bench config is listed with the reason, never with
# made-up gas. Needs gno 1.8 on PATH for the gas runs (scripts/reproduce.sh
# installs it into ~/.cache/assayer/bin).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/bin/assayer"
LIST="$ROOT/scripts/batch/realms.tsv"
CACHE="${ASSAYER_CACHE:-$HOME/.cache/assayer}/batch"
OUT="$ROOT/docs/health"
REMOTE="${ASSAYER_REMOTE:-https://rpc.onyx.testnets.gno.land:443}"

if ! command -v gno >/dev/null && [[ -x "$HOME/.cache/assayer/bin/gno" ]]; then
  export PATH="$HOME/.cache/assayer/bin:$PATH"
  export GNOROOT="${GNOROOT:-$HOME/.cache/assayer/gno-v1.8.0}"
fi
command -v gno >/dev/null || { echo "gno is not on PATH (the gas runs need gno 1.8)" >&2; exit 1; }

(cd "$ROOT" && make -s build)
mkdir -p "$CACHE" "$OUT"

while IFS=$'\t' read -r path bench why; do
  [[ -z "$path" || "$path" == \#* ]] && continue
  rel="${path#gno.land/r/}"
  slug="$(echo "$rel" | tr / _)"
  ws="$CACHE/$slug"
  if [[ ! -d "$ws/r/$rel" ]]; then
    out="$("$BIN" fetch "$path" "$ws" -remote "$REMOTE")"   # no `| head`: it would cut the fetch short
    echo "${out%%$'\n'*}"
  fi
  args=()
  [[ "$bench" != "-" && -n "$bench" ]] && args=(-config "$ROOT/scripts/batch/$bench")
  echo "== $path${args[*]:+ (gas: $bench)}"
  "$BIN" audit "$ws/r/$rel" ${args[@]+"${args[@]}"} -out "$OUT/$slug" -q
done <"$LIST"

python3 - "$LIST" "$OUT" "$ROOT/cli/internal/server/web/health.json" "$REMOTE" <<'PY'
import json, os, sys
lst, out, dst, remote = sys.argv[1:]
realms = []
for line in open(lst, encoding="utf-8"):
    if line.startswith("#") or not line.strip():
        continue
    path, bench, why = (line.rstrip("\n").split("\t") + ["", ""])[:3]
    slug = path[len("gno.land/r/"):].replace("/", "_")
    rp = os.path.join(out, slug, "report.json")
    raw = open(rp, encoding="utf-8").read()
    r = json.loads(raw)
    # The audit records the absolute workspace path; keep only the part from
    # "r/" on so no file names this machine's home directory. Only that one
    # string is replaced; every other byte stays as the tool wrote it.
    t = r.get("target", "")
    if os.path.isabs(t):
        rel = t[t.index("/r/") + 1:] if "/r/" in t else os.path.basename(t)
        raw = raw.replace(json.dumps(t), json.dumps(rel), 1)
        open(rp, "w", encoding="utf-8").write(raw)
        r["target"] = rel
    md = open(os.path.join(out, slug, "report.md"), encoding="utf-8").read()
    measured = bool(r.get("funcs"))
    failed = next((n for n in r.get("notes") or [] if n.startswith("gas measurement failed")), "")
    realms.append({
        "path": path,
        "bench": bench if bench != "-" else "",
        "measured": measured,
        "why": "" if measured else (failed or why),
        "report": r,
        "markdown": md,
    })
# Static-only reports carry no gno version; take the environment from a
# realm whose gas was measured.
env = next((x["report"]["env"] for x in realms if x["measured"]), realms[0]["report"].get("env", {}) if realms else {})
json.dump({"remote": remote, "tool": env.get("assayer", ""), "engine": env.get("engine", ""), "gno": env.get("gno", ""),
           "realms": realms}, open(dst, "w", encoding="utf-8"), indent=1)
open(dst, "a").write("\n")
print(f"wrote {dst}: {len(realms)} realms, {sum(x['measured'] for x in realms)} with measured gas")
PY
