# The on-chain board

**What a score on the board is.** A claim by the wallet that published it. The board checks the format, records the wallet, the source hash, the tool and engine version, the gno version and the gas workload, and fingerprints the result; it does not re-run the audit. Any other wallet can re-run a report with `assayer verify <id> -confirm` and attest it; the board counts the attestation only when the result hashes to the same bytes, and never from the submitter. On `assayer2` an attestation does not prove an independent re-run: once a report is submitted its result is public, so a wallet could send the same result without computing it. The app therefore says *attested by N other wallets*, not *reproduced*. Realms that want to act on a score call `ScoreBy(pkg, submitter)`, which also returns the attestation count; there is no "latest score of anyone" to gate on.

Re-run any report with the engine it names, and confirm it from your wallet: `scripts/reproduce.sh <id> [gnokey-key] [-net onyx]` (it builds the engine from the commit listed in `docs/engines.tsv` and installs gno 1.8 if needed). It reads the mainnet board unless `-net onyx` is given; the board has the same path, and reports 1 to 5 the same ids, on both chains.

## API

[`gno/r/assayer/board`](../gno/r/assayer/board) stores every submission, versioned per package path. `Submit(cur, pkgPath, sourceHash, tool, scores, funcs, findings, workload)`, with `sourceHash` = sha256 of the non-test `.gno` files sorted by name (`name\ncontent\n`), `tool` like `assayer/0.2.0 engine:1ebef02f21a1 gno:1.8.0`, and `workload` the bench config JSON. The board fingerprints the result (sha256 of scores, funcs and findings as sent). `Confirm(cur, id, scores, funcs, findings)` records an independent re-run from a wallet other than the submitter, only when the re-run hashes to the same fingerprint. `ScoreBy(pkgPath, submitter)` returns that submitter's latest score and its number of confirmations. gnoweb routes: `/r/<ns>/board` (latest), `:pkg/<pkgpath>` (history with ▲/▼ gas between versions), `:report/<id>`, `:badge/<pkgpath>`.

```bash
scripts/deploy-onyx.sh <your-namespace-or-g1address> <gnokey-key>   # simulates, then asks before each broadcast
export ASSAYER_BOARD=gno.land/r/<ns>/board
assayer submit report.json -exec -key <key>
assayer verify 1 -confirm -exec -key <another-key>   # from another wallet: re-run and confirm
```

The board also serves JSON for dApps through `vm/qrender`: `api/stats`, `api/reports?page=1&size=20`, `api/report/<id>`, `api/pkg/<pkgpath>`.


## Live on Onyx

`gno.land/p/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/pager/v0`, `gno.land/p/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/guard/v0` and the board [`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board) (JSON at `:api/stats`). `assayer serve`, `submit` and `verify` use this board for *Testnet* by default.

| Report | Realm | Result |
|---|---|---|
| [#1](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/1) | [`leakyvault`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/leakyvault) (demo) | 49, one critical |
| [#2](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/2) | [`slowboard`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/slowboard) (demo) | 64, TopAuthor O(n²) |
| [#3](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/3) | [`fastboard`](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/fastboard) (demo, slowboard fixed, same workload) | 100 |
| [#4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4) | [`whisper`](https://onyx.testnets.gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper) by another team, as deployed | 59 |
| [#5](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/5) | the same package with the case-study fix | 77 |

All five were published with commit `4728d93` (engine `1ebef02f21a1`, gno 1.8.0) and re-run with `assayer verify` from the deployed code. In the dApp, pick *Testnet*: each board report says whether its source matches the deployed code, which wallet published it, how many other wallets reproduced it, and has a *Re-run on this machine* button.

Older boards stay on chain because realms cannot be changed: `…/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/board` and `…/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/board` (before re-runs and workloads existed), and `…/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer/v2/board`, which Onyx deploys and renders but cannot call (a `v2` element in the middle of a realm path breaks calls on the current node; keep version suffixes at the end or out of the path).

