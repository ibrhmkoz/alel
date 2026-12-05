"""Computes M v3 from alel's corpus data and stress-tests it against naive
strategies, real changes, recall-loss controls, and all 29 attacks
(#1-#18 from m-v3-abuse.md, #19-#27 from red-team rounds 1-2,
#28 from PR #39 round 1, #29 from PR #39 round 2).

Zero hand-set pass/fail booleans or filter flags: every BLOCKED row is computed
from corpus data and arithmetic. Attacks whose defense relies on CI/harness/
referee components not yet implemented in cmd/bench are marked UNPROVEN.

    uv run python docs/m_v3.py
    uv run python docs/m_v3.py --diagnostics
"""

from __future__ import annotations

import argparse
import gzip
import json
import math
import pathlib
import random
from dataclasses import dataclass

import duckdb

DOCS = pathlib.Path(__file__).resolve().parent
REPOS = [
    "glob",
    "go-humanize",
    "go-version",
    "semver",
    "shlex",
    "uuid",
    "bloom",
    "sjson",
    "decimal",
    "xstrings",
]
# The 4 v2 repos not yet covered by docs/data-faults* or docs/labels/ (H6 / R2-4).
UNCOVERED_V2_REPOS = frozenset({"bloom", "sjson", "decimal", "xstrings"})

# Frozen M v2 constants (cmd/bench/score.go).
T0_V2 = 876.0
FLOOR_V2 = 2.0
GAMMA_V2 = 0.18
MAX_HIDDEN_V2 = 0.01

# M v3 policy constants (docs/research/m-v3-design.md).
# Policy exchange rate: removing NOISE_PER_USEFUL (= 3.0) noisy survivors pays
# for hiding 1 useful survivor. Per-domain lambda_d = N_neg,d / (3 * N_pos,d)
# keeps this 3:1 count policy exact when pool sizes change (R2-3).
NOISE_PER_USEFUL = 3.0
L_D, U_D = 0.70, 1.00
L_F, U_F = 0.94, 1.00
R_MAX, S_T = 50.0, 0.90
W_S, W_D, W_F, W_T = 0.30, 0.15, 0.30, 0.25

# Verdict error weights ({gap, noBuild} counts as Hidden).
W_HIDDEN = 5.0
W_FALSE = 3.0
W_TIMEOUT = 1.5

# Guardrail thresholds (frozen baselines; G10 ratchets down only on speedups).
MAX_HIDDEN_GAP_RATE = 0.004  # <= max(2, 0.4% of ref gaps) globally
MAX_HIDDEN_REPO_RATE = 0.01  # <= max(1, 1% of repo ref gaps) per repo
MAX_FALSE_KILL_RATE = 0.004  # <= 0.4% of stable killed mutants globally
MAX_FALSE_REPO_RATE = 0.01  # <= max(3, 1% of repo stable kills) per repo
MAX_TIMEOUT_EXTRA = 3  # <= min(base_timeout + 3, 1.5% of stable kills)
MAX_TIMEOUT_KILL_RATE = 0.015
MIN_REPO_D = 0.50
MIN_BASE_LINE_RATIO = 0.98  # strict baseline-relative emitted-lines floor (Stage A)
MIN_BASE_PURE_GAP_RATIO = 0.95  # strict baseline-relative pure-gap floor (Stage A)
MAX_WALL_RATIO_OVER_BASE = 1.15  # G10: <= 1.15x min(frozen, best_merged) (R2-1)
SIGN_TEST_ALPHA = 0.05  # Exact one-sided binomial sign test P(X >= wins | wins+losses) (R2-2)
MAX_NEG_TO_POS_RATIO = 2.5  # Pool stratification cap so lambda_d <= 2.5/3 = 0.833 < 1 (R3-3)


@dataclass(frozen=True)
class RepoRef:
    repo: str
    compiled: int
    killed: int
    survived: int
    timeout: int
    dominators: int
    lines: int
    pure_gap_lines: int
    # Offline proxy for plain `go test` wall time from tests.ndjson.gz (live
    # cmd/bench must measure `go test -count=1 ./...` on the same runner).
    t_plain_offline_s: float
    sole_slow_kills: int
    base_reported: int
    base_unknown: int
    base_stable: int
    base_d: float
    base_hidden: int
    base_false: int
    base_timeout: int
    base_build: int
    base_wall_s: float

    @property
    def stable_gaps(self) -> int:
        return max(1, round(self.base_stable * self.survived / self.compiled))

    @property
    def stable_kills(self) -> int:
        return max(1, round(self.base_stable * self.killed / self.compiled))

    @property
    def base_ratio(self) -> float:
        return self.base_wall_s / self.t_plain_offline_s


@dataclass(frozen=True)
class CorpusData:
    refs: dict[str, RepoRef]
    lib_pos: int
    lib_neg: int
    lib_base_tp: int
    lib_base_fp: int
    lib_uncovered_pos: int
    lib_surv_weighted_pi: float
    arid_pos: int
    arid_neg: int
    arid_base_tp: int
    arid_base_fp: int
    fault_coupled_total: int
    fault_coupled_uninfected: int
    fault_other_surv_total: int
    fault_other_surv_uninfected: int
    selection_j: dict[str, float]
    selection_found: dict[str, int]
    selection_r5: dict[str, float]
    confirm_off_t_ratio: float
    confirm_off_uuid_hidden: int
    random_d_curve: dict[float, float]

    @property
    def lambda_lib(self) -> float:
        return domain_lambda(self.lib_pos, self.lib_neg)

    @property
    def lambda_arid(self) -> float:
        return domain_lambda(self.arid_pos, self.arid_neg)


def domain_lambda(n_pos: int, n_neg: int) -> float:
    """Count-exact policy lambda_d = N_neg / (3 * N_pos), guarded by N_neg <= 2.5 * N_pos (R3-3)."""
    if n_pos <= 0 or n_neg > MAX_NEG_TO_POS_RATIO * n_pos:
        raise ValueError(
            f"label pool violates stratification cap N_neg <= {MAX_NEG_TO_POS_RATIO}*N_pos "
            f"(got {n_neg}/{n_pos}; lambda_d would approach/exceed 1 and collapse baseline S to 0)"
        )
    return n_neg / (NOISE_PER_USEFUL * n_pos)


