# Changelog

Engine versions (the rules, scoring and gas analysis that decide a report) are listed with their commits in
[docs/engines.tsv](docs/engines.tsv). A release can change the tool without changing the engine; v0.6.0
keeps engine 0.5 (`6eba2e0d9474`), so every report it writes has the same findings, scores and gas as v0.5.0.

## v0.6.1 · 2026-12-15

- The sealed board `assayer3/board` is deployed on mainnet (`gnoland-1`). The hosted app shows the *Sealed
  results* switch on mainnet (it was set for Onyx, where `assayer3` is not deployed), `assayer serve`
  sets it for mainnet by default, and `attest`, `reveal` and `open` default to mainnet.

## v0.6.0 · 2026-12-15

**On Gno.land mainnet.**
- The board `assayer2/board`, `pager/v0`, `guard/v0` and the demo realms `slowboard`, `leakyvault`,
  `fastboard` are deployed on `gnoland-1` at the same paths as on Onyx, byte for byte
  (`scripts/deploy-mainnet.sh`). `scripts/check-mainnet.sh` reads mainnet and compares reports 1 to 5 with
  Onyx field for field.
- The app opens on mainnet once the mainnet board answers, and names the network on every board page, with
  a link to the same page on the other network. `submit`, `verify` and `scripts/reproduce.sh` default to
  mainnet; `-net onyx` (or `ASSAYER_NET=onyx`) selects the testnet.

**Attestations.**
- The app and the CLI say *attested by N other wallets*, not *reproduced*, and say what an attestation on
  `assayer2` shows: the result is public once submitted, so it shows agreement, not an independent re-run.
- New sealed board `gno/r/assayer3/board` (commit-reveal with a salt): the result stays hidden while other
  wallets attest with `sha256(result, their address)`, then the submitter reveals and each attestation is
  opened and counted only if it matches. CLI `submit -board …/assayer3/board`, `attest`, `reveal`, `open`;
  the app switches between *Open results* and *Sealed results*. Tested (gno tests, hash vectors shared with
  Go, e2e on a local chain); deployed on mainnet in v0.6.1.

**Tools.**
- `assayer init <dir>` writes a starter bench config from the realm's exported functions.
- GitHub Action (`action.yml`): `path`, `config`, `fail-on`; the report goes to the job summary, findings
  at or above `fail-on` become annotations and fail the step. Docs: [docs/CI.md](docs/CI.md).
- [docs/MCP.md](docs/MCP.md): the MCP server for coding agents in three steps.
- `scripts/audit-hackathon.sh` audits the realms listed in `docs/hackathon/realms.txt` and drafts an issue
  for each; `scripts/publish-health.sh` prints the commands that publish the Realm health reports to a
  board, only for realms whose deployed bytes are the ones audited.
- Realm health shows, live, whether mainnet runs the audited bytes (10 of 11 on 2026-12-15).
- `-exec` lets gnokey ask for the password in the terminal when `ASSAYER_KEY_PASSWORD` is not set.

## v0.5.0 and earlier

Engines 0.2 to 0.5, the evaluation on 35 realms by other builders, the Onyx board and its reports 1 to 5,
the arobi-whisper case study and the hosted app. See the git history and
[docs/EVALUATION.md](docs/EVALUATION.md).
