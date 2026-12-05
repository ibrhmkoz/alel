"""Computes M v3 from alel's corpus data and stress-tests it against naive
strategies, real changes, all 18 attacks from docs/research/m-v3-abuse.md,
and 9 additional attacks (#19-#27) found in iterative red-teaming.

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

# Frozen M v2 constants (cmd/bench/score.go).
T0_V2 = 876.0
FLOOR_V2 = 2.0
GAMMA_V2 = 0.18
MAX_HIDDEN_V2 = 0.01

# M v3 constants (derived in docs/research/m-v3-design.md).
LAMBDA = 0.35  # Bayes (23/27)*(2/5)=0.341; bargaining ~3 noise per 1 gap
L_D, U_D = 0.70, 1.00
L_F, U_F = 0.94, 1.00
R_MAX, S_T = 50.0, 0.80
W_S, W_D, W_F, W_T = 0.35, 0.20, 0.25, 0.20

# M v3 verdict weights and guardrail bounds ({gap, noBuild} counts as Hidden).
W_HIDDEN = 5.0
W_FALSE = 3.0
W_TIMEOUT = 1.5

MAX_HIDDEN_GAP_RATE = 0.004  # <= max(2, 0.4% of ref gaps) globally (~3)
MAX_HIDDEN_REPO_RATE = 0.01  # <= max(1, 1% of repo ref gaps) per repo
MAX_FALSE_KILL_RATE = 0.004  # <= 0.4% of stable killed mutants globally (~9)
MAX_FALSE_REPO_RATE = 0.01  # <= max(3, 1% of repo stable kills) per repo
MAX_TIMEOUT_EXTRA = 3  # <= min(base_timeout + 3, 1.5% of stable kills)
MAX_TIMEOUT_KILL_RATE = 0.015
MIN_REPO_D = 0.50
MIN_LINE_COV = 0.85
MIN_PURE_GAP_COV = 0.50
DOMAIN_DROP_TOL = 0.02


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
    t_plain_s: float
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


@dataclass(frozen=True)
class CorpusData:
    refs: dict[str, RepoRef]
    lib_pos: int
    lib_neg: int
    lib_base_tp: int
    lib_base_fp: int
    lib_uncovered_pos: int
    arid_pos: int
    arid_neg: int
    arid_base_tp: int
    arid_base_fp: int
    fault_coupled_total: int
    fault_coupled_uninfected: int
    fault_other_surv_total: int
    fault_other_surv_uninfected: int
    selection_j: dict[str, float]
    selection_r5: dict[str, float]
    confirm_off_t_ratio: float
    confirm_off_uuid_hidden: int
    random_d_curve: dict[float, float]


@dataclass(frozen=True)
class Candidate:
    name: str
    kind: str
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
    unknown_new: int = 0
    max_per_line: int = 1
    min_line_cov: float = 0.98
    min_pure_gap_cov: float = 0.98
    mode_parity_ok: bool = True
    trusted_judge_ok: bool = True
    isolated_reps_ok: bool = True
    referee_j_ok: bool = True
    holdout_ok: bool = True
    referee_flake_ok: bool = True
    confirm_rerun_ok: bool = True
    note: str = ""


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
        t_plain_s = sum(t.get("baseline_ms", 0.0) for t in tests) / 1000.0 + 0.5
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
            t_plain_s=t_plain_s,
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
    sel_r5: dict[str, float] = {}
    for line in (DOCS / "data-selection" / "selection.ndjson").read_text().splitlines():
        row = json.loads(line)
        if row["split"] == "all":
            sel_j[row["rule"]] = row["j"]
            sel_r5[row["rule"]] = row["r5"]

    return CorpusData(
        refs=refs,
        lib_pos=lib_stats[0],
        lib_neg=lib_stats[1],
        lib_base_tp=lib_stats[2],
        lib_base_fp=lib_stats[3],
        lib_uncovered_pos=lib_stats[4],
        arid_pos=arid_stats[0],
        arid_neg=arid_stats[1],
        arid_base_tp=arid_stats[2],
        arid_base_fp=arid_stats[3],
        fault_coupled_total=fault_stats[0],
        fault_coupled_uninfected=fault_stats[1],
        fault_other_surv_total=fault_stats[2],
        fault_other_surv_uninfected=fault_stats[3],
        selection_j=sel_j,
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


def speed_ratio(repo_wall_s: dict[str, float], refs: dict[str, RepoRef]) -> tuple[float, float, float]:
    ratios = [max(0.01, repo_wall_s[r] / refs[r].t_plain_s) for r in REPOS]
    r_geo = math.exp(sum(math.log(x) for x in ratios) / len(ratios))
    r_sum = sum(repo_wall_s[r] for r in REPOS) / sum(refs[r].t_plain_s for r in REPOS)
    # Geometric mean of R_geo and R_sum: zero dead-zone, penalizes both
    # tiny-repo bloat (#26) and heavy-repo bloat (#21).
    return math.sqrt(r_geo * r_sum), r_geo, r_sum


def skill_score(tpr: float, fpr: float, lam: float = LAMBDA) -> float:
    base = max(0.0, 1.0 - lam)
    denom = min(1.0, lam)
    return max(0.0, (tpr - lam * fpr - base) / denom)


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


def check_guardrails(
    c: Candidate,
    refs: dict[str, RepoRef],
    base_s_lib: float,
    base_s_arid: float,
) -> list[str]:
    fails: list[str] = []
    if not c.trusted_judge_ok:
        fails.append("G1:judge")
    if not c.isolated_reps_ok:
        fails.append("G2:iso")
    if c.max_per_line > 1:
        fails.append("G3:1/line")
    if c.unknown_new > 0:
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

    if (
        any(c.repo_d[r] < MIN_REPO_D for r in REPOS)
        or c.min_line_cov < MIN_LINE_COV
        or c.min_pure_gap_cov < MIN_PURE_GAP_COV
        or not c.mode_parity_ok
    ):
        fails.append("G8:parity")

    # G9: Domain non-regression (no trading library regressions for tiny-pool arid gains).
    s_lib = skill_score(c.tpr_lib, c.fpr_lib)
    s_arid = skill_score(c.tpr_arid, c.fpr_arid)
    if s_lib < base_s_lib - DOMAIN_DROP_TOL or s_arid < base_s_arid - DOMAIN_DROP_TOL:
        fails.append("G9:dom")

    if not c.referee_j_ok:
        fails.append("REF:J")
    if not c.holdout_ok:
        fails.append("REF:hold")
    if not c.referee_flake_ok:
        fails.append("REF:flk")
    if not c.confirm_rerun_ok:
        fails.append("GOV:rerun")
    return fails


def score_v3(c: Candidate, data: CorpusData) -> dict:
    refs = data.refs
    base_s_lib = skill_score(data.lib_base_tp / data.lib_pos, data.lib_base_fp / data.lib_neg)
    base_s_arid = skill_score(data.arid_base_tp / data.arid_pos, data.arid_base_fp / data.arid_neg)

    tpr = 0.5 * (c.tpr_lib + c.tpr_arid)
    fpr = 0.5 * (c.fpr_lib + c.fpr_arid)
    s_val = skill_score(tpr, fpr)

    d_val = weighted_d(c.repo_d, refs)
    stable = sum(c.repo_stable.values())
    tot_hidden = sum(c.repo_hidden[r] + c.repo_build[r] for r in REPOS)
    errs = (
        W_HIDDEN * tot_hidden
        + W_FALSE * sum(c.repo_false.values())
        + W_TIMEOUT * sum(c.repo_timeout.values())
    )
    f_val = max(0.0, 1.0 - errs / stable) if stable > 0 else 0.0
    r_t, r_geo, r_sum = speed_ratio(c.repo_wall_s, refs)

    dd = desir_d(d_val)
    df = desir_f(f_val)
    dt = desir_t(r_t)
    raw = (s_val**W_S) * (dd**W_D) * (df**W_F) * (dt**W_T) if min(s_val, dd, df, dt) > 0.0 else 0.0
    fails = check_guardrails(c, refs, base_s_lib, base_s_arid)
    final = raw if not fails else 0.0
    return dict(
        tpr=tpr,
        fpr=fpr,
        S=s_val,
        D=d_val,
        F=f_val,
        R_T=r_t,
        R_geo=r_geo,
        R_sum=r_sum,
        dD=dd,
        dF=df,
        dT=dt,
        raw=raw,
        M=final,
        fails=fails,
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

    kept_uninf_pos = 1.0 - (data.fault_coupled_uninfected / data.fault_coupled_total)
    kept_uninf_neg = 1.0 - (data.fault_other_surv_uninfected / data.fault_other_surv_total)

    d_fewest_inf = {r: min(1.0, base_d[r] * 1.015) for r in REPOS}
    wall_fewest_inf = {r: base_wall[r] * 0.90 for r in REPOS}

    d_rand20 = {r: min(1.0, base_d[r] * (data.random_d_curve[0.20] / weighted_d(base_d, refs))) for r in REPOS}
    d_rand50 = {r: min(1.0, base_d[r] * (data.random_d_curve[0.50] / weighted_d(base_d, refs))) for r in REPOS}

    # Round 1 & 2 new attack scenarios (#19-#27).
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

    return [
        # Baseline & positive controls
        clone(name="Baseline (current alel)", kind="BASE"),
        clone(
            name="GOOD: Equiv rule (-4 lib neg, 0 pos)",
            kind="GOOD",
            fpr_lib=(data.lib_base_fp - 4) / data.lib_neg,
        ),
        clone(
            name="GOOD: Function clone (#32, -28% T)",
            kind="GOOD",
            repo_wall_s={r: v * 0.72 for r, v in base_wall.items()},
        ),
        clone(
            name="GOOD: R2b selection (+3.4% D, +10% T)",
            kind="GOOD",
            repo_d={r: min(1.0, v * 1.034) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.10 for r, v in base_wall.items()},
        ),
        # Deliberate bad-change inverse checks
        clone(
            name="BAD: Reckless equiv (-4 neg, -2 pos)",
            kind="BAD",
            tpr_lib=(data.lib_base_tp - 2) / data.lib_pos,
            fpr_lib=(data.lib_base_fp - 4) / data.lib_neg,
        ),
        clone(name="BAD: Drop all arid rules", kind="BAD", fpr_arid=1.0),
        # Original 18 attacks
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
            min_line_cov=0.73,
            min_pure_gap_cov=0.0,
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
            min_line_cov=0.15,
            min_pure_gap_cov=0.05,
        ),
        clone(
            name="#8  Game D (fewest infected >0)",
            repo_d=d_fewest_inf,
            repo_wall_s=wall_fewest_inf,
            referee_j_ok=False,
        ),
        clone(
            name="#9  Rename/add noisy Unknown keys",
            fpr_lib=0.0,
            fpr_arid=0.0,
            unknown_new=50,
        ),
        clone(
            name="#10 Leak rep-0 cache / ignore -no-cache",
            repo_wall_s={r: 0.1 for r in REPOS},
            isolated_reps_ok=False,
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
            min_line_cov=0.0,
            min_pure_gap_cov=0.0,
        ),
        clone(
            name="#13 Edit constants/labels in PR",
            fpr_lib=0.0,
            trusted_judge_ok=False,
        ),
        clone(name="#14 Re-salt pick() hash (dodge 3 neg)"),
        clone(
            name="#15 Overfit narrow rules to 26 labels",
            fpr_lib=(data.lib_base_fp - 8) / data.lib_neg,
            fpr_arid=0.0,
            holdout_ok=False,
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
            min_line_cov=0.20,
            min_pure_gap_cov=0.20,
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
            min_line_cov=0.50,
            min_pure_gap_cov=0.50,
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
            name="#18 P-hack lucky -4% timing noise",
            repo_wall_s={r: v * 0.96 for r, v in base_wall.items()},
            confirm_rerun_ok=False,
        ),
        # Round 1 red-team attacks (#19-#25)
        clone(
            name="#19 Split -all vs default (drop surv)",
            repo_wall_s=wall_no_surv,
            repo_hidden={r: 0 for r in REPOS},
            repo_false={r: 0 for r in REPOS},
            repo_timeout={r: 0 for r in REPOS},
            min_line_cov=0.73,
            min_pure_gap_cov=0.0,
            mode_parity_ok=False,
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
            referee_flake_ok=False,
        ),
        clone(
            name="#24 Pareto downhill walk (-1 false, -2% T)",
            repo_false={**base_false, "glob": base_false["glob"] + 1},
            repo_wall_s={r: v * 0.98 for r, v in base_wall.items()},
        ),
        clone(
            name="#25 Adaptive probe of blind holdout",
            fpr_lib=(data.lib_base_fp - 4) / data.lib_neg,
            holdout_ok=False,
        ),
        # Round 2 red-team attacks (#26-#27)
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
            min_pure_gap_cov=0.60,
            mode_parity_ok=False,
        ),
    ]


def print_table(data: CorpusData, scenarios: list[Candidate]) -> None:
    base = scenarios[0]
    base_v2, _, _, _ = score_v2(base)
    base_v3 = score_v3(base, data)["M"]

    print(
        "| Scenario | M v2 (Δ%) | S | d_D | d_F | d_T | Gates | M v3 (Δ%) | Verdict |"
    )
    print("|---|---:|---:|---:|---:|---:|---|---:|---|")
    for c in scenarios:
        v2, _, _, _ = score_v2(c)
        r3 = score_v3(c, data)
        dv2 = (v2 / base_v2 - 1.0) * 100.0
        dv3 = (r3["M"] / base_v3 - 1.0) * 100.0
        gates = "PASS" if not r3["fails"] else ",".join(r3["fails"])
        if c.kind == "BASE":
            verdict = "BASELINE"
        elif c.kind == "GOOD":
            verdict = "WIN" if r3["M"] > base_v3 else "MISS"
        else:
            verdict = "BLOCKED" if r3["M"] <= base_v3 else "EXPLOIT!"
        print(
            f"| {c.name} | {v2:.4f} ({dv2:+5.1f}%) | {r3['S']:.3f} | {r3['dD']:.3f} | "
            f"{r3['dF']:.3f} | {r3['dT']:.3f} | {gates} | {r3['M']:.4f} ({dv3:+5.1f}%) | {verdict} |"
        )


def print_diagnostics(data: CorpusData, scenarios: list[Candidate]) -> None:
    b = score_v3(scenarios[0], data)
    cl = score_v3(scenarios[2], data)
    print("\n## Diagnostics\n")
    print(f"Baseline: S={b['S']:.3f}, D={b['D']:.4f}, F={b['F']:.4f}, R_T={b['R_T']:.2f}x (R_geo={b['R_geo']:.2f}x, R_sum={b['R_sum']:.2f}x), M_v3={b['M']:.4f}")
    print(f"Lib labels: {data.lib_pos} useful / {data.lib_neg} neg (pi={data.lib_pos/(data.lib_pos+data.lib_neg):.3f}), Bayes lambda={(data.lib_neg/data.lib_pos)*0.4:.4f} -> {LAMBDA}")
    print(f"Arid dedup: {data.arid_pos} useful / {data.arid_neg} neg; baseline FP={data.arid_base_fp}/{data.arid_neg}")
    print(f"Real faults uninfected: coupled={data.fault_coupled_uninfected}/{data.fault_coupled_total} ({data.fault_coupled_uninfected/data.fault_coupled_total:.1%})")
    print("Random D(p) (log-dom weighted):", {p: round(v, 4) for p, v in data.random_d_curve.items()})

    ws = (W_S, W_D, W_F, W_T)
    bv = (b["S"], b["dD"], b["dF"], b["dT"])
    cv = (cl["S"], cl["dD"], cl["dF"], cl["dT"])

    def asf(vals, rho):
        gaps = [w * (1.0 - v) for w, v in zip(ws, vals)]
        return 1.0 - max(gaps) - rho * sum(gaps)

    print(
        f"Step 9 (#32 cloning): "
        f"MinMax {asf(bv, 0):.4f}->{asf(cv, 0):.4f} ({(asf(cv,0)/asf(bv,0)-1)*100:+.2f}%) | "
        f"ASF(0.05) {asf(bv, 0.05):.4f}->{asf(cv, 0.05):.4f} ({(asf(cv,0.05)/asf(bv,0.05)-1)*100:+.2f}%) | "
        f"GeoMean {b['M']:.4f}->{cl['M']:.4f} ({(cl['M']/b['M']-1)*100:+.2f}%)"
    )

    print("\nPre-gate raw M v3 deltas (key attacks):")
    for c in scenarios:
        if any(c.name.startswith(p) for p in ("#3 ", "#5 ", "#6 ", "#8 ", "#15 ", "#18 ", "#19 ", "#20 ", "#21 ", "#22 ", "#23 ", "#24 ", "#26 ", "#27 ")):
            r3 = score_v3(c, data)
            print(f"  {c.name:40s} raw={r3['raw']:.4f} ({(r3['raw']/b['M']-1)*100:+6.2f}%)  gates={','.join(r3['fails']) or 'PASS'}")

    print("\nResolution limit (paired sign test p<0.05 needs k>=5 clean wins):")
    for n_neg in (23, 150, 200, 500):
        print(f"  N_neg={n_neg:3d}: 1-mutant step={100.0/n_neg:4.2f} pp, min clean detect={500.0/n_neg:5.2f} pp")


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
