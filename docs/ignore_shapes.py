"""Counts this repository's //alel:ignore lines by shape, and the labeled
survivors that sit in an error path (ROADMAP, "Say when a survivor is
likely equivalent"). Usage, from the repository root:

    python3 docs/ignore_shapes.py

A line gets the first shape that fits, in the order of SHAPES. The error
path rule for labels is the one mutant.Mutant.ErrorPath uses: the mutant
is in the condition or body of `if err != nil { ...; return }`.
"""
import collections
import json
import re
import subprocess

SHAPES = [
    ("cost, not verdicts", lambda reason, code: re.search(r"cost|not verdicts|no result|no count", reason)),
    ("driver wiring", lambda reason, code: re.search(r"driver|wiring", reason)),
    ("invariant bound", lambda reason, code: re.search(r"is the same|no mark is 0|guarantees|never negative|starts at|sorts at or after", reason)),
    ("error path", lambda reason, code: re.search(r"err != nil|return .*err\b|err = ", code) or re.search(r"as above|OS refus|fails only|Abs fails|go list|found .* ago", reason)),
]

out = subprocess.run(
    ["git", "grep", "-n", "//alel:ignore", "--", "*.go", ":!*_test.go", ":!internal/mutant/mutant.go"],
    capture_output=True, text=True, check=True,
).stdout
counts = collections.Counter()
for line in out.splitlines():
    code, _, reason = line.partition("//alel:ignore")
    for name, fits in SHAPES:
        if fits(reason, code):
            counts[name] += 1
            break
    else:
        counts["other"] += 1
print("ignores outside tests:", sum(counts.values()))
for name, n in counts.most_common():
    print(f"  {name}: {n}")

adjudicated = {}
for line in open("docs/labels/adjudicated.ndjson"):
    r = json.loads(line)
    adjudicated[r["key"]] = r["label"]
labels = collections.Counter()
for line in open("docs/labels/sample.ndjson"):
    m = json.loads(line)
    lines = m["context"].split("\n")
    at = next(i for i, l in enumerate(lines) if "> " in l[:6] or re.match(r"\s*\d+>", l))
    # Walk up to the nearest line that opens a block with less indent.
    indent = len(re.sub(r"^\s*\d+[> ]\s?", "", lines[at])) - len(re.sub(r"^\s*\d+[> ]\s?", "", lines[at]).lstrip("\t"))
    cond = False
    for l in lines[at::-1]:
        text = re.sub(r"^\s*\d+[> ]\s?", "", l)
        if "err != nil {" in text and (len(text) - len(text.lstrip("\t"))) <= indent:
            cond = True
            break
        if text.startswith("func "):
            break
    if cond:
        labels[adjudicated[m["key"]]] += 1
print("labeled survivors in an error path:", sum(labels.values()), dict(labels))
