"""Counts the survivors that make a comparison constant (ROADMAP, "Measured
and dropped": a "redundant?" hint). Usage, from the repository root:

    python3 docs/constant_condition.py

Reads docs/data-always/always.ndjson (mutants with mutant.Mutant.Always set,
found by mutant.Find on each pinned corpus repository) and the kill matrices
in docs/data/. Prints the counts the ROADMAP entry quotes.
docs/data-always/sample.ndjson holds the `if` lines read by hand.
"""
import collections
import gzip
import json
import re

always = {}
for line in open("docs/data-always/always.ndjson"):
    a = json.loads(line)
    always[(a["repo"], a["file"], a["line"], a["col"], a["mutated"])] = a

found = collections.Counter(a["repo"] for a in always.values())
kinds = collections.Counter()
lines = collections.defaultdict(set)
for repo in sorted(found):
    try:
        mutants = {}
        for line in gzip.open(f"docs/data/{repo}/mutants.ndjson.gz", "rt"):
            m = json.loads(line)
            mutants[m["id"]] = m
    except FileNotFoundError:
        continue
    status = collections.defaultdict(set)
    for line in gzip.open(f"docs/data/{repo}/results.ndjson.gz", "rt"):
        r = json.loads(line)
        status[r["mutant_id"]].add(r["status"])
    for i, m in mutants.items():
        key = (repo, m["file"], m["line"], m["col"], m["mutated"])
        if key not in always or not m["compiled"] or m["equivalent"] or i not in status:
            continue
        kinds["matched"] += 1
        if "killed" in status[i]:
            continue
        outcome = "timeout" if "timeout" in status[i] else "survived"
        text = always[key].get("line_text", "")
        shape = "if" if re.match(r"(\}\s*else\s*)?if ", text) else "for" if text.startswith("for ") else "other"
        kinds[(shape, outcome)] += 1
        if shape == "if" and outcome == "survived":
            lines[shape].add((repo, m["file"], m["line"]))
print("matched always mutants:", kinds.pop("matched"))
for k, v in sorted(kinds.items()):
    print(k, v)
print("distinct surviving `if` lines:", len(lines["if"]))

labels = collections.Counter()
for name in ("adjudicated", "arid-adjudicated"):
    adjudicated = {}
    for line in open(f"docs/labels/{name}.ndjson"):
        d = json.loads(line)
        adjudicated[d["key"]] = d["label"]
    sample = name.replace("adjudicated", "sample")
    for line in open(f"docs/labels/{sample}.ndjson"):
        s = json.loads(line)
        mutated = re.sub(r"func\(\) bool \{ _[^;]*; return (true|false) \}\(\)", r"\1", s["mutated"])
        if s["operator"] == "COR" and mutated in ("true", "false"):
            labels[adjudicated[f"{s['repo']}#{s['id']}"]] += 1
print("labelled COR constant survivors:", sum(labels.values()), dict(labels))
