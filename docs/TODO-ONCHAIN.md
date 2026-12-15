# On-chain actions left for the owner

Nothing in this file has been sent. Every command here is for you to run from your own wallet.
The repository never holds a private key, and nothing below needs one in a file: gnokey asks for
the password, or reads it from `ASSAYER_KEY_PASSWORD` in your shell.

Section 0 is for Gno.land mainnet (`gnoland-1`). The rest run on Onyx (`onyx-1`,
`https://rpc.onyx.testnets.gno.land:443`). On both chains the Assayer board is
`gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board`. `assayer submit` and `verify`
use the mainnet board, chain id and RPC by default; add `-net onyx` for the testnet.

## 0. Deploy on mainnet (Gnome Tavern: required by 2026-12-18 01:00 UTC)

The rules now require a mainnet deployment. The organisers sent the GNOT for it to the address that
deployed on the testnet, and it arrived: `bank/balances/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex` on
`https://rpc.gno.land:443` returned `"50000000ugnot"` (50 GNOT) on 2026-12-12.

`scripts/deploy-mainnet.sh` copies what runs on Onyx to mainnet at the same paths:

- the packages `pager/v0`, `guard/v0`, the demo realms `slowboard`, `leakyvault`, `fastboard`, and
  `assayer2/board`, read from Onyx byte for byte (only the `[addpkg]` block the chain adds to
  `gnomod.toml` is dropped, so every source hash stays the same);
- board reports 1 to 5, rebuilt from the Onyx board's JSON. The script checks each one against its
  `resultHash` before sending, and sends them in order, so report N is the same report on both chains.

Each step is simulated first and broadcast only when you answer `y`. It needs the key for
`g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex`, because only that address can deploy under its namespace.

```sh
make build
PLAN=1 scripts/deploy-mainnet.sh          # optional: print every command, send nothing
scripts/deploy-mainnet.sh <your key name>  # 6 addpkg + 5 Submit, each simulated, then asks
```

**Mainnet reviews every new package (GPAS).** `addpkg` reports success, but the package is parked
until https://gpas.gno.land enables it ("passed, enabling at …", then enabled about an hour later).
The packages were uploaded on 2026-12-12 at heights up to 2233773; that day GPAS listed `pager/v0`
and `guard/v0` as passed and the board and the three demos as "in review queue". Once the board is
enabled, send the reports only (running the whole script again would upload the packages again):

```sh
scripts/check-mainnet.sh                          # read-only: which packages are live, how many reports
ONLY=reports scripts/deploy-mainnet.sh <your key name>
scripts/check-mainnet.sh                          # afterwards: 5 reports, each "same as Onyx"
```

`scripts/check-mainnet.sh` reads each package's state from `vm/qpkgmeta_json` (`live`, or `inert`
while the review is pending), the board's report count, and compares every mainnet report's package,
source hash, tool and resultHash with the Onyx report of the same id. It exits 0 only when all of it holds.

**Cost.** The same packages hold 222,183 bytes on Onyx today (`vm/qstorage`), and both chains charge
`100ugnot` per byte (`params/vm:p:storage_price`). That is about 22.2 GNOT of storage deposit, plus a
gas fee of `100000ugnot` (0.1 GNOT) per step, 11 steps. Each step caps its deposit with `-max-deposit`:
25 GNOT for the board, 5 GNOT for anything else. If a simulation fails with an insufficient fee, run
again with `GAS_FEE=200000ugnot`. A re-run skips the packages and reports that are already there.

**Check it.** Open the board on gnoweb, then re-run a report against mainnet:

```sh
open https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
scripts/reproduce.sh 2    # mainnet is the default: slowboard, deployed on mainnet too
```

The hosted app needs no change after the deploy: Mainnet is now its default network, and a link can
name the testnet with `?net=testnet` (e.g. `#/board/report/4?net=testnet`).

**Then, on DoraHacks** (My BUIDLs → Assayer → Edit → Details), add at the top and save:

```
Mainnet deployment link: https://gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
Mainnet realm or package path: gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board
```

The Realm health reports in section 1 stay on Onyx: the realms they audit are deployed there, and the
mainnet GNOT is better kept for the deploy.

## 0a. Publish the Realm health reports on mainnet (after reports 1 to 5)

`scripts/publish-health.sh mainnet deployer` fetches each realm of the Realm health batch from mainnet and
prints one `assayer submit` per realm whose deployed bytes are the ones audited. On 2026-12-15 it found 10
of the 11 with the same sha256 on mainnet as on Onyx; `gno.land/r/sys/params` has other bytes on mainnet
(`4ff959e03507…`, audited `595cdea74373…`), so the script prints an audit of the mainnet bytes first.

```bash
scripts/publish-health.sh mainnet deployer      # prints the commands; nothing is sent
```

