# How accurate is Assayer on code it was not written for?

The golden tests (`cli/internal/rules/rules_test.go`, `bounds_test.go`) check the rules against code written for them. That proves the rules do what they were written to do; it says nothing about precision on other people's code. This page does, for the security, state and cost rules (AS-S, AS-T, AS-G).

These rules are **advisory**. Measured gas (`assayer gas`, the Gas tab of a report) is Assayer's authoritative output: it is a measurement, not a judgement. The rule findings are a static reading of the code, and this page is how far to trust them.

## Result

Thirty-five realms deployed on Onyx by other builders, in five samples. Precision = findings judged true / all findings. Each engine is scored on every sample, but only one sample per engine is **held out**: it was chosen and read only after that engine was frozen.

| Sample | Realms | Engine 0.2 (`1ebef02f21a1`) | Engine 0.3 (`4091a6e6e3b3`) | Engine 0.4 (`0c6637f4d889`) | Engine 0.5 (`6eba2e0d9474`) |
|---|---|---|---|---|---|
| A | 5 | 14 / 32 (44%) | 15 / 15 (100%) | 15 / 15 (100%) | 15 / 15 (100%) |
| B | 5 | 25 / 58 (43%) | 25 / 33 (76%) | 25 / 33 (76%) | 25 / 33 (76%) |
| C | 5 | 12 / 33 (36%) | **12 / 21 (57%)** held out | 11 / 11 (100%) | 11 / 11 (100%) |
| D | 6 | 26 / 98 (27%) | 22 / 75 (29%) | **22 / 59 (37%)** held out | 22 / 37 (59%) |
| E | 14 | not run | 56 / 82 (68%) | 56 / 79 (71%) | **56 / 70 (80%)** held out |

**The honest numbers are the held-out ones: 57% for engine 0.3 (on C), 37% for engine 0.4 (on D) and 80% for engine 0.5 (on E).** The other cells flatter each engine, because those samples were read while designing it.

- **Side by side on held-out sample E:** 68% (0.3), 71% (0.4), 80% (0.5). All three engines report the same 56 true findings; engine 0.5 reports 9 fewer false ones than 0.4 and 12 fewer than 0.3.
- **E is an easier sample than D.** Engine 0.4 scores 71% on E against 37% on D. Many E realms keep a plain slice that anyone can append to, which is the case the rules were built for. Compare engines on the same sample, not one engine across samples.
- **No true finding was lost** on any sample from engine 0.3 to 0.5. On D, engine 0.5 reports 22 false findings fewer than 0.4 with the same 22 true ones, but D was its development set, so that is not a fair measure.
- **Two verdicts on D were corrected** on 2026-12-03, from true to false (`charterbook/fund` `render.gno:250` and `:260`: both lists are capped at 200, which the first reading missed). This lowered every engine's D figure by two true findings. Engine 0.4 on D went from 24/59 (41%) to 22/59 (37%), engine 0.3 from 24/75 (32%) to 22/75 (29%), and engine 0.2 from 28/98 (29%) to 26/98 (27%). The corrected lines carry the note "Corrected on 2026-12-03" in `verdicts.tsv`.
- **Recall.** Since engine 0.3, AS-G03 misses `+=` loops that run up to a state counter (`for i := 1; i < nextWork; i++`). Engine 0.2 caught four of these on D. Precision cannot show this; it is listed below as a known gap.

Held-out sample E, per rule, true/false:

| Rule | T01 | T02 | T03 | G01 | G02 | G03 | G04 | S04 | S09 |
|---|---|---|---|---|---|---|---|---|---|
| engine 0.3 | 11/3 | 4/1 | 1/1 | 31/11 | 4/2 | 4/1 | 0/1 | 1/1 | 0/5 |
| engine 0.4 | 11/3 | 4/0 | 1/1 | 31/11 | 4/2 | 4/1 | 0/1 | 1/1 | 0/3 |
| engine 0.5 | 11/1 | 4/0 | 1/1 | 31/5 | 4/2 | 4/0 | 0/1 | 1/1 | 0/3 |

Held-out sample D, per rule, engine 0.4 (true/false): T01 10/5, G01 10/21, G02 0/1, G03 1/1, T02 1/2, S03 0/4, S04 0/1, S08 0/1, S09 0/1.

