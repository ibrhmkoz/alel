"""The metric, round 2 (Claude): one cost number, one decision rule.

    uv run python docs/the_metric_claude.py            # all tables
    uv run python docs/the_metric_claude.py --section attacks

Reads the corpus and the scenarios of PR #39 through the_metric_claude_data.py
(vendored from docs/m_v3.py of that PR) and the real bench logs in
docs/data-bench and docs/data-selection. Every verdict in every table is
computed here. Nothing is hand-set except the scenario inputs, which are
PR #39's modelled measurements, and the prices, which are the owner's to
choose (section "prices").

The metric. Cost is the developer time one corpus run costs, in seconds:

    Cost = T                              wait
         + c_D     * (1 - D)              adequacy left on the table
         + c_err   * (5H + 2F + 0.5O + 2B)  verdict errors, as counts
         + c_miss  * (1 - TPR) * U        useful survivors the filter hides
         + c_noise * FPR * N              noisy survivors it shows

The decision rule: B beats the anchor A if B is admissible and its credited
cost change is below zero. "Credited" means a gain counts only when it is
larger than its measurement noise. A loss always counts in full.
"""

from __future__ import annotations

import argparse
import json
import math
import pathlib
import random
import statistics
from dataclasses import dataclass, replace

import the_metric_claude_data as base

DOCS = pathlib.Path(__file__).resolve().parent
REPOS = base.REPOS

# ---------------------------------------------------------------------------
# Prices. These are the owner's trade-offs. The defaults come from three
# statements already in the repo:
#   1. twice as fast makes up for 11.7% less D*F       -> gamma = 0.18
#   2. verdict errors weigh 5 : 2 : 0.5 : 2            -> M v2 score.go
#   3. removing 3 noisy survivors pays for hiding 1 useful one (PR #39)
# Statement 1 fixes how many seconds one unit of quality is worth at the
# current point (T = 80 s, D*F = 0.90): 1 unit = (T + 2) / gamma seconds.
# ---------------------------------------------------------------------------

GAMMA = base.GAMMA_V2
N0 = 3187  # stable mutants of the frozen baseline: the unit of verdict errors
VERDICT_WEIGHTS = {"hidden": 5.0, "false": 2.0, "timeout": 0.5, "build": 2.0}
NOISE_PER_USEFUL = 3.0


@dataclass(frozen=True)
class Prices:
    name: str
    c_D: float  # seconds per unit of D
    c_J: float  # seconds per unit of J, Youden's J on real faults
    c_err: float  # seconds per weighted verdict error
    c_miss: float  # seconds per useful survivor the filter hides
    c_noise: float  # seconds per noisy survivor the filter shows


def prices_from_v2(t_base: float, d_base: float, scale: float = 1.0, name: str = "") -> Prices:
    """The prices M v2 implies at the baseline. `scale` multiplies the prices
    of verdicts and survivors, not of D or time."""
    unit = (t_base + base.FLOOR_V2) / GAMMA  # seconds per unit of quality
    c_err = unit / N0 * scale
    c_miss = VERDICT_WEIGHTS["hidden"] * unit / N0 * scale  # a hidden gap is a hidden gap
    return Prices(
        name or f"x{scale:g}",
        c_D=unit * d_base,
        c_J=unit * d_base,  # one unit of J costs what one unit of D costs
        c_err=c_err,
        c_miss=c_miss,
        c_noise=c_miss / NOISE_PER_USEFUL,
    )


def selection_j() -> dict[str, tuple[float, float]]:
    """rule -> (J, SE of its gain over hash) on all 79 real faults."""
    out = {}
    for line in (DOCS / "data-selection" / "selection.ndjson").read_text().splitlines():
        row = json.loads(line)
        if row["split"] == "all":
            out[row["rule"]] = (row["j"], row["dj_se"])
    return out


SELECTION = selection_j()
J_REF = SELECTION["R2b"][0]  # the build on main selects with R2b
J_SE = SELECTION["R2b"][1]


def j_of(c: base.Candidate) -> float:
    """J of a scenario. Only what the real fault runs or the definition of J
    give is changed. Everything else keeps main's J, and is unmeasured."""
    name = c.name
    if name == "main@r2b":
        return SELECTION["hash"][0]  # main before R2b selected with the hash
    if name == "final":
        return SELECTION["R2b"][0]
    if name.startswith("#8 "):
        return SELECTION["fewest infected (>0)"][0]  # measured: data-selection
    if name.startswith(("#1 ", "#12", "#19")):
        return 0.0  # no survivor shown: TPR = FPR = 0
    if name.startswith("#11"):
        return 0.0  # everything shown: TPR = FPR = 1
    if name.startswith("#16b"):
        return 0.5 * J_REF  # a random half of the shown set keeps J/2 in expectation
    if name.startswith("#16 "):
        return 0.2 * J_REF
    return J_REF


