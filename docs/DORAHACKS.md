Mainnet deployment link: https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
Mainnet realm or package path: gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board

# Assayer

**Assayer measures how the gas of each call in a Gno realm grows as the realm's state grows, and forecasts the state size at which a call stops fitting in a block.** A realm cannot be patched once deployed, so this runs before you deploy: `gno test` at 10 to 400 items, a fitted growth class (O(1) to O(n²)), and the first size past the 3B gas limit.

## The headline result

`arobi-whisper` is a messaging realm by another team. Its home page, as deployed, costs **151.32M gas** at 400 identities and grows as O(n log n). With a one-change fix it costs **4.18M gas** with the same workload, about **36× cheaper**, and grows as O(log n). Measured past the fitted sizes, the original page costs 2.77B gas at 2,000 identities and 3.32B at 2,200: it **stops fitting in a block between 2,000 and 2,200 users**. Both measurements are board reports 4 and 5, which anyone can re-run byte for byte.

## Links

- Live app, nothing to install: https://longbds0108.github.io/Assayer/
- Board on mainnet: https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
- The same board on the Onyx testnet: https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
- Video: https://youtu.be/L3O1bZrCGHg
- Code (MIT): https://github.com/longbds0108/Assayer

## Try it in 3 minutes

1. **A call that breaks.** Open https://longbds0108.github.io/Assayer/#/try/slowboard. The Measured gas tab shows `TopAuthor` at O(n²), 296.7M gas at 400 posts, no longer fitting in a block after about 1,273 posts. Measured at 1,300 posts it costs 3.13B: the forecast was off by 0.2%.
2. **Your own realm.** On the Audit page, choose *Your files* and add your `.gno` files, or *Deployed realm* and type a `gno.land/r/...` path. The rules run in your browser and the report says what to fix, with file and line.
3. **On chain.** Open the board. Reports 4 and 5 are the whisper before and after. Each report stores the source hash, the engine version and the gas workload. The network badge on each board page links to the same page on Onyx.
4. **Re-run a report yourself.** `git clone https://github.com/longbds0108/Assayer && cd Assayer && scripts/reproduce.sh 2` rebuilds the engine the report names, measures the deployed slowboard again and prints `REPRODUCED` when the result is identical.
5. **Popular realms.** The Realm health page (#/health) shows the same audit on 11 Onyx realms, with gas measured for 3; the others say why.

## How it works

- **Measured gas.** A bench config says how to grow the state and which calls to measure. Assayer generates filetests per size, runs them with `gno test`, fits the curve and extrapolates to the block limit. The same gno version, engine and workload give the same gas to the unit.
- **A board anyone can re-run.** Each report stores what is needed to repeat it. Another wallet can attest a report with `Confirm`, and the board counts it only if that wallet's result hashes to the same bytes, never from the publisher.
- **Advisory rules.** 21 static rules flag risky lines. Each is labelled with how often it was right on held-out code: 56 of 70 findings (80%) on the newest held-out sample of 14 realms by other builders. Precision depends on the code (37% on the previous sample), so measured gas is the authoritative result.
- **Three ways to use it:** the browser app, the CLI (`assayer audit`, `assayer gas -check`, `assayer submit`) and an MCP server for agents.

## Limits, stated plainly

- In the browser, your own code gets the rules only; the examples carry gas measured when the site was built. Measuring your own code needs the CLI or `make serve`.
- A forecast extrapolates the fitted sizes. For whisper it said about 5,471 identities, while the measured break is between 2,000 and 2,200. Read a forecast as a lower bound on the risk and check it with `assayer gas -check`.
- Attestations on this board are counted, not proven: once a report is submitted its result is public, so a wallet could attest without re-running. No report has been attested by another wallet yet.
- Mainnet reviews every new package before it can be called. The board and the demo realms are deployed there; the app opens on mainnet once the board answers, and on Onyx until then.

Solo builder: https://github.com/longbds0108. Independent project, not made or endorsed by the Gno.land team.
