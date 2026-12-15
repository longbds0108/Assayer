#!/usr/bin/env bash
# Audit the hackathon's realms and draft an issue for each one.
#
#   scripts/audit-hackathon.sh                  # every realm in docs/hackathon/realms.txt
#   scripts/audit-hackathon.sh gno.land/r/x/y   # just these
#
# docs/hackathon/realms.txt has one realm per line:
#
#   <pkgpath> [mainnet|onyx] [bench config, relative to the repo]
#
# The network defaults to mainnet. For each realm the script:
#   1. fetches the deployed bytes (assayer fetch; prints their sha256);
#   2. audits them, with gas measured offline when a bench config is given,
#      static rules only otherwise;
#   3. writes docs/hackathon/<slug>/report.{json,md} and issue.md, a draft
#      issue for the realm's authors (nothing is posted anywhere).
# Then it writes docs/hackathon/SUMMARY.md, one row per realm.
# A realm that cannot be fetched is listed in the summary with the error.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/bin/assayer"
LIST="$ROOT/docs/hackathon/realms.txt"
OUT="$ROOT/docs/hackathon"
CACHE="${ASSAYER_CACHE:-$HOME/.cache/assayer}/hackathon"

if ! command -v gno >/dev/null && [[ -x "$HOME/.cache/assayer/bin/gno" ]]; then
  export PATH="$HOME/.cache/assayer/bin:$PATH"
  export GNOROOT="${GNOROOT:-$HOME/.cache/assayer/gno-v1.8.0}"
fi
(cd "$ROOT" && make -s build) || exit 1
mkdir -p "$CACHE" "$OUT"

rpc() { case "$1" in onyx | testnet) echo "https://rpc.onyx.testnets.gno.land:443" ;; *) echo "https://rpc.gno.land:443" ;; esac; }

