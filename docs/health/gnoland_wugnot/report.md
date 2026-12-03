# Assayer report: `gno.land/r/gnoland/wugnot`

**🟢 96/100 · 10 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **96** | 🟢 100 | 🟢 100 | 🟢 100 | 🟡 70 |

Source sha256 `5cdb492e4ef8ba8c6d62409ba9bab1ade560b5d5a6f5eeec1cc65c23a807e69a` · wugnot.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Quality

- **AS-Q03** `low` No README · `wugnot.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:31` · check of fact
  Exported Deposit has no doc comment.
  ```go
  31: func Deposit(cur realm) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:45` · check of fact
  Exported Withdraw has no doc comment.
  ```go
  45: func Withdraw(cur realm, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:61` · check of fact
  Exported Render has no doc comment.
  ```go
  61: func Render(path string) string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:77` · check of fact
  Exported TotalSupply has no doc comment.
  ```go
  77: func TotalSupply() int64 {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:81` · check of fact
  Exported BalanceOf has no doc comment.
  ```go
  81: func BalanceOf(owner address) int64 {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:85` · check of fact
  Exported Allowance has no doc comment.
  ```go
  85: func Allowance(owner, spender address) int64 {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:89` · check of fact
  Exported Transfer has no doc comment.
  ```go
  89: func Transfer(cur realm, to address, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:94` · check of fact
  Exported Approve has no doc comment.
  ```go
  94: func Approve(cur realm, spender address, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `wugnot.gno:99` · check of fact
  Exported TransferFrom has no doc comment.
  ```go
  99: func TransferFrom(cur realm, from, to address, amount int64) {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| quality | −3 | AS-Q03 low at wugnot.gno:1 |
| quality | −3 | AS-Q02 low at wugnot.gno:31 |
| quality | −3 | AS-Q02 low at wugnot.gno:45 |
| quality | −3 | AS-Q02 low at wugnot.gno:61 |
| quality | −3 | AS-Q02 low at wugnot.gno:77 |
| quality | −3 | AS-Q02 low at wugnot.gno:81 |
| quality | −3 | AS-Q02 low at wugnot.gno:85 |
| quality | −3 | AS-Q02 low at wugnot.gno:89 |
| quality | −3 | AS-Q02 low at wugnot.gno:94 |
| quality | −3 | AS-Q02 low at wugnot.gno:99 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
