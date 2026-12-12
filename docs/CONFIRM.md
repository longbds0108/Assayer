# Confirm a board report from your own wallet

A report on the Assayer board is a claim by the wallet that published it. It counts as reproduced only when
**another** wallet re-runs it and records `board.Confirm`, and the board accepts that only if the re-run hashes
to the same bytes. This page takes you from nothing to a confirmation on Onyx. Copy each block as it is.

The example is report [#4](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4):
`arobi-whisper` as deployed, measured with engine 0.2.

**Time.** Step 1 took 84 seconds from empty caches: a fresh clone, gno 1.8.0 and gnokey built from source,
the engine built from its commit, then the re-run. With the caches warm, the re-run took 26.9 seconds.
Steps 2 to 4 are a key, a faucet request and one transaction.

**You need** git and Go 1.22 or newer (`go version`). Nothing else: the script installs gno 1.8.0 and gnokey
into `~/.cache/assayer` if they are missing, and changes nothing outside it. If `gno` is already on your
`PATH` with `GNOROOT` set, the script uses that one, and it must be v1.8.0, the version Onyx runs.

## 1. Re-run the report (no wallet yet)

```sh
git clone https://github.com/longbds0108/Assayer && cd Assayer
scripts/reproduce.sh 4 -net onyx
```

This guide uses Onyx, where the faucet gives free GNOT. The same report has the same id on the mainnet
board; without `-net onyx` the script reads mainnet.

It reads report #4 from the board, builds the engine the report names (from the commit in `docs/engines.tsv`),
fetches the deployed code, measures it again and compares. The last line must be:

```
REPRODUCED: the re-run gives the identical result (sha256 b189b172bf97a69c…).
```

If it says `NOT REPRODUCED`, stop here: there is nothing to confirm, and the lines above it show what differs.

## 2. Make a key

```sh
export PATH="$HOME/.cache/assayer/bin:$PATH"   # gnokey, installed by step 1 if you did not have it
gnokey add confirmer                            # choose a password; write the mnemonic down
gnokey list                                     # shows confirmer's address, g1…
```

Use a key you made yourself. The wallet that published the report cannot confirm it.

## 3. Get testnet GNOT

Open [faucet.gno.land](https://faucet.gno.land) and choose **Onyx Faucet** (chain `onyx-1`). Paste the `g1…`
address into *Enter your wallet address*, keep *100 $GNOT*, tick the captcha and press **Request drip**.
Check that it arrived:

```sh
gnokey query bank/balances/<your g1 address> -remote https://rpc.onyx.testnets.gno.land:443
```

A confirmation pays a gas fee of 1 GNOT (`1000000ugnot`) and a storage deposit for the address it records.

## 4. Re-run and confirm

```sh
read -s ASSAYER_KEY_PASSWORD && export ASSAYER_KEY_PASSWORD   # the key's password, kept out of your history
scripts/reproduce.sh 4 confirmer -net onyx
```

The same re-run happens first. Only if the result is identical does the script send `board.Confirm` from
`confirmer`, simulated before it is broadcast. It ends with:

```
confirmed: report 4 now has 1 independent re-run(s)
```

The count is however many wallets have confirmed it, yours included.

## 5. See it

- On the board's gnoweb page, the [report](https://onyx.testnets.gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board:report/4)
  now says *Re-run and confirmed by 1 other wallet(s) with the identical result.*
- In the [app](https://longbds0108.github.io/Assayer/#/board/report/4?net=testnet), *Attestations* shows *Attested by 1 other wallet*.

What this proves, and what it does not: On `assayer2` an attestation does not prove an independent re-run: once a report is submitted its result is public, so a wallet could send the same result without computing it. The script re-runs before it attests, so your own attestation is backed by your re-run; the board cannot tell.

## Other reports

`scripts/reproduce.sh <id>` works for any report whose source is the deployed code: #1 to #4 on the board
today. Report #5 measured a fix that is not deployed, so it re-runs from the fixed source in this repository:

```sh
scripts/reproduce.sh 5 -net onyx -dir casestudy/whisper/fixed/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper
scripts/reproduce.sh 5 confirmer -net onyx -dir casestudy/whisper/fixed/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper
```

How the board decides, and what a confirmation does and does not prove: [BOARD.md](BOARD.md).