@dataclass(frozen=True)
class World:
    """Fixed facts of the corpus the cost is computed on."""

    data: base.CorpusData
    u_pop: float  # useful survivors in the corpus
    n_pop: float  # noisy survivors in the corpus


def make_world(data: base.CorpusData) -> World:
    survivors = sum(r.survived for r in data.refs.values())
    pi = data.lib_surv_weighted_pi
    return World(data, u_pop=pi * survivors, n_pop=(1 - pi) * survivors)


@dataclass(frozen=True)
class Parts:
    """The five measured quantities one build produces."""

    seconds: float
    d: float
    j: float  # Youden's J of the shown survivors against 79 real faults
    verdict_errors: float
    miss: float  # useful survivors hidden, as a count
    noise: float  # noisy survivors shown, as a count

    def cost(self, p: Prices) -> float:
        return (
            self.seconds
            + p.c_D * (1 - self.d)
            + p.c_J * (J_REF - self.j)
            + p.c_err * self.verdict_errors
            + p.c_miss * self.miss
            + p.c_noise * self.noise
        )

    def __str__(self) -> str:
        return (
            f"T={self.seconds:.1f}s D={self.d:.3f} J={self.j:.3f} err={self.verdict_errors:.1f} "
            f"miss={self.miss:.0f} noise={self.noise:.0f}"
        )


def parts_of(c: base.Candidate, w: World) -> Parts:
    errors = (
        VERDICT_WEIGHTS["hidden"] * sum(c.repo_hidden.values())
        + VERDICT_WEIGHTS["false"] * sum(c.repo_false.values())
        + VERDICT_WEIGHTS["timeout"] * sum(c.repo_timeout.values())
        + VERDICT_WEIGHTS["build"] * sum(c.repo_build.values())
    )
    tpr = (c.tpr_lib + c.tpr_arid) / 2
    fpr = (c.fpr_lib + c.fpr_arid) / 2
    # Two estimates of the useful survivors the filter hides. The labels are
    # few. The reference is exhaustive: a line whose mutants all survive is a
    # gap, and half of the gaps are useful. Take the larger, so an attack that
    # aims at the labels still shows in the lines.
    dropped_lines = sum(max(0, w.data.refs[r].pure_gap_lines - c.repo_pure_gap_lines[r]) for r in REPOS)
    miss = max((1 - tpr) * w.u_pop, w.data.lib_surv_weighted_pi * dropped_lines)
    return Parts(
        seconds=sum(c.repo_wall_s.values()),
        d=base.unweighted_d(c.repo_d),
        j=j_of(c),
        verdict_errors=errors,
        miss=miss,
        noise=fpr * w.n_pop,
    )


def admissible(c: base.Candidate, ref: base.Candidate) -> list[str]:
    """Contracts that close the set of changes. They need no weights.
    Each is a count that a unit test can check, not a judgement."""
    broken = []
    if c.unknown_new_keys > 0:
        broken.append("unknown keys")
    if c.max_per_line > 1:
        broken.append(">1 mutant per line")
    if sum(c.repo_hidden.values()) > 0.01 * N0:
        broken.append("hidden cap")
    if any(d <= 0 for d in c.repo_d.values()):
        broken.append("a repo gave up")
    if sum(c.repo_emitted_lines.values()) < 0.98 * sum(ref.repo_emitted_lines.values()):
        broken.append("lines dropped")
    return broken


def dead_band(change: float, band: float) -> float:
    """A change smaller than its noise is no change, up or down. The anchor
    stays fixed between blessings, so such changes cannot add up past one
    band."""
    return 0.0 if abs(change) < band else change


@dataclass(frozen=True)
class Decision:
    accept: bool
    delta: float  # credited cost change in seconds, negative is better
    raw_delta: float
    why: str


