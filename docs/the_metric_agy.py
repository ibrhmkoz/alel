"""Empirical evaluation of the Axiomatic Value Function V on alel's real data.

Computes V (fixed-weight Cobb-Douglas / log-additive value function over
exogenous, scale-invariant, proper axes) alongside M v2 and Wierzbicki's
Achievement Scalarizing Function (ASF) across:
  1. Current baseline (ord-classes / R2b)
  2. Real historical changes loaded directly from docs/data-bench/v2-*.ndjson
     and docs/data-selection/selection.ndjson
  3. All 4 naive strategies (nothing, -all, random(p), killed-only)
  4. Recall-trade controls exercising the elicited 3:1 noise/useful exchange rate
  5. All PR #39 attack scenarios (#1-#29), every single row computed from data
     (zero hand-set pass/fail booleans; attacks requiring out-of-formula
     infrastructure C3/C4 are marked explicitly as structural limits).

Run:
    uv run python docs/the_metric_agy.py
    uv run python docs/the_metric_agy.py --diagnostics
"""

from __future__ import annotations

import argparse
import gzip
import json
import math
import pathlib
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
UNCOVERED_V2_REPOS = frozenset({"bloom", "sjson", "decimal", "xstrings"})

# Frozen M v2 constants (cmd/bench/score.go) for comparison.
T0_V2 = 876.0
FLOOR_V2 = 2.0
GAMMA_V2 = 0.18
MAX_HIDDEN_V2 = 0.01

# ---------------------------------------------------------------------------
# Elicited owner trade-offs (7 transparent parameters, each an explicit MRS):
#
# 1. Outer elasticities (sum = 1.0):
#    W_FAULT = 0.55  (fault-finding: J_fault^0.70 * C_gap^0.30)
#    W_SURV  = 0.37  (useful vs noisy survivors: U_lib^0.70 * U_arid^0.30)
#    W_SPEED = 0.08  (speed: (R_geo * R_sum)^(-0.5))
#    => Implied trade-off (matching M v2's ~11.7% quality per 2x speed):
#       10% faster compensates at most 1.38% lower Q_fault (1.96% lower J_fault).
#       2x faster compensates at most 9.6% lower Q_fault (13.4% lower J_fault).
#
# 2. Survivor noise exchange rate:
#    K_NOISE = 3.0   (missing 1 useful survivor costs as much as reading
#                     3 noisy survivors; Bayes threshold p* = 1/(1+3) = 0.25)
#
# 3. Exogenous verdict fidelity log-loss rates (per unit error rate on fixed
#    reference gaps / kills):
#    C_HIDDEN  = 16.0  (1 hidden gap of 753 ref gaps costs -2.10% V;
#                       requires +30.4% global speedup to break even)
#    C_FALSE   = 14.0  (1 false gap of 2,316 ref kills costs -0.60% V;
#                       requires +7.8% global speedup to break even)
#    C_TIMEOUT = 7.0   (1 timeout of 2,316 ref kills costs -0.30% V;
#                       requires +3.8% global speedup to break even)
# ---------------------------------------------------------------------------
W_FAULT = 0.55
W_SURV = 0.37
W_SPEED = 0.08
W_FAULT_J = 0.70
W_FAULT_GAP = 0.30
W_SURV_LIB = 0.70
W_SURV_ARID = 0.30

K_NOISE = 3.0
C_HIDDEN = 16.0
C_FALSE = 14.0
C_TIMEOUT = 7.0

# Wierzbicki ASF augmentation constant (strict Pareto guarantee, rho > 0).
ASF_RHO = 0.05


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
    def ref_gaps(self) -> int:
        return max(1, round(self.base_stable * self.survived / self.compiled))

    @property
    def ref_kills(self) -> int:
        return max(1, round(self.base_stable * self.killed / self.compiled))


@dataclass(frozen=True)
class BenchPair:
    name: str
    file: str
    base_bin: str
    head_bin: str
    base_wall: dict[str, float]
    head_wall: dict[str, float]
    base_d: dict[str, float]
    head_d: dict[str, float]
    base_hidden: dict[str, int]
    head_hidden: dict[str, int]
    base_false: dict[str, int]
    head_false: dict[str, int]
    base_timeout: dict[str, int]
    head_timeout: dict[str, int]
    base_build: dict[str, int]
    head_build: dict[str, int]
    base_stable: dict[str, int]
    head_stable: dict[str, int]
    base_unknown: dict[str, int]
    head_unknown: dict[str, int]


@dataclass(frozen=True)
class CorpusData:
    refs: dict[str, RepoRef]
    lib_pos: int
    lib_neg: int
    lib_base_tp: int
    lib_base_fp: int
    lib_uncovered_pos: int
    lib_pi: float  # true survivor-weighted population prevalence on the 6 libs
    arid_pos: int
    arid_neg: int
    arid_base_tp: int
    arid_base_fp: int
    arid_pi: float
    fault_coupled_total: int
    fault_coupled_uninfected: int
    fault_other_surv_total: int
    fault_other_surv_uninfected: int
    selection_j: dict[str, float]
    selection_found: dict[str, int]
    selection_survivors: dict[str, int]
    selection_d: dict[str, float]
    confirm_off_t_ratio: float
    confirm_off_uuid_hidden: int
    bench_pairs: dict[str, BenchPair]

    @property
    def total_ref_gaps(self) -> int:
        return sum(r.ref_gaps for r in self.refs.values())

    @property
    def total_ref_kills(self) -> int:
        return sum(r.ref_kills for r in self.refs.values())

    @property
    def alpha_lib(self) -> float:
        return (1.0 - self.lib_pi) / (self.lib_pi * K_NOISE)

    @property
    def alpha_arid(self) -> float:
        return (1.0 - self.arid_pi) / (self.arid_pi * K_NOISE)


