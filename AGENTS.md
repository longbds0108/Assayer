# AGENTS.md: handoff for coding agents

Read this before changing anything. It holds what the code and README do not say: how the pieces fit, the rules the project lives by, the traps that already cost time, and what is left to do.

## What this is

Assayer is a pre-deploy analyzer for Gno realms (`.gno`), built for the Gnome Tavern hackathon (Gno.land × DoraHacks). The deadline is **2026-12-18 08:00 Vietnam time (01:00 UTC)**. Submission is a DoraHacks BUIDL: a public repo, a working testnet deploy, the README, a demo video and a short description. The video is still to do and the owner makes it.

It does four things:
1. **Static rules.** 21 deterministic checks: security AS-S, state AS-T, cost AS-G and quality AS-Q.
2. **Gas measurement.** It generates filetests, runs `gno test` at growing state sizes, fits the complexity and forecasts the size where a call stops fitting in the 3B gas limit.
3. **Score.** A deterministic score out of 100.
4. **On-chain board.** A board realm stores published reports; other wallets can re-run them and confirm.

There are three ways to use it:
- the CLI (`assayer`);
- a local web dApp (`assayer serve`);
- the same dApp hosted as WebAssembly at https://longbds0108.github.io/Assayer/.

Repository: https://github.com/longbds0108/Assayer (branch `main`; `gh-pages` holds the built site). License: MIT.

## Layout

| Path | What |
|---|---|
| `cli/` | Go module `assayer`. **Standard library only**: no third-party Go dependencies, ever. |
| `cli/cmd/assayer` | the CLI: audit, lint, gas, explain, review, diff, submit, watch, verify, fetch, mcp, serve, web-demos |
| `cli/cmd/assayer-web` | the server compiled to WebAssembly (`//go:build js && wasm`); `demos.json` holds the examples with their measured reports |
| `cli/internal/rules` | the rules. `analyze.go` collects state, funcs and taint; `security.go`, `state.go` and `quality.go` hold the rules; `bounds.go` recognises bounded patterns (engine 0.3); `catalog.go` holds the explain cards |
| `cli/internal/gas` | bench config, filetest generation (`offline.go`), chain runner, the fit and forecasts (`fit.go`) |
| `cli/internal/score`, `report` | scoring and the report format. `report/env.go` holds the engine hash and versions. `report.go` has `Version` = "0.3.0" |
| `cli/internal/audit` | the pipeline: Load → rules → lint → gas → cross-check → score. `Options.Package` audits an in-memory package |
| `cli/internal/server` | HTTP handlers for the dApp. `Config.Web` is the browser mode: in-memory uploads, precomputed demos, local-only endpoints refused |
| `cli/internal/server/web` | the UI: vanilla JS (`app.js`, `landing.js`), CSS, `index.html`. It is embedded into the binary, so **rebuild after editing** |
| `cli/internal/verify`, `source`, `chain`, `ai`, `mcp` | re-running board reports, fetching packages from chain, the RPC client, the optional AI review, the MCP server |
| `gno/r/assayer/board` | the board realm (Submit, Confirm, ScoreBy, Render, JSON API) |
| `gno/p/assayer/pager/v0`, `guard/v0` | helper packages, the fixes the rules point to |
| `demo/r/{leakyvault,slowboard,fastboard}` | demo realms. Trailing `// AS-xxx` comments are the golden answer key |
| `demo/bench/slowboard.json` | the demo bench config |
| `casestudy/whisper` | before/after on another team's realm: original and fixed code, the patch, reports, forecast checks, and a draft issue that has NOT been posted |
| `docs/` | `USAGE`, `RULES`, `GAS`, `BOARD`, `EVALUATION`. `docs/evaluation/` holds the verdict data and `score.py` |
| `deploy/vercel.json` | static-host config that `make web` copies into `site/` |
| `deploy/vercel-redirect/` | what `make vercel` deploys: the project's Vercel domain only redirects to the one public address, https://longbds0108.github.io/Assayer/ |
| `scripts/deploy-onyx.sh` | deploys pager, guard and board to Onyx (it asks before each broadcast) |
| `SPEC.md` | the original plan, in Vietnamese; historical |

## Commands