# entries: "pkgpath net bench" lines, from the arguments or the list.
entries=()
if (($#)); then
  for p in "$@"; do entries+=("$p mainnet -"); done
else
  [[ -f "$LIST" ]] || { echo "no $LIST: add one realm per line (see the header of this script)" >&2; exit 2; }
  while read -r path net bench _; do
    [[ -z "${path:-}" || "$path" == \#* ]] && continue
    entries+=("$path ${net:-mainnet} ${bench:--}")
  done <"$LIST"
fi
((${#entries[@]})) || { echo "$LIST lists no realm yet" >&2; exit 2; }

: >"$CACHE/errors.tsv"; rm -f "$CACHE/done.tsv.new"
for e in "${entries[@]}"; do
  read -r path net bench <<<"$e"
  [[ "$path" == gno.land/r/* ]] || { printf '%s\t%s\t%s\n' "$path" "$net" "not a realm path (gno.land/r/…)" >>"$CACHE/errors.tsv"; continue; }
  rel="${path#gno.land/r/}"
  slug="$(echo "$rel" | tr / _)"
  ws="$CACHE/$net/$slug"
  echo "== $path ($net)"
  if [[ ! -d "$ws/r/$rel" ]]; then
    if ! out="$("$BIN" fetch "$path" "$ws" -remote "$(rpc "$net")" 2>&1)"; then
      printf '%s\t%s\t%s\n' "$path" "$net" "fetch failed: ${out%%$'\n'*}" >>"$CACHE/errors.tsv"
      rm -rf "$ws"
      continue
    fi
    echo "${out%%$'\n'*}"
  fi
  args=()
  [[ "$bench" != "-" ]] && args=(-config "$ROOT/$bench")
  if ! "$BIN" audit "$ws/r/$rel" ${args[@]+"${args[@]}"} -out "$OUT/$slug" -q; then
    printf '%s\t%s\t%s\n' "$path" "$net" "audit failed" >>"$CACHE/errors.tsv"
    continue
  fi
  # The fix line of each rule found, for the issue draft.
  python3 -c 'import json,sys; print("\n".join(sorted({f["rule"] for f in json.load(open(sys.argv[1]))["findings"]})))' "$OUT/$slug/report.json" |
    while read -r rule; do
      [[ -n "$rule" ]] && printf '%s\t%s\n' "$rule" "$("$BIN" explain "$rule" | sed -n 's/^\*\*Fix\.\*\* //p')"
    done >"$CACHE/$slug.fixes"
  printf '%s\t%s\t%s\t%s\n' "$path" "$net" "$bench" "$slug" >>"$CACHE/done.tsv.new"
done
mv -f "$CACHE/done.tsv.new" "$CACHE/done.tsv" 2>/dev/null || : >"$CACHE/done.tsv"

python3 - "$OUT" "$CACHE" <<'PY'
import json, os, sys
out, cache = sys.argv[1:]
SEV = ["critical", "high", "medium", "low", "info"]
rows, errors = [], [l.rstrip("\n").split("\t") for l in open(os.path.join(cache, "errors.tsv")) if l.strip()]

for line in open(os.path.join(cache, "done.tsv")):
    path, net, bench, slug = line.rstrip("\n").split("\t")
    d = os.path.join(out, slug)
    rp = os.path.join(d, "report.json")
    raw = open(rp, encoding="utf-8").read()
    r = json.loads(raw)
    # Keep only the part of the audited path from "r/" on, so no file names
    # this machine's home directory (the one string replaced in the report).
    t = r.get("target", "")
    if os.path.isabs(t):
        rel = t[t.index("/r/") + 1:] if "/r/" in t else os.path.basename(t)
        raw = raw.replace(json.dumps(t), json.dumps(rel), 1)
        open(rp, "w", encoding="utf-8").write(raw)
        r["target"] = rel
        mdp = os.path.join(d, "report.md")
        md = open(mdp, encoding="utf-8").read().replace(t, rel)
        open(mdp, "w", encoding="utf-8").write(md)
    fixes = dict(l.rstrip("\n").split("\t", 1) for l in open(os.path.join(cache, slug + ".fixes")) if "\t" in l)
    s, fs, conf = r["scores"], r["findings"], r.get("confidence") or {}
    counts = {k: sum(1 for f in fs if f["severity"] == k) for k in SEV}
    funcs = [f for f in r.get("funcs") or [] if not f.get("err")]
    rank = {"O(1)": 1, "O(log n)": 2, "O(n)": 3, "O(n log n)": 4, "O(n^2)": 5}
    worst = max(funcs, key=lambda f: (rank.get(f.get("class"), 0), f.get("gasAtMaxN", 0)), default=None)
    rows.append((path, net, r, counts, worst))

    # Draft issue. Findings at medium or above, most severe first; the rest counted.
    serious = [f for f in fs if SEV.index(f["severity"]) <= 2]
    serious.sort(key=lambda f: SEV.index(f["severity"]))
    top = next((k for k in SEV if counts[k]), None)
    title = f"Assayer pre-deploy audit of {path.split('/')[-1]}: " + (
        ", ".join(f"{counts[k]} {k}" for k in SEV[:3] if counts[k]) or "no findings at medium or above")
    gw = "https://gno.land" if net == "mainnet" else "https://onyx.testnets.gno.land"
    b = [f"# {title}", "",
         f"Assayer (a pre-deploy analyzer for Gno realms) audited [`{path}`]({gw}/{path[len('gno.land/'):]}) as deployed on "
         f"{'mainnet (gnoland-1)' if net == 'mainnet' else 'Onyx (onyx-1)'}: source sha256 `{r['sourceHash'][:16]}…`, tool `{r['tool']}`.", "",
         f"Scores: overall {s['overall']}, security {s['security']}, state {s['state']}, cost {s['cost']}, quality {s['quality']} (out of 100).", ""]
    if serious:
        b += ["| Severity | Rule | Where | What | Rule confidence |", "|---|---|---|---|---|"]
        for f in serious:
            c = conf.get(f["rule"], {}).get("level", "")
            b.append(f"| {f['severity']} | {f['rule']} | `{f['file']}:{f['line']}` | {f['message'].replace('|', '/')} | {c} |")
        b.append("")
        b.append("Suggested fixes, one per rule:")
        b.append("")
        for rule in sorted({f["rule"] for f in serious}):
            if fixes.get(rule):
                b.append(f"- **{rule}**: {fixes[rule]}")
        b.append("")
    rest = len(fs) - len(serious)
    if rest:
        b += [f"{rest} more finding(s) at low or info severity are in the full report.", ""]
    if funcs:
        b += ["Gas measured offline with `gno test` as the state grows:", "", "| Function | Grows as | Gas at n |", "|---|---|---:|"]
        for f in funcs:
            b.append(f"| `{f['name']}` | {f.get('class', '?')} | {f.get('gasAtMaxN', 0):,} at {f.get('maxN', 0)} |")
        b.append("")
    else:
        b += ["Gas was not measured for this realm (no workload was written for it), so the cost score comes from the static rules only.", ""]
    b += ["Static rules read the code and can be wrong: each finding names its rule, and *rule confidence* is that rule's precision on a held-out sample of other teams' realms (`fact` means it checks a fact, such as a missing README). "
          "Please treat this as a list of places to look, not as a verdict.", "",
          "Reproduce it with the same bytes and engine:", "", "```",
          f"assayer audit {path}{' -net mainnet' if net == 'mainnet' else ''}", "```", "",
          "Assayer: https://github.com/longbds0108/Assayer", ""]
    open(os.path.join(d, "issue.md"), "w", encoding="utf-8").write("\n".join(b))

# Summary table.
t = ["# Hackathon realms audited by Assayer", "",
     "Written by `scripts/audit-hackathon.sh` from `docs/hackathon/realms.txt`. Each realm links to its full report and a draft issue; nothing was posted.", "",
     "| Realm | Network | Overall | Security | State | Cost | Quality | Findings | Slowest call | Source sha256 |",
     "|---|---|---:|---:|---:|---:|---:|---|---|---|"]
for path, net, r, counts, worst in rows:
    slug = path[len("gno.land/r/"):].replace("/", "_")
    s = r["scores"]
    found = ", ".join(f"{counts[k]} {k}" for k in SEV if counts[k]) or "none"
    slow = f"`{worst['name']}` {worst.get('class', '?')}" if worst else "not measured"
    t.append(f"| [`{path.split('/', 2)[2]}`]({slug}/report.md) ([issue]({slug}/issue.md)) | {net} | {s['overall']} | {s['security']} | {s['state']} | {s['cost']} | {s['quality']} | {found} | {slow} | `{r['sourceHash'][:12]}` |")
if errors:
    t += ["", "Not audited:", ""] + [f"- `{e[0]}` ({e[1]}): {e[2]}" for e in errors]
t.append("")
open(os.path.join(out, "SUMMARY.md"), "w", encoding="utf-8").write("\n".join(t))
print(f"{len(rows)} audited, {len(errors)} not: {os.path.join(out, 'SUMMARY.md')}")
PY
