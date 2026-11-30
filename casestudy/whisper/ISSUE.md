# Note for github.com/PossumXI/arobi-whisper

Not posted yet. It is meant to be posted from the Assayer author's own GitHub account, as an issue or a discussion. Title and body below.

---

**Title:** Measured: the realm deployed on Onyx stops rendering its home page past ~2,000 identities (already fixed in main by #8)

Hi! While building [Assayer](https://github.com/longbds0108/Assayer), a pre-deploy gas and bug checker for Gno realms, we measured the realm deployed at `gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper` (source sha256 `e736c192…`). Your commit `0b017fc` ("storage: trees and counters…", #8) already fixes this in `main`. These numbers only show what the **deployed** version does, in case it is still the one people use.

The workload: n users, each registers and sends one message. We ran it with `gno test` filetests, gno 1.8.0.

| identities | `Render("")` gas |
|---:|---:|
| 400 | 151M |
| 1,600 | 1.82B |
| 2,000 | 2.77B |
| 2,200 | 3.32B (over the 3B query limit) |

`RegisterIdentity` and `SendMessage` also grow O(n), because `identityOrder` and `messages` are package-level slices that are re-saved on every call.

A minimal patch for the deployed code measured 4.18M gas for the page at 400 identities (avl directory plus pagination). Your #8 goes further, because it also moves `messages` and `escrows` to trees. Everything can be re-run from [casestudy/whisper](https://github.com/longbds0108/Assayer/tree/main/casestudy/whisper): `scripts/reproduce.sh 4`.

Two questions:
1. Do you plan to redeploy the #8 version to Onyx?
2. Would you like us to measure it with the same workload? It needs the newer `p/arobi/assurance` with `LedgerAccumulator`. If you can publish it, we will add your version to the case study next to the old one.

Thanks for the MIT license, which let us use whisper as a real-world example.
