#!/usr/bin/env python3
"""Groups the false findings of some samples (verdicts.tsv) by root cause and
says how many each engine still reports. Output is the tables in
docs/EVALUATION.md, "Why the false findings were false".

    python3 docs/evaluation/rootcause.py        # samples A, B, C
    python3 docs/evaluation/rootcause.py D      # sample D
    python3 docs/evaluation/rootcause.py E      # sample E
"""
import collections, os, re, sys

here = os.path.dirname(os.path.abspath(__file__))
SAMPLES = sys.argv[1:] or ["A", "B", "C"]
CAUSES = [  # (cause, regex on the verdict's reason), first match wins
    ("list capped by refusing entries past a constant", r"panics at Max|at most 10 (instruments|providers)|cur0\.marks"),
    ("written only in init (or a constant list)", r"written once in init|keys come from challengeOrder|used once in init|constant list"),
    ("grown only by an admin or a trusted role", r"admin-listed|per listed market|handful of markets|role-only|agent-only|deployer-only|nominee-only|updater-only|owner-written|owner-only|stored owner|only by the owner|only the owner adds|operator"),
    ("list appended only while below a constant, then recycled", r"append only while|capped at 500"),
    ("deposit checked in a helper", r"requireExactSend"),
    ("a malformed address harms nobody (timeout, own record, own funds)", r"nobody rules|own agent record|only hurt the caller"),
    ("reverse walk that stops at an earlier period", r"reverse walk stops"),
    ("map keyed by a fixed set of payees", r"keyed by payees"),
    ("deposit pulled with a token transfer", r"TransferFrom"),
    ("guard on a related value", r"partial repayment"),
    ("queue or list bounded by an invariant of the code", r"at most one player|never holds more than one"),
    ("assertion after a nil/Has check, or on an Iterate callback value", r"nil check|checks nil|!= nil|records\.Has|callback value"),
    ("length checked in a helper, a validator or a lookup", r"validName|cleanName|ValidateKeyHex|validators|validated|ValidRealmPath|length-checked|known classes|bounds the name|checked as a commitment"),
    ("key must already exist", r"must name an existing|must already be a key|must be a listed market|must name a registered"),
    ("only a trusted caller reaches it", r"GovDAO-only|approved attestors|caller pays"),
    ("coins go to addresses stored in state", r"stored contributors|seats stored|buyer stored"),
    ("amount read from state, or compared in a helper", r"stored job price|stored quest reward|checkSpend"),
    ("not a deposit (a debit, a payout, a proof-checked claim)", r"debits a stored|airdrop|pays out"),
    ("collection trimmed or capped to a constant", r"trimmed|at most 30|MaxEvents"),
    ("loop stops after a constant count", r"stops after|breaks at a maximum|capped at 12"),
    ("string is a fresh local each iteration", r"fresh local|new local"),
    ("constant-size list, array or trip count", r"literal|fixed|constant|MaxLevels|four |three |handful|short names"),
]

def keys(path):
    realm = None
    for line in open(path, encoding="utf-8"):
        if line.startswith("== "):
            realm = line[3:].strip()  # author/name: two authors may use one name
        elif "AS-" in line:
            f = line.split()
            yield (realm, f[0], f[2])

false = []
sample = None
for line in open(os.path.join(here, "verdicts.tsv"), encoding="utf-8"):
    if line.startswith("# Sample"):
        sample = line.split()[2].rstrip(":")
        continue
    if line.startswith("#") or not line.strip() or sample not in SAMPLES:
        continue
    realm, rule, loc, verdict, reason = line.rstrip("\n").split("\t")
    if verdict == "false":
        cause = next((c for c, rx in CAUSES if re.search(rx, reason)), "other")
        false.append((sample, (realm, rule, loc), cause))

reported = {}
for e in ["1ebef02f21a1", "4091a6e6e3b3", "0c6637f4d889", "6eba2e0d9474"]:
    reported[e] = set()
    for s in SAMPLES:
        p = os.path.join(here, f"{s}-engine-{e}.txt")
        if os.path.exists(p):
            reported[e] |= set(keys(p))

groups = collections.defaultdict(list)
for s, k, c in false:
    groups[c].append(k)
print(f"{len(false)} false findings in samples {', '.join(SAMPLES)} (union of all engines run on them)\n")
print("| Root cause | False | Rules | Still reported by 0.4 | by 0.5 |")
print("|---|---:|---|---:|---:|")
for c, ks in sorted(groups.items(), key=lambda x: -len(x[1])):
    rules = ", ".join(sorted({k[1].replace("AS-", "") for k in ks}))
    left = [sum(1 for k in ks if k in reported[e]) for e in ("0c6637f4d889", "6eba2e0d9474")]
    print(f"| {c} | {len(ks)} | {rules} | {left[0]} | {left[1]} |")
