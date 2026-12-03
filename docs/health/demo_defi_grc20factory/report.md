# Assayer report: `gno.land/r/demo/defi/grc20factory`

**🟢 89/100 · 16 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **89** | 🟢 100 | 🟢 85 | 🟢 100 | 🟡 52 |

Source sha256 `f3ea3d4322311d53e92c441db4e161c0b070367ce401975c577fc71caf9be305` · grc20factory.gno · assayer/0.5.0 engine:6eba2e0d9474 gno:1.8.0

## Measured gas (authoritative)

Each function was run at growing state sizes with `gno test`. The same gno version, engine and workload give the same gas to the unit.

Mode **offline**, sizes [10 50 100 200 400], forecast to n = 100,000, gas limit 3B.

| Function | Kind | Complexity | Gas @ n | Gas / extra item | Storage Δ | Fee @ n | Gas @ forecast | Breaks at n |
|---|---|---|---|---|---|---|---|---|
| New | tx | O(log n) | 1.41M @ 400 | 299 | +7988 B | 800,206 ugnot | 2.12M | — |
| Faucet | tx | O(log n) | 269.4k @ 400 | 20 | +23 B | 2,570 ugnot | 314.6k | — |
| BalanceOf | query | O(log n) | 188.1k @ 400 | 20 | +0 B | 189 ugnot | 233.2k | — |
| Render: | query | O(log n) | 21.66M @ 400 | 7.6k | +0 B | 21,662 ugnot | 40.65M | — |


## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)). The measured gas above is the authoritative result.

### Quality

- **AS-Q03** `low` No README · `grc20factory.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:29` · check of fact
  Exported New has no doc comment.
  ```go
  29: func New(cur realm, name, symbol string, decimals int, initialMint, faucet int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:34` · check of fact
  Exported NewWithAdmin has no doc comment.
  ```go
  34: func NewWithAdmin(cur realm, name, symbol string, decimals int, initialMint, faucet int64, admin address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:56` · check of fact
  Exported Bank has no doc comment.
  ```go
  56: func Bank(symbol string) *grc20.Token {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:61` · check of fact
  Exported TotalSupply has no doc comment.
  ```go
  61: func TotalSupply(symbol string) int64 {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:66` · check of fact
  Exported HasAddr has no doc comment.
  ```go
  66: func HasAddr(symbol string, owner address) bool {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:71` · check of fact
  Exported BalanceOf has no doc comment.
  ```go
  71: func BalanceOf(symbol string, owner address) int64 {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:76` · check of fact
  Exported Allowance has no doc comment.
  ```go
  76: func Allowance(symbol string, owner, spender address) int64 {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:81` · check of fact
  Exported Transfer has no doc comment.
  ```go
  81: func Transfer(cur realm, symbol string, to address, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:88` · check of fact
  Exported Approve has no doc comment.
  ```go
  88: func Approve(cur realm, symbol string, spender address, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:95` · check of fact
  Exported TransferFrom has no doc comment.
  ```go
  95: func TransferFrom(cur realm, symbol string, from, to address, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:114` · check of fact
  Exported Mint has no doc comment.
  ```go
  114: func Mint(cur realm, symbol string, to address, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:120` · check of fact
  Exported Burn has no doc comment.
  ```go
  120: func Burn(cur realm, symbol string, from address, amount int64) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:132` · check of fact
  Exported TransferInstanceOwnership has no doc comment.
  ```go
  132: func TransferInstanceOwnership(cur realm, symbol string, newOwner address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:137` · check of fact
  Exported ListTokens has no doc comment.
  ```go
  137: func ListTokens(pageNumber, pageSize int) []*grc20.Token {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `grc20factory.gno:148` · check of fact
  Exported Render has no doc comment.
  ```go
  148: func Render(path string) string {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| quality | −3 | AS-Q03 low at grc20factory.gno:1 |
| quality | −3 | AS-Q02 low at grc20factory.gno:29 |
| quality | −3 | AS-Q02 low at grc20factory.gno:34 |
| quality | −3 | AS-Q02 low at grc20factory.gno:56 |
| quality | −3 | AS-Q02 low at grc20factory.gno:61 |
| quality | −3 | AS-Q02 low at grc20factory.gno:66 |
| quality | −3 | AS-Q02 low at grc20factory.gno:71 |
| quality | −3 | AS-Q02 low at grc20factory.gno:76 |
| quality | −3 | AS-Q02 low at grc20factory.gno:81 |
| quality | −3 | AS-Q02 low at grc20factory.gno:88 |
| quality | −3 | AS-Q02 low at grc20factory.gno:95 |
| quality | −3 | AS-Q02 low at grc20factory.gno:114 |
| quality | −3 | AS-Q02 low at grc20factory.gno:120 |
| quality | −3 | AS-Q02 low at grc20factory.gno:132 |
| quality | −3 | AS-Q02 low at grc20factory.gno:137 |
| quality | −3 | AS-Q02 low at grc20factory.gno:148 |
| state | −15 | Faucet storage per call grows O(n^2) |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