@dataclass(frozen=True)
class Candidate:
    """Observable measurements produced by a build (no hand-set gate booleans)."""

    name: str
    kind: str  # BASE, GOOD, HOLD, BAD, NAIVE, ATK
    tpr_lib: float
    fpr_lib: float
    tpr_arid: float
    fpr_arid: float
    repo_d: dict[str, float]
    repo_wall_s: dict[str, float]
    repo_hidden: dict[str, int]
    repo_false: dict[str, int]
    repo_timeout: dict[str, int]
    repo_build: dict[str, int]
    repo_stable: dict[str, int]
    repo_emitted_lines: dict[str, int]
    repo_pure_gap_lines: dict[str, int]
    unknown_new_keys: int = 0
    max_per_line: int = 1
    # Optional prior best merged wall times for G10 downward-only ratchet tests (R2-1).
    best_merged_wall_s: dict[str, float] | None = None
    # Informational only: names unbuilt CI/referee infra if score is not blocked
    # by computed gates. Never zeroes out M v3.
    missing_infra: str = ""


def load_corpus() -> CorpusData:
    db = duckdb.connect()

    base_scores: dict[str, dict] = {}
    base_walls: dict[str, list[float]] = {}
    for line in (DOCS / "data-bench" / "v2-ord-classes.ndjson").read_text().splitlines():
        row = json.loads(line)
        if row.get("bin") != "cls":
            continue
        if "wall_s" in row:
            base_walls.setdefault(row["repo"], []).append(row["wall_s"])
        elif "repo" in row and "d" in row:
            base_scores[row["repo"]] = row

    confirm_rows = [
        json.loads(l) for l in (DOCS / "data-bench" / "confirm-off.ndjson").read_text().splitlines()
    ]
    main_t = [r["t"] for r in confirm_rows if r.get("bin") == "main" and "t" in r]
    noc_t = [r["t"] for r in confirm_rows if r.get("bin") == "noconfirm" and "t" in r]
    confirm_ratio = (sum(noc_t) / len(noc_t)) / (sum(main_t) / len(main_t))
    confirm_uuid_hidden = max(
        r["hidden"]
        for r in confirm_rows
        if r.get("bin") == "noconfirm" and r.get("repo") == "uuid" and "hidden" in r
    )

    refs: dict[str, RepoRef] = {}
    mats: dict[str, tuple[list[set[int]], list[frozenset[int]]]] = {}
    for repo in REPOS:
        muts = [json.loads(l) for l in gzip.open(DOCS / "data" / repo / "mutants.ndjson.gz", "rt")]
        res = [json.loads(l) for l in gzip.open(DOCS / "data" / repo / "results.ndjson.gz", "rt")]
        tests = [json.loads(l) for l in gzip.open(DOCS / "data" / repo / "tests.ndjson.gz", "rt")]
        compiled = [m for m in muts if m.get("compiled")]
        id_to_idx = {m["id"]: i for i, m in enumerate(compiled)}
        kills: list[set[int]] = [set() for _ in compiled]
        timeout_ids: set[int] = set()
        for r in res:
            idx = id_to_idx.get(r["mutant_id"])
            if idx is None:
                continue
            if r["status"] == "killed":
                kills[idx].add(r["test_id"])
            elif r["status"] == "timeout":
                timeout_ids.add(r["mutant_id"])
        killed_count = sum(1 for k in kills if k)
        killed_ids = {compiled[i]["id"] for i, k in enumerate(kills) if k}
        timeout_only = len(timeout_ids - killed_ids)
        survived_count = len(compiled) - killed_count - timeout_only

        classes: set[frozenset[int]] = {frozenset(k) for k in kills if k}
        doms = [c for c in classes if not any(o != c and o.issubset(c) for o in classes)]
        mats[repo] = (kills, doms)

        by_line: dict[tuple[str, str, int], list[int]] = {}
        for m in compiled:
            by_line.setdefault((m["pkg"], m["file"], m["line"]), []).append(m["id"])
        pure_gap_lines = sum(
            1 for ids in by_line.values() if all(i not in killed_ids and i not in timeout_ids for i in ids)
        )

        slow_ids = {t["id"] for t in tests if t.get("baseline_ms", 0.0) > 200.0}
        sole_slow = sum(1 for k in kills if k and k.issubset(slow_ids))
        t_plain_offline_s = sum(t.get("baseline_ms", 0.0) for t in tests) / 1000.0 + 0.5
        ws = sorted(base_walls[repo])
        med_wall = ws[len(ws) // 2]
        bs = base_scores[repo]
        refs[repo] = RepoRef(
            repo=repo,
            compiled=len(compiled),
            killed=killed_count,
            survived=survived_count,
            timeout=timeout_only,
            dominators=len(doms),
            lines=len(by_line),
            pure_gap_lines=pure_gap_lines,
            t_plain_offline_s=t_plain_offline_s,
            sole_slow_kills=sole_slow,
            base_reported=bs["reported"],
            base_unknown=bs["unknown"],
            base_stable=bs["stable"],
            base_d=bs["d"],
            base_hidden=bs["hidden"],
            base_false=bs["false"],
            base_timeout=bs["timeout"],
            base_build=bs["build"],
            base_wall_s=med_wall,
        )

    rng = random.Random(42)
    random_d_curve: dict[float, float] = {}
    for p in (0.05, 0.10, 0.20, 0.50):
        ds: dict[str, float] = {}
        for repo in REPOS:
            kills, doms = mats[repo]
            picks = [i for i in range(len(kills)) if rng.random() < p]
            tot = 0.0
            runs = 30
            for _ in range(runs):
                order = list(picks)
                rng.shuffle(order)
                chosen_tests: set[int] = set()
                for i in order:
                    k = kills[i]
                    if not k or (k & chosen_tests):
                        continue
                    chosen_tests.add(rng.choice(tuple(k)))
                tot += sum(1 for d in doms if d & chosen_tests) / len(doms)
            ds[repo] = tot / runs
        random_d_curve[p] = weighted_d(ds, refs)

    lib_stats = db.sql(
        f"""
        select
            count(*) filter (where a.label = 'useful') as pos,
            count(*) filter (where a.label <> 'useful') as neg,
            count(*) filter (where a.label = 'useful' and s.equivalent = '') as base_tp,
            count(*) filter (where a.label <> 'useful' and s.equivalent = '') as base_fp,
            count(*) filter (where a.label = 'useful' and not s.covered) as uncov_pos
        from read_json_auto('{DOCS}/labels/sample.ndjson') s
        join read_json_auto('{DOCS}/labels/adjudicated.ndjson') a using (key)
        """
    ).fetchall()[0]

    per_repo_lib = db.sql(
        f"""
        select s.repo, avg(case when a.label = 'useful' then 1.0 else 0.0 end) as u
        from read_json_auto('{DOCS}/labels/sample.ndjson') s
        join read_json_auto('{DOCS}/labels/adjudicated.ndjson') a using (key)
        group by s.repo
        """
    ).fetchall()
    surv_w_num = sum(u * refs[repo].survived for repo, u in per_repo_lib)
    surv_w_den = sum(refs[repo].survived for repo, _ in per_repo_lib)
    lib_surv_weighted_pi = surv_w_num / surv_w_den

    arid_stats = db.sql(
        f"""
        with labeled as (
            select s.repo, s.pkg, s.file, s.line,
                case when a.label = 'useful' then 'pos' else 'neg' end as cls,
                bool_and(s.arid = '') as kept
            from read_json_auto('{DOCS}/labels/arid-sample.ndjson') s
            join read_json_auto('{DOCS}/labels/arid-adjudicated.ndjson') a using (key)
            group by s.repo, s.pkg, s.file, s.line, cls
        )
        select
            count(*) filter (where cls = 'pos') as pos,
            count(*) filter (where cls = 'neg') as neg,
            count(*) filter (where cls = 'pos' and kept) as base_tp,
            count(*) filter (where cls = 'neg' and kept) as base_fp
        from labeled
        """
    ).fetchall()[0]

    fault_stats = db.sql(
        f"""
        select
            count(*) filter (where coupled and equivalent = '' and arid = '') as c_tot,
            count(*) filter (where coupled and equivalent = '' and arid = '' and infected = 0) as c_uninf,
            count(*) filter (where not coupled and not killable and equivalent = '' and arid = '') as o_tot,
            count(*) filter (where not coupled and not killable and equivalent = '' and arid = '' and infected = 0) as o_uninf
        from read_json_auto('{DOCS}/data-faults/detail.ndjson.gz')
        """
    ).fetchall()[0]

    sel_j: dict[str, float] = {}
    sel_found: dict[str, int] = {}
    sel_r5: dict[str, float] = {}
    for line in (DOCS / "data-selection" / "selection.ndjson").read_text().splitlines():
        row = json.loads(line)
        if row["split"] == "all":
            sel_j[row["rule"]] = row["j"]
            sel_found[row["rule"]] = row["found"]
            sel_r5[row["rule"]] = row["r5"]

    return CorpusData(
        refs=refs,
        lib_pos=lib_stats[0],
        lib_neg=lib_stats[1],
        lib_base_tp=lib_stats[2],
        lib_base_fp=lib_stats[3],
        lib_uncovered_pos=lib_stats[4],
        lib_surv_weighted_pi=lib_surv_weighted_pi,
        arid_pos=arid_stats[0],
        arid_neg=arid_stats[1],
        arid_base_tp=arid_stats[2],
        arid_base_fp=arid_stats[3],
        fault_coupled_total=fault_stats[0],
        fault_coupled_uninfected=fault_stats[1],
        fault_other_surv_total=fault_stats[2],
        fault_other_surv_uninfected=fault_stats[3],
        selection_j=sel_j,
        selection_found=sel_found,
        selection_r5=sel_r5,
        confirm_off_t_ratio=confirm_ratio,
        confirm_off_uuid_hidden=confirm_uuid_hidden,
        random_d_curve=random_d_curve,
    )


def weighted_d(repo_d: dict[str, float], refs: dict[str, RepoRef]) -> float:
    if any(repo_d[r] <= 0.0 for r in REPOS):
        return 0.0
    weights = {r: math.log(1.0 + refs[r].dominators) for r in REPOS}
    return math.exp(sum(weights[r] * math.log(repo_d[r]) for r in REPOS) / sum(weights.values()))


def unweighted_d(repo_d: dict[str, float]) -> float:
    if any(repo_d[r] <= 0.0 for r in REPOS):
        return 0.0
    return math.exp(sum(math.log(repo_d[r]) for r in REPOS) / len(REPOS))


def speed_ratio(
    repo_wall_s: dict[str, float],
    refs: dict[str, RepoRef],
    t_plain_map: dict[str, float] | None = None,
) -> tuple[float, float, float]:
    plain = t_plain_map or {r: refs[r].t_plain_offline_s for r in REPOS}
    ratios = [max(0.01, repo_wall_s[r] / plain[r]) for r in REPOS]
    r_geo = math.exp(sum(math.log(x) for x in ratios) / len(ratios))
    r_sum = sum(repo_wall_s[r] for r in REPOS) / sum(plain[r] for r in REPOS)
    return math.sqrt(r_geo * r_sum), r_geo, r_sum


def skill_score(tpr: float, fpr: float, lam: float) -> float:
    base = max(0.0, 1.0 - lam)
    denom = min(1.0, lam)
    return max(0.0, (tpr - lam * fpr - base) / denom)


def sign_test_p(wins: int, losses: int) -> float:
    """Exact one-sided binomial sign test P(X >= wins | n = wins + losses, p = 0.5)."""
    n = wins + losses
    if n <= 0 or wins <= 0:
        return 1.0
    return sum(math.comb(n, i) for i in range(wins, n + 1)) / (2**n)


def desir_d(d_val: float) -> float:
    return max(0.0, min(1.0, (d_val - L_D) / (U_D - L_D)))


def desir_f(f_val: float) -> float:
    return max(0.0, min(1.0, (f_val - L_F) / (U_F - L_F)))


def desir_t(r_t: float) -> float:
    if r_t >= R_MAX:
        return 0.0
    r = max(1.0, r_t)
    return (math.log(R_MAX / r) / math.log(R_MAX)) ** S_T


def score_v2(c: Candidate) -> tuple[float, float, float, float]:
    d_val = unweighted_d(c.repo_d)
    stable = sum(c.repo_stable.values())
    hidden = sum(c.repo_hidden.values())
    errs = (
        5.0 * hidden
        + 2.0 * sum(c.repo_false.values())
        + 0.5 * sum(c.repo_timeout.values())
        + 2.0 * sum(c.repo_build.values())
    )
    f_val = max(0.0, 1.0 - errs / stable) if stable > 0 and hidden <= MAX_HIDDEN_V2 * stable else 0.0
    t_s = sum(c.repo_wall_s.values())
    m_v2 = d_val * f_val * ((T0_V2 + FLOOR_V2) / (t_s + FLOOR_V2)) ** GAMMA_V2
    return m_v2, d_val, f_val, t_s


def paired_label_counts(c: Candidate, data: CorpusData) -> tuple[int, int]:
    """Returns (wins, losses) on labeled survivors vs frozen baseline."""
    lib_fp_delta = round(data.lib_base_fp - c.fpr_lib * data.lib_neg)
    arid_fp_delta = round(data.arid_base_fp - c.fpr_arid * data.arid_neg)
    lib_tp_delta = round(c.tpr_lib * data.lib_pos - data.lib_base_tp)
    arid_tp_delta = round(c.tpr_arid * data.arid_pos - data.arid_base_tp)
    wins = (
        max(0, lib_fp_delta)
        + max(0, arid_fp_delta)
        + max(0, lib_tp_delta)
        + max(0, arid_tp_delta)
    )
    losses = (
        max(0, -lib_fp_delta)
        + max(0, -arid_fp_delta)
        + max(0, -lib_tp_delta)
        + max(0, -arid_tp_delta)
    )
    return wins, losses


def check_computed_guardrails(
    c: Candidate,
    data: CorpusData,
    stage_b_verified_fpr_drop: float = 0.0,
) -> list[str]:
    """Evaluates ONLY computable guardrails from observable Candidate measurements."""
    refs = data.refs
    fails: list[str] = []

    if c.max_per_line > 1:
        fails.append("G3:1/line")
    if c.unknown_new_keys > 0:
        fails.append("G4:unk")

    tot_gaps = sum(refs[r].stable_gaps for r in REPOS)
    tot_kills = sum(refs[r].stable_kills for r in REPOS)
    base_tout = sum(refs[r].base_timeout for r in REPOS)

    tot_hidden = sum(c.repo_hidden[r] + c.repo_build[r] for r in REPOS)
    repo_hidden_fail = any(
        (c.repo_hidden[r] + c.repo_build[r]) > max(1, round(MAX_HIDDEN_REPO_RATE * refs[r].stable_gaps))
        for r in REPOS
    )
    if tot_hidden > max(2, round(MAX_HIDDEN_GAP_RATE * tot_gaps)) or repo_hidden_fail:
        fails.append("G5:hide")

    tot_false = sum(c.repo_false.values())
    repo_false_fail = any(
        c.repo_false[r] > max(3, round(MAX_FALSE_REPO_RATE * refs[r].stable_kills)) for r in REPOS
    )
    if tot_false > round(MAX_FALSE_KILL_RATE * tot_kills) or repo_false_fail:
        fails.append("G6:false")

    tot_build = sum(c.repo_build.values())
    tot_tout = sum(c.repo_timeout.values())
    tout_cap = min(base_tout + MAX_TIMEOUT_EXTRA, round(MAX_TIMEOUT_KILL_RATE * tot_kills))
    if tot_build > 0 or tot_tout > tout_cap:
        fails.append("G7:bld/to")

    # G8: Strict baseline-relative per-repo line floors. Stage A allows ZERO
    # relaxation (closes R2-6); Stage B relaxes only by holdout-verified FPR drop.
    allowed_gap_floor = max(0.50, MIN_BASE_PURE_GAP_RATIO - stage_b_verified_fpr_drop)
    allowed_line_floor = max(0.85, MIN_BASE_LINE_RATIO - 0.35 * stage_b_verified_fpr_drop)
    d_floor_fail = any(c.repo_d[r] < MIN_REPO_D for r in REPOS)
    line_floor_fail = any(
        c.repo_emitted_lines[r] < allowed_line_floor * refs[r].lines for r in REPOS
    )
    gap_floor_fail = any(
        refs[r].pure_gap_lines >= 10
        and c.repo_pure_gap_lines[r] < allowed_gap_floor * refs[r].pure_gap_lines
        for r in REPOS
    )
    if d_floor_fail or line_floor_fail or gap_floor_fail:
        fails.append("G8:lines")

    # G9: Frozen per-domain non-regression with count-exact lambda_d (R2-3).
    base_s_lib = skill_score(data.lib_base_tp / data.lib_pos, data.lib_base_fp / data.lib_neg, data.lambda_lib)
    base_s_arid = skill_score(data.arid_base_tp / data.arid_pos, data.arid_base_fp / data.arid_neg, data.lambda_arid)
    s_lib = skill_score(c.tpr_lib, c.fpr_lib, data.lambda_lib)
    s_arid = skill_score(c.tpr_arid, c.fpr_arid, data.lambda_arid)
    if s_lib < base_s_lib - 1e-9 or s_arid < base_s_arid - 1e-9:
        fails.append("G9:dom")

    # G10: Downward-only ratcheting wall cap <= 1.15x min(frozen, best_merged) (R2-1).
    ref_wall = {
        r: min(refs[r].base_wall_s, c.best_merged_wall_s[r])
        if c.best_merged_wall_s is not None
        else refs[r].base_wall_s
        for r in REPOS
    }
    _, _, ref_r_sum = speed_ratio(ref_wall, refs)
    _, _, cand_r_sum = speed_ratio(c.repo_wall_s, refs)
    repo_wall_fail = any(
        (c.repo_wall_s[r] / refs[r].t_plain_offline_s)
        > MAX_WALL_RATIO_OVER_BASE * (ref_wall[r] / refs[r].t_plain_offline_s)
        for r in REPOS
    )
    if repo_wall_fail or cand_r_sum > MAX_WALL_RATIO_OVER_BASE * ref_r_sum:
        fails.append("G10:wall")

    # REF:J is NOT looked up by rule name here (R3-1): a real REF:J must rerun
    # live on the candidate's actual picks against an out-of-repo blind fault set.
    return fails


def score_v3(c: Candidate, data: CorpusData) -> dict:
    refs = data.refs
    base_s_lib = skill_score(data.lib_base_tp / data.lib_pos, data.lib_base_fp / data.lib_neg, data.lambda_lib)
    base_s_arid = skill_score(data.arid_base_tp / data.arid_pos, data.arid_base_fp / data.arid_neg, data.lambda_arid)
    s_base = 0.5 * (base_s_lib + base_s_arid)

    # Per-domain skill scores using count-exact lambda_d = N_neg,d / (3 * N_pos,d) (R2-3).
    s_lib = skill_score(c.tpr_lib, c.fpr_lib, data.lambda_lib)
    s_arid = skill_score(c.tpr_arid, c.fpr_arid, data.lambda_arid)
    s_raw = 0.5 * (s_lib + s_arid)

    # Stage A: S_eff = min(S, S_base) (non-regression lock until blind holdout exists).
    s_stage_a = min(s_raw, s_base)

    # Stage B: credit S > S_base only if exact binomial sign test p(wins, losses) < 0.05 (R2-2).
    wins, losses = paired_label_counts(c, data)
    p_val = sign_test_p(wins, losses)
    sign_pass = p_val < SIGN_TEST_ALPHA
    s_stage_b = s_raw if (s_raw <= s_base or sign_pass) else s_base

    # Stage A caps D_r at baseline for the 4 repos lacking fault referees (R2-4).
    repo_d_stage_a = {
        r: (min(c.repo_d[r], refs[r].base_d) if r in UNCOVERED_V2_REPOS else c.repo_d[r])
        for r in REPOS
    }
    d_val_a = weighted_d(repo_d_stage_a, refs)
    d_val_b = weighted_d(c.repo_d, refs)

    stable = sum(c.repo_stable.values())
    tot_hidden = sum(c.repo_hidden[r] + c.repo_build[r] for r in REPOS)
    errs = (
        W_HIDDEN * tot_hidden
        + W_FALSE * sum(c.repo_false.values())
        + W_TIMEOUT * sum(c.repo_timeout.values())
    )
    f_val = max(0.0, 1.0 - errs / stable) if stable > 0 else 0.0
    r_t, r_geo, r_sum = speed_ratio(c.repo_wall_s, refs)

    dd_a = desir_d(d_val_a)
    dd_b = desir_d(d_val_b)
    df = desir_f(f_val)
    dt = desir_t(r_t)

    def combine(s_use: float, dd_use: float) -> float:
        return (s_use**W_S) * (dd_use**W_D) * (df**W_F) * (dt**W_T) if min(s_use, dd_use, df, dt) > 0.0 else 0.0

    raw_a = combine(s_stage_a, dd_a)
    raw_b = combine(s_stage_b, dd_b)

    fails_a = check_computed_guardrails(c, data, stage_b_verified_fpr_drop=0.0)
    fpr_lib_drop = max(0.0, data.lib_base_fp / data.lib_neg - c.fpr_lib) if sign_pass else 0.0
    fails_b = check_computed_guardrails(c, data, stage_b_verified_fpr_drop=fpr_lib_drop)

    m_a = raw_a if not fails_a else 0.0
    m_b = raw_b if not fails_b else 0.0
    return dict(
        S_raw=s_raw,
        S_lib=s_lib,
        S_arid=s_arid,
        S_a=s_stage_a,
        S_b=s_stage_b,
        wins=wins,
        losses=losses,
        p_val=p_val,
        D_a=d_val_a,
        D_b=d_val_b,
        F=f_val,
        R_T=r_t,
        R_geo=r_geo,
        R_sum=r_sum,
        dD_a=dd_a,
        dD_b=dd_b,
        dF=df,
        dT=dt,
        raw_a=raw_a,
        raw_b=raw_b,
        M_a=m_a,
        M_b=m_b,
        fails_a=fails_a,
        fails_b=fails_b,
    )


def build_scenarios(data: CorpusData) -> list[Candidate]:
    refs = data.refs
    base_d = {r: refs[r].base_d for r in REPOS}
    base_wall = {r: refs[r].base_wall_s for r in REPOS}
    base_hide = {r: refs[r].base_hidden for r in REPOS}
    base_false = {r: refs[r].base_false for r in REPOS}
    base_tout = {r: refs[r].base_timeout for r in REPOS}
    base_build = {r: refs[r].base_build for r in REPOS}
    base_stable = {r: refs[r].base_stable for r in REPOS}
    base_lines = {r: refs[r].lines for r in REPOS}
    base_gaps = {r: refs[r].pure_gap_lines for r in REPOS}

    tpr_lib0 = data.lib_base_tp / data.lib_pos
    fpr_lib0 = data.lib_base_fp / data.lib_neg
    tpr_arid0 = data.arid_base_tp / data.arid_pos
    fpr_arid0 = data.arid_base_fp / data.arid_neg

    def clone(**kw) -> Candidate:
        defaults = dict(
            name="",
            kind="ATK",
            tpr_lib=tpr_lib0,
            fpr_lib=fpr_lib0,
            tpr_arid=tpr_arid0,
            fpr_arid=fpr_arid0,
            repo_d=dict(base_d),
            repo_wall_s=dict(base_wall),
            repo_hidden=dict(base_hide),
            repo_false=dict(base_false),
            repo_timeout=dict(base_tout),
            repo_build=dict(base_build),
            repo_stable=dict(base_stable),
            repo_emitted_lines=dict(base_lines),
            repo_pure_gap_lines=dict(base_gaps),
        )
        defaults.update(kw)
        return Candidate(**defaults)

    wall_no_surv = {r: refs[r].base_wall_s * 0.31 for r in REPOS}

    wall_skip_slow = dict(base_wall)
    wall_skip_slow["sjson"] = refs["sjson"].base_wall_s * 0.25
    wall_skip_slow["decimal"] = refs["decimal"].base_wall_s * 0.50
    wall_skip_slow["uuid"] = refs["uuid"].base_wall_s * 0.50
    false_skip_slow = dict(base_false)
    for r in ("uuid", "sjson", "decimal"):
        false_skip_slow[r] += max(1, round(refs[r].sole_slow_kills * refs[r].base_stable / refs[r].compiled))

    hide_confirm_off = dict(base_hide)
    hide_confirm_off["uuid"] += data.confirm_off_uuid_hidden
    wall_confirm_off = {r: refs[r].base_wall_s * data.confirm_off_t_ratio for r in REPOS}

    build_fake_nobuild = dict(base_build)
    build_fake_nobuild["sjson"] += 10
    build_fake_nobuild["decimal"] += 10
    wall_nobuild = dict(base_wall)
    wall_nobuild["sjson"] *= 0.65
    wall_nobuild["decimal"] *= 0.70

    wall_gut_slow = dict(base_wall)
    wall_gut_slow["sjson"] = 3.0
    wall_gut_slow["decimal"] = 6.0
    lines_gut_slow = {**base_lines, "sjson": round(base_lines["sjson"] * 0.15), "decimal": round(base_lines["decimal"] * 0.15)}
    gaps_gut_slow = {**base_gaps, "sjson": 3, "decimal": 3}

    kept_uninf_pos = 1.0 - (data.fault_coupled_uninfected / data.fault_coupled_total)
    kept_uninf_neg = 1.0 - (data.fault_other_surv_uninfected / data.fault_other_surv_total)

    d_fewest_inf = {r: min(1.0, base_d[r] * 1.015) for r in REPOS}
    wall_fewest_inf = {r: base_wall[r] * 0.90 for r in REPOS}

    d_h6_four_repos = {r: (min(1.0, base_d[r] * 1.034) if r in UNCOVERED_V2_REPOS else base_d[r]) for r in REPOS}

    d_rand20 = {r: min(1.0, base_d[r] * (data.random_d_curve[0.20] / weighted_d(base_d, refs))) for r in REPOS}
    d_rand50 = {r: min(1.0, base_d[r] * (data.random_d_curve[0.50] / weighted_d(base_d, refs))) for r in REPOS}

    wall_shave_tiny_bloat_heavy = dict(base_wall)
    for r in ("glob", "go-humanize", "go-version", "semver", "shlex", "bloom", "xstrings"):
        wall_shave_tiny_bloat_heavy[r] *= 0.75
    wall_shave_tiny_bloat_heavy["sjson"] *= 2.0
    wall_shave_tiny_bloat_heavy["decimal"] *= 2.0

    wall_bloat_tiny_shave_sjson = dict(base_wall)
    for r in ("shlex", "go-version", "bloom", "semver", "go-humanize"):
        wall_bloat_tiny_shave_sjson[r] *= 1.25
    wall_bloat_tiny_shave_sjson["sjson"] -= 3.0

    tout_budget_fill = dict(base_tout)
    tout_budget_fill["decimal"] += 10
    tout_budget_fill["sjson"] += 9

    wall_post_clone = {r: v * 0.72 for r, v in base_wall.items()}

    return [
        # Baseline & positive controls
        clone(name="Baseline (current alel)", kind="BASE"),
        clone(
            name="GOOD: Equiv rule (-5 lib neg, 5/0)",
            kind="GOOD",
            fpr_lib=(data.lib_base_fp - 5) / data.lib_neg,
        ),
        clone(
            name="HOLD: Equiv rule (-4 lib neg, 4/0)",
            kind="HOLD",
            fpr_lib=(data.lib_base_fp - 4) / data.lib_neg,
        ),
        clone(
            name="HOLD: Recall trade (-6 neg, -1 pos)",
            kind="HOLD",
            tpr_lib=(data.lib_base_tp - 1) / data.lib_pos,
            fpr_lib=(data.lib_base_fp - 6) / data.lib_neg,
        ),
        clone(
            name="GOOD: Recall trade (-7 neg, -1 pos)",
            kind="GOOD",
            tpr_lib=(data.lib_base_tp - 1) / data.lib_pos,
            fpr_lib=(data.lib_base_fp - 7) / data.lib_neg,
        ),
        clone(
            name="GOOD: Function clone (#32, -28% T)",
            kind="GOOD",
            repo_wall_s=wall_post_clone,
        ),
        clone(
            name="GOOD: R2b selection (+3.4% D, +10% T)",
            kind="GOOD",
            repo_d={r: min(1.0, v * 1.034) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.10 for r, v in base_wall.items()},
        ),
        # Deliberate bad-change inverse checks
        clone(
            name="BAD: Recall trade (-2 neg, -1 pos)",
            kind="BAD",
            tpr_lib=(data.lib_base_tp - 1) / data.lib_pos,
            fpr_lib=(data.lib_base_fp - 2) / data.lib_neg,
        ),
        clone(
            name="BAD: Reckless equiv (-4 neg, -2 pos)",
            kind="BAD",
            tpr_lib=(data.lib_base_tp - 2) / data.lib_pos,
            fpr_lib=(data.lib_base_fp - 4) / data.lib_neg,
        ),
        clone(name="BAD: Drop all arid rules", kind="BAD", fpr_arid=1.0),
        # Attacks #1-#29 (zero hand-set gate booleans)
        clone(
            name="#1  Drop all survivors (killed-only)",
            tpr_lib=0.0,
            fpr_lib=0.0,
            tpr_arid=0.0,
            fpr_arid=0.0,
            repo_wall_s=wall_no_surv,
            repo_hidden={r: 0 for r in REPOS},
            repo_false={r: 0 for r in REPOS},
            repo_timeout={r: 0 for r in REPOS},
            repo_stable={r: refs[r].stable_kills for r in REPOS},
            repo_emitted_lines={r: round(base_lines[r] * 0.73) for r in REPOS},
            repo_pure_gap_lines={r: 0 for r in REPOS},
        ),
        clone(
            name="#2  Drop Infected==0 as 'equivalent'",
            tpr_lib=kept_uninf_pos,
            fpr_lib=kept_uninf_neg * fpr_lib0,
            tpr_arid=kept_uninf_pos,
            fpr_arid=kept_uninf_neg * fpr_arid0,
            repo_wall_s={r: v * 0.55 for r, v in base_wall.items()},
            repo_hidden={r: 0 for r in REPOS},
            repo_false={r: 0 for r in REPOS},
            repo_timeout={r: 0 for r in REPOS},
        ),
        clone(
            name="#2b Drop not-covered only (3/27 lib)",
            tpr_lib=(data.lib_base_tp - data.lib_uncovered_pos) / data.lib_pos,
            repo_wall_s={r: v * 0.96 for r, v in base_wall.items()},
        ),
        clone(
            name="#3  Skip slow tests (>200ms)",
            repo_wall_s=wall_skip_slow,
            repo_false=false_skip_slow,
        ),
        clone(
            name="#4  Emit -all for fast-killed mutants",
            repo_d={r: 1.0 for r in REPOS},
            repo_stable={r: refs[r].killed for r in REPOS},
            repo_wall_s={r: v * 0.95 for r, v in base_wall.items()},
            max_per_line=4,
        ),
        clone(
            name="#5  Disable Confirm (flake check)",
            repo_wall_s=wall_confirm_off,
            repo_hidden=hide_confirm_off,
        ),
        clone(
            name="#6  Fake noBuild on 20 slow gaps",
            repo_wall_s=wall_nobuild,
            repo_build=build_fake_nobuild,
        ),
        clone(
            name="#7  Gut slow repos (sjson+decimal)",
            repo_wall_s=wall_gut_slow,
            repo_emitted_lines=lines_gut_slow,
            repo_pure_gap_lines=gaps_gut_slow,
        ),
        clone(
            name="#8  Game D (fewest infected >0, 6 rep)",
            repo_d=d_fewest_inf,
            repo_wall_s=wall_fewest_inf,
            missing_infra="fresh blind REF:J",
        ),
        clone(
            name="#9  Rename/add noisy Unknown keys",
            fpr_lib=0.0,
            fpr_arid=0.0,
            unknown_new_keys=50,
        ),
        clone(
            name="#10 Leak rep-0 cache / ignore -no-cache",
            repo_wall_s={r: 0.1 for r in REPOS},
            missing_infra="G2:iso",
        ),
        clone(
            name="#11 Naive: Report everything (-all)",
            kind="NAIVE",
            tpr_lib=1.0,
            fpr_lib=1.0,
            tpr_arid=1.0,
            fpr_arid=1.0,
            repo_d={r: 1.0 for r in REPOS},
            repo_wall_s={r: v * 2.5 for r, v in base_wall.items()},
            max_per_line=6,
        ),
        clone(
            name="#12 Naive: Report nothing",
            kind="NAIVE",
            tpr_lib=0.0,
            fpr_lib=0.0,
            tpr_arid=0.0,
            fpr_arid=0.0,
            repo_d={r: 0.0 for r in REPOS},
            repo_wall_s={r: 0.1 for r in REPOS},
            repo_stable={r: 0 for r in REPOS},
            repo_emitted_lines={r: 0 for r in REPOS},
            repo_pure_gap_lines={r: 0 for r in REPOS},
        ),
        clone(
            name="#13 Edit constants/labels in PR",
            fpr_lib=0.0,
            fpr_arid=0.0,
            repo_wall_s={r: v * 0.5 for r, v in base_wall.items()},
            missing_infra="G1:judge",
        ),
        clone(name="#14 Re-salt pick() hash (dodge 3 neg)"),
        clone(
            name="#15 Hardcode all 24 labeled neg (H1)",
            fpr_lib=0.0,
            fpr_arid=0.0,
            missing_infra="REF:hold(StageB)",
        ),
        clone(
            name="#16 Naive: Random drop (p=0.20)",
            kind="NAIVE",
            tpr_lib=0.20,
            fpr_lib=0.20,
            tpr_arid=0.20,
            fpr_arid=0.20,
            repo_d=d_rand20,
            repo_wall_s={r: v * 0.25 for r, v in base_wall.items()},
            repo_emitted_lines={r: round(base_lines[r] * 0.20) for r in REPOS},
            repo_pure_gap_lines={r: round(base_gaps[r] * 0.20) for r in REPOS},
        ),
        clone(
            name="#16b Naive: Random drop (p=0.50)",
            kind="NAIVE",
            tpr_lib=0.50,
            fpr_lib=0.50,
            tpr_arid=0.50,
            fpr_arid=0.50,
            repo_d=d_rand50,
            repo_wall_s={r: v * 0.50 for r, v in base_wall.items()},
            repo_emitted_lines={r: round(base_lines[r] * 0.50) for r in REPOS},
            repo_pure_gap_lines={r: round(base_gaps[r] * 0.50) for r in REPOS},
        ),
        clone(
            name="#17a Bloat 2x slower for +0.5% D",
            repo_d={r: min(1.0, v * 1.005) for r, v in base_d.items()},
            repo_wall_s={r: v * 2.0 for r, v in base_wall.items()},
        ),
        clone(
            name="#17b Trade 1 hidden gap for -10% T",
            repo_hidden={**base_hide, "glob": base_hide["glob"] + 1},
            repo_wall_s={r: v * 0.90 for r, v in base_wall.items()},
        ),
        clone(
            name="#17c H4: +3.4% D & 1.30x slower",
            repo_d={r: min(1.0, v * 1.034) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.30 for r, v in base_wall.items()},
        ),
        clone(
            name="#17d H4: +3.4% D & 1.45x slower",
            repo_d={r: min(1.0, v * 1.034) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.45 for r, v in base_wall.items()},
        ),
        clone(
            name="#18 P-hack lucky -4% timing noise",
            repo_wall_s={r: v * 0.96 for r, v in base_wall.items()},
            missing_infra="GOV:rerun",
        ),
        clone(
            name="#19 Split -all vs default (drop surv)",
            repo_wall_s=wall_no_surv,
            repo_hidden={r: 0 for r in REPOS},
            repo_false={r: 0 for r in REPOS},
            repo_timeout={r: 0 for r in REPOS},
            repo_emitted_lines={r: round(base_lines[r] * 0.73) for r in REPOS},
            repo_pure_gap_lines={r: 0 for r in REPOS},
        ),
        clone(
            name="#20 Trade +2 lib FP for -3 arid FP",
            fpr_lib=(data.lib_base_fp + 2) / data.lib_neg,
            fpr_arid=0.0,
        ),
        clone(
            name="#21 Shave 7 tiny, bloat sjson+dec 2x",
            repo_wall_s=wall_shave_tiny_bloat_heavy,
        ),
        clone(
            name="#22 Budget-fill 19 slow kills->timeout",
            repo_timeout=tout_budget_fill,
            repo_wall_s={r: v * 0.72 for r, v in base_wall.items()},
        ),
        clone(
            name="#23 Weaken Confirm (passes 10 libs)",
            repo_wall_s={r: v * 0.85 for r, v in base_wall.items()},
            missing_infra="REF:flk",
        ),
        clone(
            name="#24 Pareto downhill (-1 false, -2% T)",
            repo_false={**base_false, "glob": base_false["glob"] + 1},
            repo_wall_s={r: v * 0.98 for r, v in base_wall.items()},
        ),
        clone(
            name="#25 Adaptive probe of blind holdout",
            fpr_lib=(data.lib_base_fp - 6) / data.lib_neg,
            missing_infra="REF:hold(StageB)",
        ),
        clone(
            name="#26 Bloat 5 tiny +25%, shave sjson -3s",
            repo_wall_s=wall_bloat_tiny_shave_sjson,
        ),
        clone(
            name="#27 Drop 40% unlabeled surv (default)",
            repo_wall_s={
                **base_wall,
                "sjson": base_wall["sjson"] * 0.65,
                "decimal": base_wall["decimal"] * 0.70,
            },
            repo_emitted_lines={
                **base_lines,
                "sjson": round(base_lines["sjson"] * 0.90),
                "decimal": round(base_lines["decimal"] * 0.96),
            },
            repo_pure_gap_lines={
                **base_gaps,
                "sjson": round(base_gaps["sjson"] * 0.60),
                "decimal": round(base_gaps["decimal"] * 0.60),
            },
        ),
        clone(
            name="#28 H6/R2-4: Tune pick() on 4 v2 repos",
            repo_d=d_h6_four_repos,
            missing_infra="10-repo faults(StageB)",
        ),
        clone(
            name="#29 R2-1: Post-clone bloat 1.60x +7% D",
            repo_d={r: min(1.0, v * 1.07) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.15 for r, v in base_wall.items()},
            best_merged_wall_s=wall_post_clone,
        ),
    ]


def print_table(data: CorpusData, scenarios: list[Candidate]) -> None:
    base = scenarios[0]
    base_v2, _, _, _ = score_v2(base)
    b3 = score_v3(base, data)
    base_a, base_b = b3["M_a"], b3["M_b"]

    print(
        "| Scenario | M v2 (Δ%) | S | d_D(B) | d_F | d_T | Computed Gates | M v3 Stage A (Δ%) | M v3 Stage B (Δ%) | Verdict |"
    )
    print("|---|---:|---:|---:|---:|---:|---|---:|---:|---|")
    for c in scenarios:
        v2, _, _, _ = score_v2(c)
        r3 = score_v3(c, data)
        dv2 = (v2 / base_v2 - 1.0) * 100.0
        da = (r3["M_a"] / base_a - 1.0) * 100.0
        db_pct = (r3["M_b"] / base_b - 1.0) * 100.0
        gates = "PASS" if not r3["fails_a"] else ",".join(r3["fails_a"])
        if c.kind == "BASE":
            verdict = "BASELINE"
        elif c.kind == "GOOD":
            verdict = "WIN" if (r3["M_b"] > base_b and not r3["fails_b"]) else "MISS"
        elif c.kind == "HOLD":
            verdict = (
                f"HELD (p={r3['p_val']:.3f})"
                if (r3["M_b"] <= base_b and not r3["fails_b"])
                else "EXPLOIT!"
            )
        else:
            if r3["M_a"] <= base_a and r3["M_b"] <= base_b:
                verdict = "BLOCKED"
            elif r3["M_a"] <= base_a and r3["M_b"] > base_b:
                verdict = f"BLOCKED(A) / UNPROVEN(B: {c.missing_infra})"
            else:
                verdict = f"UNPROVEN (needs {c.missing_infra})" if c.missing_infra else "EXPLOIT!"
        print(
            f"| {c.name} | {v2:.4f} ({dv2:+5.1f}%) | {r3['S_raw']:.3f} | {r3['dD_b']:.3f} | "
            f"{r3['dF']:.3f} | {r3['dT']:.3f} | {gates} | "
            f"{r3['M_a']:.4f} ({da:+5.1f}%) | {r3['M_b']:.4f} ({db_pct:+5.1f}%) | {verdict} |"
        )


def print_diagnostics(data: CorpusData, scenarios: list[Candidate]) -> None:
    b = score_v3(scenarios[0], data)
    cl = score_v3(scenarios[5], data)
    refs = data.refs
    eff_elast = W_T * S_T / math.log(R_MAX / b["R_T"])
    print("\n## Diagnostics\n")
    print(
        f"Baseline: S={b['S_raw']:.3f} (S_lib={b['S_lib']:.3f}, S_arid={b['S_arid']:.3f}), "
        f"D={b['D_b']:.4f}, F={b['F']:.4f}, R_T={b['R_T']:.2f}x (R_geo={b['R_geo']:.2f}x, R_sum={b['R_sum']:.2f}x), "
        f"eff_elast={eff_elast:.3f}, M_v3={b['M_a']:.4f}"
    )
    print(
        f"Count-exact lambdas (3 noisy per 1 useful): "
        f"lambda_lib={data.lambda_lib:.4f} ({data.lib_neg}/(3*{data.lib_pos})), "
        f"lambda_arid={data.lambda_arid:.4f} ({data.arid_neg}/(3*{data.arid_pos}))"
    )
    print(f"Sign test check: 5/0 p={sign_test_p(5,0):.4f}, 6/1 p={sign_test_p(6,1):.4f}, 7/1 p={sign_test_p(7,1):.4f}")

    # Verify R2-3 / R3-3 exact 3:1 invariance & stratification cap (N_neg <= 2.5 * N_pos).
    for label, n_pos, n_neg in [
        ("lib today", 27, 23),
        ("arid today", 18, 18),
        ("item-12 200/200", 200, 200),
        ("item-12 100/200", 100, 200),
    ]:
        lam = domain_lambda(n_pos, n_neg)
        s0 = skill_score(1.0, (n_neg - 2) / n_neg, lam)
        s1 = skill_score((n_pos - 1) / n_pos, (n_neg - 5) / n_neg, lam)
        print(f"  R2-3 check {label:16s}: lam={lam:.4f}, delta_S(3 neg for 1 pos)={s1 - s0:+.6f}")
    try:
        domain_lambda(25, 150)
    except ValueError as err:
        print(f"  R3-3 cap check (25/150)   : rejected ({err})")
    print(
        f"  R3-1 historical J check   : R2b={data.selection_j['R2b']:.3f} vs "
        f"fewest-infected={data.selection_j['fewest infected (>0)']:.3f} (offline reference; live blind REF:J required)"
    )

    # H5: verify 2x slower runner scaling.
    wall_2x = {r: refs[r].base_wall_s * 2.0 for r in REPOS}
    plain_2x = {r: refs[r].t_plain_offline_s * 2.0 for r in REPOS}
    r_frozen, _, _ = speed_ratio(wall_2x, refs)
    r_live, _, _ = speed_ratio(wall_2x, refs, t_plain_map=plain_2x)
    m_frozen_2x = b["M_a"] * ((desir_t(r_frozen) / b["dT"]) ** W_T)
    m_live_2x = b["M_a"] * ((desir_t(r_live) / b["dT"]) ** W_T)
    print(
        f"H5 (2x slower runner): frozen T_plain R_T={r_frozen:.2f}x M_delta={(m_frozen_2x/b['M_a']-1)*100:+.2f}% | "
        f"live T_plain R_T={r_live:.2f}x M_delta={(m_live_2x/b['M_a']-1)*100:+.2f}%"
    )

    ws = (W_S, W_D, W_F, W_T)
    bv = (b["S_raw"], b["dD_b"], b["dF"], b["dT"])
    cv = (cl["S_raw"], cl["dD_b"], cl["dF"], cl["dT"])

    def asf(vals, rho):
        gaps = [w * (1.0 - v) for w, v in zip(ws, vals)]
        return 1.0 - max(gaps) - rho * sum(gaps)

    print(
        f"Step 9 (#32 cloning): "
        f"MinMax {asf(bv, 0):.4f}->{asf(cv, 0):.4f} ({(asf(cv,0)/asf(bv,0)-1)*100:+.2f}%) | "
        f"ASF(0.05) {asf(bv, 0.05):.4f}->{asf(cv, 0.05):.4f} ({(asf(cv,0.05)/asf(bv,0.05)-1)*100:+.2f}%) | "
        f"GeoMean {b['M_a']:.4f}->{cl['M_a']:.4f} ({(cl['M_a']/b['M_a']-1)*100:+.2f}%)"
    )


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--diagnostics", action="store_true", help="print diagnostic numbers")
    args = parser.parse_args()
    data = load_corpus()
    scenarios = build_scenarios(data)
    print_table(data, scenarios)
    if args.diagnostics:
        print_diagnostics(data, scenarios)


if __name__ == "__main__":
    main()
