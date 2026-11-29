# Rules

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
- Bounded patterns are not reported (engine 0.3): fixed-size arrays and literal lists that are never written, slices trimmed to a constant length after each append, loops in `init`, loops that stop after a constant number of rounds, strings rebuilt fresh in each iteration, length checks made in a helper or by an imported validator, values looked up from state rather than taken from the caller, and payouts to addresses stored in state. [bounds_test.go](../cli/internal/rules/bounds_test.go) pins each one next to an unbounded twin that is still reported.

How often the rules are right on realms they were not written for, with every verdict: [EVALUATION.md](EVALUATION.md).

`demo/r/slowboard` and `demo/r/leakyvault` tag every intended bug with `// AS-xxx`. The golden test (`cli/internal/rules`) reads those comments as the answer key and requires the analyzer to find **exactly** those rules on those lines, and nothing at all in `fastboard`, `board`, `pager` and `guard`.

