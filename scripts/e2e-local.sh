#!/usr/bin/env bash
# One command to check Assayer end to end before a submission, on a private
# local chain (nothing is sent to Onyx or anywhere else):
#
#   scripts/e2e-local.sh
#
#  0. go vet, go test and gno test on every package (make test)
#  1. a gnodev chain with the board and the demo realms, and three new wallets
#     (publisher, verifier, outsider) funded with local GNOT
#  2. the publisher audits slowboard with gas and publishes it to the board
#  3. the verifier re-runs it from the deployed code and confirms it on chain
#  4. the board refuses: the publisher confirming its own report, a confirmation
#     whose result was altered, and a second confirmation from the same wallet
#  5. scripts/reproduce.sh re-runs and confirms it from the outsider's wallet
#  6. ScoreBy / ConfirmationCount report the score and the two re-runs
#  6b. the commit-reveal board (assayer3): a sealed submit, a blind attestation
#     from the verifier, and what it refuses while the window is open (the
#     reveal and open after the window are in the board's gno tests: gnodev
#     does not skip blocks)
#  7. the dApp in Chrome: re-runs shown, re-run button, audit and publish with
#     the local key, the wallet balance, the board.Submit Adena would sign
#  8. the hosted build (make web) served locally: it loads, audits, has the
#     examples' gas and its pages
#
# Needs git, Go, python3, node and Google Chrome (or $CHROME). gno, gnokey and
# gnodev v1.8.0 are built into ~/.cache/assayer the first time. Ports used:
# 36657 (chain), 38888 (gnoweb), 38080 (dApp), 38099 (hosted build).
# E2E_SKIP_UNIT=1 skips step 0; E2E_SKIP_UI=1 skips steps 7 and 8.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CACHE="${ASSAYER_CACHE:-$HOME/.cache/assayer}"
GNO_VERSION="v1.8.0"
RPC_PORT=36657 WEB_PORT=38888 APP_PORT=38080 SITE_PORT=38099
RPC="http://127.0.0.1:$RPC_PORT"
BOARD="gno.land/r/assayer/board"
RUN="$(mktemp -d "${TMPDIR:-/tmp}/assayer-e2e.XXXXXX")"
KEYS="$RUN/keys"
BIN="$ROOT/bin/assayer"
PIDS=()
PASSED=0 FAILED=0 FAILURES=()

cleanup() { for p in "${PIDS[@]:-}"; do [[ -n "$p" ]] && kill "$p" 2>/dev/null; done; }
trap cleanup EXIT

say()  { printf '\n\033[1m== %s\033[0m\n' "$*"; }
pass() { printf '  \033[32mPASS\033[0m %s\n' "$*"; PASSED=$((PASSED + 1)); }
fail() { printf '  \033[31mFAIL\033[0m %s\n' "$*"; FAILED=$((FAILED + 1)); FAILURES+=("$*"); }
# expect <name> <regex> <file>: pass when the file matches the regex
expect() { if grep -qE "$2" "$3"; then pass "$1"; else fail "$1 (see $3)"; fi; }
die()  { printf 'e2e: %s\n' "$*" >&2; exit 2; }
wait_http() { for _ in $(seq 1 80); do curl -s -o /dev/null "$1" && return 0; sleep 0.5; done; return 1; }

for t in git go python3 node curl; do command -v "$t" >/dev/null || die "$t is required"; done
cd "$ROOT"

# ---------------------------------------------------------------- toolchain
GNOSRC="$CACHE/gno-$GNO_VERSION"
mkdir -p "$CACHE/bin"
if [[ ! -x "$CACHE/bin/gno" || ! -x "$CACHE/bin/gnokey" || ! -x "$CACHE/bin/gnodev" ]]; then
  say "Installing gno $GNO_VERSION (gno, gnokey, gnodev) into $CACHE, once"
  [[ -d "$GNOSRC/.git" ]] || git clone -q --depth 1 --branch "$GNO_VERSION" https://github.com/gnolang/gno.git "$GNOSRC" || die "cannot clone gno"
  (cd "$GNOSRC" && GOBIN="$CACHE/bin" go install ./gnovm/cmd/gno ./gno.land/cmd/gnokey) || die "cannot build gno"
  (cd "$GNOSRC/contribs/gnodev" && GOBIN="$CACHE/bin" go install .) || die "cannot build gnodev"
