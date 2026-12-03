# Assayer report: `gno.land/r/sys/params`

**🟢 90/100 · 1 medium, 15 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **90** | 🟢 92 | 🟢 100 | 🟢 100 | 🟡 55 |

Source sha256 `595cdea74373f4c84345997c5cac8abde39194ea602aa673290bc3b05f69bde7` · delegate.gno, fee_collector.gno, halt.gno, params.gno, render.gno, run_submitters.gno, unlock.gno, valoper.gno, valset.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Security

- **AS-S06** `medium` Privileged-looking function writes state with no caller check · `run_submitters.gno:98` · advisory, confidence not measured (no findings on the held-out sample)
  ProposeSetRunSubmittersManager looks admin-only but anyone can call it and it writes state.
  ```go
  98: func ProposeSetRunSubmittersManager(cur realm, pkgpath string) dao.ProposalRequest {
  ```
### Quality

- **AS-Q03** `low` No README · `delegate.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `fee_collector.gno:7` · check of fact
  Exported NewSetFeeCollectorRequest has no doc comment.
  ```go
  7: func NewSetFeeCollectorRequest(cur realm, addr address) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:66` · check of fact
  Exported NewSysParamStringPropRequest has no doc comment.
  ```go
  66: func NewSysParamStringPropRequest(cur realm, module, submodule, name, value string) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:73` · check of fact
  Exported NewSysParamInt64PropRequest has no doc comment.
  ```go
  73: func NewSysParamInt64PropRequest(cur realm, module, submodule, name string, value int64) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:80` · check of fact
  Exported NewSysParamUint64PropRequest has no doc comment.
  ```go
  80: func NewSysParamUint64PropRequest(cur realm, module, submodule, name string, value uint64) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:87` · check of fact
  Exported NewSysParamBoolPropRequest has no doc comment.
  ```go
  87: func NewSysParamBoolPropRequest(cur realm, module, submodule, name string, value bool) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:94` · check of fact
  Exported NewSysParamBytesPropRequest has no doc comment.
  ```go
  94: func NewSysParamBytesPropRequest(cur realm, module, submodule, name string, value []byte) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:101` · check of fact
  Exported NewSysParamStringsPropRequest has no doc comment.
  ```go
  101: func NewSysParamStringsPropRequest(cur realm, module, submodule, name string, value []string) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:108` · check of fact
  Exported NewSysParamStringsPropRequestWithTitle has no doc comment.
  ```go
  108: func NewSysParamStringsPropRequestWithTitle(cur realm, module, submodule, name, title string, value []string) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:114` · check of fact
  Exported NewSysParamStringsPropRequestAddWithTitle has no doc comment.
  ```go
  114: func NewSysParamStringsPropRequestAddWithTitle(cur realm, module, submodule, name, title string, value []string) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `params.gno:120` · check of fact
  Exported NewSysParamStringsPropRequestRemoveWithTitle has no doc comment.
  ```go
  120: func NewSysParamStringsPropRequestRemoveWithTitle(cur realm, module, submodule, name, title string, value []string) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `unlock.gno:14` · check of fact
  Exported ProposeUnlockTransferRequest has no doc comment.
  ```go
  14: func ProposeUnlockTransferRequest(cur realm) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `unlock.gno:18` · check of fact
  Exported ProposeLockTransferRequest has no doc comment.
  ```go
  18: func ProposeLockTransferRequest(cur realm) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `unlock.gno:22` · check of fact
  Exported ProposeAddUnrestrictedAcctsRequest has no doc comment.
  ```go
  22: func ProposeAddUnrestrictedAcctsRequest(cur realm, addrs ...address) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `unlock.gno:31` · check of fact
  Exported ProposeRemoveUnrestrictedAcctsRequest has no doc comment.
  ```go
  31: func ProposeRemoveUnrestrictedAcctsRequest(cur realm, addrs ...address) dao.ProposalRequest {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| security | −8 | AS-S06 medium at run_submitters.gno:98 |
| quality | −3 | AS-Q03 low at delegate.gno:1 |
| quality | −3 | AS-Q02 low at fee_collector.gno:7 |
| quality | −3 | AS-Q02 low at params.gno:66 |
| quality | −3 | AS-Q02 low at params.gno:73 |
| quality | −3 | AS-Q02 low at params.gno:80 |
| quality | −3 | AS-Q02 low at params.gno:87 |
| quality | −3 | AS-Q02 low at params.gno:94 |
| quality | −3 | AS-Q02 low at params.gno:101 |
| quality | −3 | AS-Q02 low at params.gno:108 |
| quality | −3 | AS-Q02 low at params.gno:114 |
| quality | −3 | AS-Q02 low at params.gno:120 |
| quality | −3 | AS-Q02 low at unlock.gno:14 |
| quality | −3 | AS-Q02 low at unlock.gno:18 |
| quality | −3 | AS-Q02 low at unlock.gno:22 |
| quality | −3 | AS-Q02 low at unlock.gno:31 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
