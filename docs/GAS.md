# Measuring gas and scoring

## Measuring gas

A bench config says how to grow the state and what to measure ([demo/bench/slowboard.json](../demo/bench/slowboard.json)):

```json
{
  "pkgpath": "gno.land/r/demo/slowboard",
  "dir": "../r/slowboard",
  "sizes": [10, 50, 100, 200, 400],
  "projectTo": 10000,
  "maxTxGas": 3000000000,
  "setup": { "func": "AddPost", "args": ["seed post number {i}"], "batchSize": 50 },
  "calls": [
    { "func": "AddPost", "args": ["bench {n}"] },
    { "func": "Like", "args": ["{mid}"] },
    { "func": "TopAuthor", "args": [], "query": true },
    { "render": "" }
  ]
}
```

### Starting a config

`assayer init <dir> [-o bench.json]` reads the realm's exported functions and writes a first config: the
setup grows the state with one write function (a crossing function named like `Add…`, `Create…`,
`Register…`, `Post…`, `Set…`, else the first one), and every exported function whose arguments are strings,
integers, booleans or addresses is measured (crossing ones as transactions, the others as queries), plus
`Render("")`. Functions with other argument types are listed as not measured. The values are placeholders:
check that one setup call adds one item, and edit the arguments where a realistic value matters. On
`demo/r/slowboard` it picks `AddPost` and measures the same `TopAuthor` O(n²) as the hand-written config.

Placeholders: `{i}` item index, `{n}` size, `{mid}` n/2, `{last}` n−1, `{caller}` the address making the call. Argument types are read from the function signatures, so `"{mid}"` becomes an `int` and `"bench {n}"` a string. Optional: `ugnotPerGas` (default 0.001, i.e. Onyx's 1ugnot/1000gas), `storagePrice` (default 100 ugnot/byte), `gasWanted`.

**Realms with one entry per address.** `"setup": {"callers": "distinct", "steps": [...]}` makes each iteration a new user (an address derived from the iteration number) that runs every step; `"before"` runs calls once first; a call's `"caller"` is `"first"` (the user of iteration 0) or `"fresh"` (a user the setup never saw). [casestudy/whisper/bench.json](../casestudy/whisper/bench.json) registers and sends a message per user. Chain mode signs with one key, so it refuses these workloads.

**What the numbers depend on.** `gno test` gas is deterministic: the same gno version, engine and workload give the same gas to the unit, and `assayer verify` compares with zero tolerance. It also depends on the package path (stored strings include it): slowboard's AddPost costs 759.4k at `gno.land/r/demo/slowboard` and 803.1k at its deployed path. A report records all of it: `env` (Assayer version, engine hash, gno version, commit) and `workload` (the bench config without machine-specific fields); the dApp's *Reproduce* tab shows them with the raw gas per state size.

**Offline** (`-gas offline`, default): for every size n, Assayer writes one filetest that only builds the state (`setup_n`) and one per call (`setup_n` + one call), runs `gno test -v` in a temp workspace (local imports are copied along), parses `--- PASS: … (gas: N, storage: pkg:+Nb)` and takes the difference. Gno finalizes realm state on every crossing return, so the cost of re-saving a slice is included. 25 filetests take about 4 s.

**Chain** (`-gas chain`): grows the state for real with batched `maketx run` scripts (use gnodev or a throwaway chain), then measures each call at each size with `-simulate only`, which costs nothing. Gas price and storage price are read from the node (`auth/gasprice`, `vm:p:storage_price`). Chain numbers include transaction overhead and store gas, so they are higher than offline ones; offline is for complexity and relative cost, chain is for exact fees.

```bash
gnodev local demo/r/slowboard &                      # in another terminal
assayer gas -config demo/bench/slowboard.json -mode chain -key test1
```

**Analysis**: for f ∈ {log n, n, n log n, n²}, fit `gas = a + b·f(n)` by least squares and keep the best R². A simpler model within 0.01 R² wins, and if `b·f(nmax) < 5%·a` the call is O(1). From the fit: gas per extra item, gas at `projectTo`, and the **smallest n whose call exceeds `maxTxGas`** (Onyx: 3B gas per block and per query). Then:

- a static AS-T01/T03/G01/G02/G04 finding whose function measured O(n) or worse is marked **confirmed**;
- one whose functions all measured flat is marked **possible false positive**.

## How far the forecasts hold

A forecast fits the measured sizes and extrapolates. `assayer gas -check` measures beyond them with the same workload:

- slowboard TopAuthor, fitted on 10–400 posts: forecast to pass the 3B limit at ~1,273 posts. Measured: 2.67B at 1,200 and **3.13B at 1,300**, forecast error ≤ 0.2%.
- whisper home page, fitted on 10–400 identities: forecast ~5,471. Measured: 1.82B at 1,600 and **6.84B at 3,200**, so the fit underestimated by up to 76%: measured, the page passes the limit between **2,000 and 2,200** identities (see the case study). Treat a forecast as a lower bound on risk and check it at the sizes you care about.

## Scoring

Deterministic. Each category starts at 100: critical −25, high −15, medium −8, low −3. Measured cost adds: transactions O(n) −15, O(n log n) −20, O(n²) −35; getters/Render O(n) −8, O(n log n) −14, O(n²) −20; forecast to exceed the gas limit before `projectTo` −20; storage per call growing with n −15 (State). Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality, capped at 49 🔴 if any finding is critical. `report.md` lists every deduction.

