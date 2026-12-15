# Using Assayer

Everything the [README](../README.md) leaves out: install, the local dApp, networks, every command, AI review, agent mode and CI.

## Install

Needs Go 1.22+. Offline gas measurement and `gno lint` also need the `gno` binary from gno **v1.8.0** (the version Onyx runs); chain mode and `submit -exec` need `gnokey`.

```bash
# gno toolchain (once)
git clone --depth 1 --branch v1.8.0 https://github.com/gnolang/gno.git ~/gno
(cd ~/gno && go install ./gnovm/cmd/gno ./gno.land/cmd/gnokey)
export GNOROOT=~/gno

# assayer
cd cli && go build -o ../bin/assayer ./cmd/assayer   # or: make build
```


## The dApp

```bash
make chain ADENA=g1your-adena-address   # gnodev with the board + demos; premines 100,000 GNOT to your Adena account
make serve                               # ./bin/assayer serve -dev-key test1 → http://127.0.0.1:8080
```

`assayer serve` is the web app: one binary, the UI is embedded. The same UI is hosted at [longbds0108.github.io/Assayer](https://longbds0108.github.io/Assayer/), where the server runs in the page as WebAssembly (`make web`): static audits of your files or of any deployed realm, the board, comparisons and Adena signing work there. Gas measurement, re-runs and the gnodev test key need the local app, because they run `gno` and `gnokey`; the hosted examples carry the gas `gno test` measured when the site was built.

- **Home** (`#/`): the landing page (Inter Tight, the ASCII field of three discs for security, state and cost, cards that stack as you scroll). Its counters are read live from the testnet board.

- **Audit**: pick a demo, drag in `.gno` files or a whole package folder, or paste a deployed path. Turn on offline gas measurement and edit the bench config (or let *Suggest from code* write one from the function signatures).
- **Report**: a hallmark score, category bars, forecasts ("TopAuthor can no longer be queried after about 1,273 items"), findings pinned to their lines with explain cards, gas charts with the fitted curve, annotated source, the score breakdown and the AI review.
- **Sign onto the board**: the report becomes a `board.Submit` MsgCall signed by your **Adena** wallet (`DoContract`). On local gnodev you can also submit with the public `test1` key the server holds (`-dev-key`; refused for any other network), or copy the `gnokey` command.
- **Board**: reads the on-chain board straight from the RPC: latest reports, each report (with "✓ matches deployed source" when the deployed code hashes to the reported source), and per-package version history with a score trend and ▲/▼ gas between versions.
- **Compare**: any two assays (this session's or board reports by id): score deltas, gas per function, complexity changes, fixed/new findings, regression verdict.
- **Rules**: all 21 rules with their cards, searchable.

### Networks

The server reads every chain ID from its RPC `/status` at startup (testnet IDs change with each testnet):

| In the app | RPC | Chain ID (today) | Board | Funds |
|---|---|---|---|---|
| Local gnodev | `127.0.0.1:26657` (`-local-rpc`) | `dev` | `gno.land/r/assayer/board` (`-local-board`) | `make chain ADENA=g1…`, or the wallet dialog's *Send 10,000 local GNOT* (needs `-dev-key`) |
| Testnet | `https://rpc.onyx.testnets.gno.land:443` | `onyx-1` | the Assayer board (`…/assayer2/board`), or yours with `-testnet-board` | [faucet.gno.land](https://faucet.gno.land) |
| Mainnet | `https://rpc.gno.land:443` | `gnoland-1` | the Assayer board (`…/assayer2/board`, same path as on Onyx), or yours with `-mainnet-board` | no faucet |

**Which network the app opens on.** The hosted app lists Mainnet first and the Onyx testnet second.
A new visitor starts on Mainnet once the mainnet board answers, and on Onyx until then (mainnet
parks every new package until its review at [gpas.gno.land](https://gpas.gno.land) enables it).
A choice made in the network menu is remembered. A link can name the network at the end of the hash,
e.g. `#/board/report/4?net=testnet` or `#/board?net=mainnet`. Board pages show a badge with the
network and chain id, and a link to the same page on the other network.

**Adena on gnodev.** Adena has no `dev` network built in. When you sign on *Local gnodev* the app asks Adena to switch to `dev` and, if needed, to add it (`AddNetwork` with RPC `http://127.0.0.1:26657`); you can also add it by hand in Adena under *Settings → Change Network → Add Custom Network*. A board submission costs about 3 GNOT: the gas fee (at least 1 ugnot per 1000 gas) plus the storage deposit (100 ugnot per byte; one slowboard report locks about 1.7 GNOT). The wallet dialog shows your balance and how to top it up.

**Testnet deploy (your own board).** Every account owns `gno.land/r/<its g1 address>/…` with nothing to register (a name like `gno.land/r/<name>/…` must be registered on chain first). Fund the key at the faucet, then:

```bash
scripts/deploy-onyx.sh <your-g1-address> <gnokey-key>   # reads the chain id, simulates, asks before each broadcast
./bin/assayer serve -testnet-board gno.land/r/<your-g1-address>/board
```

The server listens on localhost by default: audits run uploaded code in the GnoVM on your machine.

Assayer's MCP server pairs well with [gnomcp](https://mcp.gno.dev) (the gno.land MCP server): gnomcp reads and deploys realms, Assayer audits them before you do.


### Hosting the browser build

The app's public address is **https://longbds0108.github.io/Assayer/**. `pages.yml` rebuilds it with `make web` on every push to main and publishes it to the `gh-pages` branch.

`make web` writes a static site to `site/`: no server, no environment variables, no rewrites (the app routes with `#/…`). The browser talks to the Onyx RPC directly and signs with Adena, which works on any https origin. To host your own copy, serve `site/` from any static host; `site/vercel.json` (from `deploy/vercel.json`) is ready for Vercel (`npx vercel deploy site --prod`). The loader accepts `assayer.wasm.gz` whether or not the host adds `Content-Encoding: gzip`.

The project's own Vercel domain only redirects to the GitHub Pages address, so there is one link to share. The Vercel project builds from `main`, and the root `vercel.json` makes every such build that redirect; `make vercel` deploys the same thing by hand.

## Checking everything before a submission

```bash
scripts/e2e-local.sh        # or: make e2e
```

One command, about a minute and a half, and nothing leaves the machine. It builds gno, gnokey and gnodev v1.8.0 into `~/.cache/assayer` the first time, then:

0. runs `make test`;
1. starts a gnodev chain (port 36657) with the board and the demos, and creates three new wallets funded with local GNOT;
2. has one wallet audit slowboard with gas and publish it (`board.Submit`);
3. has a second wallet re-run it from the deployed code and confirm it (`board.Confirm`);
4. checks that the board refuses the publisher confirming its own report, a confirmation with an altered result, and a second confirmation from the same wallet;
5. runs `scripts/reproduce.sh` from a third wallet;
6. reads `ScoreBy` and `ConfirmationCount` as another realm would;
7. drives the dApp in Chrome: the re-runs shown on the board, the re-run button, an audit published with the local key, the wallet balance read from the chain, and the `board.Submit` Adena is asked to sign;
8. builds and serves the hosted WebAssembly app and checks that it loads, audits, carries the examples' gas and shows its pages.

It prints PASS or FAIL per check and exits non-zero on any failure. The logs stay in the run folder it prints. `E2E_SKIP_UNIT=1` skips step 0 and `E2E_SKIP_UI=1` skips steps 7–8; `$CHROME` points at another Chrome.

## Commands

| Command | What it does |
|---|---|
| `assayer audit <dir \| gno.land/r/...> [-config bench.json] [-gas offline\|chain\|none] [-out dir]` | Everything: static rules, `gno lint`, gas (when a config is given), cross-check, scores → `report.md` + `report.json` |
| `assayer lint <dir \| path> [-fail-on high] [-json]` | Static rules only (fast, no gno needed); `-fail-on` for CI |
| `assayer gas -config bench.json [-mode offline\|chain] [-check 800,1200]` | Gas only; `-check` measures beyond the fitted sizes and prints the forecast error |
| `assayer explain [RULE]` | Explain card: risk, attacker's view, what to check, fix (`explain` alone lists all rules) |
| `assayer review report.json` | AI review → `review.md` / `review.json` (explain cards when no API key) |
| `assayer diff old.json new.json [-max 10]` | Regression check: gas +max %, worse complexity, new critical/high finding, lower score → exit 1 |
| `assayer submit report.json [-exec] [-key k] [-board path] [-net mainnet\|onyx]` | Post to the board with the workload and engine version (prints the `gnokey` command unless `-exec`). Default: the Assayer board on **mainnet** (`gnoland-1`); `-net onyx` for the testnet, or `gno.land/r/assayer/board` when `-remote` is a local node |
| `assayer verify <id> [-dir src] [-net mainnet\|onyx] [-confirm [-exec -key k]]` | Re-run a published report (default: the mainnet board): fetch the deployed code, check its hash, repeat the audit with the published workload, compare byte for byte; `-confirm` records the attestation on chain |
| `assayer attest <id> [-dir src] [-addr g1…] [-exec -key k]` | Sealed board (`assayer3`): re-run a report while its result is hidden and send `sha256(result, your address)`; default board and network: the sealed board on Onyx |
| `assayer reveal <id> report.json [-exec -key k]` | Sealed board: publish your result after the window, with the salt `submit` kept in `report.json.salt` |
| `assayer open <id> [-exec -key k]` | Sealed board: after the reveal, count your attestation (only if it matches) |
| `assayer fetch gno.land/r/... <dir>` | Save a deployed package and its on-chain imports byte for byte, as a workspace you can measure offline |
| `assayer watch [-max 10] [-submit]` | Audit packages newly deployed on Onyx (tx-indexer), optionally submit |
| `assayer mcp` | MCP server over stdio for coding agents |
| `assayer serve [-addr 127.0.0.1:8080] [-dev-key test1] [-testnet-board …] [-mainnet-board …]` | The web dApp (see above) |

**Sealed results.** `assayer submit report.json -board gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board [-window blocks]` sends only a commitment; keep `report.json.salt` until you run `assayer reveal`. How it works and what it proves: [BOARD.md](BOARD.md#sealed-results-assayer3board-commit-reveal).

**Networks on the command line.** Every command that reads the chain takes `-net mainnet|onyx` (or
`ASSAYER_NET`), which sets `-remote` and `-chainid`. `submit` and `verify` default to mainnet.
`audit`, `fetch` and `gas` read Onyx by default, because the evaluation samples
(`docs/evaluation/realms.tsv`) and the Realm health batch are realms deployed there; add `-net mainnet`
to read mainnet.

A target that starts with `gno.land/` is fetched from the chain (`vm/qfile`, default Onyx `https://rpc.onyx.testnets.gno.land:443`, override with `-net` or `-remote`), so you can audit deployed realms too:

```bash
assayer audit gno.land/r/gnoland/blog
```

### Hackathon realms

`scripts/audit-hackathon.sh` audits every realm listed in `docs/hackathon/realms.txt` (one package path per
line, then `mainnet` or `onyx`, then an optional bench config) from the chain it is deployed on. It writes
`docs/hackathon/<realm>/report.{json,md}`, a draft issue for the realm's authors in
`docs/hackathon/<realm>/issue.md` (nothing is posted) and a table of all of them in `docs/hackathon/SUMMARY.md`.
A realm that cannot be fetched is listed there with the error. `scripts/audit-hackathon.sh gno.land/r/x/y`
audits just the realms given.

### Realm health (a batch of deployed realms)

`scripts/audit-batch.sh` fetches the realms listed in `scripts/batch/realms.tsv` from Onyx and audits
each one. A realm with a workload in `scripts/batch/` gets its gas measured; for the others, the list
says why no workload was written. The script writes `docs/health/<realm>/report.{json,md}` and
`cli/internal/server/web/health.json`, which the dApp shows on its Realm health page (`#/health`). To add a
realm, add a line to `realms.tsv` (and a bench config if its writes can be driven) and run the script
again. The page's *On mainnet* column is checked live when it opens: the app fetches each realm from mainnet, hashes it and says whether mainnet runs the audited bytes (on 2026-12-15: 10 of 11; `sys/params` differs), with a link to the realm's report on the mainnet board once there is one. Publishing these reports to the board is a step for the owner: `scripts/publish-health.sh mainnet` prints the commands, see [TODO-ONCHAIN.md](TODO-ONCHAIN.md).


## AI review

```bash
export ANTHROPIC_API_KEY=…   # Claude (default model claude-opus-5-5, structured JSON output)
# or
export GROQ_API_KEY=…        # free tier, OpenAI-compatible (default llama-3.3-70b-versatile)
assayer review report.json
```

`ASSAYER_MODEL` overrides the model; `ASSAYER_OPENAI_BASE_URL` points the OpenAI-compatible path elsewhere. The AI gets the numbered source, the findings and the measured gas, and returns a summary, a false-positive opinion and a short diff per finding, and optimizations citing the numbers. Its answer is matched back to the existing findings by index (extra ones dropped, missing ones filled from the explain card) and the output is labeled **AI-generated**. Without a key, `review` prints the explain cards.


## Agent mode (MCP)

```bash
claude mcp add assayer -- /path/to/bin/assayer mcp
```

Tools: `audit_dir`, `audit_realm`, `estimate_gas`, `explain_rule`. A coding agent can then audit a realm before deploying it and look up the fix for any finding.


## CI

- [`.github/workflows/assayer.yml`](../.github/workflows/assayer.yml): template for pull requests. Audits the realm on the head and base commits, writes the report and the diff to the job summary and fails on a regression. Set `REALM_DIR` and `BENCH`.
- [`.github/workflows/pages.yml`](../.github/workflows/pages.yml): on every push to main, rebuilds the hosted dApp (`make web`) and publishes it to the `gh-pages` branch.
- [`.github/workflows/watch.yml`](../.github/workflows/watch.yml): every 6 hours, audits realms newly deployed on Onyx; with secrets `ASSAYER_MNEMONIC` and `ASSAYER_BOARD` it also submits them.


## Demo (2–3 minutes)

```bash
assayer audit demo/r/leakyvault            # 🔴 49: anyone can drain the vault, balances go negative, each with its line
assayer explain AS-S01
assayer audit demo/r/slowboard -config demo/bench/slowboard.json -out old
                                            # AddPost O(n), TopAuthor O(n²) breaks at ~1,273 posts; static + measured agree
assayer review old/report.json              # AI: move to avl.Tree + pager
assayer audit demo/r/fastboard -config demo/bench/slowboard.json -out new
assayer diff old/report.json new/report.json   # total gas −99%, 10 findings fixed
assayer submit new/report.json -exec -key <key>
```

Note: `diff` honestly reports that fastboard's `Like` costs more than slowboard's at n=400 (141k vs 17k gas). The bench never grows slowboard's `likes` map, while fastboard reads the post from a 400-entry tree. That is what the numbers say, and it shows `diff` catching a real per-function regression.


## Layout

| Path | What |
|---|---|
| `gno/p/assayer/pager/v0` | bounded pagination over `avl.Tree`, the fix for AS-G01/G02 |
| `gno/p/assayer/guard/v0` | `OnlyOwner`, `SafeSub`, `RequireMaxLen`, `RequireValidAddr`, … |
| `gno/r/assayer/board` | on-chain report board |
| `demo/r/leakyvault` | deliberately buggy vault (security rules) |
| `demo/r/slowboard` | deliberately expensive guestbook (state and cost rules) |
| `demo/r/fastboard` | slowboard fixed, same API |
| `cli/` | the `assayer` CLI, Go standard library only: `source`, `rules`, `gas`, `score`, `report`, `audit`, `ai`, `chain`, `mcp`, `server` |
| `cli/internal/server/web` | the dApp UI (vanilla JS, embedded into the binary) |
| `cli/cmd/assayer-web` | the server compiled to WebAssembly for the hosted dApp (`make web`), with the examples' measured reports in `demos.json` |
| `docs/evaluation` | the evaluation data: engine outputs on 15 realms, every verdict, the scoring script |

Tests: `make test` runs the Go tests (golden rule test, fit, real offline bench when `gno` is installed, MCP, scoring, diff) and `gno test` on every Gno package.

