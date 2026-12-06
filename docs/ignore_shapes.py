"""Counts this repository's //alel:ignore lines by shape, and the labeled
survivors that sit in an error path (ROADMAP, "Say when a survivor is
likely equivalent"). Usage, from the repository root:

    python3 docs/ignore_shapes.py

A line gets the first shape that fits, in the order of SHAPES. The error
path rule for labels is the one mutant.Mutant.ErrorPath uses: the mutant
is in the body of `if err != nil { ...; return }` (no else), or turns its
condition to false.
"""
import collections
import json
import re
import subprocess

SHAPES = [
    ("cost, not verdicts", lambda reason, code: re.search(r"cost|not verdicts|changes no (result|count)", reason)),
    ("driver wiring", lambda reason, code: re.search(r"driver|wiring", reason)),
    ("invariant bound", lambda reason, code: re.search(r"is the same|no mark is 0|guarantees|never negative|starts at|sorts at or after", reason)),
    ("error path", lambda reason, code: re.search(r"err != nil|return .*err\b|err = ", code) or re.search(r"OS refus|fails only|Abs fails|go list|found .* ago", reason)),
]

out = subprocess.run(
    ["git", "grep", "-n", "//alel:ignore", "--", "*.go", ":!*_test.go"],
    capture_output=True, text=True, check=True,
).stdout
counts = collections.Counter()
previous = "other"
for line in out.splitlines():
    code, _, reason = line.partition("//alel:ignore")
    body = code.split(":", 2)[2].strip()
    # Doc comments and help text mention the directive. Only a comment at
    # the end of a line of code is an annotation.
    if body.startswith("//") or body.count('"') % 2 or "`" in body or "Contains(" in body:
        continue
    if reason.strip() == "as above":
        counts[previous] += 1
        continue
    for name, fits in SHAPES:
        if fits(reason, code):
            previous = name
            break
    else:
        previous = "other"
    counts[previous] += 1
print("ignores outside tests:", sum(counts.values()))
for name, n in counts.most_common():
    print(f"  {name}: {n}")

adjudicated = {}
for line in open("docs/labels/adjudicated.ndjson"):
    r = json.loads(line)
    adjudicated[r["key"]] = r["label"]
labels = collections.Counter()
keys = []
for line in open("docs/labels/sample.ndjson"):
    m = json.loads(line)
    lines = m["context"].split("\n")
    at = next(i for i, l in enumerate(lines) if "> " in l[:6] or re.match(r"\s*\d+>", l))
    # Walk up to the nearest line that opens a block with less indent.
    indent = len(re.sub(r"^\s*\d+[> ]\s?", "", lines[at])) - len(re.sub(r"^\s*\d+[> ]\s?", "", lines[at]).lstrip("\t"))
    # Walk up from the mutant. A line that closes a block at the mutant's
    # indent or less ends the search. The first `if err != nil {` at less
    # indent than the mutant, whose block holds it, is the error path.
    cond = False
    for l in lines[at - 1 :: -1]:
        text = re.sub(r"^\s*\d+[> ]\s?", "", l)
        depth = len(text) - len(text.lstrip("\t"))
        if text.strip() and depth < indent and not text.lstrip("\t").startswith("}"):
            cond = re.match(r"\s*if (err != nil|nil != err) \{$", text) is not None
            break
    own = re.sub(r"^\s*\d+[> ]\s?", "", lines[at]).strip()
    if m["operator"] == "COR" and m["mutated"] == "false" and re.match(r"if (err != nil|nil != err) \{", own):
        # The condition turned to false: only a failing call kills it.
        labels[adjudicated[m["key"]]] += 1
        keys.append(m["key"])
        continue
    if cond:
        after = [re.sub(r"^\s*\d+[> ]\s?", "", l) for l in lines[at:]]
        # The block must end in a return, and have no else.
        body = []
        for text in after:
            if text.strip() == "}" and len(text) - len(text.lstrip("\t")) < indent:
                break
            body.append(text.strip())
        closing = after[len(body)].strip() if len(body) < len(after) else "}"
        cond = bool(body) and body[-1].startswith("return") and not closing.startswith("} else")
    if cond:
        labels[adjudicated[m["key"]]] += 1
        keys.append(m["key"])
print("labeled survivors in an error path:", sum(labels.values()), dict(labels), keys)
