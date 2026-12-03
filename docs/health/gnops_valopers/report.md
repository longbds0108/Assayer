# Assayer report: `gno.land/r/gnops/valopers`

**🟢 99/100 · 3 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **99** | 🟢 100 | 🟢 100 | 🟢 100 | 🟢 91 |

Source sha256 `2de1947f9b52d80a93294e238157488658478d06423e04134925e379ca3b7d22` · admin.gno, init.gno, valopers.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Quality

- **AS-Q03** `low` No README · `admin.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `valopers.gno:120` · check of fact
  Exported AddToAuthList has no doc comment.
  ```go
  120: func AddToAuthList(cur realm, addr address, member address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `valopers.gno:127` · check of fact
  Exported DeleteFromAuthList has no doc comment.
  ```go
  127: func DeleteFromAuthList(cur realm, addr address, member address) {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| quality | −3 | AS-Q03 low at admin.gno:1 |
| quality | −3 | AS-Q02 low at valopers.gno:120 |
| quality | −3 | AS-Q02 low at valopers.gno:127 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