Storage measured by submitting each report to a board on a local gnodev (2026-12-15), at 100 ugnot per byte: gov/dao 30,008 B (3.00 GNOT), demo/profile 26,904 B (2.69), gnoland/blog 24,103 B (2.41), sys/params (mainnet bytes) 22,939 B (2.29), grc20factory 22,159 B (2.22), wugnot 19,379 B (1.94), sys/cla 17,106 B (1.71), sys/users 16,340 B (1.63), sys/names 15,776 B (1.58), valopers 15,193 B (1.52), coins 14,586 B (1.46): 22.45 GNOT for all eleven, plus 0.15 GNOT of fee each. gov/dao used 78.5M gas, so the commands ask for 120M. Run the printed commands one by one. Each `submit -exec` simulates, then broadcasts; gnokey asks for the
password in the terminal. They become reports 6 and up, so run them after `ONLY=reports`.

## 0b. Deploy the sealed board (`assayer3/board`, commit-reveal)

New package, new path: `gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board`. Nothing
already on chain is uploaded again; the board imports `pager/v0`, which is live on both chains.
Measured on a local gnodev: 77,621,731 gas and 75,045 bytes (7.5045 GNOT of deposit). The script asks
for 120M gas, a 0.15 GNOT fee and at most 10 GNOT of deposit.

Onyx first, then mainnet. Each command simulates, shows the result and asks before it broadcasts:

```bash
cd ~/Downloads/Assayer/assayer
export PATH="$HOME/.cache/assayer/bin:$PATH" GNOROOT="$HOME/.cache/assayer/gno-v1.8.0"
PLAN=1 scripts/deploy-assayer3.sh onyx              # read the commands first
scripts/deploy-assayer3.sh onyx deployer            # simulate, ask, broadcast (needs Onyx GNOT)
scripts/deploy-assayer3.sh mainnet deployer         # same on gnoland-1; then wait for GPAS
```

On mainnet the package then waits for its review: <https://gpas.gno.land/?path=gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board>.
The first packages took about two hours from `addpkg` to enabled on 2026-12-12, so the mainnet step
fits before the top-up cutoff (2026-12-16 01:00 UTC) if it is sent by 2026-12-15. If it does not,
the sealed board ships on Onyx only, and the docs say so.

After it is enabled, set `sealedBoard` on the mainnet network in `cli/cmd/assayer-web/main.go` (the
hosted build) and pass `-mainnet-sealed-board` to `assayer serve`, so the app shows the switch there.

Try the flow with two wallets (window of 300 blocks is the minimum; about 18 minutes on mainnet):

```bash
assayer audit demo/r/slowboard -config demo/bench/slowboard.json -out /tmp/sb
assayer submit /tmp/sb/report.json -board gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board -window 300 -net onyx -key deployer -exec
assayer attest <id> -net onyx -key <another key> -exec      # from another wallet, before the window ends
assayer reveal <id> /tmp/sb/report.json -net onyx -key deployer -exec   # after the window
assayer open <id> -net onyx -key <another key> -exec
```

## Before you start (once)

```sh
make build                              # bin/assayer, engine 6eba2e0d9474 (assayer 0.5.0)
gnokey list                             # the key you will publish with
export ASSAYER_KEY=<your key name>      # or pass -key on each command
```

The account needs testnet GNOT: [faucet.gno.land](https://faucet.gno.land). Each Submit pays the
`-gas-fee` you pass (default `1000000ugnot`, 1 GNOT) plus a storage deposit for the bytes the report
adds; the web app asks for 3 GNOT of balance per Submit before it lets you publish.

## 1. Publish the Realm health reports (engine 0.5)

The web app's Realm health page (`#/health`) shows 11 realms deployed on Onyx, audited by
`scripts/audit-batch.sh`. The reports are committed in `docs/health/<realm>/report.json`. None of them is
on the board yet.

**Check first that you get the same reports.** A re-run changes only the `generated` timestamps:

```sh
scripts/audit-batch.sh
git diff -- docs/health cli/internal/server/web/health.json | grep '^[-+] ' | grep -v '"generated"'   # prints nothing
```

**Preview one.** Without `-exec`, `assayer submit` prints the exact `gnokey maketx call … -func Submit`
command and sends nothing:

```sh
bin/assayer submit docs/health/sys_cla/report.json
```

**Publish.** Do the three realms with measured gas first; they carry the growth curves and the
block-limit forecasts. Each command sends one transaction and prints the new report id:

```sh
bin/assayer submit docs/health/sys_cla/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/demo_profile/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/demo_defi_grc20factory/report.json -exec -key "$ASSAYER_KEY"
```

Then the eight static-only reports (rules only, no gas; their pages say why no workload was written):

```sh
bin/assayer submit docs/health/sys_users/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/gov_dao/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/sys_names/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/sys_params/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/gnoland_blog/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/gnoland_wugnot/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/gnoland_coins/report.json -exec -key "$ASSAYER_KEY"
bin/assayer submit docs/health/gnops_valopers/report.json -exec -key "$ASSAYER_KEY"
```

`-exec` runs gnokey with `-simulate test`, so a transaction that would fail is not broadcast.

**Check each one.** With `<id>` the number a Submit printed:

```sh
bin/assayer verify <id>        # re-runs the report from the deployed code; ends with REPRODUCED
```

Every Submit argument is inside the board's input limits: the longest findings string is 687 characters
(`gov/dao`), against 8,192 allowed.
