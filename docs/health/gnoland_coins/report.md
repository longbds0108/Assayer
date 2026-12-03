# Assayer report: `gno.land/r/gnoland/coins`

**🟢 99/100 · 2 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **99** | 🟢 100 | 🟢 100 | 🟢 100 | 🟢 94 |

Source sha256 `b1e8a083bec22798b0e2add9be8374a449b1fd58f0f35322921720c2fa31386b` · coins.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Quality

- **AS-Q03** `low` No README · `coins.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `coins.gno:65` · check of fact
  Exported Render has no doc comment.
  ```go
  65: func Render(path string) string {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| quality | −3 | AS-Q03 low at coins.gno:1 |
| quality | −3 | AS-Q02 low at coins.gno:65 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