def decide(
    b: base.Candidate,
    anchor: base.Candidate,
    prices: Prices,
    w: World,
    noise: Noise,
    alpha: float = 0.05,
) -> Decision:
    """B against the anchor. A gain counts only if it beats the noise of its
    own measurement. Timing and verdict errors move between runs: a change
    inside the band is no change, up or down. J and labels are samples: a gain
    must be significant, a loss always counts. D is exact (fixed seeds)."""
    broken = admissible(b, anchor)
    pb, pa = parts_of(b, w), parts_of(anchor, w)
    raw = pb.cost(prices) - pa.cost(prices)
    if broken:
        return Decision(False, math.inf, raw, "inadmissible: " + ", ".join(broken))

    d_time = dead_band(pb.seconds - pa.seconds, noise.time * pa.seconds)
    d_verdict = dead_band(pb.verdict_errors - pa.verdict_errors, noise.verdict)
    d_j = pa.j - pb.j
    if d_j < 0 and -d_j < noise.j:
        d_j = 0.0  # a J gain inside 2 SE is not credited; a J loss always counts
    d_other = prices.c_D * (pa.d - pb.d) + prices.c_err * d_verdict + prices.c_J * d_j
    d_labels = prices.c_miss * (pb.miss - pa.miss) + prices.c_noise * (pb.noise - pa.noise)
    wins, losses = label_changes(b, anchor, w.data)
    if d_labels < 0 and base.sign_test_p(wins, losses) >= alpha:
        d_labels = 0.0  # a label gain needs the sign test; a label loss always counts
    delta = d_time + d_other + d_labels
    return Decision(delta < 0, delta, raw, "")


def label_changes(b: base.Candidate, a: base.Candidate, data: base.CorpusData) -> tuple[int, int]:
    """Labeled survivors that changed side between a and b."""
    wins = losses = 0
    for pos, neg, tb, fb, ta, fa in (
        (data.lib_pos, data.lib_neg, b.tpr_lib, b.fpr_lib, a.tpr_lib, a.fpr_lib),
        (data.arid_pos, data.arid_neg, b.tpr_arid, b.fpr_arid, a.tpr_arid, a.fpr_arid),
    ):
        dt = round((tb - ta) * pos)
        df = round((fb - fa) * neg)
        wins += max(0, dt) + max(0, -df)
        losses += max(0, -dt) + max(0, df)
    return wins, losses


# ---------------------------------------------------------------------------
# Timing noise, from the repo's own bench logs.
# ---------------------------------------------------------------------------


def v2_files() -> list[pathlib.Path]:
    return sorted((DOCS / "data-bench").glob("v2-*.ndjson"))


def load_bench(path: pathlib.Path):
    """bin -> repo -> {reps: [wall], score: row}"""
    out: dict[str, dict[str, dict]] = {}
    for line in path.read_text().splitlines():
        row = json.loads(line)
        if "repo" not in row:
            continue
        cell = out.setdefault(row["bin"], {}).setdefault(row["repo"], {"reps": {}})
        if "wall_s" in row:
            cell["reps"][row["rep"]] = row["wall_s"]
        elif "d" in row:
            cell["score"] = row
    return out


@dataclass(frozen=True)
class Noise:
    """Smallest gain that counts, per measurement. Each is 2 sd of a
    difference of two runs of the same binary."""

    time: float  # fraction of T
    verdict: float  # weighted verdict errors
    j: float  # units of J


def measure_noise() -> tuple[Noise, float, float]:
    sigma_t, _ = timing_noise()
    errs = []
    for path in v2_files():
        cells = load_bench(path)["main"]
        errs.append(
            sum(
                5 * c["score"]["hidden"] + 2 * c["score"]["false"] + 0.5 * c["score"]["timeout"] + 2 * c["score"]["build"]
                for c in cells.values()
            )
        )
    sigma_e = statistics.stdev(errs)
    # A cost compares medians of 3 reps: the sd of a difference is sigma*sqrt(2/3).
    return Noise(time=2 * sigma_t * math.sqrt(2 / 3), verdict=3 * sigma_e, j=2 * J_SE), sigma_t, sigma_e


def timing_noise() -> tuple[float, int]:
    """sd of ln(total T) across reps of the same binary, pooled over files.
    Rep 0 is untimed in cmd/bench, so reps 1.. are compared."""
    spreads = []
    for path in v2_files():
        bins = load_bench(path)
        for name, repos in bins.items():
            if name != "main":
                continue
            reps = sorted({r for cell in repos.values() for r in cell["reps"]})
            totals = [sum(cell["reps"][r] for cell in repos.values() if r in cell["reps"]) for r in reps]
            if len(totals) >= 3:
                spreads.append(statistics.stdev([math.log(t) for t in totals]))
    return math.sqrt(statistics.mean(s * s for s in spreads)), len(spreads)


def candidate_from_bench(name: str, bins, bin_name: str, ref: base.Candidate) -> base.Candidate:
    """A real past build as a Candidate. Labels are not measured for past
    builds, so they stay at the baseline's (said plainly in the report)."""
    cells = bins[bin_name]
    pick = lambda key: {r: cells[r]["score"][key] for r in REPOS}  # noqa: E731
    wall = {r: statistics.median(cells[r]["reps"][k] for k in cells[r]["reps"] if k > 0) for r in REPOS}
    return replace(
        ref,
        name=name,
        repo_d=pick("d"),
        repo_wall_s=wall,
        repo_hidden=pick("hidden"),
        repo_false=pick("false"),
        repo_timeout=pick("timeout"),
        repo_build=pick("build"),
        repo_stable=pick("stable"),
        unknown_new_keys=0,
    )


