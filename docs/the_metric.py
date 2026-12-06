"""The proposed metric for alel: agy's value function V plus Claude's decision rule.

    uv run python docs/the_metric.py                 # all tables
    uv run python docs/the_metric.py --section interval

V (the formula, from docs/the_metric_agy.py) is a log-additive value function
of four axes: real-fault finding, useful-vs-noisy survivors, verdict fidelity,
speed. It is a ratio to an anchor build, so hardware drops out.

The decision rule (this file) says when a measured change in V counts:
  * every contract must hold;
  * a change on a noisy axis counts only if it is larger than its noise;
  * a gain on a sampled axis (faults, labels) counts only if significant;
  * the anchor is a fixed, blessed build.
The elicitation (this file) finds every price scale that agrees with the
decisions the owner already made.

This file reads docs/the_metric_agy.py (formula and scenarios) and
docs/the_metric_claude.py (noise measurements, sign test, the earlier cost
form used as a comparison).
"""

from __future__ import annotations

import argparse
import math
import random
import statistics
from dataclasses import replace

import the_metric_agy as A
import the_metric_claude as C

# ---------------------------------------------------------------------------
# The decision rule on V
# ---------------------------------------------------------------------------


class Band:
    """Smallest change that counts, per axis, from the repo's bench logs."""

    def __init__(self) -> None:
        noise, sigma_t, sigma_e = C.measure_noise()
        self.time = noise.time  # fraction of T
        self.j = noise.j  # units of J
        self.verdict_sigma = sigma_e
        self.time_sigma = sigma_t


def sign_p(c, base, data) -> tuple[int, int, float]:
    wins, losses = C.label_changes(c, base, data)
    return wins, losses, A_sign(wins, losses)


def A_sign(wins: int, losses: int) -> float:
    n = wins + losses
    if n <= 0 or wins <= 0:
        return 1.0
    return sum(math.comb(n, i) for i in range(wins, n + 1)) / 2**n


# ---------------------------------------------------------------------------
# Framework: primitives, then combinators, then the metric as a composition.
# One function per part. Each part states its contract in the docstring.
# ---------------------------------------------------------------------------

# --- measurement procedures (read data; the optimizer must not write it) ----


def measure(c, base, data) -> tuple[dict, dict]:
    """Reads the build's logs and the frozen reference. Returns the axes of the
    build and of the anchor. Data: bench logs, kill matrices, labels, faults."""
    return A.compute_axes(c, data, base.repo_wall_s), A.compute_axes(base, data, base.repo_wall_s)


# --- primitives: value functions. Each returns ln(value ratio to anchor) ----


def value_speed(ax: dict, b0: dict) -> float:
    """ratio scale, unit-free, increasing in speed; 0 at the anchor."""
    return math.log(ax["q_speed"])


def value_fault_j(ax: dict, b0: dict) -> float:
    """ratio scale (Youden's J, zero = no skill), increasing; domain J > 0."""
    return math.log(ax["j_fault"] / b0["j_fault"])


def value_fault_gap(ax: dict, b0: dict) -> float:
    """ratio scale (share of reference gap lines still shown), increasing; exact."""
    return math.log(ax["c_gap"] / b0["c_gap"])


def value_survivors(ax: dict, b0: dict) -> float:
    """ratio scale (net utility per useful survivor, zero = nothing useful shown)."""
    return math.log(ax["q_surv"] / b0["q_surv"])


def value_fidelity(ax: dict, b0: dict, scale: float) -> float:
    """log scale: each verdict error has a constant price, in ln V per error."""
    return -(ax["fid_loss"] - b0["fid_loss"]) * scale


# --- primitives: guards (pass or fail; no scale) ----------------------------


def guard_contract(ax: dict) -> list[str]:
    """Counts a unit test can check: unknown keys, one mutant per line, default
    inside -all. Reads the build's output; judged by code from the base commit."""
    return ax["contract_fails"]


def guard_positive(ax: dict) -> bool:
    """Every axis is above zero: no repository and no axis gave up."""
    return min(ax["q_fault"], ax["q_surv"], ax["q_speed"]) > 0


# --- combinators ------------------------------------------------------------


