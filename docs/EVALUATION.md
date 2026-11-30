# How accurate is Assayer on code it was not written for?

The golden tests (`cli/internal/rules/rules_test.go`, `bounds_test.go`) check the rules against code written for them. That proves the rules do what they were written to do; it says nothing about precision on other people's code. This page does, for the security, state and cost rules (AS-S, AS-T, AS-G).

## Result

Twenty-one realms deployed on Onyx by other builders, in four samples. Precision = findings judged true / all findings. Each engine is scored on every sample, but only one sample per engine is **held out**: it was chosen and read only after that engine was frozen.

| Sample | Realms | Engine 0.2 (`1ebef02f21a1`) | Engine 0.3 (`4091a6e6e3b3`) | Engine 0.4 (`0c6637f4d889`) |
|---|---|---|---|---|
| A | 5 | 14 / 32 (44%) | 15 / 15 (100%) | 15 / 15 (100%) |
| B | 5 | 25 / 58 (43%) | 25 / 33 (76%) | 25 / 33 (76%) |
| C | 5 | 12 / 33 (36%) | **12 / 21 (57%)** held out | 11 / 11 (100%) |
| D | 6 | 28 / 98 (29%) | 24 / 75 (32%) | **24 / 59 (41%)** held out |

**The honest numbers are the held-out ones: 57% for engine 0.3 (on C) and 41% for engine 0.4 (on D).** The other cells flatter each engine, because those samples were read while designing it. D is a harder sample than C. On the same six realms, engine 0.4 is 41% against 32% for 0.3 and 29% for 0.2.

- **What engine 0.4 fixed, measured on D.** The security rules and T02 now flag functions only a trusted caller can reach correctly. On D, their false findings fell from 24 (engine 0.3) to 8, with no true finding lost: S09 went from 11 false to 1, and T02 from 7 false to 2.
- **What still goes wrong.** Most of what remains is G01 on one realm (`charterbook/fund`, 2 true out of 20). It uses bounded patterns the engine does not yet recognise:
  - a list that refuses new entries at a constant (`if len(x) >= Max { panic }`), rather than one trimmed after each append;
  - a list written only in `init`;
  - a reverse walk that stops at the first entry of an earlier period;
  - a map keyed only by the fund's service providers.

  Without that realm, engine 0.4 is right on 22 of 39 findings on D (56%).
- **Recall.** Engines 0.3 and 0.4 miss four true G03 findings on D that engine 0.2 had. Each is a `+=` loop running up to a state counter (`for i := 1; i < nextWork; i++`), which the G03 rewrite in 0.3 no longer treats as growing. Precision cannot show this; it is listed below as a known gap.

No finding judged true under engine 0.3 disappeared under 0.4 on samples A, B or D. On C, one did, by design: an S09 finding on an admin-only setter. One G03 finding in arena3 moved from line 404 to line 411 of the same function between 0.2 and 0.3.

Held-out sample D, per rule, engine 0.4 (true/false):

| Rule | T01 | G01 | G02 | G03 | T02 | S03 | S04 | S08 | S09 |
|---|---|---|---|---|---|---|---|---|---|
| true/false | 10/5 | 12/19 | 0/1 | 1/1 | 1/2 | 0/4 | 0/1 | 0/1 | 0/1 |

Held-out sample C, per rule, engine 0.3 (true/false): T01 4/0, G01 4/2, G02 1/0, G03 1/0, T02 1/2, S09 1/1, S03 0/1, S04 0/2, T04 0/1.

## Method

- **Samples.** A is the five realms of the first evaluation (2026-11-28), picked from `assayer watch` output for having state or cost findings. For B and C the selection rule was fixed before any code was read. From one `assayer watch -max 60` run over the newest Onyx deployments:
  1. for each author, take the realm with the most S/T/G findings;
  2. rank the authors by that count;
  3. B is the top five authors, excluding A's authors;
  4. C is the next five.
  5. D was chosen by the same rule after engine 0.4 was frozen (commit `eb7befe`). It comes from a new `assayer watch` run over the deployments made since the previous one, excluding the authors of A, B and C. Two authors tied for fifth place, and both were kept, so D has six realms.