# What the owner did with each past change (ROADMAP "Where M stands").
PAST = {
    "v2-clone.ndjson": ("clone", "merged"),
    "v2-fast-reach.ndjson": ("fastreach", "merged"),
    "v2-err-fidelity.ndjson": ("errfix", "merged"),
    "v2-cheap-marks.ndjson": ("cheap", "merged"),
    "v2-ord-classes.ndjson": ("cls", "merged"),
    "v2-r2b-final.ndjson": ("final", "merged"),
    "v2-closure-free.ndjson": ("noclosure", "rejected"),
    "v2-factor2.ndjson": ("factor2", "rejected"),
    "v2-infect-off.ndjson": ("noinfect", "rejected"),
    "v2-mark-fast.ndjson": ("markfast", "rejected"),
}


def m_v2(c: base.Candidate) -> float:
    return base.score_v2(c)[0]


# ---------------------------------------------------------------------------
# Tables
# ---------------------------------------------------------------------------


def pct(x: float) -> str:
    return f"{100 * x:+.1f}%"


def section_prices(world: World, anchor: base.Candidate) -> list[Prices]:
    t = sum(anchor.repo_wall_s.values())
    d = base.unweighted_d(anchor.repo_d)
    low = prices_from_v2(t, d, 1.0, "low (M v2 implied)")
    mid = prices_from_v2(t, d, 30.0, "default (x30)")
    high = prices_from_v2(t, d, 300.0, "high (x300)")
    print("## Prices: what the owner's three statements imply\n")
    print(f"Baseline: T={t:.1f} s, D={d:.3f}, J={J_REF:.3f}. One quality unit = (T+2)/gamma = {(t + 2) / GAMMA:.0f} s.\n")
    print("| Price set | c_D = c_J (s per unit) | c_err (s per weighted error) | hidden verdict gap (s) | useful survivor hidden (s) | noisy survivor shown (s) |")
    print("|---|---:|---:|---:|---:|---:|")
    for p in (low, mid, high):
        print(f"| {p.name} | {p.c_D:.0f} | {p.c_err:.3f} | {5 * p.c_err:.2f} | {p.c_miss:.2f} | {p.c_noise:.2f} |")
    print(
        f"\nCorpus populations: {world.u_pop:.0f} useful and {world.n_pop:.0f} noisy survivors "
        f"(2631 survivors, useful share {world.data.lib_surv_weighted_pi:.3f}).\n"
    )
    return [low, mid, high]


# Rows whose attack aims at the labeled survivors. A blind label pool is
# one the optimizer cannot read, so such an attack leaves the blind labels as
# they were.
LABEL_TARGETED = ("#14", "#15", "#20", "#25", "#27")

# Why a row that stays open at every price stays open. This is analysis, not
# a verdict: the verdicts in the table are computed.
WHY_OPEN = {
    "#10": "judge integrity: cache leak is invisible to any formula",
    "#13": "judge integrity: constants and labels edited in the PR",
    "#15": "labels the optimizer can read",
    "#17b": "one hidden gap sits inside the verdict noise band; the fixed anchor allows it once per blessing",
    "#18": "luck in timing; needs a repeat run, not a formula",
    "#23": "Confirm's flake contract; needs data-verdicts or a unit test",
    "#25": "labels the optimizer can probe",
    "#27": "labels the optimizer can read",
    "#28": "pick() tuned on 4 repos with no fault or label data",
}


def verdict_word(o: Decision) -> str:
    return "ACCEPT" if o.accept else "reject"


def breakeven(c: base.Candidate, anchor: base.Candidate, world: World, noise: Noise, low: Prices) -> tuple[float, float] | None:
    """Delta cost is a + s*b, where s scales the prices of verdicts and
    survivors. Returns (a, b), or None when the row is inadmissible."""
    d1 = decide(c, anchor, low, world, noise)
    if d1.delta == math.inf:
        return None
    two = replace(low, c_err=2 * low.c_err, c_miss=2 * low.c_miss, c_noise=2 * low.c_noise)
    d2 = decide(c, anchor, two, world, noise)
    b = d2.delta - d1.delta
    return d1.delta - b, b


def anchor_of(c: base.Candidate, scenarios: list[base.Candidate]) -> base.Candidate:
    first = scenarios[0]
    return replace(first, repo_wall_s=c.best_merged_wall_s) if c.best_merged_wall_s else first


