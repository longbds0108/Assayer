# Assayer

**Test a Gno realm before you deploy it: logic bugs, state that grows the expensive way, and gas cost as the state grows.**

**Open it:** [longbds0108.github.io/Assayer](https://longbds0108.github.io/Assayer/) runs in your browser. Nothing to install; connect Adena to publish.
**On chain:** the [Assayer board on Onyx](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board) lists every published audit.

| Audit report | Gas as the state grows | A board report on Onyx |
|---|---|---|
| ![Report page: score, findings, verdict](docs/img/report.png) | ![Gas tab: fitted curves and the size where a call stops fitting](docs/img/gas.png) | ![Board report 4 read from the chain: source matches, who published it, re-runs](docs/img/board-report.png) |

Built for the Gnome Tavern Hackathon (Gno.land × DoraHacks, Nov–Dec 2026). An independent project, not made or endorsed by the Gno.land team.

## What it does

1. **Finds logic bugs.** 21 deterministic rules, from unguarded payouts and unrestricted mints to balance underflow and weak randomness. Each finding comes with its `file:line` and an explain card that gives the risk, the attacker's view and the fix.
2. **Finds state that will get expensive.** A package-level slice or map is re-saved whole on every write; an `avl.Tree` saves only the nodes that changed. Assayer flags the first kind when it grows with use.
3. **Measures gas as the state grows.** Assayer generates filetests and runs `gno test` at 10, 50, … 400 items. It fits the complexity (O(1) to O(n²)) and estimates the size at which a call no longer fits in a block. The measurement confirms the static findings or marks them as possible false positives.
4. **Publishes the result on chain, so anyone can re-run it.** A report records the source hash, the engine version and the gas workload. Any other wallet can re-run the report, and the board counts it as reproduced only when the result is byte-identical.

The score comes only from these checks. An optional AI review (Claude or any OpenAI-compatible model) explains the findings and suggests fixes; it never changes the score.

## Try it

- **In the browser:** [open the app](https://longbds0108.github.io/Assayer/), pick *slowboard*, press *Run audit*. You get two high findings, `TopAuthor` measured O(n²) and estimated to stop fitting at about 1,273 posts. Then audit any deployed realm by its path, or drop in your own `.gno` files. The browser runs the static rules; the examples include the gas measured when the site was built.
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

Measured beyond the fitted sizes, the original page passes the 3B query limit between 2,000 and 2,200 identities. The [case study](casestudy/whisper/README.md) has every number, the trade-off, the commands to re-run them, and where the forecast was too optimistic. The whisper authors have not confirmed the finding yet.

**Accuracy on code Assayer was not written for.** 15 realms by other builders were checked, each finding read against the code. On the held-out sample, which was read only after the engine was frozen, the current engine is right on 12 of 21 findings (57%). Before the changes, it was right on 12 of 33. The state and cost rules are right on 10 of 12; the remaining false findings come from the security rules. Every verdict, the method and the known weak spots: [docs/EVALUATION.md](docs/EVALUATION.md).

**Forecasts are checked against measurements.** `assayer gas -check` measures beyond the fitted sizes with the same workload.
- slowboard `TopAuthor`: the forecast was off by 0.2% or less.
- whisper home page: the forecast was too low by up to 76%, because the curve was still steepening.

Treat a forecast as a lower bound on the risk ([docs/GAS.md](docs/GAS.md)).

**What a score on the board means.** A score is a claim by the wallet that published it. The board records that wallet, the source hash, the engine and the workload; it does not re-run anything itself. Another wallet runs `assayer verify <id> -confirm`. The board counts the report as reproduced only when that re-run hashes to the same bytes ([docs/BOARD.md](docs/BOARD.md)).

## Live on Onyx

- The board [`…/assayer2/board`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board).
- The packages `pager/v0` and `guard/v0`, the fixes the rules point to.
- The demo realms `leakyvault`, `slowboard` and `fastboard`.

Reports #1 to #5 were published with engine 0.2 (`1ebef02f21a1`, commit `4728d93`). The current engine is 0.3 (`4091a6e6e3b3`), and its rules recognise bounded patterns. A report stays re-runnable with the engine it names.

**Re-run a report yourself, and confirm it from your wallet.** One command reads the report, builds the engine it names from its commit (`docs/engines.tsv`), installs gno 1.8 if it is missing, fetches the deployed code and compares the result byte for byte. From a clean machine it takes about a minute:

```bash
git clone https://github.com/longbds0108/Assayer && cd Assayer
scripts/reproduce.sh 4               # prints REPRODUCED, or what differs
scripts/reproduce.sh 4 <gnokey-key>  # and records the re-run on chain (board.Confirm)
```

The board counts a confirmation only from a wallet other than the publisher's, and only when the result hashes to the same bytes. No report has been confirmed by an independent wallet yet. If you run one, it shows up on the board as *Reproduced by 1 other wallet*.

## Documentation

| | |
|---|---|
| [docs/USAGE.md](docs/USAGE.md) | install, the dApp and its networks, every command, AI review, agent mode (MCP), CI, the demo script |
| [docs/RULES.md](docs/RULES.md) | the 21 rules and how they decide |
| [docs/GAS.md](docs/GAS.md) | bench configs, offline and chain measurement, the fit, forecasts, scoring |
| [docs/BOARD.md](docs/BOARD.md) | the on-chain board: trust model, API, reports on Onyx, deploying your own |
| [docs/EVALUATION.md](docs/EVALUATION.md) | precision on 15 realms by other builders, with every verdict |
| [casestudy/whisper](casestudy/whisper/README.md) | before and after on another team's realm |

`make test` runs the Go tests (the golden rule tests, the bounded patterns, the fit, a real offline bench, MCP, scoring, diff) and `gno test` on every Gno package.

## Acknowledgements

The dApp's look reuses the author's own earlier front ends: the landing and page layout of [IDagent](https://github.com/longbds0108/IDagent) and the animated panel borders and stacking cards of [Defi](https://github.com/longbds0108/Defi).

Some techniques were inspired by other Gnome Tavern entries. No code was copied.
- From [RealmCheck](https://github.com/dunoil/realmcheck): deterministic rule IDs, severity scoring, line-cited findings, explain cards, an importable rules package and agent mode.
- From [GnoSage](https://github.com/cezo484/gnosage): versioned on-chain reviews, category scores, "deterministic checks score, the LLM writes the verdict" and scheduled scans.

## License

MIT
