# Assayer report: `gno.land/r/sys/users`

**🟢 98/100 · 5 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **98** | 🟢 100 | 🟢 100 | 🟢 100 | 🟢 85 |

Source sha256 `c92ed9aa4394be2d7eb3e0434922b83a4109bcef1cd2a4a2c31f7331cf5ea923` · admin.gno, api.gno, canonical.gno, errors.gno, render.gno, store.gno, users.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Quality

- **AS-Q03** `low` No README · `admin.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `errors.gno:52` · check of fact
  Exported Error has no doc comment.
  ```go
  52: func (e ErrNotWhitelisted) Error() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `render.gno:5` · check of fact
  Exported Render has no doc comment.
  ```go
  5: func Render(_ string) string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `store.gno:44` · check of fact
  Exported Name has no doc comment.
  ```go
  44: func (u UserData) Name() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `store.gno:48` · check of fact
  Exported Addr has no doc comment.
  ```go
  48: func (u UserData) Addr() address {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| quality | −3 | AS-Q03 low at admin.gno:1 |
| quality | −3 | AS-Q02 low at errors.gno:52 |
| quality | −3 | AS-Q02 low at render.gno:5 |
| quality | −3 | AS-Q02 low at store.gno:44 |
| quality | −3 | AS-Q02 low at store.gno:48 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
