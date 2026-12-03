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
            realm = re.sub(r"^g1[a-z0-9]+/", "", line[3:].strip())
        elif "AS-" in line:
            f = line.split()
            yield (realm, f[0], f[2])

# The sample each engine was frozen before reading (its held-out sample).
HELD_OUT = {"4091a6e6e3b3": "C", "0c6637f4d889": "D", "6eba2e0d9474": "E"}
rows = []
by_rule = collections.defaultdict(lambda: [0, 0])
for path in sorted(glob.glob(os.path.join(here, "*-engine-*.txt"))):
    sample, _, engine = os.path.basename(path)[:-4].partition("-engine-")
    keys = list(findings(path))
    true = sum(verdict[k] for k in keys)
    rows.append((sample, engine, len(keys), true))
    if sample == "D":
        for k in keys:
            by_rule[(engine, k[1])][0 if verdict[k] else 1] += 1

print("sample  engine        findings  true  false  precision")
for s, e, n, t in sorted(rows):
    mark = "  held out" if HELD_OUT.get(e) == s else ""
    print(f"{s:<7} {e:<13} {n:>8} {t:>5} {n - t:>6}  {100 * t / n:>8.0f}%{mark}")
print("\nsample D (held out for engine 0.4), per rule (true/false):")
for (e, r), (t, f) in sorted(by_rule.items()):
    print(f"  {e}  {r}  {t}/{f}")
