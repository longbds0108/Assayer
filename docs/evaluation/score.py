#!/usr/bin/env python3
"""Precision of each engine on each sample, from verdicts.tsv and the
findings files (output of `assayer lint <realm> -json`, S/T/G rules only).

    python3 docs/evaluation/score.py
"""
import collections, glob, os, re

here = os.path.dirname(os.path.abspath(__file__))
verdict = {}
for line in open(os.path.join(here, "verdicts.tsv"), encoding="utf-8"):
    if line.startswith("#") or not line.strip():
        continue
    realm, rule, loc, v, _ = line.rstrip("\n").split("\t")
    verdict[(realm, rule, loc)] = v == "true"

def findings(path):
    realm = None
    for line in open(path, encoding="utf-8"):
        if line.startswith("== "):
            realm = line[3:].strip()  # author/name: two authors may use one name
        elif "AS-" in line:
            f = line.split()
            yield (realm, f[0], f[2])

# The sample each engine was frozen before reading (its held-out sample).
HELD_OUT = {"4091a6e6e3b3": "C", "0c6637f4d889": "D", "6eba2e0d9474": "E"}
rows = []
PER_RULE = ("D", "E")  # samples printed per rule below
by_rule = collections.defaultdict(lambda: [0, 0])
for path in sorted(glob.glob(os.path.join(here, "*-engine-*.txt"))):
    sample, _, engine = os.path.basename(path)[:-4].partition("-engine-")
    keys = list(findings(path))
    unjudged = [k for k in keys if k not in verdict]
    if unjudged:
        print(f"{os.path.basename(path)}: {len(unjudged)} findings have no verdict yet, left out")
        keys = [k for k in keys if k in verdict]
    if not keys:
        continue
    true = sum(verdict[k] for k in keys)
    rows.append((sample, engine, len(keys), true))
    if sample in PER_RULE:
        for k in keys:
            by_rule[(sample, engine, k[1])][0 if verdict[k] else 1] += 1

print("sample  engine        findings  true  false  precision")
for s, e, n, t in sorted(rows):
    mark = "  held out" if HELD_OUT.get(e) == s else ""
    print(f"{s:<7} {e:<13} {n:>8} {t:>5} {n - t:>6}  {100 * t / n:>8.0f}%{mark}")
held = {s: e for e, s in HELD_OUT.items()}
for s in PER_RULE:
    print(f"\nsample {s} (held out for engine {held[s]}), per rule (true/false):")
    for (s2, e, r), (t, f) in sorted(by_rule.items()):
        if s2 == s:
            print(f"  {e}  {r}  {t}/{f}")