fi
export GNOROOT="$GNOSRC" PATH="$CACHE/bin:$PATH"
make build >/dev/null || die "make build failed"
echo "run folder: $RUN"

# ---------------------------------------------------------------- 0. unit tests
if [[ -z "${E2E_SKIP_UNIT:-}" ]]; then
  say "0. Unit and golden tests (make test)"
  if make test >"$RUN/unit.log" 2>&1; then pass "make test"; else fail "make test (see $RUN/unit.log)"; fi
fi

# ---------------------------------------------------------------- 1. chain and wallets
say "1. Local chain and new wallets"
mkdir -p "$KEYS"
for n in publisher verifier outsider; do
  printf '\n\n' | gnokey add "$n" -home "$KEYS" -insecure-password-stdin >/dev/null 2>&1 || die "cannot create key $n"
done
# gnodev's public test1 key, used by the dApp's "Publish with test1" button.
TEST1="source bonus chronic canvas draft south burst lottery vacant surface solve popular case indicate oppose farm nothing bullet exhibit title speed wink action roast"
printf '%s\n\n\n' "$TEST1" | gnokey add test1 -recover -home "$KEYS" -insecure-password-stdin >/dev/null 2>&1
addr() { gnokey list -home "$KEYS" 2>/dev/null | awk -v n="$1" '$2 == n { for (i = 1; i <= NF; i++) if ($i == "addr:") print $(i + 1) }'; }
PUB="$(addr publisher)" VER="$(addr verifier)" OUT="$(addr outsider)"
[[ "$PUB" == g1* && "$VER" == g1* && "$OUT" == g1* ]] && pass "three new wallets: $PUB, $VER, $OUT" || die "could not read the wallet addresses"
lsof -nP -iTCP:$RPC_PORT -sTCP:LISTEN >/dev/null 2>&1 && die "port $RPC_PORT is busy"
gnodev local -node-rpc-listener "127.0.0.1:$RPC_PORT" -web-listener "127.0.0.1:$WEB_PORT" \
  -add-account "$PUB=1000000000ugnot" -add-account "$VER=1000000000ugnot" -add-account "$OUT=1000000000ugnot" \
  gno/p/assayer/pager/v0 gno/p/assayer/guard/v0 gno/r/assayer/board gno/r/assayer3/board demo/r/slowboard demo/r/fastboard demo/r/leakyvault \
  >"$RUN/gnodev.log" 2>&1 &
PIDS+=($!)
for _ in $(seq 1 120); do grep -q 'node is ready' "$RUN/gnodev.log" 2>/dev/null && break; sleep 0.5; done
if grep -q 'node is ready' "$RUN/gnodev.log" && wait_http "$RPC/status"; then
  pass "gnodev ready on $RPC with the board and the demos"
else
  die "gnodev did not start (see $RUN/gnodev.log)"
fi
gnokey query "bank/balances/$PUB" -remote "127.0.0.1:$RPC_PORT" 2>&1 | grep -q '1000000000ugnot' && pass "wallets funded" || fail "wallets funded"

k() { echo -home "$KEYS" -remote "$RPC"; }

# ---------------------------------------------------------------- 2. publish
say "2. Publisher audits slowboard with gas and publishes it"
"$BIN" audit demo/r/slowboard -config demo/bench/slowboard.json -out "$RUN/slowboard" >"$RUN/audit.log" 2>&1
SCORE="$(python3 -c "import json,sys; print(json.load(open(sys.argv[1]))['scores']['overall'])" "$RUN/slowboard/report.json" 2>/dev/null)"
[[ -n "$SCORE" ]] && pass "audit: slowboard scores $SCORE, gas measured" || fail "audit (see $RUN/audit.log)"
"$BIN" submit "$RUN/slowboard/report.json" -exec -key publisher $(k) >"$RUN/submit.log" 2>&1
expect "board.Submit from the publisher's wallet" '^submitted .*result 1 int' "$RUN/submit.log"

# ---------------------------------------------------------------- 3. independent re-run
say "3. Verifier re-runs it and confirms it on chain"
"$BIN" verify 1 -board "$BOARD" -confirm -exec -key verifier $(k) >"$RUN/verify.log" 2>&1
expect "re-run gives the identical result" '^REPRODUCED' "$RUN/verify.log"
expect "board.Confirm from another wallet" 'now has 1 attestation' "$RUN/verify.log"