- **Run.** `assayer lint <dir> -json` on the exact deployed bytes (`assayer fetch`), with each engine. The outputs are in [`evaluation/`](evaluation/) (`<sample>-engine-<hash>.txt`).
- **Scope.** Every AS-S, AS-T and AS-G finding. The quality findings (no tests, no README, missing doc comments) are checks of fact and are left out.
- **Verdict.** Each finding was read against the code by the Assayer author, not by the realms' authors. *True* means the pattern is there and matters as the message says. *False* means one of three things:
  - the code already handles it;
  - the cost is bounded, so it does not matter;
  - only a trusted caller (admin, GovDAO, oracle) can reach it, and an untrusted caller cannot cause the stated harm.

  All 125 verdicts are in [`evaluation/verdicts.tsv`](evaluation/verdicts.tsv), each with its reason. [`evaluation/score.py`](evaluation/score.py) recomputes every number on this page from those files.

## What changed in engine 0.3

Each change came from a false finding in A or B:

| Rule | Was wrong because | Now |
|---|---|---|
| AS-T02 | the length check sat in a helper (`cleanName`), an imported validator (`ValidateKeyHex`, `ParseDigest`) or on a derived local (`rs := []rune(s); len(rs)`) | follows the argument into local helpers three calls deep, accepts imported validator calls and checks on derived locals; a record looked up by the argument (`mustResolve(to)`) is not the argument |
| AS-G03 | the string was a fresh local per iteration, or the loop ran a fixed number of times | fires only in loops whose trip count grows with state (a state collection, an Iterate callback on one, or the result of a local function that walks one), on strings declared outside the loop |
| AS-S01 | coins went to addresses stored in state (refunds, payouts to stored seats) | only when the caller picks the recipient or the amount, followed through helpers |
| AS-S03 | the amount was read back from state through a local lookup (`q := mustOpen(id); q.Reward`) | values from local functions that read state are stored data, not the caller's |
| AS-S06 | `Settle` matched the privileged word `Set` | whole camel-case words only |
| AS-S08 | the assertion followed `if v == nil`, sat inside `if tree.Has(k)`, or was on an Iterate callback value | those are skipped |
| AS-T01, AS-G01, AS-G02 | the collection was a fixed array, a literal list never written, or a slice trimmed to a constant after each append; the loop ran in `init`; the loop stopped after a constant number of rounds | those are bounded and skipped (a queue that pops when non-empty is not a cap) |

[`bounds_test.go`](../cli/internal/rules/bounds_test.go) pins each of these, next to an unbounded twin that must still be reported.

## What changed in engine 0.4

Each change came from a false finding in sample C:

| Rule | Was wrong because | Now |
|---|---|---|
| AS-T02, AS-T04, AS-S09 | only a trusted caller (admin, GovDAO, oracle, role) reaches the code | functions that panic unless the caller is a stored admin, passes an authorization helper, is in an allowlist, or passes `onlyRole`/ownable checks are skipped. Checks on *how* a call arrives (`IsUserCall`, `IsCurrent`) do not count. |
| AS-S04 | an airdrop pinned to fixed amounts; a function that pays out | skipped for trusted callers, payout functions and amounts the function only accepts at constant values |
| AS-S03 | the balance comparison sat in a helper (`checkSpend`) | a local helper that compares the argument counts |
| AS-T02 | the key had to exist already (`v, ok := m[id]; if !ok { panic }`) | writes under such a key are not new input |
| AS-T04 | the slice was only iterated, at the caller's own cost | reported only when the slice reaches state |
| AS-G01 | an Iterate callback stopped with `return n >= perPage` | a constant bound in the return is a bounded loop |

## Still wrong, on held-out sample D

- **AS-G01** (19 false on D) does not recognise:
  - a list that refuses entries at a constant (`if len(x) >= Max { panic }`);
  - a list written only in `init`;
  - a reverse walk that stops at the first entry of an earlier period (`if r.period < current { return true }`);
  - a map whose keys can only be a fixed set of payees.
- **AS-S03** (0 of 4) misses a guard on a related value: after `if amount >= debt { … return }`, the shares burned in the partial branch cannot exceed the balance.
- **AS-S04** misses a deposit pulled with a GRC20 `TransferFrom` instead of `OriginSend`.
- **AS-S09** and **AS-S08** miss a role check named `assertAgent`, and keys registered once in `init`.
- **AS-T01** reports maps and slices that only an admin grows (a handful of markets).
- **Recall:** since engine 0.3, AS-G03 misses `+=` loops that run up to a state counter (`for i := 1; i < nextWork; i++`). Engine 0.2 caught four of these on D.