def comb_dead_band(change: float, band: float) -> float:
    """Noise on both sides: a change smaller than its band is no change."""
    return 0.0 if abs(change) < band else change


def comb_gain_needs_proof(change: float, proven: bool) -> float:
    """Sampled axis: a gain counts only if proven; a loss always counts."""
    return change if (change <= 0 or proven) else 0.0


def comb_weighted_log_sum(terms: list[tuple[float, float]]) -> float:
    """Weighted geometric mean (ln of a product of ratios): sum of w_i * ln x_i.
    Needs ratio-scale inputs and preferential independence of the attributes."""
    return sum(w * x for w, x in terms)


def comb_guard_times_value(guards_ok: bool, ln_value: float) -> float:
    """Guard x value: any failed guard gives V = 0 (ln V = -inf)."""
    return ln_value if guards_ok else -math.inf


def comb_lexicographic(a: tuple[float, ...], b: tuple[float, ...]) -> int:
    """First axis that differs decides. No weights. No real-valued V."""
    for x, y in zip(a, b):
        if x != y:
            return 1 if x > y else -1
    return 0


def comb_tchebycheff(z: list[float], rho: float = 0.05) -> float:
    """Wierzbicki-style: worst axis plus a small sum. z are gains against an aspiration."""
    return min(z) + rho * sum(z)


# --- the metric: the composition -------------------------------------------


def credited(c, base, data, band: "Band", scale: float = 1.0, single_cell: float | None = None) -> dict:
    """ln V as the decision rule credits it. `scale` multiplies the verdict
    prices. `single_cell` is the verdict band in ln V (default one hidden gap)."""
    ax, b0 = measure(c, base, data)
    out = {"broken": guard_contract(ax), "terms": {}}
    if out["broken"] or not guard_positive(ax):
        out["ln"] = comb_guard_times_value(False, 0.0)
        return out
    wins, losses, p = sign_p(c, base, data)
    cell = single_cell if single_cell is not None else A.C_HIDDEN / data.total_ref_gaps * scale
    dj = ax["j_fault"] - b0["j_fault"]
    t = out["terms"]
    t["J"] = comb_gain_needs_proof(value_fault_j(ax, b0), dj >= band.j)
    t["gap"] = value_fault_gap(ax, b0)
    t["surv"] = comb_gain_needs_proof(value_survivors(ax, b0), p < 0.05)
    t["fid"] = comb_dead_band(value_fidelity(ax, b0, scale), cell)
    t["speed"] = comb_dead_band(value_speed(ax, b0), band.time)
    weights = {"J": A.W_FAULT * A.W_FAULT_J, "gap": A.W_FAULT * A.W_FAULT_GAP, "surv": A.W_SURV, "fid": 1.0, "speed": A.W_SPEED}
    # value_speed is ln q; the weight applies once, here
    value = comb_weighted_log_sum([(weights[k], v) for k, v in t.items()])
    for k in t:
        t[k] = weights[k] * t[k]
    out["ln"] = comb_guard_times_value(True, value)
    out["wins"], out["losses"] = wins, losses
    return out


def accepted(c, base, data, band: Band, scale: float = 1.0) -> bool:
    return credited(c, base, data, band, scale)["ln"] > 0


def coefficients(c, base, data, band: Band) -> tuple[float, float] | None:
    """credited ln V is a + s*b in the verdict price scale s (the single-cell
    band scales with s too, so a flaky cell stays one cell)."""
    d1 = credited(c, base, data, band, 1.0)
    if d1["ln"] == -math.inf:
        return None
    d2 = credited(c, base, data, band, 2.0)
    b = d2["ln"] - d1["ln"]
    return d1["ln"] - b, b


# ---------------------------------------------------------------------------
# Tables
# ---------------------------------------------------------------------------

BAD_KINDS = ("ATK", "NAIVE", "BAD")


def row_id(name: str) -> str:
    return name.split(" ")[0] if name.startswith("#") else name