```bash
export GNOROOT=~/src/gno-v1.8.0 PATH=$PATH:~/go/bin   # gno, gnokey, gnodev v1.8.0 (Onyx runs 1.8)
make build        # bin/assayer
make test         # go vet + go test ./... and gno test/lint on the Gno packages. Run before every commit.
make e2e          # scripts/e2e-local.sh: everything end to end on a private gnodev, ~90 s. Run before every submission or push.
make demo         # audits the three demos and diffs slowboard vs fastboard
make chain ADENA=g1…   # gnodev with board + demos (needs ADENA for a funded wallet)
make serve        # dApp on http://127.0.0.1:8080 with the gnodev test1 key
make web          # static hosted build in site/ (wasm + UI); no gno needed
make web-demos    # re-measure the examples with gno test → cli/cmd/assayer-web/demos.json (needs gno)
python3 docs/evaluation/score.py   # recompute the evaluation numbers
```

CI (`.github/workflows`):
- `pages.yml` rebuilds the site on every push to `main` and force-pushes `gh-pages`;
- `assayer.yml` is a pull-request template plus Assayer's own tests;
- `watch.yml` runs a scheduled scan of new Onyx deployments.

## Rules of the project (do not break these)

1. **The engine hash.** `report.EngineHash()` is the sha256 of the embedded non-test sources of `rules`, `score` and `gas`; each package's `source.go` lists them in a `//go:embed` line. **Any change to those files changes the engine hash.** Changes to tests, comments in other packages, the server or the UI do not.
   - Published board reports name their engine. Reports #1–#5 use engine `1ebef02f21a1`, re-runnable from commit `4728d93`.
   - The current engine is 0.5 `6eba2e0d9474`, frozen at commit `736f90a` (0.4 `0c6637f4d889` at `eb7befe`, 0.3 `4091a6e6e3b3` at `32c3edf`).
   - If you change the rules, say so in the commit, update `docs/EVALUATION.md`, and keep the old reports verifiable at their commit.
   - When you add a rule source file, add it to that `//go:embed` line.
   - When the engine hash changes, add a line to `docs/engines.tsv` (engine → the first commit that builds it). `scripts/reproduce.sh` uses it to rebuild the engine a board report names.
