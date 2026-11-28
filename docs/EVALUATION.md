# How accurate is Assayer on code it was not written for?

The golden tests (`cli/internal/rules/rules_test.go`) check the rules against the demo realms, whose expected findings are marked in comments. That proves the rules do what they were written to do; it says nothing about precision on other people's code. This page does.

## Method

- **Sample**: five realms deployed on Onyx by other builders, picked from `assayer watch` output for having state or gas findings, before reading their code. None was written with Assayer in mind.
- **Run**: `assayer audit gno.land/r/<path> -gas none` with commit `4728d93` (engine `1ebef02f21a1`).
- **Scope**: the 32 security, state and cost findings (AS-S, AS-T, AS-G). The 19 quality findings (no tests, no README, exported functions without comments) are checks of fact and are left out.
- **Verdict**: each finding was read against the code by us (the Assayer author), not yet by the realms' authors. *True* means the pattern is there and matters as the message says. *False* means the code already handles it, or the cost is bounded so that it does not matter.

## Result

| Rule | True | False | Precision | Why the false ones were wrong |
|---|---:|---:|---:|---|
| AS-T01 slice or map re-saved whole | 7 | 1 | 88% | the slice is capped at 30 entries |
| AS-G01 loop over all of a collection | 7 | 3 | 70% | the loop stops early, runs once in `init`, or walks a capped slice |
| AS-T02 unbounded string stored | 0 | 5 | 0% | the length is checked in a helper (`ValidateKeyHex`, `validName`, `cleanName`) the rule does not follow |
| AS-G03 string `+=` in a loop | 0 | 6 | 0% | the string is a fresh local per iteration, or the loop has a fixed small count |
| AS-S01 coins sent with no caller check | 0 | 2 | 0% | permissionless by design (settle, expire); coins go to addresses stored in state, never to the caller |
| AS-S03 balance decreased without a check | 0 | 1 | 0% | internal accounting: the amount was added to the same counter earlier |
| **Total** | **14** | **18** | **44%** | |

The state and cost rules, which carry the gas measurements, are right 14 times out of 18 (78%). Three rules (T02, G03, S01) produce only false positives on this sample and need the changes listed below. The numbers stay here unchanged until those changes ship with a new engine version and the same sample is re-run.

## Every finding

| Realm | Finding | Verdict | Reason |
|---|---|---|---|
| whisper | AS-T01 `identityOrder` | true | measured: RegisterIdentity O(n), home page O(n log n) ([case study](../casestudy/whisper/README.md)) |
| whisper | AS-T01 `messages` | true | measured: SendMessage O(n), +3.6k gas per message |
| whisper | AS-T01 `escrows` | true | same pattern as `messages` (not measured) |
| whisper | AS-T02 RegisterIdentity keys | false | `ValidateKeyHex` fixes them at 64 chars |
| whisper | AS-T02 SendMessage fields | false | nonce, keys and commitment are validated to fixed sizes |
| whisper | AS-T02 SendEscrowMessage fields | false | same validators; ciphertext capped at 16 KiB |
| whisper | AS-G01 renderHome over `identityOrder` | true | measured: 151M gas at 400 identities |
| gnometavern | AS-T01 `joinOrder` | true | grows by one address per player |
| gnometavern | AS-T01 `wall` | false | capped at `MaxWallNotes` = 30 |
| gnometavern | AS-T01 `gnomes` map | true | one entry per player, re-saved whole |
| gnometavern | AS-T02 Register `name` | false | `validName` allows 3 to 16 chars |
| gnometavern | AS-G01 Register over `joinOrder` | true | the name-uniqueness check reads every gnome |
| gnometavern | AS-G01 `ranked` over `joinOrder` | true | the leaderboard walks every player |
| gnometavern | AS-G01 `wallList` over `wall` | false | at most 30 notes |
| gnometavern | AS-G01 `renderGnome` over `joinOrder` | true | walks every player to find one rank |
| questboard | AS-S03 Award `escrowed -= amount` | false | `amount` is the quest reward that was added to `escrowed` when posted |
| questboard | AS-S01 Expire sends coins | false | anyone may expire after the grace period by design; refunds go to stored contributors |
| questboard | AS-G01 renderHome over `open` | false | stops after `maxHomeRows` |
| questboard | AS-G03 `line +=` | false | `line` is a new local each iteration |
| questboard | AS-G03 `state +=` | false | `state` is a new local each iteration |
| lamplighter/registry/v1 | AS-G01 `init` over `recent` | false | fixed-size array, runs once at deploy |
| lamplighter/registry/v1 | AS-G01 DueJobs over `jobs` | true | walks every job and builds the answer with `+=` |
| lamplighter/registry/v1 | AS-G01 renderHome over `jobs` | true | lists every job on the home page |
| lamplighter/registry/v1 | AS-G03 `span` | false | four fixed units |
| cutpurse/v5 | AS-S01 Settle sends coins | false | permissionless settlement guarded by phase; pays the seats stored in the job |
| cutpurse/v5 | AS-T02 CreateJob `name` | false | `cleanName` truncates to `MaxNameRunes` |
| cutpurse/v5 | AS-T01 `jobs` map | true | up to ~540 entries re-saved on every write |
| cutpurse/v5 | AS-T01 `active` map | true | one entry per seated player, re-saved whole |
| cutpurse/v5 | AS-G01 purgeOld over `jobs` | true | nested: up to 500 passes over the map per settle |
| cutpurse/v5 | AS-G03 `pick +=` | false | fresh local per seat |
| cutpurse/v5 | AS-G03 `s +=` in `cards` | false | a handful of bodies |
| cutpurse/v5 | AS-G03 `s +=` in `meter` | false | a fixed small number of segments |

Realm paths: `gno.land/r/g1jdc6h96he7wf7xfycu6u7wqhv5j762qtxu5k5t/whisper`, `gno.land/r/g17dvvky49vjqj6a4cjhwcvzctteqjm9stee000h/gnometavern`, `gno.land/r/g1rwxskhs8tm98yxcj5tuehwplwnqzacuqsqgrtq/questboard`, `gno.land/r/g1zjumaghw5cgzhyj46eygvd452p6the6n56dppx/lamplighter/registry/v1`, `gno.land/r/g1e4jarvm80rz800tmw8nvx43j2fq2z9atkya5na/cutpurse/v5`.

## What the false positives teach

1. **AS-T02** should follow the parameter into helper calls in the same package and accept a length check there (or a call that panics on bad length).
2. **AS-G03** should fire only when the string is declared outside the loop and grows across iterations, and stay quiet when the loop bound is a constant.
3. **AS-S01** should rate the call by where the coins go: to the caller or to a parameter is the drain pattern; to addresses read from state, behind a state guard, is a design note at most.
4. **AS-G01 / AS-T01** should recognise a cap: an early `return true` after a counter, or a slice trimmed to a constant length after each append.

Changing a rule changes the engine hash, so reports published with engine `1ebef02f21a1` stay re-runnable from commit `4728d93`.