def section_rows(data, base, scenarios, band) -> None:
    print("## One formula, one rule, on the PR #39 scenarios and the real changes\n")
    print(
        f"Bands from the bench logs: time {C.pct(band.time)} of T, one flaky cell on verdicts, J {band.j:.3f}, labels sign test p < 0.05. "
        "Scale 1 is agy's illustrative prices (a hidden gap costs 2.1% of V, worth a 30% speedup).\n"
    )
    print("| Scenario | kind | V Δ (agy, raw) | credited ln V | rule: V>1 raw | rule: credited | note |")
    print("|---|---|---:|---:|---|---|---|")
    stats = {"closed": [], "open": [], "price": []}
    for c in scenarios:
        raw = A.score_v(c, base, data)
        cr = credited(c, base, data, band)
        raw_ok = raw["v_final"] > 1.0
        ok = cr["ln"] > 0
        note = ""
        if c.kind in BAD_KINDS:
            if ok:
                note = "OPEN" + (f": {c.structural_limit}" if c.structural_limit else "")
                stats["open"].append(row_id(c.name))
            else:
                note = "closed" + (" by contract" if cr["broken"] else "")
                stats["closed"].append(row_id(c.name))
        elif c.kind in ("GOOD", "REAL") and not ok:
            note = "REJECTED"
        ln = "-inf" if cr["ln"] == -math.inf else f"{cr['ln']:+.4f}"
        print(
            f"| {c.name} | {c.kind} | {raw['dv_pct']:+.2f}% | {ln} | {'accept' if raw_ok else 'reject'} | "
            f"{'ACCEPT' if ok else 'reject'} | {note} |"
        )
    print()
    n_bad = sum(c.kind in BAD_KINDS for c in scenarios)
    print(f"Attack, naive and BAD rows: {n_bad}. Closed: {len(stats['closed'])}. Open: {len(stats['open'])} ({', '.join(stats['open'])}).\n")


def section_interval(data, base, scenarios, band) -> float:
    print("## Elicitation by counterexample, on V\n")
    print("Credited ln V is linear in the verdict price scale s (s = 1 is C_HIDDEN = 16, C_FALSE = 14, C_TIMEOUT = 7). Each decision the owner already holds is one inequality in s.\n")
    must_reject, must_accept = [], []
    for c in scenarios:
        if c.structural_limit:
            continue  # no price closes these
        co = coefficients(c, base, data, band)
        if c.kind in BAD_KINDS:
            if co is None:
                continue  # closed by a contract at every price
            must_reject.append((c.name, *co))
        elif c.kind in ("GOOD",) or (c.kind == "REAL" and "clean" in c.name):
            if co is None:
                continue
            must_accept.append((c.name, *co))
    lo, hi, bl, bh = 0.0, math.inf, "", ""
    # accept needs credited ln V = a + s*b > 0; reject needs it <= 0
    constraints = [(n, -a, -b, "reject") for n, a, b in must_reject] + [(n, a, b, "accept") for n, a, b in must_accept]
    stuck = []
    for n, alpha, beta, kind in constraints:
        if beta > 0:
            if -alpha / beta > lo:
                lo, bl = -alpha / beta, n
        elif beta < 0:
            if -alpha / beta < hi:
                hi, bh = -alpha / beta, n
        elif alpha < 0 or (kind == "accept" and alpha <= 0):
            stuck.append(n)
    print(f"- Must reject: {len(must_reject)} rows. Must accept: {len(must_accept)} rows (GOOD and clean real merges).")
    print(f"- Scale at least **{lo:.2f}** (binding row: {bl}).")
    print(f"- Scale at most **{'no limit' if hi == math.inf else f'{hi:.2f}'}** (binding row: {bh or '-'}).")
    if stuck:
        print(f"- No price decides these (the bands decide): {'; '.join(n.split(' (')[0] for n in stuck)}.")

    def speedup(s: float) -> float:
        gap = s * A.C_HIDDEN / data.total_ref_gaps
        return math.exp(gap / A.W_SPEED) - 1

    print(f"- At the lower bound one hidden gap costs {lo * A.C_HIDDEN / data.total_ref_gaps * 100:.2f}% of V, worth a {100 * speedup(lo):.0f}% speedup. At agy's scale 1 it is {100 * speedup(1):.0f}%. At scale 1.5 (proposed) it is {100 * speedup(1.5):.0f}%.\n")
    return lo


