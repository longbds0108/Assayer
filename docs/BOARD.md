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


## Sealed results: `assayer3/board` (commit-reveal)

On `assayer2` the result is public as soon as it is submitted, so an attestation can be copied. [`gno/r/assayer3/board`](../gno/r/assayer3/board) keeps the result sealed while other wallets attest:

1. **Submit.** `Submit(cur, pkgPath, sourceHash, tool, workload, resultCommit, window)` stores the metadata and `resultCommit = sha256(salt "\n" result)`, where `result = scores "\n" funcs "\n" findings`. Scores, gas and findings are not on chain yet. `assayer submit report.json -board …/assayer3/board` makes a 32-byte random salt, keeps it in `report.json.salt` and sends the commitment.
2. **Attest, during the window.** Any wallet other than the submitter calls `Attest(cur, id, sha256(result "\n" its address))`, once. `assayer attest <id>` re-runs the audit on the deployed code with the published workload, without seeing the result, and sends that hash. A wallet that has not re-run the audit cannot compute it, and copying another wallet's hash does not work, because that hash names the other address.
3. **Reveal, after the window.** The submitter calls `Reveal(cur, id, salt, scores, funcs, findings)` (`assayer reveal <id> report.json`). It must hash to `resultCommit`, and it must be in the exact form assayer writes, because the board rebuilds the result from the parsed fields. A report not revealed within `RevealWindow` blocks shows as *never revealed* and has no score.
4. **Open, after the reveal.** Each attester calls `Open(cur, id)` (`assayer open <id>`). The board recomputes the attester's hash from the revealed result and counts the attestation only if it matches.

The salt stops a guessable result (say, a score with no gas and no findings) from being found by hashing guesses against `resultCommit`. Windows, in blocks: `DefaultWindow` 24,000 (`Submit` with 0), `MinWindow` 300, `MaxWindow` 200,000, `RevealWindow` 24,000. On mainnet 24,000 blocks are about 23.5 hours: heights 2,233,000 to 2,235,256 took 7,938 s on 2026-12-12, 3.52 s per block.

**Limits.** A counted attestation proves that the wallet knew the result before it was public. It does not prove that the wallets are independent: a submitter can give the result to wallets it controls before the reveal. So the count means something only for wallets you have a reason to trust, which is why `ScoreBy(pkg, submitter)` names the submitter and returns the count rather than a verdict. The board does not re-run anything itself. A wrong result revealed by the submitter is stored as revealed; matching attestations from honest wallets will then be missing, which is the signal.

**Cost, measured on a local gnodev (gno 1.8.0, 2026-12-12).** `addpkg` of the board: 77,621,731 gas and 75,045 bytes of storage (7.5045 GNOT at 100 ugnot per byte, the price on Onyx and mainnet). A sealed `Submit` of the slowboard report: 15,742,174 gas, 8,993 bytes. One `Attest`: 5,528,184 gas, 1,142 bytes. `Reveal` and `Open` run after a window of at least 300 blocks, which gnodev does not skip, so their gas was measured only inside `gno test`, not on a chain.

**Tests.** `gno test ./gno/r/assayer3/board` covers the happy path, an early reveal, a wrong reveal (other scores, other salt, short salt, another wallet), an attestation after the reveal, a copied attestation, self-attestation, a double attestation, the unrevealed timeout, a non-canonical reveal, input checks, Render and JSON in each state, and hash vectors that `cli/internal/verify` checks too. `scripts/e2e-local.sh` step 6b runs the CLI against the board on gnodev: sealed submit, blind attestation from another wallet, and the refusals while the window is open.

**Where it is deployed.** On mainnet (`gnoland-1`) at [`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board`](https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board), deployed with `scripts/deploy-assayer3.sh mainnet`. It is not on Onyx. The app shows a *Sealed results* switch on the mainnet board page (the hosted build and `assayer serve` set it for mainnet; `-testnet-sealed-board` adds one for a testnet). `assayer attest`, `reveal` and `open` default to mainnet; `-net onyx` selects the testnet.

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

