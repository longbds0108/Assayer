# Assayer in CI

## The GitHub Action

Add one step to a workflow in the repository that holds your realm:

```yaml
name: assayer
on: [pull_request]
jobs:
  audit:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: longbds0108/Assayer@v0.6.0
        with:
          path: r/myrealm            # the realm's directory
          config: bench/myrealm.json # optional: measure gas as the state grows
          fail-on: high              # critical | high | medium | low | none
```

| Input | Default | What it does |
|---|---|---|
| `path` | (required) | Realm directory in the repository, or a deployed `gno.land/r/…` path |
| `config` | none | Bench config (see [GAS.md](GAS.md)). With one, the action installs gno and measures gas offline with `gno test`; without one, only the static rules run |
| `fail-on` | `high` | The step fails when a finding is at least this severe. `none` never fails |
| `gno-version` | `v1.8.0` | gno release used for the gas runs (cached between runs) |

What it writes:

- the full report (scores, measured gas, findings with their lines) in the job summary;
- one `::error` annotation per finding at or above `fail-on`, on its file and line;
- outputs `overall` (0 to 100), `findings` (count) and `report-dir` (`report.md` and `report.json`, for
  `actions/upload-artifact` or `assayer diff`).

The action builds the CLI from its own source at the tag you pin, so the engine (and with it every
finding and score) is fixed by the tag. Static rules read the code and can be wrong; each finding names
its rule, and `assayer explain <rule>` says what to check.

The step body is [`scripts/action-run.sh`](../scripts/action-run.sh), which runs the same way outside
GitHub:

```bash
ASSAYER=bin/assayer INPUT_PATH=demo/r/leakyvault INPUT_FAIL_ON=critical scripts/action-run.sh
# assayer: overall 49, 10 finding(s); fail-on critical: 1 at or above   (exit 1)
```

This repository runs the action on its own demo realms in the `action` job of
[`.github/workflows/assayer.yml`](../.github/workflows/assayer.yml): `fastboard` with gas must pass
`fail-on: high`, and `leakyvault` must fail `fail-on: critical`.

## Regressions between commits

The `audit` job in the same workflow is a template for pull requests: it audits the realm on the head
and on the base commit, adds `assayer diff` to the job summary and fails when a function gets more than
`MAX_GAS_PCT` % more expensive, a complexity class gets worse, a new critical or high finding appears, or
the overall score drops. Set `REALM_DIR` and `BENCH` at the top.

## Other workflows here

- [`pages.yml`](../.github/workflows/pages.yml): on every push to main, rebuilds the hosted dApp and
  publishes it to `gh-pages`.
- [`watch.yml`](../.github/workflows/watch.yml): every 6 hours, audits realms newly deployed on Onyx; with
  the secrets `ASSAYER_MNEMONIC` and `ASSAYER_BOARD` it also submits them.
