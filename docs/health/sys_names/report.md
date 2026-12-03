# Assayer report: `gno.land/r/sys/names`

**🟢 98/100 · 4 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **98** | 🟢 97 | 🟢 100 | 🟢 100 | 🟢 91 |

Source sha256 `8f9168b632ff8153de0708b9fd19bd0d7e5659b3e8f60103b6efd74bff629b3f` · render.gno, verifier.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Security

- **AS-S07** `low` Hard-coded admin that can never change · `verifier.gno:59` · advisory, confidence not measured (no findings on the held-out sample)
  `admin` is set once and no function can change it.
  ```go
  59: admin   = address("g1skl80cuz8zq3lul9pgz5pc35l2pfzgxgfpsqkx")
  ```
### Quality

- **AS-Q03** `low` No README · `render.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `render.gno:3` · check of fact
  Exported Render has no doc comment.
  ```go
  3: func Render(_ string) string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `verifier.gno:123` · check of fact
  Exported IsEnabled has no doc comment.
  ```go
  123: func IsEnabled() bool {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| security | −3 | AS-S07 low at verifier.gno:59 |
| quality | −3 | AS-Q03 low at render.gno:1 |
| quality | −3 | AS-Q02 low at render.gno:3 |
| quality | −3 | AS-Q02 low at verifier.gno:123 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
