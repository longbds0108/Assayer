# Demo video script (2 minutes)

Every number said or shown below is what the app and the commands print today (engine 0.5 for the app,
engine 0.2 for board reports #4 and #5, gno 1.8.0). Record at 1440×900. Total: 2:00.

## Before recording

```sh
make build
scripts/reproduce.sh 4 -net onyx     # once, so the engine for report #4 and gno 1.8 are already cached
```

Open three tabs:
1. `https://longbds0108.github.io/Assayer/#/audit`
2. `https://longbds0108.github.io/Assayer/#/board/report/4` (the app reads report #4 from the board on Onyx)
3. A terminal in the repository root, font large enough to read on a phone.

## 0:00–0:30 · A call that breaks

**Screen.** Tab 1. Open `#/try/slowboard` (or keep *slowboard* selected and press *Run audit*). The report
opens on **Measured gas**. Point at the `TopAuthor` row, then at the forecast box above the tabs.

**Voice.** "This is slowboard, a guestbook. Assayer ran it with gno test at five state sizes, up to 400 posts.
`TopAuthor` grows as n squared: 296.7 million gas at 400 posts. Extrapolated, it stops fitting in a block after
about 1,273 posts; measured at 1,300, it really costs 3.13 billion. Past that, nobody can call it, and a deployed
realm can't be patched."

**On screen, must be readable:** `TopAuthor · query · O(n²) · 296.7M · 1,273 items`.

## 0:30–1:05 · The same check on another team's realm, on chain

**Screen.** Tab 2, board report #4. Show the line "Source matches the deployed code", then the gas table
(`Render: · O(n log n) · 151.32M at 400`). Then open report #5 (change the URL to `#/board/report/5`):
`Render: · O(log n) · 4.18M at 400`.

**Voice.** "Here is the same measurement on a realm by another team, arobi-whisper, published to the Assayer
board on Onyx. The source hash matches the deployed code. Its home page costs 151.32 million gas at 400
identities and grows as n log n. Report 5 is a one-change fix measured with the same workload: 4.18 million
gas, log n. Measured further, the original page costs 2.77 billion gas at 2,000 identities and 3.32 billion at
2,200: over the limit."

## 1:05–1:45 · Anyone can re-run it

**Screen.** Tab 3. Type and run:

```sh
scripts/reproduce.sh 4 -net onyx
```

With the engine already cached it took 26.9 s on the machine these numbers come from. Speed up the middle
(the filetests running) and show the last lines at normal speed:

```
  source matches the deployed code: yes (e736c1925a49b3e9)
  same engine: yes · scores identical: yes · findings identical: yes
  gas SendMessage            published 4.94M O(n)   re-run 4.94M O(n)   identical
  gas RegisterIdentity       published 1.73M O(n)   re-run 1.73M O(n)   identical
  gas Render:                published 151.32M O(n log n) re-run 151.32M O(n log n) identical

REPRODUCED: the re-run gives the identical result (sha256 b189b172bf97a69c…).
```

Put a caption on the speed-up: "sped up: building the engine and running the filetests".

**Voice.** "The report names its engine. This script builds that engine from its commit, fetches the deployed
code, measures it again and compares byte for byte. Same gas to the unit: reproduced. With a key added, the
same command confirms the report on chain from your wallet. The board only counts a confirmation from another
wallet, and only when the result is identical."

## 1:45–2:00 · Close

**Screen.** Tab 1, `#/health` (Realm health), scroll the table once. End on the README's 2-minute tour.

**Voice.** "The same audit runs on popular realms on Onyx. The rule findings are advisory; the measured gas is
the result. Assayer: know when your realm breaks, before you deploy it."