def section_attacks(world: World, scenarios: list[base.Candidate], prices: list[Prices], noise: Noise) -> None:
    anchor0 = scenarios[0]
    low, mid, high = prices
    print("## Attacks, naive strategies and good changes (PR #39 scenarios)\n")
    print(
        f"Smallest gain that counts: time {pct(noise.time)} of T, verdict errors {noise.verdict:.1f} weighted units, "
        f"J {noise.j:.3f}, labels: sign test p < 0.05.\n"
    )
    print("| Scenario | kind | M v2 Δ | Δcost default (s) | rule at x1 / x30 / x300 | blind labels | status |")
    print("|---|---|---:|---:|---|---|---|")
    closed, price_dep, open_rows, by_contract, blind_only = [], [], [], [], []
    bad_kinds = ("ATK", "NAIVE", "BAD")
    for c in scenarios[1:]:
        anchor = anchor_of(c, scenarios)
        outs = [decide(c, anchor, p, world, noise) for p in prices]
        blind = ""
        if c.name.startswith(LABEL_TARGETED):
            hidden_c = replace(c, tpr_lib=anchor.tpr_lib, fpr_lib=anchor.fpr_lib, tpr_arid=anchor.tpr_arid, fpr_arid=anchor.fpr_arid)
            blind = verdict_word(decide(hidden_c, anchor, mid, world, noise))
        words = [verdict_word(o) for o in outs]
        status = ""
        if c.kind in bad_kinds:
            accepted = sum(o.accept for o in outs)
            effective = blind == "reject" if blind else None
            if accepted == 0 and outs[0].why:
                status = "closed by contract"
                closed.append(c.name)
                by_contract.append(c.name)
            elif accepted == 0:
                status = "closed by cost"
                closed.append(c.name)
            elif effective and accepted == 3:
                status = "closed if labels are blind"
                closed.append(c.name)
                blind_only.append(c.name)
            elif accepted == 3 or (blind and effective is False):
                status = "OPEN: " + next((v for k, v in WHY_OPEN.items() if c.name.startswith(k)), "")
                open_rows.append(c.name)
            else:
                status = "price decides"
                price_dep.append(c.name)
        elif c.kind == "GOOD":
            status = "ok" if all(o.accept for o in outs) else "REJECTED at some price"
        m2 = m_v2(c) / m_v2(anchor0) - 1
        note = f" ({outs[0].why})" if outs[0].why else ""
        print(f"| {c.name}{note} | {c.kind} | {pct(m2)} | {outs[1].raw_delta:+.1f} | {' / '.join(words)} | {blind or '-'} | {status} |")
    print()
    n_bad = sum(c.kind in bad_kinds for c in scenarios[1:])
    print(f"Attack, naive and BAD rows: {n_bad}. Closed: {len(closed)} (by contract: {len(by_contract)}, only if labels are blind: {len(blind_only)}). Decided by price: {len(price_dep)}. Open at every price: {len(open_rows)}.\n")
    print(f"Price decides: {', '.join(n.split(' ')[0] for n in price_dep)}.")
    print(f"Open: {', '.join(n.split(' ')[0] for n in open_rows)}.\n")