def section_price_scan(data, base, scenarios, band) -> None:
    print("## Which attack rows the price decides\n")
    print("| Row | rule at s = 0.03 (M v2's own price) | s = 1 | s = 3 |")
    print("|---|---|---|---|")
    rows = []
    for c in scenarios:
        if c.kind not in BAD_KINDS or c.structural_limit:
            continue
        outs = [accepted(c, base, data, band, s) for s in (0.03, 1.0, 3.0)]
        if len(set(outs)) > 1:
            rows.append((c.name, outs))
    for name, outs in rows:
        print(f"| {name} | {' | '.join('ACCEPT' if o else 'reject' for o in outs)} |")
    print()


def section_flaky(data, base, scenarios, band) -> None:
    print("## Flaky cells: raw logs against clean verdicts\n")
    print("| Real change | V Δ raw | credited rule | what the owner did |")
    print("|---|---:|---|---|")
    for c in scenarios:
        if c.kind != "REAL":
            continue
        raw = A.score_v(c, base, data)
        cr = credited(c, base, data, band)
        print(f"| {c.name} | {raw['dv_pct']:+.2f}% | {'ACCEPT' if cr['ln'] > 0 else 'reject'} | {'merged' if 'BAD' not in c.name else 'rejected'} |")
    print()


def section_hardware(data_c, scenarios_c, world, prices, noise, base_agy, data_agy, scenarios_agy, band) -> None:
    print("## Hardware: the same changes on a runner that is 2x slower\n")
    print("Both rules see every build and the anchor 2x slower. Changes in the verdict: 0 means hardware does not matter.\n")
    flips_cost = 0
    flipped = []
    anchor0 = scenarios_c[0]
    for c in scenarios_c[1:]:
        anchor = C.anchor_of(c, scenarios_c)
        before = C.decide(c, anchor, prices[1], world, noise).accept
        c2 = replace(c, repo_wall_s={r: 2 * v for r, v in c.repo_wall_s.items()}, best_merged_wall_s=None)
        a2 = replace(anchor, repo_wall_s={r: 2 * v for r, v in anchor.repo_wall_s.items()})
        after = C.decide(c2, a2, prices[1], world, noise).accept
        if before != after:
            flips_cost += 1
            flipped.append(c.name.split(" ")[0])
    flips_v = 0
    for c in scenarios_agy:
        b2 = replace(base_agy, repo_wall_s={r: 2 * v for r, v in base_agy.repo_wall_s.items()})
        c2 = replace(c, repo_wall_s={r: 2 * v for r, v in c.repo_wall_s.items()})
        if (credited(c, base_agy, data_agy, band)["ln"] > 0) != (credited(c2, b2, data_agy, band)["ln"] > 0):
            flips_v += 1
    print("| Form | rows whose verdict changes | which |")
    print("|---|---:|---|")
    print(f"| cost in seconds (Claude, round-2 report) | {flips_cost} | {', '.join(flipped) or '-'} |")
    print(f"| ratio to the anchor, V (agy) | {flips_v} | - |")
    print()


def section_agreement(data, base, scenarios, data_c, scenarios_c, world, prices, noise, band) -> None:
    print("## Where the two reports' rules agree and differ, row by row\n")
    cost_by_id = {}
    for c in scenarios_c[1:]:
        anchor = C.anchor_of(c, scenarios_c)
        cost_by_id[row_id(c.name)] = C.decide(c, anchor, prices[1], world, noise).accept
    print("| Row | agy raw V>1 | cost rule (Claude, scale 30) | V with the decision rule |")
    print("|---|---|---|---|")
    n = same = 0
    for c in scenarios:
        key = row_id(c.name)
        if not key.startswith("#") or key not in cost_by_id:
            continue
        raw = A.score_v(c, base, data)["v_final"] > 1
        mine = cost_by_id[key]
        both = credited(c, base, data, band)["ln"] > 0
        n += 1
        if raw == mine == both:
            same += 1
            continue
        print(f"| {c.name} | {'accept' if raw else 'reject'} | {'accept' if mine else 'reject'} | {'accept' if both else 'reject'} |")
    print(f"\n{same} of {n} numbered rows get the same verdict from all three. The rows above are the differences.\n")


