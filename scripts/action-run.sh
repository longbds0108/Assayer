#!/usr/bin/env bash
# The body of the Assayer GitHub Action (action.yml), kept here so it can be
# run and tested outside GitHub:
#
#   ASSAYER=bin/assayer INPUT_PATH=demo/r/leakyvault INPUT_FAIL_ON=critical scripts/action-run.sh
#
# Inputs (environment): INPUT_PATH (realm dir or gno.land/r/… path),
# INPUT_CONFIG (bench config, optional: gas is measured only with one),
# INPUT_FAIL_ON (critical|high|medium|low|none, default high).
# Writes the report to $OUT (default $RUNNER_TEMP/assayer), appends it to
# $GITHUB_STEP_SUMMARY and sets the outputs overall and report-dir in
# $GITHUB_OUTPUT when those files are given. Exits 1 when a finding is at
# least as severe as INPUT_FAIL_ON.
set -uo pipefail

ASSAYER="${ASSAYER:-assayer}"
path="${INPUT_PATH:?INPUT_PATH: the realm to audit}"
config="${INPUT_CONFIG:-}"
fail_on="${INPUT_FAIL_ON:-high}"
out="${OUT:-${RUNNER_TEMP:-/tmp}/assayer}"
case "$fail_on" in critical | high | medium | low | none) ;; *) echo "fail-on must be critical, high, medium, low or none" >&2; exit 2 ;; esac

args=()
[[ -n "$config" ]] && args=(-config "$config")
"$ASSAYER" audit "$path" ${args[@]+"${args[@]}"} -out "$out" || { echo "assayer audit failed" >&2; exit 2; }

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  cat "$out/report.md" >>"$GITHUB_STEP_SUMMARY"
fi
python3 - "$out/report.json" "$fail_on" "${GITHUB_OUTPUT:-}" "$out" <<'PY'
import json, sys
report, fail_on, gh_out, out = sys.argv[1:]
r = json.load(open(report))
rank = {"info": 0, "low": 1, "medium": 2, "high": 3, "critical": 4}
fs = r.get("findings") or []
over = [f for f in fs if fail_on != "none" and rank[f["severity"]] >= rank[fail_on]]
if gh_out:
    with open(gh_out, "a") as f:
        f.write(f"overall={r['scores']['overall']}\nreport-dir={out}\nfindings={len(fs)}\n")
print(f"assayer: overall {r['scores']['overall']}, {len(fs)} finding(s); fail-on {fail_on}: {len(over)} at or above")
for f in over:
    print(f"::error file={f['file']},line={f['line']}::{f['rule']} ({f['severity']}) {f['message']}")
sys.exit(1 if over else 0)
PY
