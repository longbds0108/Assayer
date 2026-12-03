# On-chain actions left for the owner

Nothing in this file has been sent. Every command here is for you to run from your own wallet.
The repository never holds a private key, and nothing below needs one in a file: gnokey asks for
the password, or reads it from `ASSAYER_KEY_PASSWORD` in your shell.

All commands run from the repository root, on Onyx (`onyx-1`, `https://rpc.onyx.testnets.gno.land:443`),
against the Assayer board `gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board`.
`assayer submit` uses that board, chain id and RPC by default.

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