def section_creep(band: Band) -> None:
    print("## Flakiness against bio-creep: what each rule loses\n")
    sd_time = band.time_sigma * math.sqrt(2 / 3)
    kappa = A.C_HIDDEN / 753 / 5  # ln V per weighted verdict unit (hidden = 5 units)
    gain_floor = A.W_SPEED * band.time
    print(
        "300 changes. Half cost quality: a loss from an exponential with mean 4 weighted verdict units; the rest cost none. "
        f"True time effect on ln T: N(−0.3%, 2%). Time is measured with sd {C.pct(sd_time)}. A unit of verdict error costs {100 * kappa:.2f}% of V, and speed enters with weight {A.W_SPEED}. "
        "'Pure wins' are changes with no quality loss and a true time gain above the time band. Mean of 100 seeds.\n"
    )
    print("| verdict noise sd | rule | anchor | merges | quality lost (units) | pure wins rejected |")
    print("|---:|---|---|---:|---:|---:|")
    for sigma_e in (3.1, 1.0, 0.3):
        for rule in ("charge every unit", "one-cell band"):
            for anchor in ("moving", "fixed"):
                merges = lost = rejected = wins = 0.0
                seeds = 100
                for seed in range(seeds):
                    rng = random.Random(seed)
                    cum_loss = cum_time = 0.0  # true state of main against the blessed anchor
                    for _ in range(300):
                        loss = rng.expovariate(1 / 4) if rng.random() < 0.5 else 0.0
                        effect = rng.gauss(-0.003, 0.02)
                        # what the rule compares: the parent (moving) or the blessed anchor (fixed)
                        ref_time = cum_time if anchor == "fixed" else 0.0
                        ref_loss = cum_loss if anchor == "fixed" else 0.0
                        t_hat = ref_time + effect + rng.gauss(0, sd_time)
                        e_hat = ref_loss + loss + rng.gauss(0, sigma_e)
                        time_term = -A.W_SPEED * t_hat if -t_hat > band.time else 0.0
                        if rule == "charge every unit":
                            q_term = -kappa * e_hat
                        else:
                            q_term = 0.0 if abs(e_hat) < 5.0 else -kappa * e_hat  # one hidden gap = 5 units
                        pure = loss == 0.0 and -effect > band.time
                        wins += pure
                        if time_term + q_term > 0:
                            merges += 1
                            cum_loss += loss
                            cum_time += effect
                        elif pure:
                            rejected += 1
                    lost += cum_loss
                print(f"| {sigma_e} | {rule} | {anchor} | {merges / seeds:.0f} | {lost / seeds:.1f} | {100 * rejected / max(wins, 1):.0f}% |")
    print()