These are the next changes. They will be measured on a new held-out sample; fixing them now, after reading D, would make D another development set.

Recall is not otherwise measured. A missed problem leaves no finding to judge, so precision says nothing about how much Assayer misses.

## Realms

Sample A:
- `whisper` (`e736c192…`): `gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper`
- `gnometavern` (`0d1e6f0f…`): `gno.land/r/g17dvvky49vjqj6a4cjhwcvzctteqjm9stee000h/gnometavern`
- `questboard` (`075b5b57…`): `gno.land/r/g1rwxskhs8tm98yxcj5tuehwplwnqzacuqsqgrtq/questboard`
- `lamplighter/registry/v1` (`73525fb8…`): `gno.land/r/g1zjumaghw5cgzhyj46eygvd452p6the6n56dppx/lamplighter/registry/v1`
- `cutpurse/v5` (`e45b2035…`): `gno.land/r/g1e4jarvm80rz800tmw8nvx43j2fq2z9atkya5na/cutpurse/v5`

Sample B:
- `arena3` (`f05ce6eb…`): `gno.land/r/g16hucg22xp3nvd95sr7qawwfs5hujwpelcx033j/arena3`
- `v2/vault` (`449291af…`): `gno.land/r/g12uesl2nr27jh8q63x06lrpwarrndwsngm2u3d6/v2/vault`
- `ironcrypt` (`e6ed6e60…`): `gno.land/r/g1sc97z6ha2wspe9zmlag4thcxjvatnxe5c57x2w/ironcrypt`
- `latent/signal` (`ed3f5d0a…`): `gno.land/r/g1m70cfdara82m4thk20n5gwmdf7rea6j0902ehg/latent/signal`
- `sandiwara/v2` (`cdd8b6da…`): `gno.land/r/g1xf93j69vmuav53rlshfd249yyehq9jedrkwteq/sandiwara/v2`

Sample C:
- `hungryminds/v5` (`13871319…`): `gno.land/r/g1zk3x6hfrdcscf2nzkgymjvcqna0vq5k4m48tj2/hungryminds/v5`
- `bellringer` (`867a41e2…`): `gno.land/r/g1lvrf0372249rx0tp6wcx4pcekhe2pqxsry8g7e/bellringer`
- `cov_token` (`8b07630b…`): `gno.land/r/g1stjpk272rj9nfsca8q7yzeesp7nfv0ysz08mne/cov_token`
- `agentpermit` (`1834ad87…`): `gno.land/r/g1uff0jjx9ce4rn5csckda3qqrzeuy4dafjryezc/agentpermit`
- `tavernbrawl` (`7d42e51f…`): `gno.land/r/g1wa3thxvqs78rpvpz9q22gr5u75zuagzacv3yev/tavernbrawl`

Sample D:
- `charterbook/fund` (`d9c39632…`): `gno.land/r/g1thug63es793ckaw63l2704qzp3a92y58kekda0/charterbook/fund`
- `palimpsest/v1` (`d3fcab30…`): `gno.land/r/g1gmh3z93ctrrvvmx5p33y6laaqd0fk9mz5ypyt8/palimpsest/v1`
- `nandloom/v2` (`4acede7c…`): `gno.land/r/g1jxrrf695x7r3h0wqvmkq2vyyqy39wjraxyph3j/nandloom/v2`
- `ale_lend` (`03cdcb33…`): `gno.land/r/g1wxpdsh7kt77eg4pm4wc2jx9lm5q5afnx6y053r/ale_lend`
- `questboard` (`843b5247…`): `gno.land/r/g10dggqy0zjwsjr7dpppf0zewyftgq5z6znll63d/questboard`
- `vita` (`c6fee083…`): `gno.land/r/g1dhf7qvq8v8nx7vcr2huvgs2ppeujvc8caqcd2n/vita`

To re-run one realm:

```bash
./bin/assayer fetch gno.land/r/<path> /tmp/ws   # prints the sha256; it must match
./bin/assayer lint /tmp/ws/r/<path> -json       # engine 0.4: eb7befe; 0.3: 32c3edf; 0.2: 4728d93 (docs/engines.tsv)
python3 docs/evaluation/score.py
```

The reports published on the board (#1 to #5) name engine `1ebef02f21a1` and stay re-runnable from commit `4728d93` (`scripts/reproduce.sh <id>`).