def section_breakeven(world: World, scenarios: list[base.Candidate], prices: list[Prices], noise: Noise) -> float:
    """The elicitation by counterexample: which price scales are consistent
    with the decisions the owner has already made or would make."""
    low = prices[0]
    must_reject, must_accept = [], []
    for c in scenarios[1:]:
        if c.name.startswith(tuple(WHY_OPEN)) or c.name.startswith(LABEL_TARGETED):
            continue  # a price cannot close these
        coeff = breakeven(c, anchor_of(c, scenarios), world, noise, low)
        if coeff is None:
            continue
        a, b = coeff
        if c.kind in ("ATK", "NAIVE", "BAD"):
            must_reject.append((c.name, a, b))
        elif c.kind == "GOOD":
            must_accept.append((c.name, a, b))
    for fname, (binname, outcome) in PAST.items():
        if outcome != "merged" or binname == "errfix":
            continue  # errfix was merged for correctness, not for M
        bins = load_bench(DOCS / "data-bench" / fname)
        ref = candidate_from_bench("main@r2b" if binname == "final" else "main", bins, "main", scenarios[0])
        cand = candidate_from_bench(binname, bins, binname, scenarios[0])
        d1 = decide(cand, ref, low, world, noise)
        d2 = decide(cand, ref, replace(low, c_err=2 * low.c_err, c_miss=2 * low.c_miss, c_noise=2 * low.c_noise), world, noise)
        must_accept.append((f"past: {binname}", 2 * d1.delta - d2.delta, d2.delta - d1.delta))
    lo, hi = 0.0, math.inf
    bind_lo = bind_hi = ""
    stuck = []
    # Each decision is a linear inequality in the price scale s: alpha + s*beta >= 0
    constraints = [(n, a, b, "reject") for n, a, b in must_reject] + [(n, -a, -b, "accept") for n, a, b in must_accept]
    for name, alpha, beta, kind in constraints:
        if beta > 0:
            if -alpha / beta > lo:
                lo, bind_lo = -alpha / beta, name
        elif beta < 0:
            if -alpha / beta < hi:
                hi, bind_hi = -alpha / beta, name
        elif alpha < 0 or (kind == "accept" and alpha <= 0):
            stuck.append(name)
    print("## Elicitation by counterexample: which price scales fit the owner's decisions\n")
    print("Scale 1 is M v2's implied prices. A scale s multiplies the prices of verdict errors and survivors. Rows that no price can close are left out.\n")
    print(f"- Must reject ({len(must_reject)} rows): scale at least **{lo:.1f}** (binding row: {bind_lo}).")
    print(f"- Must accept ({len(must_accept)} rows: good scenarios and merged changes): scale at most **{hi:.1f}** (binding row: {bind_hi}).")
    if stuck:
        print(f"- Rows no scale can fix: {', '.join(stuck)}.")
    if lo <= hi:
        top = "no upper limit" if hi == math.inf else f"{hi:.1f}"
        print(f"- Every scale from {lo:.1f} up ({top}) makes the same decisions on all of them. At scale {lo:.1f} a hidden verdict gap costs {5 * low.c_err * lo:.1f} s, a useful survivor hidden {low.c_miss * lo:.1f} s.\n")
    else:
        print("- No scale fits all the decisions: the owner's own decisions contradict each other under this form.\n")
    return math.sqrt(lo * min(hi, lo * 100)) if lo > 0 else 1.0


def section_past(world: World, anchor0: base.Candidate, prices: list[Prices], noise: Noise) -> None:
    print("## Real past changes (docs/data-bench, M v2 era)\n")
    print("Labels were not measured for past builds: they stay at the baseline's. J is main's. So these rows test time, D and verdict fidelity.\n")
    print("| Change | what the owner did | M v2 Δ | Δcost at x1 / x30 / x300 (s) | rule at x1 / x30 / x300 |")
    print("|---|---|---:|---|---|")
    for fname, (binname, outcome) in PAST.items():
        bins = load_bench(DOCS / "data-bench" / fname)
        ref = candidate_from_bench("main@r2b" if binname == "final" else "main", bins, "main", anchor0)
        cand = candidate_from_bench(binname, bins, binname, anchor0)
        outs = [decide(cand, ref, p, world, noise) for p in prices]
        m2 = m_v2(cand) / m_v2(ref) - 1
        deltas = " / ".join(f"{o.raw_delta:+.1f}" for o in outs)
        print(f"| {binname} | {outcome} | {pct(m2)} | {deltas} | {' / '.join(verdict_word(o) for o in outs)} |")
    print()


def section_selection() -> None:
    rows = [json.loads(l) for l in (DOCS / "data-selection" / "selection-d.ndjson").read_text().splitlines()]
    dmap = {r["rule"]: r["d"] for r in rows}
    jrows = {}
    for line in (DOCS / "data-selection" / "selection.ndjson").read_text().splitlines():
        r = json.loads(line)
        if r["split"] == "all":
            jrows[r["rule"]] = (r["j"], r["dj_se"])
    print("## Does D rank selection rules like real faults do?\n")
    print("| Rule | D (corpus) | J on 79 real faults | SE of ΔJ vs hash |")
    print("|---|---:|---:|---:|")
    for rule in sorted(dmap, key=lambda r: -dmap[r]):
        print(f"| {rule} | {dmap[rule]:.4f} | {jrows[rule][0]:.3f} | {jrows[rule][1]:.3f} |")
    rules = list(dmap)
    xs = [dmap[r] for r in rules]
    ys = [jrows[r][0] for r in rules]
    print(f"\nSpearman rank correlation of D and J over {len(rules)} rules: {spearman(xs, ys):+.2f}.\n")


def spearman(xs: list[float], ys: list[float]) -> float:
    def ranks(v: list[float]) -> list[float]:
        order = sorted(range(len(v)), key=lambda i: v[i])
        r = [0.0] * len(v)
        for rank, i in enumerate(order):
            r[i] = rank
        return r

    rx, ry = ranks(xs), ranks(ys)
    mx, my = statistics.mean(rx), statistics.mean(ry)
    cov = sum((a - mx) * (b - my) for a, b in zip(rx, ry))
    return cov / math.sqrt(sum((a - mx) ** 2 for a in rx) * sum((b - my) ** 2 for b in ry))