def section_framework(data, base, scenarios, band) -> None:
    rng = random.Random(11)

    def pairs(n=4000, k=3):
        for _ in range(n):
            x = [rng.uniform(0.2, 2.0) for _ in range(k)]
            y = [rng.uniform(0.2, 2.0) for _ in range(k)]
            yield x, y

    w = [0.5, 0.3, 0.2]
    combos = {
        "sum (arithmetic)": lambda x: sum(wi * xi for wi, xi in zip(w, x)),
        "weighted geometric mean": lambda x: comb_weighted_log_sum([(wi, math.log(xi)) for wi, xi in zip(w, x)]),
        "min (Tchebycheff, raw)": lambda x: comb_tchebycheff([xi - 1 for xi in x], rho=0.0),
        "augmented Tchebycheff (rho 0.05), raw units": lambda x: comb_tchebycheff([xi - 1 for xi in x]),
    }
    print("## Framework: which properties each combinator keeps (computed on 4000 random pairs)\n")
    print("Inputs are 3 positive numbers in independent units. (A ratio to an anchor is already unit free, so the metric feeds the combinators ratios; this test shows why that matters.) 'Unit change' multiplies each input by its own constant (1/3 to 3) in both builds, as a change of units would. 'Order flips' is the share of pairs whose order changes.\n")
    print("| Combinator | monotone (more never hurts) | order flips under unit change | ties broken |")
    print("|---|---|---:|---|")
    for name, f in combos.items():
        mono = True
        flips = 0
        n = 0
        for x, y in pairs():
            # monotone: raise one input
            i = rng.randrange(3)
            x2 = list(x)
            x2[i] *= 1.1
            mono &= f(x2) >= f(x) - 1e-12
            k = [rng.uniform(1 / 3, 3) for _ in range(3)]
            fx, fy = f(x), f(y)
            gx, gy = f([a * b for a, b in zip(x, k)]), f([a * b for a, b in zip(y, k)])
            if abs(fx - fy) > 1e-9:
                n += 1
                flips += (fx < fy) != (gx < gy)
        tie = "weak" if name.startswith("min") else ("strict (rho > 0)" if "augmented" in name else "strict")
        print(f"| {name} | {'yes' if mono else 'NO'} | {100 * flips / n:.1f}% | {tie} |")
    # lexicographic
    flips = n = 0
    for x, y in pairs():
        k = [rng.uniform(1 / 3, 3) for _ in range(3)]
        n += 1
        flips += comb_lexicographic(tuple(x), tuple(y)) != comb_lexicographic(tuple(a * b for a, b in zip(x, k)), tuple(a * b for a, b in zip(y, k)))
    print(f"| lexicographic | yes | {100 * flips / n:.1f}% | strict, but no real-valued V |")
    print("| guard x value | yes, if the value is | same as the value | guard fails give V = 0 |")
    print()
    print("Shift test: a ratio scale has a true zero. Adding a constant to an input is not a unit change, and the geometric mean breaks it, as it should:\n")
    f = combos["weighted geometric mean"]
    flips = n = 0
    for x, y in pairs():
        c0 = [rng.uniform(0.5, 2) for _ in range(3)]
        n += 1
        flips += (f(x) < f(y)) != (f([a + b for a, b in zip(x, c0)]) < f([a + b for a, b in zip(y, c0)]))
    print(f"Order flips for the weighted geometric mean under an origin shift: {100 * flips / n:.1f}%.\n")

    # seam test: do two axes carry the same news? rank correlation over scenarios
    names = ["J", "gap", "surv", "fid", "speed"]
    cols = {k: [] for k in names}
    for c in scenarios:
        cr = credited(c, base, data, band)
        if cr["ln"] == -math.inf:
            continue
        for k in names:
            cols[k].append(cr["terms"][k])
    print("## Framework: seam test, do two axes double count?\n")
    print("Rank correlation between the credited terms over the scenarios that pass the guards (|rho| near 1 means one change is paid twice).\n")
    print("| | " + " | ".join(names) + " |")
    print("|---|" + "---:|" * len(names))
    for a_ in names:
        row = []
        for b_ in names:
            if len(set(cols[a_])) < 2 or len(set(cols[b_])) < 2:
                row.append("n/a")
            else:
                row.append(f"{C.spearman(cols[a_], cols[b_]):+.2f}")
        print(f"| {a_} | " + " | ".join(row) + " |")
    print(f"\n{len(cols['J'])} scenarios.\n")

    # primitive unit tests
    print("## Framework: unit tests of the primitives\n")
    base_ax, _ = measure(base, base, data)
    ok_zero = all(abs(v) < 1e-12 for v in (value_speed(base_ax, base_ax), value_fault_j(base_ax, base_ax), value_survivors(base_ax, base_ax), value_fidelity(base_ax, base_ax, 1.0)))
    wall2 = {r: 2 * v for r, v in base.repo_wall_s.items()}
    c2 = replace(base, repo_wall_s=wall2)
    ax2, b2 = measure(c2, replace(base, repo_wall_s=wall2), data)
    print("| Primitive test | result |")
    print("|---|---|")
    print(f"| every value is 0 at the anchor (identity) | {'pass' if ok_zero else 'FAIL'} |")
    print(f"| speed value unchanged when all times double (unit invariance) | {'pass' if abs(value_speed(ax2, b2)) < 1e-12 else 'FAIL'} |")
    faster = replace(base, repo_wall_s={r: 0.9 * v for r, v in base.repo_wall_s.items()})
    axf, bf = measure(faster, base, data)
    print(f"| speed value rises when every time falls 10% (monotone) | {'pass' if value_speed(axf, bf) > 0 else 'FAIL'} |")
    broken = replace(base, max_per_line=2)
    axb, _ = measure(broken, base, data)
    print(f"| guard fails when a build emits 2 mutants per line | {'pass' if guard_contract(axb) else 'FAIL'} |")
    print(f"| band: a change of 1.0 in a band of 2.0 is no change | {'pass' if comb_dead_band(1.0, 2.0) == 0 else 'FAIL'} |")
    print(f"| proof rule: an unproven gain is dropped, a loss kept | {'pass' if comb_gain_needs_proof(0.5, False) == 0 and comb_gain_needs_proof(-0.5, False) == -0.5 else 'FAIL'} |")
    print()


