# Case study: the whisper key directory

**Realm.** `gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper`, the on-chain part of [arobi-whisper](https://github.com/PossumXI/arobi-whisper) (MIT, see [LICENSE-arobi-whisper](LICENSE-arobi-whisper)), deployed on Onyx by another team. Not written with Assayer in mind.

**One issue.** The realm keeps its identity directory in a package-level `[]string` (`identityOrder`), and the home page (`Render("")`) walks all of it, reading every `Identity`. Assayer flags it statically (AS-T01 at `whisper.gno:84`, AS-G01 at `render.gno:61`, both reported on board report #4). The measurement says how much it matters.

## Workload

[bench.json](bench.json), used unchanged for both versions:

- state size n = number of users; sizes 10, 50, 100, 200, 400;
- each setup iteration is a new user (`"callers": "distinct"`) who calls `RegisterIdentity` then `SendMessage` to themselves, so the global message list grows with n and no inbox does;
- measured calls: `SendMessage` by the first user, `RegisterIdentity` by a user the setup never saw, and `Render("")`;
- gno 1.8.0, `gno test` filetests, Assayer commit `4728d93` (engine `1ebef02f21a1`).

## Before and after

| | Before: as deployed | After: [fix.patch](fix.patch) |
|---|---|---|
| Source | [original/](original/), sha256 `e736c192…`, the deployed code | [fixed/](fixed/), sha256 `25d76681…`, not deployed |
| Commit | `66339c0` | `4e42269` |
| Board report | [#4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4) | [#5](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5), version 2 of the same package |
| Score | 59 (state 31, cost 28) | 77 (state 46, cost 85) |
| `Render("")` at n = 400 | 151.32M gas, O(n log n) | **4.18M gas, O(log n)** |
| `RegisterIdentity` at n = 400 | 1.73M gas, O(n), +4,491 B | 2.08M gas, O(log n), +6,551 B |
| `SendMessage` at n = 400 | 4.94M gas, O(n) | 4.94M gas, O(n) (not changed) |

The change: the directory becomes an `avl.Tree` from a zero-padded registration number to the address, and the home page shows 20 identities per page with links to `:dir/<page>`. Nothing else moves.

**The trade-off.** A registration now writes a few avl nodes instead of appending to a slice. Below roughly 800 identities that costs more gas (2.08M against 1.73M at 400) and every registration stores about 2 KB more (about 0.2 GNOT of deposit at 100 ugnot per byte). Above that the slice version keeps growing and the tree does not. The page itself is 36× cheaper at 400 identities and stays flat.

**Left alone on purpose.** `SendMessage` stays O(n): every message appends to the package-level `messages` slice and to the evidence accumulator's `leaves` slice in `gno.land/p/…/assurance`. Fixing that touches an imported package, which needs a new package path, so it is a separate change. Assayer saw `messages` statically; `leaves` lives in the imported package and only the measurement shows its cost.

## Reproduce

Report #4 (the deployed code) in one command: it builds the engine the report names and installs gno 1.8 if needed. Add your gnokey key name to confirm it on chain from your wallet:

```bash
scripts/reproduce.sh 4
```

Or by hand, both versions:

```bash
git checkout 4728d93 && make build && git checkout main   
# before: the deployed code (re-fetch it yourself with assayer fetch, the hash must be e736c192…)
./bin/assayer audit casestudy/whisper/original/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper \
  -gas offline -config casestudy/whisper/bench.json
# after
./bin/assayer audit casestudy/whisper/fixed/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper \
  -gas offline -config casestudy/whisper/bench.json
# or straight from the board (commit 4728d93 predates the board's final path, hence -board)
BOARD=gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
./bin/assayer verify 4 -board $BOARD
./bin/assayer verify 5 -board $BOARD -dir casestudy/whisper/fixed/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper
```

Each command takes about 15 seconds. The numbers come out identical to the gas unit on any machine with gno 1.8.0.

## How far the forecast holds

The report extrapolates the fitted curves to the 3B query limit: `Render("")` at about 5,471 identities. [forecast-check.txt](forecast-check.txt) measures the original beyond the fitted sizes with the same workload (`assayer gas -config bench.json -check 800,1600,3200`):

| n | Forecast | Measured | Error |
|---:|---:|---:|---:|
| 800 | 334M | 508M | −34% |
| 1,600 | 747M | 1.82B | −59% |
| 3,200 | 1.64B | **6.84B** | −76% |

The fit was too optimistic. The local growth was still steepening at 400 (log-log slope 0.92, 1.26, 1.44, 1.60 between consecutive sizes), and the rule that prefers the simpler model within 0.01 R² picked O(n log n). In reality the page passes the 3B limit between **2,000 and 2,200** identities, not at 5,471. [forecast-check-break.txt](forecast-check-break.txt) measures it (`-check 2000,2200,2400,2800`):

| n | Forecast | Measured |
|---:|---:|---:|
| 2,000 | 964M | 2.77B (under the limit) |
| 2,200 | 1.07B | **3.32B (over the 3B limit)** |
| 2,400 | 1.19B | 3.93B |
| 2,800 | 1.41B | 5.28B |
 The fixed version has no such point: at 400 identities its page costs 4.18M and grows by the logarithm.

What this means for reading any Assayer forecast: it is a lower bound on the risk, valid for the workload it names, and `-check` at the sizes you expect is the way to confirm it.

## Status

- **The authors' own fix points the same way.** On 2026-11-24, before this measurement, the arobi-whisper repo moved `identityOrder`, `messages` and `escrows` from slices to `avl.Tree`s and limited the home page to the latest 20 identities (commit [`0b017fc`](https://github.com/PossumXI/arobi-whisper/commit/0b017fc), *"storage: trees and counters, so a send's gas stops growing with history"*). Their fix goes further than [fix.patch](fix.patch), which left `SendMessage` alone. This case study's patch was written from the deployed code, without knowing about that commit; the two reach the same design independently.
- **The deployed realm still runs the measured code** (sha256 `e736c192…`): at this path, the home page stops rendering between 2,000 and 2,200 identities. A note for the authors, with the numbers and an offer to measure their new version, is in [ISSUE.md](ISSUE.md). It has not been sent yet.
- **Measuring the authors' version** with the same workload needs their newer `gno.land/p/arobi/assurance` (it adds `LedgerAccumulator`), which is not published in the repository or on chain.
- **Re-run independently** (board `Confirm`): not yet. Anyone can do it with `scripts/reproduce.sh 4 <gnokey-key>`.
