# Draft issue for github.com/PossumXI/arobi-whisper

Not posted yet. Title and body below.

---

**Title:** Home page gas grows with every identity; it stops rendering past ~2,000 users (measured, with a small fix)

Hi! We measured the deployed realm `gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper` (source sha256 `e736c192…` as on Onyx) with offline `gno test` filetests while building Assayer, a pre-deploy analyzer for Gno realms.

**What we see.** `renderHome` walks the whole `identityOrder` slice and loads every `Identity`. With n users who each register and send one message:

| identities | `Render("")` gas |
|---:|---:|
| 400 | 151M |
| 1,600 | 1.82B |
| 2,000 | 2.77B |
| 2,200 | 3.32B |
| 3,200 | 6.84B |

Onyx caps a query at 3B gas, so the home page stops rendering between 2,000 and 2,200 identities. `identityOrder` being a package-level `[]string` also makes `RegisterIdentity` re-save the whole list on every registration.

**A small fix** (about 40 lines, one concept): keep the directory in an `avl.Tree` keyed by a zero-padded registration number and show 20 identities per page (`:dir/<page>`). Same workload: home page 151M → 4.18M gas at 400 identities, flat after that; `RegisterIdentity` becomes O(log n). Trade-off: below ~800 identities a registration costs a bit more gas and about 2 KB more storage.

Patch, workload and the commands to re-run every number: https://github.com/longbds0108/Assayer/tree/main/casestudy/whisper

Could you tell us whether this matches what you see, or whether we misread how the directory is used? We would like to record your answer next to the measurement.

(Separate and not in the patch: `SendMessage` is O(n) too, because each message appends to `messages` and to the accumulator's `leaves` slice in `p/…/assurance`.)