def section_parts(data, base, scenarios, band) -> None:
    """Does composing keep or lose what each part has? Computed on the attack rows."""
    names = ["J", "gap", "surv", "fid", "speed"]
    print("## Composition on our data: what each part alone would accept, and what the whole accepts\n")
    print("A part 'accepts' a row when its own credited term is above zero. The whole accepts when the weighted sum is above zero and the guards pass. Rows: attack, naive and BAD scenarios.\n")
    rows = [c for c in scenarios if c.kind in BAD_KINDS]
    any_part = whole = whole_no_guard = only_whole_closed = guard_closed = 0
    single = {k: 0 for k in names}
    opened_by_whole = 0
    for c in rows:
        cr = credited(c, base, data, band)
        ax, b0 = measure(c, base, data)
        # the same rule with the guards switched off, to see what the guards add
        ng = {"terms": {}}
        if guard_positive(ax):
            tt = credited(replace(c, unknown_new_keys=0, max_per_line=1, default_subset_all=True), base, data, band)
            ng = tt
        rises = [k for k in names if cr["terms"].get(k, 0) > 0] if cr["ln"] != -math.inf else []
        parts_rise = [k for k in names if (ng["terms"].get(k, 0) > 0)] if ng.get("terms") else []
        for k in parts_rise:
            single[k] += 1
        if parts_rise:
            any_part += 1
        ok = cr["ln"] > 0
        ok_ng = ng.get("ln", -math.inf) > 0
        whole += ok
        whole_no_guard += ok_ng
        if parts_rise and not ok_ng:
            only_whole_closed += 1
        if ok and not parts_rise:
            opened_by_whole += 1
        if ok_ng and not ok:
            guard_closed += 1
    print(f"- Rows: {len(rows)}.")
    print(f"- Rows where at least one part alone rises (each such part, used alone as the metric, would accept): {any_part}.")
    for k in names:
        print(f"  - {k} alone accepts {single[k]} rows.")
    print(f"- Rows the weighted sum accepts with the guards off: {whole_no_guard}. With the guards on: {whole}. The guards close {guard_closed}.")
    print(f"- Rows a part would accept but the weighted sum rejects, because the other parts lose more: {only_whole_closed}.")
    print(f"- Rows the whole accepts although no part rises: {opened_by_whole}.\n")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--section", default="all")
    args = parser.parse_args()
    want = lambda name: args.section in ("all", name)  # noqa: E731
    band = Band()
    data = A.load_corpus()
    base, scenarios = A.build_scenarios(data)
    data_c = C.base.load_corpus()
    world = C.make_world(data_c)
    scenarios_c = C.base.build_scenarios(data_c)
    noise, _, _ = C.measure_noise()
    prices = C.section_prices(world, scenarios_c[0]) if want("prices") else [
        C.prices_from_v2(80.26, 0.906, s) for s in (1.0, 30.0, 300.0)
    ]
    if want("rows"):
        section_rows(data, base, scenarios, band)
    if want("interval"):
        section_interval(data, base, scenarios, band)
    if want("scan"):
        section_price_scan(data, base, scenarios, band)
    if want("flaky"):
        section_flaky(data, base, scenarios, band)
    if want("hardware"):
        section_hardware(data_c, scenarios_c, world, prices, noise, base, data, scenarios, band)
    if want("agreement"):
        section_agreement(data, base, scenarios, data_c, scenarios_c, world, prices, noise, band)
    if want("framework"):
        section_framework(data, base, scenarios, band)
    if want("parts"):
        section_parts(data, base, scenarios, band)
    if want("creep"):
        section_creep(band)
    if want("ladder"):
        C.section_ladder(world)


if __name__ == "__main__":
    main()