2. **Evaluation honesty.**
   - `docs/EVALUATION.md` reports precision on five samples. A and B were used to design engine 0.3, C (its held-out sample) to design 0.4, and D (0.4's held-out sample, 37%) to design 0.5. E is engine 0.5's held-out sample: 80%, against 71% for 0.4 and 68% for 0.3 on the same realms.
   - **Do not tune rules on sample E and then quote E**: once you change rules after reading it, it is a development sample. The next engine needs a new sample F.
   - `docs/evaluation/run.sh <binary> <sample>` re-runs an engine on a sample from `realms.tsv`; `score.py` scores it; `rootcause.py <sample>` groups the false findings.
   - To improve rules further, follow this order:
     1. Pick a NEW sample with the stated selection rule (one `assayer watch` run over deployments not seen before; per author, the realm with the most S/T/G findings; the top ten unused authors, keeping ties at the last place). Add it to `realms.tsv`.
     2. Commit the engine.
     3. Only then read and judge the findings.
     4. Add the verdicts to `verdicts.tsv`.
     5. Save the outputs as `<sample>-engine-<hash>.txt`.
   - Never write a number in docs that `score.py` does not reproduce.
3. **Golden tests.** In `demo/r/*`, every intended finding carries a trailing `// AS-xxx` comment. `fastboard`, `board`, `pager` and `guard` must stay at zero non-quality findings. `cli/internal/rules/bounds_test.go` pins each bounded pattern next to an unbounded twin. Add a case there for every rule change.
4. **The score never depends on AI.** The AI review only explains. Findings and scores come from deterministic code.
5. **Gas numbers are deterministic** for the same gno version, engine and workload. They also depend on the package path, because the stored strings include it.
6. **The Go CLI stays standard-library only.** The UI stays vanilla JS: no framework, no build step.

## UI conventions

- The look follows the owner's own repos: the IDagent landing and app pages, and the Defi panel and box effects.
- Dark only: ink `#111015`, surfaces `#16121f` and `#1d1829`, violet `#9b5de5` for actions. **Inter Tight is the only font**, code included.
- Panels have an animated gradient ring (`.sheet::after`, `page-border-sheen`). Home cards stack sticky on scroll.
- Do not pull styles or skills from other projects unless the owner names them.
- Copy is short and plain: sentence case and active voice. UI text is English.
- Every route lives inside the app. Footer links never leave the app (owner's request). External links are kept only for Adena install, the faucet and "View on gnoweb".
- Routes: `#/` home, `#/audit`, `#/report`, `#/board`, `#/board/report/<id>`, `#/board/pkg/<path>`, `#/diff`, `#/rules`, `#/docs[/<section>]`, `#/code/<pkgpath>`.
- In `app.js`, `WEB` (`window.ASSAYER_WEB`) switches `api()` from HTTP to `window.assayerFetch` (the wasm server). `S.cfg.web` hides local-only features: re-run, gas on uploads, the dev key.
- Check every UI change in a real browser at 1440 px and 390 px wide:
  - there must be no horizontal overflow and no console errors;
  - drive it with playwright-core and the installed Chrome at `/Applications/Google Chrome.app`;
  - stub `window.adena` to test wallet flows.

## Chain facts (Onyx testnet)

- RPC `https://rpc.onyx.testnets.gno.land:443`, chain `onyx-1`. gnoweb is `https://onyx.testnets.gno.land`; the indexer is at `https://indexer.onyx.testnets.gno.land/graphql/query`.
- Gas and fees:
  - limits: 3B gas per block and per query;
  - gas price: 1 ugnot per 1000 gas;
  - storage: 100 ugnot per byte;
  - one board Submit costs about 3 GNOT in total.
- Deployer namespace `g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex`:
  - board: `gno.land/r/<ns>/assayer2/board`, the current one and the default in `TestnetBoard`;
  - helper packages: `gno.land/p/<ns>/pager/v0` and `guard/v0`;
  - demos: `gno.land/r/<ns>/{leakyvault,slowboard,fastboard}`.
- The older boards `…/board` and `…/assayer/board` are obsolete. `…/assayer/v2/board` is **broken**: a `v2` element in the middle of a realm path deploys and renders, but calls panic. Never put a version element mid-path; use names like `assayer2/board`.
- Realms are immutable. A new board version needs a new path, and the package name must equal the last path element.
- Probe the chain with the Go `chain.Client`. Shell `curl` and `gnokey query vm/qrender` gave misleading "expected <pkgpath>:<path>" errors.
- The deployer key is **not in the repo and must never be**. If a deploy is needed, ask the owner. Never commit keys, mnemonics or `.env` files.

## Gotchas already paid for

- The UI is embedded with `go:embed`: after editing `web/*`, run `make build` and restart `assayer serve`, or you are testing the old UI.
- `assayer fetch` reads real import declarations (go/parser). An earlier regex took any `"gno.land/…"` string as an import.
- In the rules, taint is by **name**, not by scope. Two variables with the same name mix their values. `strictTaint` and `declCount` guard the length-check logic; keep that in mind elsewhere.
- `isPrivilegedName` matches whole camel-case words: `Settle` is not `Set`.
- The hosted wasm is served as `assayer.wasm.gz`. The loader only gunzips when the gzip magic bytes are present, because some hosts add `Content-Encoding: gzip`.
- Board args must be printable single-line strings. Reports send the workload as canonical compact JSON (`CanonicalJSON`).
- Version strings and the chain id of a local node: commands read the chain id from the node's `/status`. Never assume `onyx-1` for a non-Onyx RPC.
- macOS shell is zsh: `$var` lists are not word-split in `for`. Use `bash -c` or explicit lists.
- Git identity is configured in the repo. Commit messages end with a `Co-Authored-By:` line for the AI that wrote them.

## Status (2026-11-29)

Done:
- CLI, dApp (local and hosted), board v2 with re-run confirmations, and engine 0.3.
- Whisper case study and evaluation on 21 realms (four samples, engines 0.2–0.4).
- Docs page in the app, static build hosted on GitHub Pages (the only public app link; Vercel redirects to it), CI green.
- `scripts/reproduce.sh` re-runs a board report with the engine it names.

Open, in priority order:
1. **Demo video**, 2–3 minutes. The owner records it. A script is in `docs/USAGE.md` ("Demo").
2. **DoraHacks BUIDL description.** It is short: what it does, the live link, the board link, the evidence.
3. **GitHub repo "About"**: website `https://longbds0108.github.io/Assayer/` and topics. The owner sets these; the CLI is not authenticated.
4. **Rule precision.** On held-out sample E, engine 0.5 still reports 14 false findings (docs/EVALUATION.md, "Still wrong"):
   - a list appended only while below a constant, then recycled (`if len(x) < Max { append }`);
   - an operator check against a function result (`caller != operatorAddr()`);
   - T03 on a list only the owner writes;
   - S09 where a malformed address harms nobody;
   - S04 with the payment check in a helper reading `unsafe.OriginSend()`.

   Fix them only with a new held-out sample F (rule 2 above). It means a new engine version.
5. Optional: post `casestudy/whisper/ISSUE.md` to the whisper authors. The owner does it from their account, never an agent.

Never push, deploy to chain, or post to external services without the owner's go-ahead. The owner writes in Vietnamese; answer in Vietnamese and keep code, comments, commit messages and UI text in English.