# ---------------------------------------------------------------- 4. what the board refuses
say "4. The board refuses what it must"
"$BIN" verify 1 -board "$BOARD" -confirm -exec -key publisher $(k) >"$RUN/self.log" 2>&1
expect "refuses the publisher confirming its own report" 'submitter cannot confirm their own report' "$RUN/self.log"
"$BIN" verify 1 -board "$BOARD" $(k) -json >"$RUN/verify.json" 2>/dev/null
python3 - "$RUN/verify.json" "$KEYS" "$RPC_PORT" >"$RUN/tampered.log" 2>&1 <<'PY'
import json, subprocess, sys
res, keys, port = json.load(open(sys.argv[1])), sys.argv[2], sys.argv[3]
args = list(res["confirmArgs"])
args[1] = "100,100,100,100,100"  # claim a perfect score
cmd = ["gnokey", "maketx", "call", "-pkgpath", "gno.land/r/assayer/board", "-func", "Confirm"]
for a in args:
    cmd += ["-args", a]
cmd += ["-gas-fee", "1000000ugnot", "-gas-wanted", "30000000", "-broadcast", "-chainid", "dev",
        "-remote", "127.0.0.1:" + port, "-home", keys, "-insecure-password-stdin", "outsider"]
r = subprocess.run(cmd, input="\n", capture_output=True, text=True)
print(r.stdout + r.stderr)
PY
expect "refuses a confirmation with an altered result" 'result differs from report 1' "$RUN/tampered.log"

# ---------------------------------------------------------------- 5. reproduce.sh
say "5. scripts/reproduce.sh re-runs and confirms from a third wallet"
ASSAYER_BOARD="$BOARD" ASSAYER_REMOTE="$RPC" ASSAYER_GNOKEY_HOME="$KEYS" ASSAYER_CACHE="$CACHE" \
  scripts/reproduce.sh 1 outsider >"$RUN/reproduce.log" 2>&1
expect "reproduce.sh builds the named engine and reproduces" '^REPRODUCED' "$RUN/reproduce.log"
expect "second independent confirmation" 'now has 2 independent re-run' "$RUN/reproduce.log"
"$BIN" verify 1 -board "$BOARD" -confirm -exec -key verifier $(k) >"$RUN/twice.log" 2>&1
expect "refuses a second confirmation from the same wallet" 'already confirmed by this address' "$RUN/twice.log"

# ---------------------------------------------------------------- 6. what other realms read
say "6. What other realms read"
gnokey query vm/qeval -remote "127.0.0.1:$RPC_PORT" -data "$BOARD.ScoreBy(\"gno.land/r/demo/slowboard\", address(\"$PUB\"))" >"$RUN/scoreby.log" 2>&1
expect "ScoreBy returns the published score ($SCORE)" "\\($SCORE int\\)" "$RUN/scoreby.log"
gnokey query vm/qeval -remote "127.0.0.1:$RPC_PORT" -data "$BOARD.ConfirmationCount(1)" >"$RUN/count.log" 2>&1
expect "ConfirmationCount is 2" '\(2 int\)' "$RUN/count.log"

# ---------------------------------------------------------------- 6b. commit-reveal
say "6b. Commit-reveal board: sealed submit, blind attestation"
SEALED="gno.land/r/assayer3/board"
cp "$RUN/slowboard/report.json" "$RUN/sealed.json"
"$BIN" submit "$RUN/sealed.json" -board "$SEALED" -window 300 -exec -key publisher $(k) >"$RUN/sealed-submit.log" 2>&1
expect "sealed Submit stores a commitment, not the result" '^submitted .* sealed: report 1,' "$RUN/sealed-submit.log"
[[ -s "$RUN/sealed.json.salt" ]] && pass "the salt is kept next to the report" || fail "salt file $RUN/sealed.json.salt"
curl -s "$RPC" -H 'Content-Type: application/json' -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"abci_query\",\"params\":{\"path\":\"vm/qrender\",\"data\":\"$(printf '%s:api/report/1' "$SEALED" | base64 | tr -d '\n')\"}}" \
  | python3 -c 'import json,sys,base64; print(base64.b64decode(json.load(sys.stdin)["result"]["response"]["ResponseBase"]["Data"]).decode())' >"$RUN/sealed-api.json" 2>&1
