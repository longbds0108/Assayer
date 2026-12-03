# Assayer

**Assayer measures how the gas of each call in a Gno realm grows as the realm's state grows, and forecasts the state size at which a call stops fitting in a block.** A realm cannot be patched once deployed, so this runs before you deploy: `gno test` at 10 to 400 items, a fitted growth class (O(1) to O(n²)), and the first size past the 3B gas limit.

## 2-minute tour

1. **A call that breaks.** [Open slowboard](https://longbds0108.github.io/Assayer/#/try/slowboard): the Measured gas tab shows `TopAuthor` at O(n²), 296.7M gas at 400 posts, no longer fitting in a block after about 1,273 posts. Measured at 1,300 posts, it costs 3.13B: the forecast was off by 0.2%.
2. **On chain, on another team's realm.** Board reports [#4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4) and [#5](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5) on Onyx: `arobi-whisper`'s home page as deployed costs 151.32M gas at 400 identities (O(n log n)); with a one-change fix, 4.18M (O(log n)), same workload. Re-run #4 yourself: `scripts/reproduce.sh 4` prints `REPRODUCED`.
3. **The case study.** [casestudy/whisper](https://github.com/longbds0108/Assayer/tree/main/casestudy/whisper): measured past the fitted sizes, that page costs 2.77B gas at 2,000 identities and 3.32B at 2,200, over the limit.

**Links:** [app](https://longbds0108.github.io/Assayer/) (no install) · [code, MIT](https://github.com/longbds0108/Assayer) · [board on Onyx](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board) · [video](https://youtu.be/L3O1bZrCGHg)

## How it works

- **Measured gas.** A bench config says how to grow the state and which calls to measure. Assayer generates filetests per size, runs them with `gno test`, fits the curve and extrapolates to the block limit. The same gno version, engine and workload give the same gas to the unit.
- **A board anyone can re-run.** Each report stores the source hash, engine hash and workload. Another wallet's `Confirm` counts only if its re-run hashes to the same bytes, and never from the publisher.
- **Advisory rules.** 21 static rules flag risky lines, each labelled with how often it was right on held-out code: 56 of 70 findings (80%) on the newest held-out sample of 14 realms by other builders. Precision depends on the code (37% on the previous sample), so measured gas is the authoritative result.
- **Realm health.** [The same audit on 11 popular Onyx realms](https://longbds0108.github.io/Assayer/#/health), with gas measured for 3; the others say why.

## Limits, stated up front

- In the browser, your own code gets the rules only; the examples carry gas measured when the site was built. Measuring your code needs the CLI or `make serve`.
- A forecast extrapolates the fitted sizes. For whisper it said about 5,471 identities; the measured break is between 2,000 and 2,200. Read a forecast as a lower bound on the risk and check it with `assayer gas -check`.
- No report has been confirmed by an independent wallet yet. [How to confirm one from your wallet](https://github.com/longbds0108/Assayer/blob/main/docs/CONFIRM.md).

Solo builder: [longbds0108](https://github.com/longbds0108). Independent project, not made or endorsed by the Gno.land team.
