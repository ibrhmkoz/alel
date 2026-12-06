"""Data layer for docs/the_metric_claude.py: the corpus loaders and the
attack scenarios of PR #39 (docs/m_v3.py on branch metric/m-v3-design),
vendored unchanged except that the M v3 scoring and its printing are cut.
The scenario numbers are PR #39's modelled measurements. The metric that
reads them is in the_metric_claude.py.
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