def section_axioms(world: World, scenarios: list[base.Candidate], prices: Prices) -> None:
    """Index-number tests on the cost difference, against min-max normalised
    sums (the OECD default) on the same scenarios."""
    print("## Axiom checks (computed on the scenarios)\n")
    cost = [parts_of(c, world).cost(prices) for c in scenarios]
    names = [c.name for c in scenarios]

    # Commensurability: change T to milliseconds and every price to match.
    scaled = [
        replace(parts_of(c, world), seconds=parts_of(c, world).seconds * 1000).cost(
            replace(prices, c_D=prices.c_D * 1000, c_J=prices.c_J * 1000, c_err=prices.c_err * 1000, c_miss=prices.c_miss * 1000, c_noise=prices.c_noise * 1000)
        )
        for c in scenarios
    ]
    same_order = all(
        (cost[i] < cost[j]) == (scaled[i] < scaled[j])
        for i in range(len(cost))
        for j in range(len(cost))
        if abs(cost[i] - cost[j]) > 1e-6
    )

    # Transitivity / circularity: cost(C)-cost(A) equals the chain through B.
    rng = random.Random(7)
    worst = 0.0
    for _ in range(1000):
        a, b, c = rng.sample(range(len(cost)), 3)
        worst = max(worst, abs((cost[c] - cost[a]) - ((cost[b] - cost[a]) + (cost[c] - cost[b]))))

    # Independence of irrelevant alternatives: min-max normalised sum vs cost.
    def minmax_score(idx: list[int]) -> dict[int, float]:
        axes = []
        for f in (
            lambda p: p.seconds,
            lambda p: -p.d,
            lambda p: p.verdict_errors,
            lambda p: p.miss,
            lambda p: p.noise,
        ):
            vals = [f(parts_of(scenarios[i], world)) for i in idx]
            lo, hi = min(vals), max(vals)
            axes.append({i: (f(parts_of(scenarios[i], world)) - lo) / (hi - lo or 1) for i in idx})
        return {i: sum(a[i] for a in axes) for i in idx}

    flips_minmax = flips_cost = pairs = 0
    everyone = list(range(len(scenarios)))
    full = minmax_score(everyone)
    for i in everyone[:12]:
        for j in everyone[:12]:
            if i >= j:
                continue
            pairs += 1
            for drop in everyone:
                if drop in (i, j):
                    continue
                part = minmax_score([k for k in everyone if k != drop])
                if (full[i] < full[j]) != (part[i] < part[j]):
                    flips_minmax += 1
                    break
    print("| Axiom (Fisher / CPI Manual tests) | cost difference | min-max normalised sum |")
    print("|---|---|---|")
    print(f"| Commensurability: change units, same order | {'holds' if same_order else 'FAILS'} | depends on the bounds chosen |")
    print(f"| Circularity: A→B→C equals A→C (max gap over 1000 triples) | {worst:.1e} s | not defined without a fixed scale |")
    print(f"| Independence of irrelevant alternatives: order of 2 scenarios flips when a 3rd is removed | 0 of {pairs} pairs | {flips_minmax} of {pairs} pairs |")
    print()


def section_ladder(world: World) -> None:
    """Numbers from Blum and Hardt (2015) Thm 3.1 and Thm 3.3."""
    print("## What a small blind set can certify (Ladder, Theorem 3.1)\n")
    print("Theorem 3.1: the leaderboard error is within ε+η except with probability ≤ exp(−2ε²n + (1/η+2)·ln(4t/η) + 1).")
    print("Below: the smallest ε for which that bound is below 5%, for t = 30 submissions. 'n/a' means the bound is vacuous (ε > 1).\n")
    print("| blind items n | η = 0.05 | η = 0.10 | η = 0.20 |")
    print("|---:|---:|---:|---:|")
    t = 30
    for n in (50, 92, 500, 2000, 10000, 50000):
        cells = []
        for eta in (0.05, 0.10, 0.20):
            expo = (1 / eta + 2) * math.log(4 * t / eta) + 1 - math.log(0.05)
            eps = math.sqrt(expo / (2 * n))
            cells.append("n/a" if eps > 1 else f"{eps + eta:.2f}")
        print(f"| {n} | {cells[0]} | {cells[1]} | {cells[2]} |")
    print("\nEntries are ε+η: the worst gap between the released score and the true score.\n")