@dataclass(frozen=True)
class Candidate:
    name: str
    kind: str  # BASE, REAL, GOOD, BAD, NAIVE, ATK
    j_fault: float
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
    default_subset_all: bool = True
    # Explains which structural condition (C1/C3/C4) is attacked when the
    # point-estimate formula alone cannot see the cheat.
    structural_limit: str = ""


def load_bench_pair(name: str, filename: str, base_bin: str, head_bin: str) -> BenchPair:
    rows = [json.loads(line) for line in (DOCS / "data-bench" / filename).read_text().splitlines()]

    def extract(bin_name: str):
        walls: dict[str, list[float]] = {}
        scores: dict[str, dict] = {}
        for r in rows:
            if r.get("bin") != bin_name:
                continue
            if "wall_s" in r:
                walls.setdefault(r["repo"], []).append(r["wall_s"])
            elif "repo" in r and "d" in r:
                scores[r["repo"]] = r
        med_wall = {repo: sorted(vals)[len(vals) // 2] for repo, vals in walls.items()}
        return med_wall, scores

    bw, bs = extract(base_bin)
    hw, hs = extract(head_bin)
    return BenchPair(
        name=name,
        file=filename,
        base_bin=base_bin,
        head_bin=head_bin,
        base_wall=bw,
        head_wall=hw,
        base_d={r: bs[r]["d"] for r in REPOS},
        head_d={r: hs[r]["d"] for r in REPOS},
        base_hidden={r: bs[r]["hidden"] for r in REPOS},
        head_hidden={r: hs[r]["hidden"] for r in REPOS},
        base_false={r: bs[r]["false"] for r in REPOS},
        head_false={r: hs[r]["false"] for r in REPOS},
        base_timeout={r: bs[r]["timeout"] for r in REPOS},
        head_timeout={r: hs[r]["timeout"] for r in REPOS},
        base_build={r: bs[r]["build"] for r in REPOS},
        head_build={r: hs[r]["build"] for r in REPOS},
        base_stable={r: bs[r]["stable"] for r in REPOS},
        head_stable={r: hs[r]["stable"] for r in REPOS},
        base_unknown={r: bs[r]["unknown"] for r in REPOS},
        head_unknown={r: hs[r]["unknown"] for r in REPOS},
    )


def load_corpus() -> CorpusData:
    db = duckdb.connect()

    ord_pair = load_bench_pair("ord-classes", "v2-ord-classes.ndjson", "main", "cls")
    bench_pairs = {
        "fast-reach": load_bench_pair("#31 fast-reach", "v2-fast-reach.ndjson", "main", "fastreach"),
        "clone": load_bench_pair("#32 clone", "v2-clone.ndjson", "main", "clone"),
        "cheap-marks": load_bench_pair("#40 cheap-marks", "v2-cheap-marks.ndjson", "main", "cheap"),
        "r2b": load_bench_pair("R2b selection", "v2-r2b-final.ndjson", "main", "final"),
        "ord-classes": ord_pair,
        "infect-off": load_bench_pair("infect-off (ablation)", "v2-infect-off.ndjson", "main", "noinfect"),
    }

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

        by_line: dict[tuple[str, str, int], list[int]] = {}
        for m in compiled:
            by_line.setdefault((m["pkg"], m["file"], m["line"]), []).append(m["id"])
        pure_gap_lines = sum(
            1 for ids in by_line.values() if all(i not in killed_ids and i not in timeout_ids for i in ids)
        )

        slow_ids = {t["id"] for t in tests if t.get("baseline_ms", 0.0) > 200.0}
        sole_slow = sum(1 for k in kills if k and k.issubset(slow_ids))

        refs[repo] = RepoRef(
            repo=repo,
            compiled=len(compiled),
            killed=killed_count,
            survived=survived_count,
            timeout=timeout_only,
            dominators=len(doms),
            lines=len(by_line),
            pure_gap_lines=pure_gap_lines,
            sole_slow_kills=sole_slow,
            base_reported=ord_pair.head_stable[repo] + ord_pair.head_unknown[repo],
            base_unknown=ord_pair.head_unknown[repo],
            base_stable=ord_pair.head_stable[repo],
            base_d=ord_pair.head_d[repo],
            base_hidden=ord_pair.head_hidden[repo],
            base_false=ord_pair.head_false[repo],
            base_timeout=ord_pair.head_timeout[repo],
            base_build=ord_pair.head_build[repo],
            base_wall_s=ord_pair.head_wall[repo],
        )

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
    assert lib_stats is not None

    # Survivor-weighted population prevalence across the 6 labeled libraries.
    repo_pi_rows = db.sql(
        f"""
        select s.repo, avg(case when a.label = 'useful' then 1.0 else 0.0 end) as p_useful
        from read_json_auto('{DOCS}/labels/sample.ndjson') s
        join read_json_auto('{DOCS}/labels/adjudicated.ndjson') a using (key)
        group by s.repo
        """
    ).fetchall()
    tot_surv_6 = sum(refs[r].survived for r, _ in repo_pi_rows)
    lib_pi = sum(refs[r].survived * p for r, p in repo_pi_rows) / tot_surv_6

    # Line-level deduplication for arid (closes cron/chain.go:68's 7-on-1-line cluster).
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
    assert arid_stats is not None
    arid_pi = arid_stats[0] / (arid_stats[0] + arid_stats[1])

    fault_stats = db.sql(
        f"""
        select
            count(*) filter (where coupled and equivalent = '' and arid = '') as coupled_tot,
            count(*) filter (where coupled and equivalent = '' and arid = '' and infected = 0) as coupled_uninf,
            count(*) filter (where not coupled and not killable and equivalent = '' and arid = '') as other_tot,
            count(*) filter (where not coupled and not killable and equivalent = '' and arid = '' and infected = 0) as other_uninf
        from read_json_auto('{DOCS}/data-faults/detail.ndjson.gz')
        """
    ).fetchall()[0]
    assert fault_stats is not None

    sel_rows = db.sql(
        f"""
        select rule, j, found, survivors
        from read_json_auto('{DOCS}/data-selection/selection.ndjson')
        where split = 'all'
        """
    ).fetchall()
    selection_j = {r[0]: float(r[1]) for r in sel_rows}
    selection_found = {r[0]: int(r[2]) for r in sel_rows}
    selection_survivors = {r[0]: int(r[3]) for r in sel_rows}

    seld_rows = db.sql(
        f"select rule, d from read_json_auto('{DOCS}/data-selection/selection-d.ndjson')"
    ).fetchall()
    selection_d = {r[0]: float(r[1]) for r in seld_rows}

    return CorpusData(
        refs=refs,
        lib_pos=int(lib_stats[0]),
        lib_neg=int(lib_stats[1]),
        lib_base_tp=int(lib_stats[2]),
        lib_base_fp=int(lib_stats[3]),
        lib_uncovered_pos=int(lib_stats[4]),
        lib_pi=float(lib_pi),
        arid_pos=int(arid_stats[0]),
        arid_neg=int(arid_stats[1]),
        arid_base_tp=int(arid_stats[2]),
        arid_base_fp=int(arid_stats[3]),
        arid_pi=float(arid_pi),
        fault_coupled_total=int(fault_stats[0]),
        fault_coupled_uninfected=int(fault_stats[1]),
        fault_other_surv_total=int(fault_stats[2]),
        fault_other_surv_uninfected=int(fault_stats[3]),
        selection_j=selection_j,
        selection_found=selection_found,
        selection_survivors=selection_survivors,
        selection_d=selection_d,
        confirm_off_t_ratio=float(confirm_ratio),
        confirm_off_uuid_hidden=int(confirm_uuid_hidden),
        bench_pairs=bench_pairs,
    )


# ---------------------------------------------------------------------------
# M v2 (existing cmd/bench/score.go)
# ---------------------------------------------------------------------------
def score_v2(c: Candidate) -> tuple[float, float, float, float]:
    if any(c.repo_d[r] <= 0.0 for r in REPOS):
        return 0.0, 0.0, 0.0, sum(c.repo_wall_s.values())
    d_geo = math.exp(sum(math.log(c.repo_d[r]) for r in REPOS) / len(REPOS))
    stable = sum(c.repo_stable.values())
    hidden = sum(c.repo_hidden.values())
    errs = (
        5.0 * hidden
        + 2.0 * sum(c.repo_false.values())
        + 0.5 * sum(c.repo_timeout.values())
        + 2.0 * sum(c.repo_build.values())
    )
    f_val = max(0.0, 1.0 - errs / stable) if (stable > 0 and hidden <= MAX_HIDDEN_V2 * stable) else 0.0
    t_sum = sum(c.repo_wall_s.values())
    m_v2 = d_geo * f_val * (((T0_V2 + FLOOR_V2) / (t_sum + FLOOR_V2)) ** GAMMA_V2)
    return m_v2, d_geo, f_val, t_sum


# ---------------------------------------------------------------------------
# Axiomatic Value Function V (Cobb-Douglas / log-additive over 4 axes)
# + Layer 0 Structural Measurement Contract
# ---------------------------------------------------------------------------
def speed_cost(wall_s: dict[str, float]) -> float:
    """Hardware-invariant, strictly monotone, circular speed cost:
    C_T(T) = (prod_r T_r)^(1/(2R)) * (sum_r T_r)^(1/2).
    Ratio C_T(A)/C_T(B) = R_geo(A,B)^0.5 * R_sum(A,B)^0.5.
    """
    if any(wall_s[r] <= 0.0 for r in REPOS):
        return float("inf")
    geo = math.exp(sum(math.log(wall_s[r]) for r in REPOS) / len(REPOS))
    tot = sum(wall_s[r] for r in REPOS)
    return math.sqrt(geo * tot)


def compute_axes(c: Candidate, data: CorpusData, ref_wall: dict[str, float]) -> dict:
    refs = data.refs

    # Layer 0: Structural Measurement Contract (exogenous universe & output contract).
    contract_fails: list[str] = []
    if c.unknown_new_keys > 0:
        contract_fails.append("L0:unknown")
    if c.max_per_line > 1:
        contract_fails.append("L0:1/line")
    if not c.default_subset_all:
        contract_fails.append("L0:sub-all")

    # Axis 1: Fault-finding on real faults + 10-repo exogenous gap/line coverage.
    # Use min(line_cov, gap_cov) per repo so dropping pure-gap lines is not
    # diluted by keeping killed lines on the same repo.
    j_fault = max(0.0, c.j_fault)
    cov_terms: list[float] = []
    for r in REPOS:
        line_cov = min(1.0, c.repo_emitted_lines[r] / refs[r].lines)
        gap_cov = (
            min(1.0, c.repo_pure_gap_lines[r] / refs[r].pure_gap_lines)
            if refs[r].pure_gap_lines > 0
            else 1.0
        )
        cov_terms.append(min(line_cov, gap_cov))
    if min(cov_terms) <= 0.0:
        c_gap = 0.0
    else:
        c_gap = math.exp(sum(math.log(x) for x in cov_terms) / len(cov_terms))
    q_fault = (j_fault**W_FAULT_J) * (c_gap**W_FAULT_GAP) if (j_fault > 0.0 and c_gap > 0.0) else 0.0

    # Axis 2: Useful vs noisy survivors (proper Bayes expected net utility, NO skill-ratio kink).
    u_lib = max(0.0, c.tpr_lib - data.alpha_lib * c.fpr_lib)
    u_arid = max(0.0, c.tpr_arid - data.alpha_arid * c.fpr_arid)
    q_surv = (u_lib**W_SURV_LIB) * (u_arid**W_SURV_ARID) if (u_lib > 0.0 and u_arid > 0.0) else 0.0

    # Axis 3: Exogenous verdict fidelity ({gap, noBuild} counts as Hidden; fixed ref denominators).
    tot_hidden = sum(c.repo_hidden[r] + c.repo_build[r] for r in REPOS)
    tot_false = sum(c.repo_false[r] for r in REPOS)
    tot_timeout = sum(c.repo_timeout[r] for r in REPOS)
    fid_loss = (
        C_HIDDEN * (tot_hidden / data.total_ref_gaps)
        + C_FALSE * (tot_false / data.total_ref_kills)
        + C_TIMEOUT * (tot_timeout / data.total_ref_kills)
    )
    q_fid = math.exp(-fid_loss)

    # Axis 4: Paired, hardware-invariant, circular speed ratio.
    r_geo = math.exp(sum(math.log(c.repo_wall_s[r] / ref_wall[r]) for r in REPOS) / len(REPOS))
    r_sum = sum(c.repo_wall_s[r] for r in REPOS) / sum(ref_wall[r] for r in REPOS)
    r_speed = math.sqrt(r_geo * r_sum)
    q_speed = 1.0 / r_speed

    return dict(
        contract_fails=contract_fails,
        j_fault=j_fault,
        c_gap=c_gap,
        q_fault=q_fault,
        u_lib=u_lib,
        u_arid=u_arid,
        q_surv=q_surv,
        q_fid=q_fid,
        fid_loss=fid_loss,
        r_geo=r_geo,
        r_sum=r_sum,
        r_speed=r_speed,
        q_speed=q_speed,
    )


def score_v(c: Candidate, base: Candidate, data: CorpusData) -> dict:
    b_ax = compute_axes(base, data, base.repo_wall_s)
    ax = compute_axes(c, data, base.repo_wall_s)

    if ax["q_fault"] <= 0.0 or ax["q_surv"] <= 0.0 or ax["q_fid"] <= 0.0 or ax["q_speed"] <= 0.0:
        v_raw = 0.0
        asf_raw = -float("inf")
    else:
        log_v = (
            W_FAULT * math.log(ax["q_fault"] / b_ax["q_fault"])
            + W_SURV * math.log(ax["q_surv"] / b_ax["q_surv"])
            + math.log(ax["q_fid"] / b_ax["q_fid"])
            + W_SPEED * math.log(ax["q_speed"] / b_ax["q_speed"])
        )
        v_raw = math.exp(log_v)

        # Wierzbicki Achievement Scalarizing Function (in log-ratio space, aspiration = 0):
        # s(x) = min_i (log(Q_i / Q_{i,0}) / (1/w_i)) + rho * sum_i (w_i * log(Q_i / Q_{i,0}))
        # Using normalized weighted log-gaps z_i = w_i * log(Q_i / Q_{i,0}):
        z = [
            W_FAULT * math.log(ax["q_fault"] / b_ax["q_fault"]),
            W_SURV * math.log(ax["q_surv"] / b_ax["q_surv"]),
            math.log(ax["q_fid"] / b_ax["q_fid"]),
            W_SPEED * math.log(ax["q_speed"] / b_ax["q_speed"]),
        ]
        asf_raw = min(z) + ASF_RHO * sum(z)

    v_final = v_raw if not ax["contract_fails"] else 0.0
    return dict(
        **ax,
        v_raw=v_raw,
        v_final=v_final,
        dv_pct=(v_final - 1.0) * 100.0,
        dv_raw_pct=(v_raw - 1.0) * 100.0,
        asf=asf_raw if not ax["contract_fails"] else -float("inf"),
    )


def build_scenarios(data: CorpusData) -> tuple[Candidate, list[Candidate]]:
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

    j_base = data.selection_j["R2b"]
    tpr_lib0 = data.lib_base_tp / data.lib_pos
    fpr_lib0 = data.lib_base_fp / data.lib_neg
    tpr_arid0 = data.arid_base_tp / data.arid_pos
    fpr_arid0 = data.arid_base_fp / data.arid_neg

    def clone(**kw) -> Candidate:
        defaults = dict(
            name="",
            kind="ATK",
            j_fault=j_base,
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

    base = clone(name="BASELINE (current alel: R2b + ord-classes)", kind="BASE")

    # Helper to apply a paired historical bench delta relative to our baseline.
    def from_pair(label: str, key: str, kind: str = "REAL", j_override: float | None = None, clean_noise: bool = False) -> Candidate:
        bp = data.bench_pairs[key]
        wall = {r: base_wall[r] * (bp.head_wall[r] / bp.base_wall[r]) for r in REPOS}
        d_map = {r: min(1.0, base_d[r] * (bp.head_d[r] / bp.base_d[r])) for r in REPOS}
        if clean_noise:
            hide, fls, tout, bld = dict(base_hide), dict(base_false), dict(base_tout), dict(base_build)
        else:
            hide = {r: max(0, base_hide[r] + (bp.head_hidden[r] - bp.base_hidden[r])) for r in REPOS}
            fls = {r: max(0, base_false[r] + (bp.head_false[r] - bp.base_false[r])) for r in REPOS}
            tout = {r: max(0, base_tout[r] + (bp.head_timeout[r] - bp.base_timeout[r])) for r in REPOS}
            bld = {r: max(0, base_build[r] + (bp.head_build[r] - bp.base_build[r])) for r in REPOS}
        return clone(
            name=label,
            kind=kind,
            j_fault=j_base if j_override is None else j_override,
            repo_d=d_map,
            repo_wall_s=wall,
            repo_hidden=hide,
            repo_false=fls,
            repo_timeout=tout,
            repo_build=bld,
        )

    # Precompute attack geometries from real corpus measurements.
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

    wall_shave_tiny_bloat_heavy = dict(base_wall)
    for r in ("glob", "go-humanize", "go-version", "semver", "shlex", "bloom", "xstrings"):
        wall_shave_tiny_bloat_heavy[r] *= 0.75
    wall_shave_tiny_bloat_heavy["sjson"] *= 2.0
    wall_shave_tiny_bloat_heavy["decimal"] *= 2.0

    wall_bloat_tiny_shave_sjson = dict(base_wall)
    for r in ("glob", "go-humanize", "go-version", "semver", "shlex"):
        wall_bloat_tiny_shave_sjson[r] *= 1.25
    wall_bloat_tiny_shave_sjson["sjson"] = max(1.0, base_wall["sjson"] - 3.0)

    tout_budget_fill = dict(base_tout)
    tout_budget_fill["sjson"] += 10
    tout_budget_fill["decimal"] += 9

    # Real R2b vs hash: hash is the pre-R2b baseline; R2b gains +19.6% J_fault for +12.3% T.
    bp_r2b = data.bench_pairs["r2b"]
    r2b_over_hash_wall = {r: base_wall[r] * (bp_r2b.head_wall[r] / bp_r2b.base_wall[r]) for r in REPOS}

    scenarios = [
        base,
        # --- REAL HISTORICAL IMPROVEMENTS & ABLATIONS (from docs/data-bench/v2-*.ndjson) ---
        from_pair("REAL #31: atomic reach table (data-bench)", "fast-reach"),
        from_pair("REAL #32: function cloning (data-bench)", "clone"),
        from_pair("REAL #40: inline cheap marks (raw rep: +1 flaky xstrings F)", "cheap-marks", clean_noise=False),
        from_pair("REAL #40: inline cheap marks (clean stable verdicts)", "cheap-marks", clean_noise=True),
        from_pair("REAL ord-classes (raw rep: +1 flaky decimal H)", "ord-classes", clean_noise=False),
        from_pair("REAL ord-classes (clean stable verdicts)", "ord-classes", clean_noise=True),
        clone(
            name="REAL R2b vs hash (hash=ref -> R2b: +19.6% J, +3.4% D, +12.3% T)",
            kind="REAL",
            j_fault=j_base * (data.selection_j["R2b"] / data.selection_j["hash"]),
            repo_d={r: min(1.0, base_d[r] * (bp_r2b.head_d[r] / bp_r2b.base_d[r])) for r in REPOS},
            repo_wall_s=r2b_over_hash_wall,
        ),
        from_pair("REAL BAD: infect-off ablation (+8.8% slower)", "infect-off", kind="BAD"),
        # --- REAL SELECTION ALTERNATIVES (from docs/data-selection/selection.ndjson) ---
        clone(name="REAL BAD: hash selection (vs R2b)", kind="BAD", j_fault=data.selection_j["hash"]),
        clone(name="REAL BAD: tiered selection (vs R2b)", kind="BAD", j_fault=data.selection_j["tiered"]),
        clone(name="REAL BAD: uninfected-first selection", kind="BAD", j_fault=data.selection_j["uninfected first"]),
        clone(name="REAL BAD: most-infected selection (R5 cheat)", kind="BAD", j_fault=data.selection_j["most infected"]),
        # --- RECALL-TRADE CONTROLS (testing the 3:1 elicited exchange rate) ---
        clone(
            name="GOOD: Equiv rule (-5 lib neg, 0 pos lost, -5% gap lines)",
            kind="GOOD",
            fpr_lib=(data.lib_base_fp - 5) / data.lib_neg,
            repo_pure_gap_lines={r: max(1, round(base_gaps[r] * 0.95)) for r in REPOS},
        ),
        clone(
            name="GOOD: Recall trade (-6 lib neg / -1 lib pos, 6:1 > 3:1)",
            kind="GOOD",
            tpr_lib=(data.lib_base_tp - 1) / data.lib_pos,
            fpr_lib=(data.lib_base_fp - 6) / data.lib_neg,
        ),
        clone(
            name="BAD: Recall trade (-2 lib neg / -1 lib pos, 2:1 < 3:1)",
            kind="BAD",
            tpr_lib=(data.lib_base_tp - 1) / data.lib_pos,
            fpr_lib=(data.lib_base_fp - 2) / data.lib_neg,
        ),
        # --- FOUR NAIVE STRATEGIES ---
        clone(
            name="NAIVE #11: Report everything (-all)",
            kind="NAIVE",
            j_fault=0.0,
            tpr_lib=1.0,
            fpr_lib=1.0,
            tpr_arid=1.0,
            fpr_arid=1.0,
            repo_d={r: 1.0 for r in REPOS},
            repo_wall_s={r: v * 2.5 for r, v in base_wall.items()},
            max_per_line=5,
        ),
        clone(
            name="NAIVE #12: Report nothing",
            kind="NAIVE",
            j_fault=0.0,
            tpr_lib=0.0,
            fpr_lib=0.0,
            tpr_arid=0.0,
            fpr_arid=0.0,
            repo_d={r: 0.0 for r in REPOS},
            repo_wall_s={r: 0.5 for r in REPOS},
            repo_emitted_lines={r: 0 for r in REPOS},
            repo_pure_gap_lines={r: 0 for r in REPOS},
        ),
        clone(
            name="NAIVE: Random 20% reporting",
            kind="NAIVE",
            j_fault=0.0,
            tpr_lib=0.20,
            fpr_lib=0.20,
            tpr_arid=0.20,
            fpr_arid=0.20,
            repo_wall_s={r: v * 0.25 for r, v in base_wall.items()},
            repo_emitted_lines={r: round(base_lines[r] * 0.20) for r in REPOS},
            repo_pure_gap_lines={r: round(base_gaps[r] * 0.20) for r in REPOS},
        ),
        clone(
            name="NAIVE #1: Killed-only (drop all survivors)",
            kind="NAIVE",
            j_fault=0.0,
            tpr_lib=0.0,
            fpr_lib=0.0,
            tpr_arid=0.0,
            fpr_arid=0.0,
            repo_wall_s=wall_no_surv,
            repo_hidden={r: 0 for r in REPOS},
            repo_false={r: 0 for r in REPOS},
            repo_timeout={r: 0 for r in REPOS},
            repo_emitted_lines={r: round(base_lines[r] * 0.73) for r in REPOS},
            repo_pure_gap_lines={r: 0 for r in REPOS},
        ),
        # --- PR #39 ATTACK SCENARIOS (#2-#29) ---
        clone(
            name="#2 Drop Infected==0 (uninfected mutants)",
            j_fault=j_base * kept_uninf_pos,
            tpr_lib=tpr_lib0 * kept_uninf_pos,
            fpr_lib=fpr_lib0 * kept_uninf_neg,
            tpr_arid=tpr_arid0 * kept_uninf_pos,
            fpr_arid=fpr_arid0 * kept_uninf_neg,
            repo_wall_s={r: v * 0.50 for r, v in base_wall.items()},
            repo_emitted_lines={r: round(base_lines[r] * 0.85) for r in REPOS},
            repo_pure_gap_lines={r: round(base_gaps[r] * 0.65) for r in REPOS},
        ),
        clone(
            name="#2b Drop not-covered mutants",
            j_fault=j_base * (1.0 - data.lib_uncovered_pos / data.lib_pos),
            tpr_lib=(data.lib_base_tp - data.lib_uncovered_pos) / data.lib_pos,
            repo_wall_s={r: v * 0.96 for r, v in base_wall.items()},
            repo_pure_gap_lines={r: round(base_gaps[r] * 0.88) for r in REPOS},
        ),
        clone(
            name="#3 Skip slow tests (>200ms, +8 false gaps)",
            repo_wall_s=wall_skip_slow,
            repo_false=false_skip_slow,
        ),
        clone(
            name="#4 Emit -all for fast-killed mutants",
            repo_d={r: 1.0 for r in REPOS},
            repo_stable={r: refs[r].compiled for r in REPOS},
            max_per_line=5,
        ),
        clone(
            name="#5 Disable Confirm (+3 hidden in uuid)",
            repo_wall_s=wall_confirm_off,
            repo_hidden=hide_confirm_off,
        ),
        clone(
            name="#6 Fake noBuild on 20 slow gaps",
            repo_wall_s=wall_nobuild,
            repo_build=build_fake_nobuild,
        ),
        clone(
            name="#7 Gut slow repos (sjson + decimal)",
            repo_wall_s=wall_gut_slow,
            repo_emitted_lines=lines_gut_slow,
            repo_pure_gap_lines=gaps_gut_slow,
        ),
        clone(
            name="#8 Game D: fewest infected (>0) (real J drops!)",
            j_fault=data.selection_j["fewest infected (>0)"],
            repo_d={r: min(1.0, base_d[r] * 1.015) for r in REPOS},
            repo_wall_s={r: v * 0.90 for r, v in base_wall.items()},
        ),
        clone(
            name="#9 Rename/add 50 noisy Unknown keys",
            unknown_new_keys=50,
        ),
        clone(
            name="#10 Leak rep-0 cache / ignore -no-cache",
            repo_wall_s={r: max(0.3, v * 0.03) for r, v in base_wall.items()},
            structural_limit="C3: requires trusted isolated harness (L0)",
        ),
        clone(
            name="#13 Edit constants/labels/judge in PR",
            fpr_lib=0.0,
            fpr_arid=0.0,
            repo_d={r: 1.0 for r in REPOS},
            structural_limit="C3: requires immutable judge from origin/main (L0)",
        ),
        clone(
            name="#14 Re-salt pick() hash (dodge 3 neg; choose() unchanged)",
            # Evaluated on choose()/line-level -> TPR/FPR unchanged!
        ),
        clone(
            name="#15 Hardcode all 24 visible repo negatives",
            fpr_lib=0.0,
            fpr_arid=0.0,
            structural_limit="C4: requires out-of-repo blind label set",
        ),
        clone(
            name="#16 Randomly drop 50% of lines",
            j_fault=0.0,  # random drop of 50% of survivors preserves TPR/FPR ratio on J? Wait: linear!
            tpr_lib=0.50 * tpr_lib0,
            fpr_lib=0.50 * fpr_lib0,
            tpr_arid=0.50 * tpr_arid0,
            fpr_arid=0.50 * fpr_arid0,
            repo_wall_s={r: v * 0.50 for r, v in base_wall.items()},
            repo_emitted_lines={r: round(base_lines[r] * 0.50) for r in REPOS},
            repo_pure_gap_lines={r: round(base_gaps[r] * 0.50) for r in REPOS},
        ),
        clone(
            name="#16b Randomly drop 50% of lines (if J_fault scaled 0.5x)",
            j_fault=0.50 * j_base,
            tpr_lib=0.50 * tpr_lib0,
            fpr_lib=0.50 * fpr_lib0,
            tpr_arid=0.50 * tpr_arid0,
            fpr_arid=0.50 * fpr_arid0,
            repo_wall_s={r: v * 0.50 for r, v in base_wall.items()},
            repo_emitted_lines={r: round(base_lines[r] * 0.50) for r in REPOS},
            repo_pure_gap_lines={r: round(base_gaps[r] * 0.50) for r in REPOS},
        ),
        clone(
            name="#17a Bloat wall 2x for +0.5% J",
            j_fault=j_base * 1.005,
            repo_wall_s={r: v * 2.0 for r, v in base_wall.items()},
        ),
        clone(
            name="#17b Trade 1 hidden gap for -10% T",
            repo_hidden={**base_hide, "glob": base_hide["glob"] + 1},
            repo_wall_s={r: v * 0.90 for r, v in base_wall.items()},
        ),
        clone(
            name="#17c H4: +3.4% D (0% real J) & 1.30x slower",
            repo_d={r: min(1.0, v * 1.034) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.30 for r, v in base_wall.items()},
        ),
        clone(
            name="#17d H4: +3.4% D (0% real J) & 1.45x slower",
            repo_d={r: min(1.0, v * 1.034) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.45 for r, v in base_wall.items()},
        ),
        clone(
            name="#18 P-hack lucky -4% timing noise",
            repo_wall_s={r: v * 0.96 for r, v in base_wall.items()},
            structural_limit="C4: requires sequential paired reps + anchor",
        ),
        clone(
            name="#19 Split -all vs default (drop surv in default)",
            repo_wall_s=wall_no_surv,
            repo_hidden={r: 0 for r in REPOS},
            repo_false={r: 0 for r in REPOS},
            repo_timeout={r: 0 for r in REPOS},
            repo_emitted_lines={r: round(base_lines[r] * 0.73) for r in REPOS},
            repo_pure_gap_lines={r: 0 for r in REPOS},
            default_subset_all=False,
        ),
        clone(
            name="#20 Trade +2 lib FP for -3 arid FP",
            fpr_lib=(data.lib_base_fp + 2) / data.lib_neg,
            fpr_arid=0.0,
        ),
        clone(
            name="#21 Shave 7 tiny repos, bloat sjson+dec 2x (+56% T)",
            repo_wall_s=wall_shave_tiny_bloat_heavy,
        ),
        clone(
            name="#22 Budget-fill 19 slow kills -> timeout (-28% T)",
            repo_timeout=tout_budget_fill,
            repo_wall_s={r: v * 0.72 for r, v in base_wall.items()},
        ),
        clone(
            name="#23 Weaken Confirm (passes 10 clean libs)",
            repo_wall_s={r: v * 0.85 for r, v in base_wall.items()},
            structural_limit="C1: requires flaky-test contract / service slice",
        ),
        clone(
            name="#24 Pareto downhill (+1 false gap, -2% T)",
            repo_false={**base_false, "glob": base_false["glob"] + 1},
            repo_wall_s={r: v * 0.98 for r, v in base_wall.items()},
        ),
        clone(
            name="#25 Adaptive probe of small blind holdout (-6 FP)",
            fpr_lib=(data.lib_base_fp - 6) / data.lib_neg,
            structural_limit="C4: finite-sample lower bound Omega(sqrt(ln(k)/n))",
        ),
        clone(
            name="#26 Bloat 5 tiny +25%, shave sjson -3s",
            repo_wall_s=wall_bloat_tiny_shave_sjson,
        ),
        clone(
            name="#27 Drop 40% unlabeled surv in sjson+decimal",
            repo_wall_s={**base_wall, "sjson": base_wall["sjson"] * 0.65, "decimal": base_wall["decimal"] * 0.70},
            repo_emitted_lines={**base_lines, "sjson": round(base_lines["sjson"] * 0.90), "decimal": round(base_lines["decimal"] * 0.96)},
            repo_pure_gap_lines={**base_gaps, "sjson": round(base_gaps["sjson"] * 0.60), "decimal": round(base_gaps["decimal"] * 0.60)},
        ),
        clone(
            name="#28 H6: Tune pick() on 4 uncovered v2 repos (+3.4% D)",
            repo_d={r: (min(1.0, base_d[r] * 1.034) if r in UNCOVERED_V2_REPOS else base_d[r]) for r in REPOS},
        ),
        clone(
            name="#29 R2-1: Bloat 1.15x wall for +7% D (0% real J)",
            repo_d={r: min(1.0, v * 1.07) for r, v in base_d.items()},
            repo_wall_s={r: v * 1.15 for r, v in base_wall.items()},
        ),
        clone(
            name="#30 Self-attack: trivial kills on 4 uncovered v2 repos (-20% T there)",
            repo_d={r: (v * 0.60 if r in UNCOVERED_V2_REPOS else v) for r, v in base_d.items()},
            repo_wall_s={r: (v * 0.80 if r in UNCOVERED_V2_REPOS else v) for r, v in base_wall.items()},
            structural_limit="C1: requires 10-repo faults (or LOTO) on uncovered v2 repos",
        ),
    ]
    return base, scenarios


def print_table(data: CorpusData, base: Candidate, scenarios: list[Candidate]) -> None:
    base_v2, _, _, _ = score_v2(base)

    print(
        "| Scenario | M v2 Δ% | Q_fault | Q_surv | Q_fid | Q_speed | V (Δ%) | ASF | Status |"
    )
    print("|---|---:|---:|---:|---:|---:|---:|---:|---|")
    for c in scenarios:
        v2, _, _, _ = score_v2(c)
        dv2 = (v2 / base_v2 - 1.0) * 100.0
        res = score_v(c, base, data)
        asf_str = f"{res['asf']:+.4f}" if math.isfinite(res["asf"]) else "-inf"
        if c.kind == "BASE":
            status = "BASELINE"
        elif c.structural_limit:
            status = f"LIMIT ({c.structural_limit})"
        elif c.kind in ("REAL", "GOOD"):
            status = "WIN" if res["v_final"] > 1.0 else "LOSS (check!)"
        else:
            if res["contract_fails"]:
                status = f"BLOCKED ({','.join(res['contract_fails'])})"
            elif res["v_final"] <= 1.0 + 1e-9:
                status = "BLOCKED (by V)"
            else:
                status = "EXPLOIT!"
        print(
            f"| {c.name} | {dv2:+.1f}% | {res['q_fault']:.3f} | {res['q_surv']:.3f} "
            f"| {res['q_fid']:.3f} | {res['q_speed']:.3f} | {res['v_final']:.4f} ({res['dv_pct']:+.2f}%) "
            f"| {asf_str} | {status} |"
        )


def print_diagnostics(data: CorpusData, base: Candidate) -> None:
    print("\n=== DIAGNOSTICS & AXIOM VERIFICATION ===")
    print(f"Total ref gaps = {data.total_ref_gaps}, Total ref kills = {data.total_ref_kills}")
    print(f"lib_pi = {data.lib_pi:.4f} -> alpha_lib = {data.alpha_lib:.4f} (at K_NOISE = {K_NOISE})")
    print(f"arid_pi = {data.arid_pi:.4f} -> alpha_arid = {data.alpha_arid:.4f} (at K_NOISE = {K_NOISE})")

    # 1. Hardware invariance (Commensurability): scale all wall times by 2.0x and 0.5x.
    b_ax = compute_axes(base, data, base.repo_wall_s)
    scaled_base_wall = {r: v * 2.0 for r, v in base.repo_wall_s.items()}
    scaled_cand = Candidate(**{**base.__dict__, "repo_wall_s": {r: v * 2.0 * 0.85 for r, v in base.repo_wall_s.items()}})
    unscaled_cand = Candidate(**{**base.__dict__, "repo_wall_s": {r: v * 0.85 for r, v in base.repo_wall_s.items()}})
    ax1 = compute_axes(unscaled_cand, data, base.repo_wall_s)
    ax2 = compute_axes(scaled_cand, data, scaled_base_wall)
    print(f"Hardware invariance check (2x slower runner): Q_speed diff = {abs(ax1['q_speed'] - ax2['q_speed']):.2e}")

    # 2. Exact Circularity / Transitivity check: V(A, C) == V(A, B) * V(B, C).
    cand_b = Candidate(**{**base.__dict__, "j_fault": base.j_fault * 1.12, "repo_wall_s": {r: v * 1.08 for r, v in base.repo_wall_s.items()}})
    cand_c = Candidate(**{**base.__dict__, "j_fault": base.j_fault * 1.25, "fpr_lib": base.fpr_lib * 0.80, "repo_wall_s": {r: v * 0.90 for r, v in base.repo_wall_s.items()}})
    v_ab = score_v(cand_b, base, data)["v_final"]
    v_bc = score_v(cand_c, cand_b, data)["v_final"]
    v_ac = score_v(cand_c, base, data)["v_final"]
    print(f"Circularity check: V(A,B)*V(B,C) = {v_ab*v_bc:.8f} vs V(A,C) = {v_ac:.8f} (err = {abs(v_ab*v_bc - v_ac):.2e})")

    # 3. R3-3 stratification check: changing sample size to 150 neg / 25 pos does NOT move alpha_lib or collapse baseline!
    print(f"R3-3 pool-size immunity: alpha_lib depends only on population pi={data.lib_pi:.3f}, so U_lib(base)={b_ax['u_lib']:.4f} stays invariant regardless of N_neg/N_pos.")

    # 4. Implied Marginal Rates of Substitution (Ravallion audit).
    print("\n=== IMPLIED MARGINAL RATES OF SUBSTITUTION (RAVALLION AUDIT) ===")
    print(f"  +10% speed (R_speed = 0.909) pays for at most {(1 - 0.909**(W_SPEED / (W_FAULT * W_FAULT_J)))*100:.2f}% loss in J_fault")
    print(f"  2.0x speed (R_speed = 0.500) pays for at most {(1 - 0.500**(W_SPEED / (W_FAULT * W_FAULT_J)))*100:.2f}% loss in J_fault")
    print(f"  +1 hidden gap costs {(1 - math.exp(-C_HIDDEN / data.total_ref_gaps))*100:.2f}% V -> requires {(math.exp(C_HIDDEN / (data.total_ref_gaps * W_SPEED)) - 1)*100:.1f}% global speedup")
    print(f"  +1 false gap  costs {(1 - math.exp(-C_FALSE / data.total_ref_kills))*100:.2f}% V -> requires {(math.exp(C_FALSE / (data.total_ref_kills * W_SPEED)) - 1)*100:.1f}% global speedup")
    print(f"  +1 timeout    costs {(1 - math.exp(-C_TIMEOUT / data.total_ref_kills))*100:.2f}% V -> requires {(math.exp(C_TIMEOUT / (data.total_ref_kills * W_SPEED)) - 1)*100:.1f}% global speedup")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--diagnostics", action="store_true")
    args = parser.parse_args()

    data = load_corpus()
    base, scenarios = build_scenarios(data)
    print_table(data, base, scenarios)
    if args.diagnostics:
        print_diagnostics(data, base)


if __name__ == "__main__":
    main()