Held-out sample C, per rule, engine 0.3 (true/false): T01 4/0, G01 4/2, G02 1/0, G03 1/0, T02 1/2, S09 1/1, S03 0/1, S04 0/2, T04 0/1.

## How confident to be in each finding

The report, the CLI and the web app label every rule finding as advisory, with a confidence taken from the held-out results above (sample E for engine 0.5). [`evaluation/confidence.py`](evaluation/confidence.py) computes the counts from `verdicts.tsv`; the levels and the table are in [RULES.md](RULES.md#confidence). `make test` fails if the labels no longer match the verdicts.

## Method

- **Samples.** A is the five realms of the first evaluation (2026-11-28), picked from `assayer watch` output for having state or cost findings. For B to E the selection rule was fixed before any code was read:
  1. run `assayer watch` over the newest Onyx deployments;
  2. for each author, take the realm with the most S/T/G findings (ties: the first path in sort order);
  3. rank the authors by that count, excluding the authors of the earlier samples and Assayer's own;
  4. take the top authors; when several tie at the last place, keep them all.

  B is the top five of one `assayer watch -max 60` run and C the next five. D was chosen after engine 0.4 was frozen (commit `eb7befe`), from a new watch run over the deployments since the previous one; two authors tied for fifth place, so D has six realms.
- **Sample E** was chosen after engine 0.5 was frozen at commit `736f90a`. One run of `assayer watch -since 1518991 -max 150` with that engine (`6eba2e0d9474`) found 427 new deployments since height 1518991 and audited the first 150. After excluding the 21 authors of A–D and Assayer's own address, 50 authors remained. The top ten were taken; places 8 to 14 tie at four findings, so all seven were kept and E has 14 realms. Two of them (`colophon`, by two different authors) are near-copies of the same code; both were kept, as the rule says.
- **Run.** `assayer lint <dir> -json` on the exact deployed bytes (`assayer fetch`), with each engine. [`evaluation/run.sh`](evaluation/run.sh) does this for every realm in [`evaluation/realms.tsv`](evaluation/realms.tsv) and checks each deployed hash. The outputs are in [`evaluation/`](evaluation/) (`<sample>-engine-<hash>.txt`).
- **Scope.** Every AS-S, AS-T and AS-G finding. The quality findings (no tests, no README, missing doc comments) are checks of fact and are left out.
- **Verdict.** Each finding was read against the code by the Assayer author, not by the realms' authors. *True* means the pattern is there and matters as the message says. *False* means one of three things:
  - the code already handles it;
  - the cost is bounded, so it does not matter;
  - only a trusted caller (admin, owner, operator, GovDAO, oracle) can reach it, and an untrusted caller cannot cause the stated harm.

  All 300 verdicts are in [`evaluation/verdicts.tsv`](evaluation/verdicts.tsv), each with its reason, keyed by the realm's full `author/name`. One line covers each (realm, rule, location); where one line holds two findings (the two S09 findings at `tavernpay2.gno:393`), the reason says so. [`evaluation/score.py`](evaluation/score.py) recomputes every number on this page from those files.

## Why the false findings were false

[`evaluation/rootcause.py`](evaluation/rootcause.py) groups the false findings by the reason written in their verdict. It counts verdict lines, so the two S09 findings at `tavernpay2.gno:393` count once.

Development samples A, B and C (`python3 docs/evaluation/rootcause.py`):

| Root cause | False | Rules | Still reported by 0.4 | by 0.5 |
|---|---:|---|---:|---:|
| assertion after a nil/Has check, or on an Iterate callback value | 19 | S08 | 0 | 0 |
| constant-size list, array or trip count | 12 | G01, G03 | 0 | 0 |
| length checked in a helper, a validator or a lookup | 7 | T02 | 1 | 1 |
| queue or list bounded by an invariant of the code | 7 | G01, G03, T03 | 7 | 7 |
| collection trimmed or capped to a constant | 5 | G01, G03, T01 | 0 | 0 |
| loop stops after a constant count | 4 | G01, G03 | 0 | 0 |
| amount read from state, or compared in a helper | 3 | S03 | 0 | 0 |
| coins go to addresses stored in state | 3 | S01 | 0 | 0 |
| string is a fresh local each iteration | 3 | G03 | 0 | 0 |
| only a trusted caller reaches it | 3 | S09, T02, T04 | 0 | 0 |
| key must already exist | 2 | T02 | 0 | 0 |
| not a deposit (a debit, a payout, a proof-checked claim) | 2 | S04 | 0 | 0 |
| written only in init (or a constant list) | 2 | G01 | 0 | 0 |

Sample D, the development set for engine 0.5 (`python3 docs/evaluation/rootcause.py D`):

| Root cause | False | Rules | Still reported by 0.4 | by 0.5 |
|---|---:|---|---:|---:|
| grown only by an admin or a trusted role | 20 | G02, G03, S09, T01, T02 | 7 | 0 |
| written only in init (or a constant list) | 11 | G01, S08 | 6 | 6 |
| list capped by refusing entries past a constant | 10 | G01, T01 | 10 | 2 |
| assertion after a nil/Has check, or on an Iterate callback value | 6 | S08 | 0 | 0 |
| reverse walk that stops at an earlier period | 5 | G01 | 5 | 1 |
| guard on a related value | 4 | S03 | 4 | 4 |
| other | 3 | G01, S06 | 2 | 0 |
| loop stops after a constant count | 2 | G01, G03 | 0 | 0 |
| key must already exist | 2 | T02 | 1 | 1 |
| deposit pulled with a token transfer | 1 | S04 | 1 | 0 |
| not a deposit (a debit, a payout, a proof-checked claim) | 1 | S04 | 0 | 0 |
| map keyed by a fixed set of payees | 1 | G01 | 1 | 1 |
| constant-size list, array or trip count | 1 | G03 | 0 | 0 |
| length checked in a helper, a validator or a lookup | 1 | T02 | 0 | 0 |

Held-out sample E (`python3 docs/evaluation/rootcause.py E`):

| Root cause | False | Rules | Still reported by 0.4 | by 0.5 |
|---|---:|---|---:|---:|
| grown only by an admin or a trusted role | 16 | G01, G02, G03, S09, T01, T02, T03 | 14 | 5 |
| list appended only while below a constant, then recycled | 5 | G01, G04, T01 | 5 | 5 |
| a malformed address harms nobody (timeout, own record, own funds) | 3 | S09 | 2 | 2 |
| deposit checked in a helper | 1 | S04 | 1 | 1 |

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

## What changed in engine 0.5

Each change came from a false finding in sample D. Engine 0.5 was then frozen (commit `736f90a`, engine `6eba2e0d9474`) before sample E was chosen.

| Rule | Was wrong because | Now |
|---|---|---|
| AS-T01, AS-G01, AS-G02, AS-G03 | the collection is written only in `init` | skipped: it cannot grow after deployment |
| AS-T01, AS-G01, AS-G02, AS-G03 | only functions that panic unless the caller is a stored admin grow it. The admin is a package-level address or an ownable, or an allowlist that only such an admin writes. | skipped. A check against a record's own owner (`caller != p.owner`) does not count, because anyone can own a record. Neither does an allowlist that anyone can join. |
| AS-T01, AS-G01, AS-G02, AS-G03 | every function that grows it first refuses past a constant: `if len(x) >= Max { panic }`, or the same on `tree.Size()` | skipped: the collection is capped |
| AS-S04 | the deposit was pulled with a GRC20 `TransferFrom` | a function that calls `TransferFrom` is not crediting an unpaid amount |

A map or tree that a function hands out (returns) is not treated as capped or trusted, since the caller may write to it. [`bounds_test.go`](../cli/internal/rules/bounds_test.go) (`TestEngine05Patterns`) pins each case next to an unbounded twin that must still be reported:
- a capped list against an open one;
- a list written in `init`;
- an admin-only list against an open one;
- an owner-gated comment list, which is still reported;
- a role check through a helper;
- `TransferFrom` against a free credit;
- a paginated walk against a full walk;
- a fixed-size array.

## Still wrong

On held-out sample E, engine 0.5 still reports 14 false findings:

- **A list appended only while it is below a constant, then recycled** (`if len(posts) < maxPosts { append } else { reuse a slot }`), in `shiftcover`: 5 findings. Engine 0.5 recognises a refusal (`if len(x) >= Max { panic }`), not an append guarded the other way round.
- **An operator whose address comes from a function** (`if caller != operatorAddr() { panic }`), in `relay_worlds/directory/v1`: 4 findings. Engine 0.5 only trusts a package-level admin value.
- **AS-T03 on a list that only the owner writes** (`tavernquests` `blocked`): T03 does not yet skip trusted writers the way T01 does.
- **AS-S09 where a malformed address harms nobody**: a dispute judge with a timeout fallback, and the key of the caller's own record. That is 3 findings on 2 verdict lines.
- **AS-S04 when the payment check sits in a helper that reads `unsafe.OriginSend()`** (`requireExactSend`).

On D, its development set, engine 0.5 still reports 15 false findings:
- index loops (`for i := 0; i < len(x); i++`) over a list written only in `init`;
- a map keyed by a fixed set of payees;
- lists capped at 10 through a field of another record;
- a reverse walk that stops at an earlier period;
- AS-S03 guards on a related value;
- a T02 whose key must name a listed market.

**Recall:** since engine 0.3, AS-G03 misses `+=` loops that run up to a state counter (`for i := 1; i < nextWork; i++`). Engine 0.2 caught four of these on D.

These are candidates for the next engine. They will be measured on a new held-out sample; fixing them now, after reading E, would make E another development set.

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

Sample E:
- `tavernquests` (`4d58a6ed…`): `gno.land/r/g16c9aypj4qk9wynxx4fuwz42xk8a7gvgcnln7qk/tavernquests`
- `continuum` (`1af4d1cf…`): `gno.land/r/g1n558f577t9x2ylx4zwffwwr4zrluqqygck5dez/continuum`
- `nftmarketplace` (`c5c61f6f…`): `gno.land/r/g1t2mur5wq232ynst7tn2dfvq3qvppp3s0rkk6xm/nftmarketplace`
- `pulseloop/ring/v0` (`74749ed0…`): `gno.land/r/g18utprklrkcj0ayw4f7jhnrpq6a5j5fncf9ld2t/pulseloop/ring/v0`
- `pixelpub` (`bd20ad0f…`): `gno.land/r/g1cyfg3df96qdu6rhqm9gxwy830aggqvqhkn5pev/pixelpub`
- `shiftcover` (`7a48e581…`): `gno.land/r/g1mmauvurr863nsghrpzq2nhsmgejd3cmpg7ry7a/shiftcover`
- `tavernboard` (`4d45d104…`): `gno.land/r/g1ndysz3hlqqdjmfd4hjjtsazet54rsmfvdeq8m5/tavernboard`
- `tavernpay2` (`2f5f5518…`): `gno.land/r/g12anqc5cfe65ekt6mxne4fae27j6g9j89at7kzd/tavernpay2`
- `liberties` (`637836e6…`): `gno.land/r/g13hu9mm49cs0l33gpe7czx02l2s49azydyyfupz/liberties`
- `colophon` (`d19de00c…`): `gno.land/r/g13whh0u44ff065ny2j7t2903m2a8gxq7c3ck3n7/colophon`
- `colophon` (`5b64dd0a…`): `gno.land/r/g1743gr8sgcameqdccyp58zdcmmvepcp5rz94yc0/colophon`
- `relay_worlds/directory/v1` (`25480d7f…`): `gno.land/r/g1k2wudgz52w4j5admxsqtsj6ke73h9sz3f6rt7m/relay_worlds/directory/v1`
- `gnotipjar` (`8a350288…`): `gno.land/r/g1uunvrrx6j3mt2k5n7ahyhyrztul4z658dswk6m/gnotipjar`
- `tipboard` (`4a5c8ee2…`): `gno.land/r/g1zpzrewk0rkc2te7uun50ck0lnqef5wau9rp0gw/tipboard`

To re-run one realm:

```bash
./bin/assayer fetch gno.land/r/<path> /tmp/ws   # prints the sha256; it must match
./bin/assayer lint /tmp/ws/r/<path> -json       # engine 0.5: 736f90a; 0.4: eb7befe; 0.3: 32c3edf; 0.2: 4728d93 (docs/engines.tsv)
```

To re-run a whole sample with one engine and score it:

```bash
docs/evaluation/run.sh bin/assayer E            # writes docs/evaluation/E-engine-<hash>.txt
python3 docs/evaluation/score.py
python3 docs/evaluation/rootcause.py E
```

The reports published on the board (#1 to #5) name engine `1ebef02f21a1` and stay re-runnable from commit `4728d93` (`scripts/reproduce.sh <id>`).
