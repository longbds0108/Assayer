# Assayer report: `gno.land/r/sys/cla`

**🟢 95/100 · 2 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **95** | 🟢 100 | 🟢 100 | 🟢 85 | 🟢 94 |

Source sha256 `2fe02a558929ef1b0363904674e57929a543fd6cc6859d0c957080c4bf275763` · admin.gno, cla.gno, render.gno · assayer/0.5.0 engine:6eba2e0d9474 gno:1.8.0

## Measured gas (authoritative)

Each function was run at growing state sizes with `gno test`. The same gno version, engine and workload give the same gas to the unit.

Mode **offline**, sizes [10 50 100 200 400], forecast to n = 1,000,000, gas limit 3B.

| Function | Kind | Complexity | Gas @ n | Gas / extra item | Storage Δ | Fee @ n | Gas @ forecast | Breaks at n |
|---|---|---|---|---|---|---|---|---|
| Sign | tx | O(n) | 518.2k @ 400 | 406 | +2034 B | 203,919 ugnot | 406.44M | **~7,386,957** |
| HasValidSignature | query | O(1) | 101.8k @ 400 | 0 | +0 B | 102 ugnot | 101.8k | — |
| Render: | query | O(1) | 152.4k @ 400 | 0 | +0 B | 153 ugnot | 152.4k | — |

- Sign is O(n): 518.2k gas at n=400, ~406 gas per extra item; extrapolated from the measured sizes, it would no longer be called after about 7,386,957 items (limit 3B gas, same workload).

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)). The measured gas above is the authoritative result.

### Quality

- **AS-Q03** `low` No README · `admin.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `render.gno:10` · check of fact
  Exported Render has no doc comment.
  ```go
  10: func Render(path string) string {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| quality | −3 | AS-Q03 low at admin.gno:1 |
| quality | −3 | AS-Q02 low at render.gno:10 |
| cost | −15 | Sign measured O(n) (tx) |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
