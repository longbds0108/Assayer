# Assayer report: `gno.land/r/demo/profile`

**🟡 65/100 · 9 medium, 8 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟡 **65** | 🟢 100 | 🟡 76 | 🔴 0 | 🟡 76 |

Source sha256 `dd1773e09ca894db736099fddf0a56f09456a8563c2a595b8f19b0066c23577c` · profile.gno, render.gno · assayer/0.5.0 engine:6eba2e0d9474 gno:1.8.0

## Measured gas (authoritative)

Each function was run at growing state sizes with `gno test`. The same gno version, engine and workload give the same gas to the unit.

Mode **offline**, sizes [10 50 100 200 400], forecast to n = 1,000,000, gas limit 3B.

| Function | Kind | Complexity | Gas @ n | Gas / extra item | Storage Δ | Fee @ n | Gas @ forecast | Breaks at n |
|---|---|---|---|---|---|---|---|---|
| SetStringField | tx | O(n) | 528.1k @ 400 | 406 | +2116 B | 212,129 ugnot | 406.34M | **~7,388,915** |
| SetStringField | tx | O(n^2) | 446.9k @ 400 | 247 | +2101 B | 210,547 ugnot | 309.43B | **~98,458** ⚠ |
| GetStringField | query | O(log n) | 177.5k @ 400 | 24 | +0 B | 178 ugnot | 256.3k | — |
| Render: | query | O(1) | 8.07M @ 400 | 0 | +0 B | 8,066 ugnot | 8.07M | — |

- SetStringField is O(n): 528.1k gas at n=400, ~406 gas per extra item; extrapolated from the measured sizes, it would no longer be called after about 7,388,915 items (limit 3B gas, same workload).
- SetStringField is O(n^2): 446.9k gas at n=400, ~247 gas per extra item; extrapolated from the measured sizes, it would no longer be called after about 98,458 items (limit 3B gas, same workload).

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)). The measured gas above is the authoritative result.

### State

- **AS-T02** `medium` Unbounded string stored into a collection · `profile.gno:72` · advisory, medium confidence (4 of 4 right on held-out sample E)
  SetStringField stores `field`, `value` into state with no length limit.
  ```go
  72: func SetStringField(cur realm, field, value string) bool {
  ```
- **AS-T02** `medium` Unbounded string stored into a collection · `profile.gno:87` · advisory, medium confidence (4 of 4 right on held-out sample E)
  SetIntField stores `field` into state with no length limit.
  ```go
  87: func SetIntField(cur realm, field string, value int) bool {
  ```
- **AS-T02** `medium` Unbounded string stored into a collection · `profile.gno:102` · advisory, medium confidence (4 of 4 right on held-out sample E)
  SetBoolField stores `field` into state with no length limit.
  ```go
  102: func SetBoolField(cur realm, field string, value bool) bool {
  ```
### Cost

- **AS-G01** `medium` Unbounded iteration over state · `render.gno:24` · advisory, high confidence (31 of 36 right on held-out sample E)
  homeHandler walks all of `stringFields`; gas grows with its size.
  ```go
  24: for field := range stringFields {
  ```
- **AS-G01** `medium` Unbounded iteration over state · `render.gno:29` · advisory, high confidence (31 of 36 right on held-out sample E)
  homeHandler walks all of `intFields`; gas grows with its size.
  ```go
  29: for field := range intFields {
  ```
- **AS-G01** `medium` Unbounded iteration over state · `render.gno:34` · advisory, high confidence (31 of 36 right on held-out sample E)
  homeHandler walks all of `boolFields`; gas grows with its size.
  ```go
  34: for field := range boolFields {
  ```
- **AS-G01** `medium` Unbounded iteration over state · `render.gno:52` · advisory, high confidence (31 of 36 right on held-out sample E)
  profileHandler walks all of `stringFields`; gas grows with its size.
  ```go
  52: for field := range stringFields {
  ```
- **AS-G01** `medium` Unbounded iteration over state · `render.gno:58` · advisory, high confidence (31 of 36 right on held-out sample E)
  profileHandler walks all of `intFields`; gas grows with its size.
  ```go
  58: for field := range intFields {
  ```
- **AS-G01** `medium` Unbounded iteration over state · `render.gno:64` · advisory, high confidence (31 of 36 right on held-out sample E)
  profileHandler walks all of `boolFields`; gas grows with its size.
  ```go
  64: for field := range boolFields {
  ```
### Quality

- **AS-Q03** `low` No README · `profile.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `profile.gno:72` · check of fact
  Exported SetStringField has no doc comment.
  ```go
  72: func SetStringField(cur realm, field, value string) bool {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `profile.gno:87` · check of fact
  Exported SetIntField has no doc comment.
  ```go
  87: func SetIntField(cur realm, field string, value int) bool {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `profile.gno:102` · check of fact
  Exported SetBoolField has no doc comment.
  ```go
  102: func SetBoolField(cur realm, field string, value bool) bool {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `profile.gno:119` · check of fact
  Exported GetStringField has no doc comment.
  ```go
  119: func GetStringField(addr address, field, def string) string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `profile.gno:128` · check of fact
  Exported GetBoolField has no doc comment.
  ```go
  128: func GetBoolField(addr address, field string, def bool) bool {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `profile.gno:137` · check of fact
  Exported GetIntField has no doc comment.
  ```go
  137: func GetIntField(addr address, field string, def int) int {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `render.gno:100` · check of fact
  Exported Render has no doc comment.
  ```go
  100: func Render(path string) string {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| state | −8 | AS-T02 medium at profile.gno:72 |
| state | −8 | AS-T02 medium at profile.gno:87 |
| state | −8 | AS-T02 medium at profile.gno:102 |
| cost | −8 | AS-G01 medium at render.gno:24 |
| cost | −8 | AS-G01 medium at render.gno:29 |
| cost | −8 | AS-G01 medium at render.gno:34 |
| cost | −8 | AS-G01 medium at render.gno:52 |
| cost | −8 | AS-G01 medium at render.gno:58 |
| cost | −8 | AS-G01 medium at render.gno:64 |
| quality | −3 | AS-Q03 low at profile.gno:1 |
| quality | −3 | AS-Q02 low at profile.gno:72 |
| quality | −3 | AS-Q02 low at profile.gno:87 |
| quality | −3 | AS-Q02 low at profile.gno:102 |
| quality | −3 | AS-Q02 low at profile.gno:119 |
| quality | −3 | AS-Q02 low at profile.gno:128 |
| quality | −3 | AS-Q02 low at profile.gno:137 |
| quality | −3 | AS-Q02 low at render.gno:100 |
| cost | −15 | SetStringField measured O(n) (tx) |
| cost | −35 | SetStringField measured O(n^2) (tx) |
| cost | −20 | SetStringField exceeds 3B gas after ~98,458 items (≤ projectTo 1,000,000) |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
