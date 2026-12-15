# Demo video script (2 minutes 30)

Five parts: audit, forecast, compare, publish to mainnet, another wallet attesting. Every number below was
printed by the app or a command on 2026-12-15 (engine 0.5, gno 1.8.0), except the ones written as `<…>`:
those come from your own terminal while you record, so read them off the screen. Record at 1440×900.

## Before recording

```sh
make build
export PATH="$HOME/.cache/assayer/bin:$PATH" GNOROOT="$HOME/.cache/assayer/gno-v1.8.0"
scripts/check-mainnet.sh            # all packages live, reports 1 to 5 on mainnet
bin/assayer audit demo/r/slowboard -config demo/bench/slowboard.json -out /tmp/old -q
bin/assayer audit demo/r/fastboard -config demo/bench/slowboard.json -out /tmp/new -q
```

For the attestation you need a second key with a little GNOT on the chain you use (see part 5).

Tabs:
1. `https://longbds0108.github.io/Assayer/#/try/slowboard`
2. `https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board` (gnoweb, mainnet)
3. A terminal in the repository root, font large enough to read on a phone.

## 0:00–0:25 · Audit

**Screen.** Tab 1. The audit runs in the browser and opens on the verdict: 64 of 100, *Fix before deploying*,
2 high, 6 medium, 2 low. Open **Advisory findings** for two seconds, then **Measured gas**.

**Voice.** "This is slowboard, a guestbook realm, before deploy. Assayer reads the code with 21 rules, and,
more important, runs it with gno test at five state sizes, from 10 to 400 posts."

## 0:25–0:55 · Forecast

**Screen.** The *When calls stop fitting in a block* box, then the `TopAuthor` row and its curve.

**Voice.** "`TopAuthor` grows as n squared: 296.7 million gas at 400 posts, 1.48 million more for every post.
Extrapolated, it stops fitting in a block after about 1,273 posts; measured at 1,300 it costs 3.13 billion.
After that nobody can call it, and a deployed realm cannot be patched."

**Must be readable:** `TopAuthor · query · O(n²) · 296.7M · 1,273 items`.

## 0:55–1:25 · Compare

**Screen.** Terminal:

```sh
bin/assayer diff /tmp/old/report.json /tmp/new/report.json
```

```
| TopAuthor | O(n^2) → O(1) | 296.7M | 23.2k | ▼ -100.0% |
| Render:   | O(n) → O(log n) | 117.48M | 2.17M | ▼ -98.1% |
| Like      | O(1) → O(log n) | 17.3k | 141.3k | ▲ +716.6% |
| **total** |  | 414.95M | 3.04M | **▼ -99.3%** |
```

**Voice.** "fastboard is the fix: the posts move into avl trees and the top author is kept as a counter.
Same workload: TopAuthor drops to 23.2 thousand gas, constant. The total drops 99.3 percent. And the diff
says what got worse: Like is now 141 thousand instead of 17, because it writes to a tree. In CI this exits 1
on that regression, so the trade-off is a decision, not a surprise."

## 1:25–1:55 · Publish to mainnet

**Screen.** Terminal. Publish the Realm health report of `gno.land/r/sys/cla`, a realm whose mainnet bytes are
the ones audited (`scripts/publish-health.sh mainnet` lists them):

```sh
bin/assayer submit docs/health/sys_cla/report.json -net mainnet -gas-fee 100000ugnot -key deployer -exec
```

Type the password when gnokey asks (it is not shown). Show the line
`submitted gno.land/r/sys/cla: gas used <…>, storage <…> bytes, result <id> int`, then Tab 2, reload, and open
`:report/<id>`.

**Voice.** "Publishing puts the result on Gno.land mainnet: the source hash, the engine, the gno version, the
workload and the gas per function. The board stores what this wallet claims; it does not re-run anything.
That is what other wallets are for."

## 1:55–2:30 · Another wallet attests

**Screen.** Terminal, with a second key:

```sh
scripts/reproduce.sh <id> <second-key>      # mainnet board, assayer2
```

Speed up the middle (building the engine, running the filetests) with a caption "sped up". Show the end:
`REPRODUCED` and the line that records it on chain (the engine's own build, from commit `736f90a`, still words it `confirmed: report <id> now has 1 independent re-run(s)`). Then reload the report
in the app: *Attested by 1 other wallet*, and the note under it.

**Voice.** "A second wallet re-runs the report with the engine it names, on the code that is deployed, and
gets the same bytes. Its attestation is on chain. On this board the result was already public, so the app
says exactly that: it shows the other wallet sent the same result, not that it computed it. The sealed board,
assayer3, closes that gap: the result stays hidden while other wallets attest. Assayer: know when your realm
breaks, before you deploy it."

If the sealed board is deployed by then (`docs/TODO-ONCHAIN.md`, 0b), use it instead for this part:
`bin/assayer submit … -board …/assayer3/board -window 300`, `bin/assayer attest <id>` from the second key,
then after the window `bin/assayer reveal` and `bin/assayer open`. That takes at least 300 blocks (about 18
minutes on mainnet), so record it in two takes.
