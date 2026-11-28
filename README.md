# Assayer

**Test your realm before you deploy it: logic bugs, state bloat and gas cost.**

An assayer tests ore: is it genuine, and what is it worth. Assayer does the same for Gno.land realms (`.gno`) before they hit the chain:

1. **Logic bugs**: 21 deterministic rules (unguarded fund movement, unrestricted mint, balance underflow, unverified deposits, weak randomness, missing access control, …), each with the exact `file:line`, the code line and an explain card.
2. **State layout**: package-level slices and maps are persisted whole on every write, while an `avl.Tree` only persists the nodes that changed ([Gno docs](https://github.com/gnolang/gno/blob/master/docs/resources/gno-data-structures.md)). Assayer flags state that grows the expensive way.
3. **Execution cost**: measures gas and storage per function as the state grows, either **offline** (generated filetests run by `gno test`, no node) or **on a node** (`gnokey -simulate only`). It fits the complexity (O(1) … O(n²)) and predicts when a call stops fitting in the gas limit, and it uses those numbers to **confirm static findings or flag them as possible false positives**.
4. **AI-assisted review**: Claude (or any Groq/OpenAI-compatible model) explains findings, flags likely false positives and proposes fixes grounded in the measured numbers. It **never** changes the score or the list of findings.

Reports go to an on-chain board with per-version history, so anyone can see on gnoweb whether a realm got safer or cheaper between deploys.

Built for the Gnome Tavern Hackathon (Gno.land × DoraHacks, Nov–Dec 2026).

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

- **Home** (`#/`): the landing page, in the visual language of the [IDagent](https://github.com/longbds0108/IDagent) landing (ink and paper sections, Inter Tight, the ASCII field of three discs for security, state and cost, text scramble, a header that follows the section under it). Its counters are read live from the testnet board.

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
| Testnet | `https://rpc.latest.testnets.gno.land:443` | `onyx-1` | yours, `-testnet-board gno.land/r/<g1addr>/board` | [faucet.gno.land](https://faucet.gno.land) |
| Mainnet | `https://rpc.gno.land:443` | `gnoland-1` | audit-only unless `-mainnet-board` | no faucet |

**Adena on gnodev.** Adena has no `dev` network built in. When you sign on *Local gnodev* the app asks Adena to switch to `dev` and, if needed, to add it (`AddNetwork` with RPC `http://127.0.0.1:26657`); you can also add it by hand in Adena under *Settings → Change Network → Add Custom Network*. A board submission costs about 3 GNOT: the gas fee (at least 1 ugnot per 1000 gas) plus the storage deposit (100 ugnot per byte; one slowboard report locks about 1.7 GNOT). The wallet dialog shows your balance and how to top it up.

**Live on Onyx (`onyx-1`).** `gno.land/p/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/pager/v0`, `gno.land/p/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/guard/v0` and the board [`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/board`](https://latest.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/board) (JSON at `:api/stats`). `assayer serve` uses this board for *Testnet* by default.

**Live demo on Onyx.** The three demo realms are deployed next to the board and their audits are published on it:

| Realm | Board report |
|---|---|
| [`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/leakyvault`](https://latest.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/leakyvault) | [report 1](https://latest.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/board:report/1): 49, one critical |
| [`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/slowboard`](https://latest.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/slowboard) | [report 2](https://latest.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/board:report/2): 64, TopAuthor O(n²) |
| [`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/fastboard`](https://latest.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/fastboard) | [report 3](https://latest.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/board:report/3): 100 |

In the dApp, pick *Testnet*: the Board shows them with "matches the deployed code", *Deployed realm* suggests them, and *Compare* report 2 against report 3 shows total gas −99%.

The first board, `gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/board`, is the earlier version with plain tables; realms can't be upgraded, so the redesigned board lives at a new path.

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
| `assayer gas -config bench.json [-mode offline\|chain]` | Gas only |
| `assayer explain [RULE]` | Explain card: risk, attacker's view, what to check, fix (`explain` alone lists all rules) |
| `assayer review report.json` | AI review → `review.md` / `review.json` (explain cards when no API key) |
| `assayer diff old.json new.json [-max 10]` | Regression check: gas +max %, worse complexity, new critical/high finding, lower score → exit 1 |
| `assayer submit report.json [-exec] [-key k]` | Post to the board (prints the `gnokey` command unless `-exec`) |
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

Placeholders: `{i}` item index, `{n}` size, `{mid}` n/2, `{last}` n−1. Argument types are read from the function signatures, so `"{mid}"` becomes an `int` and `"bench {n}"` a string. Optional: `ugnotPerGas` (default 0.001, i.e. Onyx's 1ugnot/1000gas), `storagePrice` (default 100 ugnot/byte), `gasWanted`.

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

[`gno/r/assayer/board`](gno/r/assayer/board) stores every submission, versioned per package path. `Submit(cur, pkgPath, sourceHash, tool, scores, funcs, findings)`, with `sourceHash` = sha256 of the non-test `.gno` files sorted by name (`name\ncontent\n`). gnoweb routes: `/r/<ns>/board` (latest), `:pkg/<pkgpath>` (history with ▲/▼ gas between versions), `:report/<id>`, `:badge/<pkgpath>`.

```bash
scripts/deploy-onyx.sh <your-namespace-or-g1address> <gnokey-key>   # simulates, then asks before each broadcast
export ASSAYER_BOARD=gno.land/r/<ns>/board
assayer submit report.json -exec -key <key>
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
assayer diff old/report.json new/report.json   # total gas −99%, 9 findings fixed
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

The dApp's design follows the principles of [taste-skill](https://github.com/Leonxlnx/taste-skill) for a developer tool: its "Stone and blueprint" and "Night and sky blue" palettes, Geist type, sharp corners, the product's own UI as the hero, plain verb-and-object buttons, and its hover, press and entrance timings (no code from it is used).

Techniques inspired by other Gnome Tavern entries: deterministic rule IDs, severity scoring, line-cited findings, explain cards, an importable rules package and agent mode ([RealmCheck](https://github.com/dunoil/realmcheck)); versioned on-chain reviews, category scores, "deterministic checks score, the LLM writes the verdict" and scheduled scans ([GnoSage](https://github.com/cezo484/gnosage)). No code was copied.

## License

MIT