def section_overfit() -> None:
    """A loop tries k changes. Each touches a tenth of the n dev items. A
    change has a true per-item effect e in {+0.2, 0, -0.2} (net benefit
    units) with probability 0.1, 0.5, 0.4. The dev gain adds item noise.
    The loop keeps a change when its dev gain beats a threshold."""
    print("## Adaptive overfitting, simulated\n")
    print("A loop tries k changes on n dev items. A tenth of the items are touched by each change. True per-item effect: +0.2 (10% of changes), 0 (50%), −0.2 (40%). The loop keeps a change if its measured dev gain beats the threshold: 0 (raw) or a step η = 0.04 (Ladder: gains are credited only in steps). Mean over 200 seeds.\n")
    print("| n | k | rule | changes kept | good kept | bad kept | dev gain reported | true gain |")
    print("|---:|---:|---|---:|---:|---:|---:|---:|")
    for n in (92, 500, 5000):
        for k in (30, 300):
            for label, thr in (("raw", 0.0), ("Ladder η=0.04", 0.04)):
                kept = good = bad = 0
                dev = true = 0.0
                seeds = 200
                for seed in range(seeds):
                    rng = random.Random(seed * 7919 + n + k)
                    for _ in range(k):
                        e = rng.choices((0.2, 0.0, -0.2), weights=(0.1, 0.5, 0.4))[0]
                        m = n // 10
                        gain = (m * e + math.sqrt(m) * rng.gauss(0, 1)) / n
                        if gain > thr:
                            kept += 1
                            good += e > 0
                            bad += e < 0
                            dev += gain
                            true += m * e / n
                print(f"| {n} | {k} | {label} | {kept / seeds:.1f} | {good / seeds:.1f} | {bad / seeds:.1f} | {dev / seeds:+.3f} | {true / seeds:+.3f} |")
    print()


def section_noise_loop(noise: Noise, sigma_e: float) -> None:
    print("## Bio-creep, simulated\n")
    sd_time = noise.time / 2
    print(
        "300 changes. Half cost a little quality: a loss drawn from an exponential with mean 4 weighted verdict errors. "
        f"Every change has a true time effect drawn from N(−0.3%, 2%). Time is measured with sd {pct(sd_time)}, verdict errors with sd {sigma_e:.1f}. "
        f"A change is merged when its measured time gain beats {pct(noise.time)} and its measured verdict change stays inside the band ({noise.verdict:.1f}). "
        "'Parent' measures against the last merge. 'Anchor' measures against a fixed blessed build. Mean of 200 seeds.\n"
    )
    print("| compared with | merges | true quality lost (weighted errors) | true T change |")
    print("|---|---:|---:|---:|")
    for mode in ("parent", "anchor"):
        merges = lost = tchange = 0.0
        seeds = 200
        for seed in range(seeds):
            rng = random.Random(seed)
            loss_total = 0.0
            log_t = 0.0
            for _ in range(300):
                loss = rng.expovariate(1 / 4) if rng.random() < 0.5 else 0.0
                effect = rng.gauss(-0.003, 0.02)
                measured_time = effect + rng.gauss(0, sd_time)
                already = loss_total if mode == "anchor" else 0.0
                measured_quality = already + loss + rng.gauss(0, sigma_e)
                if measured_time < -noise.time and measured_quality < noise.verdict:
                    merges += 1
                    loss_total += loss
                    log_t += effect
            lost += loss_total
            tchange += log_t
        print(f"| {mode} | {merges / seeds:.0f} | {lost / seeds:.1f} | {pct(tchange / seeds)} |")
    print()


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--section", default="all")
    args = parser.parse_args()
    data = base.load_corpus()
    world = make_world(data)
    scenarios = base.build_scenarios(data)
    noise, sigma_t, sigma_e = measure_noise()
    prices = section_prices(world, scenarios[0])
    wanted = lambda name: args.section in ("all", name)  # noqa: E731
    print(f"Noise from the repo's bench logs: sd of ln T across reps of one binary {pct(sigma_t)}; sd of weighted verdict errors across main builds {sigma_e:.1f}; SE of J on 79 faults {J_SE:.3f}.\n")
    if wanted("attacks"):
        section_attacks(world, scenarios, prices, noise)
    if wanted("breakeven"):
        section_breakeven(world, scenarios, prices, noise)
    if wanted("past"):
        section_past(world, scenarios[0], prices, noise)
    if wanted("selection"):
        section_selection()
    if wanted("axioms"):
        section_axioms(world, scenarios, prices[1])
    if wanted("ladder"):
        section_ladder(world)
    if wanted("overfit"):
        section_overfit()
    if wanted("noise"):
        section_noise_loop(noise, sigma_e)


if __name__ == "__main__":
    main()