expect "while sealed the API has no scores" '"state":"open".*"scores":\{"overall":0' "$RUN/sealed-api.json"
"$BIN" attest 1 -board "$SEALED" -exec -key verifier $(k) >"$RUN/attest.log" 2>&1
expect "verifier re-runs blind and attests sealed" 'attested report 1 sealed \(1 sealed' "$RUN/attest.log"
"$BIN" attest 1 -board "$SEALED" -exec -key verifier $(k) >"$RUN/attest2.log" 2>&1
expect "refuses a second attestation from the same wallet" 'already attested by this address' "$RUN/attest2.log"
"$BIN" attest 1 -board "$SEALED" -exec -key publisher $(k) >"$RUN/attest-self.log" 2>&1
expect "refuses the submitter attesting its own report" 'attest it from another wallet' "$RUN/attest-self.log"
"$BIN" reveal 1 "$RUN/sealed.json" -board "$SEALED" -exec -key publisher $(k) >"$RUN/reveal-early.log" 2>&1
expect "refuses a reveal while the window is open" 'too early' "$RUN/reveal-early.log"
"$BIN" open 1 -board "$SEALED" -exec -key verifier $(k) >"$RUN/open-early.log" 2>&1
expect "refuses opening before the reveal" 'not revealed yet' "$RUN/open-early.log"

# ---------------------------------------------------------------- 7-8. browser
if [[ -z "${E2E_SKIP_UI:-}" ]]; then
  PW="$CACHE/node"
  if [[ ! -d "$PW/node_modules/playwright-core" ]]; then
    say "Installing playwright-core into $PW, once"
    mkdir -p "$PW" && (cd "$PW" && npm init -y >/dev/null 2>&1 && npm i --silent playwright-core@1.48.2 >/dev/null 2>&1) || die "cannot install playwright-core"
  fi
  cp scripts/e2e/ui.mjs "$PW/ui.mjs"

  say "7. The dApp in Chrome, against the local chain"
  "$BIN" serve -addr "127.0.0.1:$APP_PORT" -local-rpc "$RPC" -dev-key test1 -home "$KEYS" >"$RUN/serve.log" 2>&1 &
  PIDS+=($!)
  wait_http "http://127.0.0.1:$APP_PORT/api/config" || die "the dApp did not start (see $RUN/serve.log)"
  (cd "$PW" && E2E_PUBLISHER="$PUB" node ui.mjs local "http://127.0.0.1:$APP_PORT") >"$RUN/ui-local.log" 2>&1
  while read -r status rest; do [[ "$status" == PASS ]] && pass "$rest"; [[ "$status" == FAIL ]] && fail "$rest"; done <"$RUN/ui-local.log"
  grep -qE '^(PASS|FAIL)' "$RUN/ui-local.log" || fail "browser checks did not run (see $RUN/ui-local.log)"

  say "8. The hosted build (WebAssembly), served locally"
  make web >"$RUN/web.log" 2>&1 || fail "make web (see $RUN/web.log)"
  (cd site && python3 -m http.server "$SITE_PORT" --bind 127.0.0.1 >"$RUN/site.log" 2>&1) &
  PIDS+=($!)
  wait_http "http://127.0.0.1:$SITE_PORT/" || die "could not serve site/"
  (cd "$PW" && node ui.mjs web "http://127.0.0.1:$SITE_PORT") >"$RUN/ui-web.log" 2>&1
  while read -r status rest; do [[ "$status" == PASS ]] && pass "$rest"; [[ "$status" == FAIL ]] && fail "$rest"; done <"$RUN/ui-web.log"
  grep -qE '^(PASS|FAIL)' "$RUN/ui-web.log" || fail "hosted-build checks did not run (see $RUN/ui-web.log)"
fi

# ---------------------------------------------------------------- summary
say "Summary: $PASSED passed, $FAILED failed (logs in $RUN)"
if (( FAILED > 0 )); then
  for f in "${FAILURES[@]}"; do printf '  - %s\n' "$f"; done
  exit 1
fi
echo "Everything checks out."
