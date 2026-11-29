# Assayer

**Test your realm before you deploy it: logic bugs, state bloat and gas cost.**

An assayer tests ore: is it genuine, and what is it worth. Assayer does the same for Gno.land realms (`.gno`) before they hit the chain:

1. **Logic bugs**: 21 deterministic rules (unguarded fund movement, unrestricted mint, balance underflow, unverified deposits, weak randomness, missing access control, …), each with the exact `file:line`, the code line and an explain card.
2. **State layout**: package-level slices and maps are persisted whole on every write, while an `avl.Tree` only persists the nodes that changed ([Gno docs](https://github.com/gnolang/gno/blob/master/docs/resources/gno-data-structures.md)). Assayer flags state that grows the expensive way.
3. **Execution cost**: measures gas and storage per function as the state grows, either **offline** (generated filetests run by `gno test`, no node) or **on a node** (`gnokey -simulate only`). It fits the complexity (O(1) … O(n²)) and predicts when a call stops fitting in the gas limit, and it uses those numbers to **confirm static findings or flag them as possible false positives**.
4. **AI-assisted review**: Claude (or any Groq/OpenAI-compatible model) explains findings, flags likely false positives and proposes fixes grounded in the measured numbers. It **never** changes the score or the list of findings.

Reports go to an on-chain board with per-version history, so anyone can see on gnoweb whether a realm got safer or cheaper between deploys.

Built for the Gnome Tavern Hackathon (Gno.land × DoraHacks, Nov–Dec 2026). An independent project, not made or endorsed by the Gno.land team.

**See it running, nothing to install:** the [board on Onyx](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board) lists every published audit; [report #4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4) is a realm by another team, [report #5](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5) the same package after the fix. To run the dApp yourself: [Install](#install), then `make chain` and `make serve` ([The dApp](#the-dapp)).

| Audit report | Gas as the state grows | A board report on Onyx |
|---|---|---|
| ![Report page: score, findings, verdict](docs/img/report.png) | ![Gas tab: fitted curves and the size where a call stops fitting](docs/img/gas.png) | ![Board report 4 read from the chain: source matches, who published it, re-runs](docs/img/board-report.png) |

```
$ assayer audit demo/r/slowboard -config demo/bench/slowboard.json
gno.land/r/demo/slowboard  🟡 64/100 · 2 high, 6 medium, 2 low
  security 🟢 92 · state 🟡 61 · cost 🔴 11 · quality 🟢 89

  🟠 AS-T01  high     board.gno:19   Package-level slice `posts` is re-saved whole on every write; written by AddPost (board.gno:25), Delete (board.gno:45).
      │ posts []Post      // AS-T01: whole slice is re-saved on every append
      └ confirmed: measured AddPost O(n)
  🟠 AS-G04  high     board.gno:56   TopAuthor nests a loop over `posts` inside a loop over `posts`: O(n²).
      └ confirmed: measured TopAuthor O(n^2)
  …
Measured cost
  function       kind   complexity  gas @ n        per item     forecast
  AddPost        tx     O(n)        759.4k @ 400   1.8k         breaks at ~1,644,157 items
  Like           tx     O(1)        17.3k @ 400    0            no limit risk
  TopAuthor      query  O(n^2)      296.7M @ 400   1.48M        breaks at ~1,273 items ⚠
  Render:        query  O(n)        117.48M @ 400  294.7k       breaks at ~10,184 items
```

## Evidence: one realm by another builder, before and after

[`arobi-whisper`](https://github.com/PossumXI/arobi-whisper) (MIT) is an encrypted-messaging realm deployed on Onyx by another team. Its home page lists every registered identity. Assayer measured it with a workload of n users who each register and send one message, then measured a one-change fix with **the same workload and the same command**:

| | Report on the board | Commit | Home page (`Render ""`) at 400 identities | RegisterIdentity |
|---|---|---|---|---|
| As deployed (`e736c192…`) | [#4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4) · 59/100 · source matches the deployed code | [`66339c0`](https://github.com/longbds0108/Assayer/commit/66339c0) | 151.32M gas, O(n log n) | 1.73M, O(n) |
| With the fix ([`fix.patch`](casestudy/whisper/fix.patch)) | [#5](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5) · 77/100 · version 2 of the same package | [`4e42269`](https://github.com/longbds0108/Assayer/commit/4e42269) | 4.18M gas, O(log n) (−97%) | 2.08M, O(log n) |

Re-run either report yourself; it prints identical numbers or says what differs:

```bash
git checkout 4728d93 && make build && git checkout main   # the engine the reports name
BOARD=gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
./bin/assayer verify 4 -board $BOARD                     # fetches the deployed whisper, checks its hash, re-runs
./bin/assayer verify 5 -board $BOARD -dir casestudy/whisper/fixed/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper
```

The fix has a cost too: a registration writes avl nodes instead of appending to a slice, so it is dearer below about 800 identities and stores about 2 KB more. The [case study](casestudy/whisper/README.md) has the workload, every number, the trade-off and the forecast check. The finding has not yet been confirmed by the whisper authors.

**What a score on the board is.** A claim by the wallet that published it. The board checks the format, records the wallet, the source hash, the tool and engine version, the gno version and the gas workload, and fingerprints the result; it does not re-run the audit. Any other wallet can re-run a report with `assayer verify <id> -confirm`, and the board counts it as reproduced only when the re-run hashes to the same bytes. Realms that want to act on a score call `ScoreBy(pkg, submitter)`, which also returns the number of independent re-runs; there is no "latest score of anyone" to gate on.

**How far the forecasts hold.** A forecast fits the measured sizes and extrapolates. `assayer gas -check` measures beyond them with the same workload:

- slowboard TopAuthor, fitted on 10–400 posts: forecast to pass the 3B limit at ~1,273 posts. Measured: 2.67B at 1,200 and **3.13B at 1,300**, forecast error ≤ 0.2%.
- whisper home page, fitted on 10–400 identities: forecast ~5,471. Measured: 1.82B at 1,600 and **6.84B at 3,200**, so the fit underestimated by up to 76%: measured, the page passes the limit between **2,000 and 2,200** identities (see the case study). Treat a forecast as a lower bound on risk and check it at the sizes you care about.

**Accuracy on code Assayer was not written for.** On five other builders' realms, 14 of 32 security, state and cost findings were right (state and cost rules: 14 of 18); three rules produced only false positives. Every verdict and reason: [docs/EVALUATION.md](docs/EVALUATION.md).

## Install

Needs Go 1.22+. Offline gas measurement and `gno lint` also need the `gno` binary from gno **v1.8.0** (the version Onyx runs); chain mode and `submit -exec` need `gnokey`.

```bash
# gno toolchain (once)
git clone --depth 1 --branch v1.8.0 https://github.com/gnolang/gno.git ~/gno
(cd ~/gno && go install ./gnovm/cmd/gno ./gno.land/cmd/gnokey)
export GNOROOT=~/gno

# assayer
cd cli && go build -o ../bin/assayer ./cmd/assayer   # or: make build
```

## The dApp

```bash
make chain ADENA=g1your-adena-address   # gnodev with the board + demos; premines 100,000 GNOT to your Adena account
make serve                               # ./bin/assayer serve -dev-key test1 → http://127.0.0.1:8080
```

`assayer serve` is the web app: one binary, the UI is embedded.

- **Home** (`#/`): the landing page (Inter Tight, the ASCII field of three discs for security, state and cost, cards that stack as you scroll). Its counters are read live from the testnet board.

- **Audit**: pick a demo, drag in `.gno` files or a whole package folder, or paste a deployed path. Turn on offline gas measurement and edit the bench config (or let *Suggest from code* write one from the function signatures).
- **Report**: a hallmark score, category bars, forecasts ("TopAuthor can no longer be queried after about 1,273 items"), findings pinned to their lines with explain cards, gas charts with the fitted curve, annotated source, the score breakdown and the AI review.
- **Sign onto the board**: the report becomes a `board.Submit` MsgCall signed by your **Adena** wallet (`DoContract`). On local gnodev you can also submit with the public `test1` key the server holds (`-dev-key`; refused for any other network), or copy the `gnokey` command.
- **Board**: reads the on-chain board straight from the RPC: latest reports, each report (with "✓ matches deployed source" when the deployed code hashes to the reported source), and per-package version history with a score trend and ▲/▼ gas between versions.
- **Compare**: any two assays (this session's or board reports by id): score deltas, gas per function, complexity changes, fixed/new findings, regression verdict.
- **Rules**: all 21 rules with their cards, searchable.

### Networks

The server reads every chain ID from its RPC `/status` at startup (testnet IDs change with each testnet):

| In the app | RPC | Chain ID (today) | Board | Funds |
|---|---|---|---|---|
| Local gnodev | `127.0.0.1:26657` (`-local-rpc`) | `dev` | `gno.land/r/assayer/board` (`-local-board`) | `make chain ADENA=g1…`, or the wallet dialog's *Send 10,000 local GNOT* (needs `-dev-key`) |
| Testnet | `https://rpc.onyx.testnets.gno.land:443` | `onyx-1` | the Assayer board (`…/assayer2/board`), or yours with `-testnet-board` | [faucet.gno.land](https://faucet.gno.land) |
| Mainnet | `https://rpc.gno.land:443` | `gnoland-1` | audit-only unless `-mainnet-board` | no faucet |

**Adena on gnodev.** Adena has no `dev` network built in. When you sign on *Local gnodev* the app asks Adena to switch to `dev` and, if needed, to add it (`AddNetwork` with RPC `http://127.0.0.1:26657`); you can also add it by hand in Adena under *Settings → Change Network → Add Custom Network*. A board submission costs about 3 GNOT: the gas fee (at least 1 ugnot per 1000 gas) plus the storage deposit (100 ugnot per byte; one slowboard report locks about 1.7 GNOT). The wallet dialog shows your balance and how to top it up.

**Live on Onyx (`onyx-1`).** `gno.land/p/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/pager/v0`, `gno.land/p/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/guard/v0` and the board [`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board) (JSON at `:api/stats`). `assayer serve`, `submit` and `verify` use this board for *Testnet* by default.

| Report | Realm | Result |
|---|---|---|
| [#1](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/1) | [`leakyvault`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/leakyvault) (demo) | 49, one critical |
| [#2](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/2) | [`slowboard`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/slowboard) (demo) | 64, TopAuthor O(n²) |
| [#3](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/3) | [`fastboard`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/fastboard) (demo, slowboard fixed, same workload) | 100 |
| [#4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4) | [`whisper`](https://onyx.testnets.gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper) by another team, as deployed | 59 |
| [#5](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5) | the same package with the case-study fix | 77 |

All five were published with commit `4728d93` (engine `1ebef02f21a1`, gno 1.8.0) and re-run with `assayer verify` from the deployed code. In the dApp, pick *Testnet*: each board report says whether its source matches the deployed code, which wallet published it, how many other wallets reproduced it, and has a *Re-run on this machine* button.

Older boards stay on chain because realms cannot be changed: `…/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/board` and `…/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/board` (before re-runs and workloads existed), and `…/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/v2/board`, which Onyx deploys and renders but cannot call (a `v2` element in the middle of a realm path breaks calls on the current node; keep version suffixes at the end or out of the path).

**Testnet deploy (your own board).** Every account owns `gno.land/r/<its g1 address>/…` with nothing to register (a name like `gno.land/r/<name>/…` must be registered on chain first). Fund the key at the faucet, then:

```bash
scripts/deploy-onyx.sh <your-g1-address> <gnokey-key>   # reads the chain id, simulates, asks before each broadcast
./bin/assayer serve -testnet-board gno.land/r/<your-g1-address>/board
```

The server listens on localhost by default: audits run uploaded code in the GnoVM on your machine.

Assayer's MCP server pairs well with [gnomcp](https://mcp.gno.dev) (the gno.land MCP server): gnomcp reads and deploys realms, Assayer audits them before you do.

## Commands

| Command | What it does |
|---|---|
| `assayer audit <dir \| gno.land/r/...> [-config bench.json] [-gas offline\|chain\|none] [-out dir]` | Everything: static rules, `gno lint`, gas (when a config is given), cross-check, scores → `report.md` + `report.json` |
| `assayer lint <dir \| path> [-fail-on high] [-json]` | Static rules only (fast, no gno needed); `-fail-on` for CI |
| `assayer gas -config bench.json [-mode offline\|chain] [-check 800,1200]` | Gas only; `-check` measures beyond the fitted sizes and prints the forecast error |
| `assayer explain [RULE]` | Explain card: risk, attacker's view, what to check, fix (`explain` alone lists all rules) |
| `assayer review report.json` | AI review → `review.md` / `review.json` (explain cards when no API key) |
| `assayer diff old.json new.json [-max 10]` | Regression check: gas +max %, worse complexity, new critical/high finding, lower score → exit 1 |
| `assayer submit report.json [-exec] [-key k] [-board path]` | Post to the board with the workload and engine version (prints the `gnokey` command unless `-exec`). Default board: the Assayer board on Onyx, or `gno.land/r/assayer/board` when `-remote` is a local node |
| `assayer verify <id> [-dir src] [-confirm [-exec -key k]]` | Re-run a published report: fetch the deployed code, check its hash, repeat the audit with the published workload, compare byte for byte; `-confirm` records the re-run on chain |
| `assayer fetch gno.land/r/... <dir>` | Save a deployed package and its on-chain imports byte for byte, as a workspace you can measure offline |
| `assayer watch [-max 10] [-submit]` | Audit packages newly deployed on Onyx (tx-indexer), optionally submit |
| `assayer mcp` | MCP server over stdio for coding agents |
| `assayer serve [-addr 127.0.0.1:8080] [-dev-key test1] [-testnet-board …] [-mainnet-board …]` | The web dApp (see above) |

A target that starts with `gno.land/` is fetched from the chain (`vm/qfile`, default Onyx `https://rpc.onyx.testnets.gno.land:443`, override with `-remote`), so you can audit deployed realms too:

```bash
assayer audit gno.land/r/gnoland/blog
```

## Rules

Each rule has a fixed id; `assayer explain AS-S03` prints its card.

| Security | | State | | Cost | | Quality | |
|---|---|---|---|---|---|---|---|
| AS-S01 | SendCoins with no caller check (critical) | AS-T01 | slice/map state written by a tx | AS-G01 | unbounded iteration over state | AS-Q01 | no tests |
| AS-S02 | Mint/IssueCoin with no caller check (critical) | AS-T02 | unbounded string stored | AS-G02 | Render walks all state | AS-Q02 | exported func without doc |
| AS-S03 | balance subtracted without a check | AS-T03 | slice delete by shifting | AS-G03 | `s +=` in a loop | AS-Q03 | no README |
| AS-S04 | deposit credited from an argument | AS-T04 | unbounded slice argument | AS-G04 | nested loops over state, O(n²) | AS-Q04 | `gno lint` error |
| AS-S05 | block height / time as randomness | | | | | | |
| AS-S06 | privileged-looking setter, no caller check | | | | | | |
| AS-S07 | hard-coded admin, never rotatable | | | | | | |
| AS-S08 | unchecked type assertion on state | | | | | | |
| AS-S09 | address argument without `IsValid()` | | | | | | |

How the rules decide (all deterministic, from the AST):

- A **crossing function** is one whose first parameter is `realm`. Entry-point rules (S01, S02, S04, S09, T02, T04) apply to exported crossing functions; a helper's behavior is attributed to the exported function that reaches it.
- A **caller check** is a call to `Previous()`, `OriginCaller`, `AssertOriginCall`, `AssertOwnedBy`/`OwnedBy`, anything `ownable`, a helper named like `only*`/`assert*Admin`/`require*Owner`, or a local function that does one of these (followed transitively).
- S01/S02 are critical when `SendCoins`/`Mint` sits in the entry function itself and high when it is reached through helpers (recipients usually come from state then).
- S03 only fires when the subtracted amount derives from a parameter, so internal bookkeeping (`total -= stored.Weight`) is not flagged.
- A loop with an early `break`/`return` is reported one severity lower, with a note.

`demo/r/slowboard` and `demo/r/leakyvault` tag every intended bug with `// AS-xxx`. The golden test (`cli/internal/rules`) reads those comments as the answer key and requires the analyzer to find **exactly** those rules on those lines, and nothing at all in `fastboard`, `board`, `pager` and `guard`.

## Measuring gas

A bench config says how to grow the state and what to measure ([demo/bench/slowboard.json](demo/bench/slowboard.json)):

```json
{
  "pkgpath": "gno.land/r/demo/slowboard",
  "dir": "../r/slowboard",
  "sizes": [10, 50, 100, 200, 400],
  "projectTo": 10000,
  "maxTxGas": 3000000000,
  "setup": { "func": "AddPost", "args": ["seed post number {i}"], "batchSize": 50 },
  "calls": [
    { "func": "AddPost", "args": ["bench {n}"] },
    { "func": "Like", "args": ["{mid}"] },
    { "func": "TopAuthor", "args": [], "query": true },
    { "render": "" }
  ]
}
```

Placeholders: `{i}` item index, `{n}` size, `{mid}` n/2, `{last}` n−1, `{caller}` the address making the call. Argument types are read from the function signatures, so `"{mid}"` becomes an `int` and `"bench {n}"` a string. Optional: `ugnotPerGas` (default 0.001, i.e. Onyx's 1ugnot/1000gas), `storagePrice` (default 100 ugnot/byte), `gasWanted`.

**Realms with one entry per address.** `"setup": {"callers": "distinct", "steps": [...]}` makes each iteration a new user (an address derived from the iteration number) that runs every step; `"before"` runs calls once first; a call's `"caller"` is `"first"` (the user of iteration 0) or `"fresh"` (a user the setup never saw). [casestudy/whisper/bench.json](casestudy/whisper/bench.json) registers and sends a message per user. Chain mode signs with one key, so it refuses these workloads.

**What the numbers depend on.** `gno test` gas is deterministic: the same gno version, engine and workload give the same gas to the unit, and `assayer verify` compares with zero tolerance. It also depends on the package path (stored strings include it): slowboard's AddPost costs 759.4k at `gno.land/r/demo/slowboard` and 803.1k at its deployed path. A report records all of it: `env` (Assayer version, engine hash, gno version, commit) and `workload` (the bench config without machine-specific fields); the dApp's *Reproduce* tab shows them with the raw gas per state size.

**Offline** (`-gas offline`, default): for every size n, Assayer writes one filetest that only builds the state (`setup_n`) and one per call (`setup_n` + one call), runs `gno test -v` in a temp workspace (local imports are copied along), parses `--- PASS: … (gas: N, storage: pkg:+Nb)` and takes the difference. Gno finalizes realm state on every crossing return, so the cost of re-saving a slice is included. 25 filetests take about 4 s.

**Chain** (`-gas chain`): grows the state for real with batched `maketx run` scripts (use gnodev or a throwaway chain), then measures each call at each size with `-simulate only`, which costs nothing. Gas price and storage price are read from the node (`auth/gasprice`, `vm:p:storage_price`). Chain numbers include transaction overhead and store gas, so they are higher than offline ones; offline is for complexity and relative cost, chain is for exact fees.

```bash
gnodev local demo/r/slowboard &                      # in another terminal
assayer gas -config demo/bench/slowboard.json -mode chain -key test1
```

**Analysis**: for f ∈ {log n, n, n log n, n²}, fit `gas = a + b·f(n)` by least squares and keep the best R². A simpler model within 0.01 R² wins, and if `b·f(nmax) < 5%·a` the call is O(1). From the fit: gas per extra item, gas at `projectTo`, and the **smallest n whose call exceeds `maxTxGas`** (Onyx: 3B gas per block and per query). Then:

- a static AS-T01/T03/G01/G02/G04 finding whose function measured O(n) or worse is marked **confirmed**;
- one whose functions all measured flat is marked **possible false positive**.

## Scoring

Deterministic. Each category starts at 100: critical −25, high −15, medium −8, low −3. Measured cost adds: transactions O(n) −15, O(n log n) −20, O(n²) −35; getters/Render O(n) −8, O(n log n) −14, O(n²) −20; forecast to exceed the gas limit before `projectTo` −20; storage per call growing with n −15 (State). Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality, capped at 49 🔴 if any finding is critical. `report.md` lists every deduction.

## AI review

```bash
export ANTHROPIC_API_KEY=…   # Claude (default model claude-opus-5-5, structured JSON output)
# or
export GROQ_API_KEY=…        # free tier, OpenAI-compatible (default llama-3.3-70b-versatile)
assayer review report.json
```

`ASSAYER_MODEL` overrides the model; `ASSAYER_OPENAI_BASE_URL` points the OpenAI-compatible path elsewhere. The AI gets the numbered source, the findings and the measured gas, and returns a summary, a false-positive opinion and a short diff per finding, and optimizations citing the numbers. Its answer is matched back to the existing findings by index (extra ones dropped, missing ones filled from the explain card) and the output is labeled **AI-generated**. Without a key, `review` prints the explain cards.

## Agent mode (MCP)

```bash
claude mcp add assayer -- /path/to/bin/assayer mcp
```

Tools: `audit_dir`, `audit_realm`, `estimate_gas`, `explain_rule`. A coding agent can then audit a realm before deploying it and look up the fix for any finding.

## On-chain board

[`gno/r/assayer/board`](gno/r/assayer/board) stores every submission, versioned per package path. `Submit(cur, pkgPath, sourceHash, tool, scores, funcs, findings, workload)`, with `sourceHash` = sha256 of the non-test `.gno` files sorted by name (`name\ncontent\n`), `tool` like `assayer/0.2.0 engine:1ebef02f21a1 gno:1.8.0`, and `workload` the bench config JSON. The board fingerprints the result (sha256 of scores, funcs and findings as sent). `Confirm(cur, id, scores, funcs, findings)` records an independent re-run from a wallet other than the submitter, only when the re-run hashes to the same fingerprint. `ScoreBy(pkgPath, submitter)` returns that submitter's latest score and its number of confirmations. gnoweb routes: `/r/<ns>/board` (latest), `:pkg/<pkgpath>` (history with ▲/▼ gas between versions), `:report/<id>`, `:badge/<pkgpath>`.

```bash
scripts/deploy-onyx.sh <your-namespace-or-g1address> <gnokey-key>   # simulates, then asks before each broadcast
export ASSAYER_BOARD=gno.land/r/<ns>/board
assayer submit report.json -exec -key <key>
assayer verify 1 -confirm -exec -key <another-key>   # from another wallet: re-run and confirm
```

The board also serves JSON for dApps through `vm/qrender`: `api/stats`, `api/reports?page=1&size=20`, `api/report/<id>`, `api/pkg/<pkgpath>`.

## CI

- [`.github/workflows/assayer.yml`](.github/workflows/assayer.yml): template for pull requests. Audits the realm on the head and base commits, writes the report and the diff to the job summary and fails on a regression. Set `REALM_DIR` and `BENCH`.
- [`.github/workflows/watch.yml`](.github/workflows/watch.yml): every 6 hours, audits realms newly deployed on Onyx; with secrets `ASSAYER_MNEMONIC` and `ASSAYER_BOARD` it also submits them.

## Demo (2–3 minutes)

```bash
assayer audit demo/r/leakyvault            # 🔴 49: anyone can drain the vault, balances go negative, each with its line
assayer explain AS-S01
assayer audit demo/r/slowboard -config demo/bench/slowboard.json -out old
                                            # AddPost O(n), TopAuthor O(n²) breaks at ~1,273 posts; static + measured agree
assayer review old/report.json              # AI: move to avl.Tree + pager
assayer audit demo/r/fastboard -config demo/bench/slowboard.json -out new
assayer diff old/report.json new/report.json   # total gas −99%, 10 findings fixed
assayer submit new/report.json -exec -key <key>
```

Note: `diff` honestly reports that fastboard's `Like` costs more than slowboard's at n=400 (141k vs 17k gas). The bench never grows slowboard's `likes` map, while fastboard reads the post from a 400-entry tree. That is what the numbers say, and it shows `diff` catching a real per-function regression.

## Layout

| Path | What |
|---|---|
| `gno/p/assayer/pager/v0` | bounded pagination over `avl.Tree`, the fix for AS-G01/G02 |
| `gno/p/assayer/guard/v0` | `OnlyOwner`, `SafeSub`, `RequireMaxLen`, `RequireValidAddr`, … |
| `gno/r/assayer/board` | on-chain report board |
| `demo/r/leakyvault` | deliberately buggy vault (security rules) |
| `demo/r/slowboard` | deliberately expensive guestbook (state and cost rules) |
| `demo/r/fastboard` | slowboard fixed, same API |
| `cli/` | the `assayer` CLI, Go standard library only: `source`, `rules`, `gas`, `score`, `report`, `audit`, `ai`, `chain`, `mcp`, `server` |
| `cli/internal/server/web` | the dApp UI (vanilla JS, embedded into the binary) |

Tests: `make test` runs the Go tests (golden rule test, fit, real offline bench when `gno` is installed, MCP, scoring, diff) and `gno test` on every Gno package.

## Acknowledgements

The dApp's look reuses the author's own earlier front ends: the landing and page layout of [IDagent](https://github.com/longbds0108/IDagent) and the animated panel borders and stacking cards of [Defi](https://github.com/longbds0108/Defi).

Techniques inspired by other Gnome Tavern entries: deterministic rule IDs, severity scoring, line-cited findings, explain cards, an importable rules package and agent mode ([RealmCheck](https://github.com/dunoil/realmcheck)); versioned on-chain reviews, category scores, "deterministic checks score, the LLM writes the verdict" and scheduled scans ([GnoSage](https://github.com/cezo484/gnosage)). No code was copied.

## License

MIT
