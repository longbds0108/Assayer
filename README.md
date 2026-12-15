# Assayer

[![gno.land mainnet: live on gnoland-1](docs/img/mainnet.svg)](https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board)

**Find out before you deploy a Gno realm whether its calls will still fit in a block when the realm is full.** Assayer runs the realm with `gno test` at growing state sizes, fits how each call's gas grows (O(1) to O(n²)), and says at what size a call passes the 3B gas limit, after which it cannot be called and the realm cannot be patched. It also runs 21 static bug rules, whose findings are advisory, and publishes the result on chain, on Gno.land mainnet, where anyone can re-run it.

**Open it:** [longbds0108.github.io/Assayer](https://longbds0108.github.io/Assayer/) runs in your browser, nothing to install. **Demo video:** [youtu.be/L3O1bZrCGHg](https://youtu.be/L3O1bZrCGHg). **On chain:** the [Assayer board on mainnet](https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board) (gnoland-1), and the same board [on Onyx](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board).

![A 53-second tour: slowboard's TopAuthor measures O(n²) and stops fitting in a block at about 1,273 posts; fastboard, the fix, stays O(1) or O(log n); Realm health checks 11 deployed realms against mainnet](docs/img/tour.gif)

## 2-minute tour

1. **A call that breaks** (30 seconds). [Open slowboard in the app](https://longbds0108.github.io/Assayer/#/try/slowboard): it runs the example and opens the **Measured gas** tab. `TopAuthor` measures O(n²), 296.7M gas at 400 posts, and stops fitting in a block at about 1,273 posts.
2. **The same on chain, on another team's realm** (30 seconds). Board reports [#4](https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4) and [#5](https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5) on mainnet (the same ids [on Onyx](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4)): the messaging realm `arobi-whisper` as deployed (home page 151.32M gas at 400 identities, O(n log n)) and with a one-change fix (4.18M gas, O(log n)), measured with the same workload. `scripts/reproduce.sh 4 -net onyx` re-runs #4 and prints `REPRODUCED`.
3. **The whole case** (1 minute). The [arobi-whisper case study](casestudy/whisper/README.md): measured past the fitted sizes, the deployed home page passes the 3B limit between 2,000 and 2,200 identities. It has the fix, its trade-off and every command.

| Gas as the state grows | Audit report | A board report on Onyx |
|---|---|---|
| ![Gas tab: fitted curves and the size where a call stops fitting](docs/img/gas.png) | ![Report page: score, findings, verdict](docs/img/report.png) | ![Board report 4 read from the chain: source matches, who published it, re-runs](docs/img/board-report.png) |

Built for the Gnome Tavern Hackathon (Gno.land × DoraHacks, Nov–Dec 2026). An independent project, not made or endorsed by the Gno.land team.

## Gas measured as the state grows

A realm that works with 10 users can break with 2,000. In Gno, a package-level slice or map is re-saved *whole* on every write, and a `Render` that walks every entry gets dearer with each new user. Once a call passes the 3B gas limit it cannot be called at all, and the realm cannot be patched. Code review and static rules can point at the risky line, but they cannot tell you **how much it costs or when it breaks**. Assayer measures it.

For each size n, Assayer generates filetests that build the state (call `AddPost` n times, or register n distinct users) and then make one call. It runs them with gno's own `gno test`, which reports the gas and storage used. From those numbers it fits the growth class, the gas per extra item, the storage per call, and the **first size at which the call passes the block limit**:

```
$ assayer audit demo/r/slowboard -config demo/bench/slowboard.json
  function   kind   complexity  gas @ n        per item   forecast
  AddPost    tx     O(n)        759.4k @ 400   1.8k       breaks at ~1,644,157 items
  Like       tx     O(1)        17.3k @ 400    0          no limit risk
  TopAuthor  query  O(n^2)      296.7M @ 400   1.48M      breaks at ~1,273 items ⚠
  Render:    query  O(n)        117.48M @ 400  294.7k     breaks at ~10,184 items
```

- **The measurement checks the static findings.** A "slice re-saved on every write" finding is marked *confirmed* when its function measures O(n) or worse, and *possible false positive* when it measures flat.
- **Fixes are compared with the same workload.** `assayer diff` shows the gas per function before and after, and fails CI on a regression.
- **Forecasts are tested.** `assayer gas -check 1200,1300` measures beyond the fitted sizes: the slowboard forecast held to 0.2%.
- **The numbers are deterministic,** so anyone can reproduce them to the gas unit. This is what the on-chain board relies on.

**On another team's realm.** [`arobi-whisper`](https://github.com/PossumXI/arobi-whisper)'s home page costs **151M gas at 400 users**, and measured further, it breaks the 3B limit between **2,000 and 2,200 users**. A one-change fix costs **4.18M gas, O(log n)**, with the same workload; the trade-off is a dearer registration, 1.73M → 2.08M. Details are in [Evidence](#evidence).

## Also in every audit

1. **Bug rules.** 21 deterministic rules, from unguarded payouts and unrestricted mints to balance underflow and weak randomness. Each finding comes with its `file:line` and an explain card that gives the risk, the attacker's view and the fix.
2. **State layout.** Collections that grow the expensive way, with the `avl.Tree` and pagination fixes ([`pager`](gno/p/assayer/pager/v0), [`guard`](gno/p/assayer/guard/v0)).
3. **A score out of 100,** made only of fixed deductions for findings and measured growth. An optional AI review (Claude or any OpenAI-compatible model) explains the findings; it never changes the score.
4. **An on-chain record anyone can re-run.** A report stores the source hash, the engine version and the gas workload. Another wallet re-runs it with `scripts/reproduce.sh <id> <key>` and attests it; the board counts the attestation only when the result is byte-identical. On `assayer2` an attestation does not prove an independent re-run: once a report is submitted its result is public, so a wallet could send the same result without computing it.

## Try it

- **In the browser:** [open the app](https://longbds0108.github.io/Assayer/), pick *slowboard* and press *Run audit*. Open the **Gas** tab: `TopAuthor` measures O(n²) and is forecast to stop fitting at about 1,273 posts. Then audit any deployed realm by its path, or drop in your own `.gno` files. The browser runs the rules on any code; the examples carry the gas `gno test` measured when the site was built. [Realm health](https://longbds0108.github.io/Assayer/#/health) shows the same audit on 11 popular realms deployed on Onyx, with gas measured for 3 of them.
- **On your machine** (adds gas measurement of your own code, re-runs and a local chain):

```bash
git clone https://github.com/longbds0108/Assayer && cd Assayer
make build                                  # Go 1.22+; gas also needs gno v1.8.0, see docs/USAGE.md
./bin/assayer audit demo/r/slowboard -config demo/bench/slowboard.json
./bin/assayer audit gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper   # any deployed realm
make chain ADENA=g1…  &&  make serve        # the dApp on http://127.0.0.1:8080 with a local gnodev
```

## Evidence

**A realm by another team, before and after.** [`arobi-whisper`](https://github.com/PossumXI/arobi-whisper) (MIT) is an encrypted-messaging realm on Onyx. Its home page walks every registered identity. Assayer measured it with n users who each register and send a message. It then measured a one-change fix with the same workload and the same command:

| | Board report | Commit | Home page at 400 identities | RegisterIdentity |
|---|---|---|---|---|
| As deployed | [#4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4), source matches the deployed code | [`66339c0`](https://github.com/longbds0108/Assayer/commit/66339c0) | 151.32M gas, O(n log n) | 1.73M, O(n) |
| With the fix | [#5](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5), version 2 of the same package | [`4e42269`](https://github.com/longbds0108/Assayer/commit/4e42269) | 4.18M gas, O(log n) | 2.08M, O(log n) |

Measured beyond the fitted sizes, the original page passes the 3B query limit between 2,000 and 2,200 identities. The [case study](casestudy/whisper/README.md) has every number, the trade-off, the commands to re-run them, and where the forecast was too optimistic. **The authors reached the same diagnosis on their own.** On 2026-11-24, four days before Assayer measured the deployed realm, their repo moved the identity directory, messages and escrows from slices to `avl.Tree`s, with the home page limited to the latest 20 (commit [`0b017fc`](https://github.com/PossumXI/arobi-whisper/commit/0b017fc), *"storage: trees and counters, so a send's gas stops growing with history"*). The realm deployed on Onyx, which is what Assayer measured, still runs the earlier code. That fix depends on a version of their `assurance` package that is not published, so Assayer has not measured it yet.

**Accuracy on code Assayer was not written for.** 35 realms by other builders were checked, in five samples, and each finding was read against the code. On the newest held-out sample (14 realms, chosen and read only after the engine was frozen), the current engine (0.5) is right on 56 of 70 findings (80%). On the same realms engines 0.4 and 0.3 were right on 71% and 68%, and all three found the same 56 true findings. On the previous held-out sample engine 0.4 scored 37%: precision depends on the code, so compare engines on the same sample. Rule findings are therefore advisory; measured gas is the authoritative output. Every verdict, the method and the known gaps: [docs/EVALUATION.md](docs/EVALUATION.md).

**Forecasts are checked against measurements.** `assayer gas -check` measures beyond the fitted sizes with the same workload.
- slowboard `TopAuthor`: the forecast was off by 0.2% or less.
- whisper home page: the forecast was too low by up to 76%, because the curve was still steepening.

Treat a forecast as a lower bound on the risk ([docs/GAS.md](docs/GAS.md)).

**What a score on the board means.** A score is a claim by the wallet that published it. The board records that wallet, the source hash, the engine and the workload; it does not re-run anything itself. Another wallet runs `assayer verify <id> -confirm`. The board counts that wallet's attestation only when the result hashes to the same bytes; what an attestation does and does not show is in [docs/BOARD.md](docs/BOARD.md).

## Live on mainnet and on Onyx

The same packages, at the same paths and byte for byte, run on Gno.land mainnet (`gnoland-1`) and on the
Onyx testnet (`onyx-1`), under `g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex`:

- the board `assayer2/board` ([mainnet](https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board), [Onyx](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board));
- the packages `pager/v0` and `guard/v0`, the fixes the rules point to;
- the demo realms `leakyvault`, `slowboard` and `fastboard`.

`scripts/check-mainnet.sh` reads mainnet and says whether each package is live and whether reports 1 to 5
match the Onyx ones field for field (package, source hash, tool, result hash).

Reports #1 to #5 were published with engine 0.2 (`1ebef02f21a1`, commit `4728d93`). The current engine is 0.5 (`6eba2e0d9474`, commit `736f90a`): its rules skip collections that cannot grow after deployment (written only in `init`, capped by a constant, or grown only by a stored admin). A report stays re-runnable with the engine it names.

**Re-run a report yourself, and confirm it from your wallet.** One command reads the report, builds the engine it names from its commit (`docs/engines.tsv`), installs gno 1.8 if it is missing, fetches the deployed code and compares the result byte for byte. From a clean machine it takes about a minute:

```bash
git clone https://github.com/longbds0108/Assayer && cd Assayer
scripts/reproduce.sh 4 -net onyx               # prints REPRODUCED, or what differs
scripts/reproduce.sh 4 <gnokey-key> -net onyx  # and records it on chain (board.Confirm)
```

`scripts/reproduce.sh` reads the mainnet board by default; reports 1 to 5 have the same ids on both
chains. `-net onyx` reads the testnet copy. arobi-whisper (reports 4 and 5) is deployed only on Onyx, so
on mainnet those two re-run from the source in this repository:
`scripts/reproduce.sh 4 -dir casestudy/whisper/original/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper`.

The board counts an attestation only from a wallet other than the publisher's, and only when the result hashes to the same bytes. On `assayer2` an attestation does not prove an independent re-run: once a report is submitted its result is public, so a wallet could send the same result without computing it. The sealed board [`assayer3`](docs/BOARD.md#sealed-results-assayer3board-commit-reveal) hides the result while other wallets attest, then reveals it (commit-reveal); it is deployed on mainnet at `gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board`. No report has been attested by another wallet yet. If you send one, the app shows *attested by 1 other wallet*. [docs/CONFIRM.md](docs/CONFIRM.md) walks through it, from a new key and the faucet to the confirmation on Onyx.

## Documentation

| | |
|---|---|
| [docs/USAGE.md](docs/USAGE.md) | install, the dApp and its networks, every command, AI review, agent mode (MCP), CI, the demo script |
| [docs/RULES.md](docs/RULES.md) | the 21 rules and how they decide |
| [docs/GAS.md](docs/GAS.md) | bench configs, offline and chain measurement, the fit, forecasts, scoring |
| [docs/BOARD.md](docs/BOARD.md) | the on-chain board: trust model, API, reports on Onyx, the sealed (commit-reveal) board and its limits, deploying your own |
| [docs/CONFIRM.md](docs/CONFIRM.md) | re-run a board report and confirm it from your own wallet, step by step |
| [docs/MCP.md](docs/MCP.md) | coding agents: the MCP server in three steps, with an example prompt |
| [docs/CI.md](docs/CI.md) | the GitHub Action: audit a realm on every pull request, fail on serious findings |
| [docs/EVALUATION.md](docs/EVALUATION.md) | precision on 35 realms by other builders in five samples, with every verdict |
| [casestudy/whisper](casestudy/whisper/README.md) | before and after on another team's realm |

`make test` runs the Go tests (the golden rule tests, the bounded patterns, the fit, a real offline bench, MCP, scoring, diff) and `gno test` on every Gno package. `make e2e` (`scripts/e2e-local.sh`) checks everything end to end on a private local chain in about a minute and a half:
- new wallets publish, re-run and confirm a report on chain;
- the board refuses self-confirmation, altered results and double confirmations;
- on the sealed board (`assayer3`, on mainnet) another wallet attests a result it cannot see, and the board refuses self-attestation, double attestation and an early reveal;
- the dApp and the hosted build work in Chrome.

## Acknowledgements

The dApp's look reuses the author's own earlier front ends: the landing and page layout of [IDagent](https://github.com/longbds0108/IDagent) and the animated panel borders and stacking cards of [Defi](https://github.com/longbds0108/Defi).

Some techniques were inspired by other Gnome Tavern entries. No code was copied.
- From [RealmCheck](https://github.com/dunoil/realmcheck): deterministic rule IDs, severity scoring, line-cited findings, explain cards, an importable rules package and agent mode.
- From [GnoSage](https://github.com/cezo484/gnosage): versioned on-chain reviews, category scores, "deterministic checks score, the LLM writes the verdict" and scheduled scans.

## License

MIT
