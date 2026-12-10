import marimo

__generated_with = "0.25.2"
app = marimo.App(width="medium", app_title="alel measurements")


@app.cell
def _():
    import altair as alt
    import duckdb
    import marimo as mo

    @alt.theme.register("alel", enable=True)
    def _alel_theme():
        return {
            "config": {
                "font": "Inter, -apple-system, BlinkMacSystemFont, Helvetica, Arial, sans-serif",
                "view": {"stroke": None},
                "title": {
                    "anchor": "start",
                    "fontSize": 15,
                    "fontWeight": 600,
                    "color": "#111827",
                    "subtitleFontSize": 12,
                    "subtitleColor": "#6b7280",
                    "subtitlePadding": 4,
                    "offset": 12,
                },
                "axis": {
                    "labelFontSize": 11,
                    "titleFontSize": 11,
                    "titleFontWeight": 500,
                    "labelColor": "#374151",
                    "titleColor": "#374151",
                    "gridColor": "#eceef2",
                    "gridDash": [2, 2],
                    "domainColor": "#d1d5db",
                    "tickColor": "#d1d5db",
                },
                "axisY": {"domain": False, "ticks": False, "labelPadding": 8, "grid": False},
                "axisX": {"labelPadding": 6, "tickSize": 4},
                "legend": {
                    "orient": "top",
                    "title": None,
                    "labelFontSize": 11,
                    "labelColor": "#374151",
                    "symbolSize": 75,
                    "padding": 4,
                    "offset": 6,
                },
                "bar": {"cornerRadiusEnd": 3},
                "header": {"labelFontSize": 12, "labelFontWeight": 600, "labelColor": "#111827", "title": None},
            }
        }

    def rows(rel):
        cols = rel.columns
        return [dict(zip(cols, r)) for r in rel.fetchall()]

    def one(rel):
        return rows(rel)[0]

    def data(items):
        return alt.Data(values=items)

    def title(text, subtitle=""):
        return alt.TitleParams(text, subtitle=subtitle)

    def span(values, fmt="{:.0f}"):
        # "a–b" over values, or one value when they agree.
        vals = list(values)
        lo, hi = fmt.format(min(vals)), fmt.format(max(vals))
        return lo if lo == hi else f"{lo}–{hi}"

    def dumbbell(items, y, x0, x1, names, colors=("#94a3b8", "#2563eb"), x_title="", x_fmt=None, x_scale=None, sort=None, label=None, tooltip=None):
        _d = [{**r, "_hi": max(r[x0], r[x1])} for r in items]
        _axis = alt.Axis(format=x_fmt) if x_fmt else alt.Axis()
        _x_kw = {"title": x_title, "axis": _axis}
        if x_scale is not None:
            _x_kw["scale"] = x_scale
        _y_enc = alt.Y(f"{y}:N", title=None, sort=sort)
        _link = alt.Chart(data(_d)).mark_rule(strokeWidth=2.5, color="#cbd5e1").encode(
            x=alt.X(f"{x0}:Q", **_x_kw), x2=f"{x1}:Q", y=_y_enc
        )
        _long = [
            {**r, "_series": names[0], "_val": r[x0]} for r in _d
        ] + [
            {**r, "_series": names[1], "_val": r[x1]} for r in _d
        ]
        _pts = alt.Chart(data(_long)).mark_point(filled=True, size=95, opacity=1).encode(
            x=alt.X("_val:Q", **_x_kw),
            y=_y_enc,
            color=alt.Color("_series:N", scale=alt.Scale(domain=list(names), range=list(colors)), title=None),
            tooltip=tooltip or [f"{y}:N", "_series:N", alt.Tooltip("_val:Q", format=x_fmt or ".2f")],
        )
        _layers = _link + _pts
        if label:
            _txt = alt.Chart(data(_d)).mark_text(align="left", dx=8, fontSize=11, color="#374151").encode(
                x=alt.X("_hi:Q", **_x_kw), y=_y_enc, text=f"{label}:N"
            )
            _layers = _layers + _txt
        return _layers

    PHASE = alt.Scale(domain=["build", "test runs"], range=["#0d9488", "#94a3b8"])
    return PHASE, alt, data, duckdb, dumbbell, mo, one, rows, span, title


@app.cell
def _(duckdb, mo, one):
    _dir = mo.notebook_dir()
    db = duckdb.connect()
    for _name, _sub in [("", "data"), ("rerun_", "data-rerun"), ("j1_", "data-j1"), ("sch_", "data-schemata"), ("sel_", "data-select"), ("ext_", "data-extreme"), ("ver_", "data-verdicts")]:
        for _t in ["mutants", "tests", "results"]:
            _ = db.sql(
                f"create view {_name}{_t} as select split_part(parse_path(filename)[-2], '/', 1) repo, * exclude (filename) "
                f"from read_json_auto('{_dir}/{_sub}/*/{_t}.ndjson.gz', filename=true)"
            )
    _ = db.sql(f"create view summary as select * from read_json_auto('{_dir}/data/summary.ndjson')")
    _ = db.sql(f"create view strategies as select * from read_json_auto('{_dir}/data/strategies.ndjson')")
    totals = one(db.sql("""
        select (select count(*) from mutants) mutants, (select count(*) from mutants where compiled) compiled,
            (select count(*) from mutants where repaired) repaired, (select count(*) from tests) leaves,
            (select count(*) from tests where state <> 'ok') excluded, (select count(*) from results) results,
            (select count(*) from results where status = 'timeout') timeouts
    """))
    return db, totals


@app.cell
def _(mo, totals):
    mo.md(rf"""
    # alel measurements

    - **Setup:** M1 Pro 16 GiB (AC power), Go 1.27.3, `killmatrix -j 8` (8 mutants in parallel; §6 compares `-j 1`). Measured 2026-11-23: two full runs (`data/`, `data-rerun/`), schemata (`data-schemata/`, §8), schemata + selection (`data-select/`, §9), and `-j 1` on two repos (`data-j1/`).
    - **Corpus:** 13 pinned repos (`tool/corpus`). 10 libraries with full kill matrices in `data/`: 6 original (glob, go-humanize, go-version, semver, shlex, uuid) plus 4 added for M v2 (bloom, decimal, sjson, xstrings); charts name the set they use. 3 services with verdicts only, no matrix (go-retryablehttp, robfig/cron, hashicorp/yamux; §13, §17, §18). Across the 10 libraries: {totals['mutants']:,} mutants ({totals['compiled']:,} compile, {totals['repaired']} repaired), {totals['leaves']} leaf tests ({totals['excluded']} flaky/failing), {totals['results']:,} results.
    - **Kill matrix:** Baseline runs compile one binary per mutant (`go test -c -vet=off -overlay`, without schemata) and invoke each top-level test separately. Columns are leaf subtests (`-test.v=test2json`). Timeout = 3× baseline + 1 s ({totals['timeouts']:,} timeouts, not counted as kills). Build errors are excluded from scores.
    - **Score:** Share of dominator mutants killed (Kurtz et al., FSE 2016). Strategies are simulated on the matrix: add random tests until every kept mutant dies, then score on all mutants. Each strategy is paired with a random control of equal size (200 test sets × 30 seeds).
    - **Terms:**
      - **Schemata:** All mutants of a package compiled into one test binary, toggled at runtime via env var (Untch et al., ISSTA 1993).
      - **Dominator:** A minimal mutant subset. Killing them kills every other killable mutant (removes duplicate credit).
      - **Coupled:** A real bug linked to a mutant that only the fix's new tests kill.
      - **Arid:** Code nobody tests directly (logging, metrics, tracing, capacity hints, `//alel:ignore`).
    """)
    return


@app.cell
def _(mo):
    mo.md(r"""
    ## Summary: what worked vs what was dropped

    | Idea | § | Outcome | Why |
    |---|---|---|---|
    | One mutant per line, picked by R2b | 4, 21 | **Kept** (default; `-all` runs every mutant) | Mutants on a line mostly share a fate; R2b shows a bug-coupled mutant on more fault lines than a hash pick, with fewer survivors |
    | Build repair | 5 | **Kept** | Dropping mutants that fail to build loses dominators |
    | Equivalence rules | 5 | **Kept** | Cheap: tags survivors that no test could kill |
    | Schemata | 8 | **Kept** | One binary per package; matrix matches build-per-mutant except on flaky lines |
    | Function-level test selection | 9 | **Kept** | Skips tests that never reach the mutant's function; site-level missed real kills |
    | Arid filtering | 13 | **Kept** (`-arid` turns it off) | 100% precision: every tagged survivor was noise |
    | Batching fast tests + stop on timeout | 15, 16 | **Kept** | Fewer process starts; a timed-out mutant cannot survive |
    | 100 ms timeout pad | 18 | **Kept** | Faster and higher M than 1 s, with no extra errors under load |
    | Infect (skip tests that never infect) | 19 | **Kept** | Modest gain, same F |
    | Function cloning (unmutated code runs without helpers) | 20 | **Kept** | Hot loops run as written: `sjson` 45 → 27 s, same verdicts |
    | Extreme mutation | 12 | Dropped | Fine-grained runs already catch pseudo-tested functions |
    | Wild-caught operators | 14 | Dropped | Kept at tag `experiment/wild-caught` |
    | Skipping Confirm for reliable tests | 17 | Dropped | Flakiness follows CPU load, not tests; every kill is still confirmed |
    """)
    return


@app.cell
def _(alt, data, db, mo, rows, span, title):
    _d = rows(db.sql("""
        select repo, killable, dominators, raw_score,
            dominators / killable::double dom_share,
            killable - dominators redundant,
            printf('%.0f%% (%d / %d)', 100.0 * dominators / killable, dominators, killable) label
        from summary order by killable desc
    """))
    _order = [r["repo"] for r in _d]
    _seg = [
        {**r, "part": "dominators (unique)", "x0": 0.0, "x1": r["dom_share"], "count": r["dominators"], "share": r["dom_share"]}
        for r in _d
    ] + [
        {**r, "part": "redundant", "x0": r["dom_share"], "x1": 1.0, "count": r["redundant"], "share": 1.0 - r["dom_share"]}
        for r in _d
    ]
    _bars = (
        alt.Chart(data(_seg))
        .mark_bar(cornerRadiusEnd=0)
        .encode(
            x=alt.X("x0:Q", title="share of killable mutants", axis=alt.Axis(format="%"), scale=alt.Scale(domain=[0, 1])),
            x2="x1:Q",
            y=alt.Y("repo:N", sort=_order, title=None),
            color=alt.Color("part:N", scale=alt.Scale(domain=["dominators (unique)", "redundant"], range=["#2563eb", "#e2e8f0"]), title=None),
            tooltip=["repo:N", "part:N", alt.Tooltip("count:Q", format=".0f"), alt.Tooltip("share:Q", format=".0%"), "killable:Q", alt.Tooltip("raw_score:Q", format=".2f")],
        )
    )
    _lbls = (
        alt.Chart(data(_d))
        .mark_text(align="left", dx=8, fontSize=11, color="#374151")
        .encode(
            x=alt.value(540),
            y=alt.Y("repo:N", sort=_order),
            text="label:N",
        )
    )
    _chart = (_bars + _lbls).properties(
        width=540,
        height=210,
        title=title(
            f"{span((1 - r['dom_share']) * 100 for r in _d)}% of killable mutants are redundant",
            f"Killing the {span(r['dominators'] for r in _d)} dominators kills all {span(r['killable'] for r in _d)} killable mutants. Raw scores: {span((r['raw_score'] for r in _d), '{:.2f}')}.",
        ),
    )
    mo.vstack(
        [
            mo.md("## 1. How much of a raw score is redundancy?"),
            _chart,
            mo.md(r"""
            - **Why:** One `if` with `>` creates 2 COR and 5 ROR mutants. One test usually kills most of them, so they share a kill set and count once.
            - **Limit:** Dominators depend on the test suite. Few dominators make scores coarse: `shlex` has 2, so scores can only be 0, 0.5, or 1. §2 shows each repo's count.
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, rows, title):
    _d = rows(db.sql("""
        with paired as (
            select a.repo, a.strategy, a.seed, a.score, b.score score_random,
                a.score - b.score delta, a.cost, a.mutants
            from strategies a
            join strategies b using (repo, strategy, seed)
            where not a.control and b.control
        ),
        agg as (
            select p.repo, s.dominators, p.strategy,
                avg(p.delta) delta,
                quantile_cont(p.delta, 0.025) lo,
                quantile_cont(p.delta, 0.975) hi,
                avg(p.score) score,
                avg(p.score_random) score_random,
                avg(p.cost) cost,
                avg(p.mutants) mutants
            from paired p join summary s using (repo)
            group by all
        )
        select *,
            printf('%s (%d)', repo, dominators) repo_lbl,
            printf('%+.2f', delta) txt,
            (lo > 0 or hi < 0) sig
        from agg
    """))
    _order = [r["strategy"] for r in rows(db.sql("""
        select a.strategy from strategies a join strategies b using (repo, strategy, seed)
        where not a.control and b.control
        group by a.strategy order by avg(a.score - b.score) desc
    """))]
    _repo_order = [r["lbl"] for r in rows(db.sql("select printf('%s (%d)', repo, dominators) lbl from summary order by dominators desc"))]
    _x = alt.X("repo_lbl:N", sort=_repo_order, title=None, axis=alt.Axis(orient="top", labelAngle=0, labelPadding=8, domain=False, ticks=False))
    _y = alt.Y("strategy:N", sort=_order, title=None)
    _cells = (
        alt.Chart(data(_d))
        .mark_rect(stroke="white", strokeWidth=2, cornerRadius=3)
        .encode(
            x=_x,
            y=_y,
            color=alt.Color(
                "delta:Q",
                title="Δ dominator score vs random",
                scale=alt.Scale(scheme="redblue", domain=[-0.25, 0.25], domainMid=0, clamp=True),
                legend=alt.Legend(orient="bottom", format="+.2f", gradientLength=220, titleAnchor="middle"),
            ),
            tooltip=[
                "repo:N",
                "dominators:Q",
                "strategy:N",
                alt.Tooltip("delta:Q", format="+.3f", title="Δ vs random"),
                alt.Tooltip("lo:Q", format="+.3f", title="95% lo"),
                alt.Tooltip("hi:Q", format="+.3f", title="95% hi"),
                alt.Tooltip("score:Q", format=".2f"),
                alt.Tooltip("score_random:Q", format=".2f", title="random mutants"),
                alt.Tooltip("cost:Q", format=".0%", title="share of cost"),
                alt.Tooltip("mutants:Q", format=".0f"),
            ],
        )
    )
    _text = (
        alt.Chart(data(_d))
        .mark_text(fontSize=11, fontWeight=600)
        .encode(
            x=_x,
            y=_y,
            text="txt:N",
            color=alt.condition("abs(datum.delta) >= 0.14", alt.value("white"), alt.value("#111827")),
            opacity=alt.condition("datum.sig", alt.value(1.0), alt.value(0.45)),
        )
    )
    _opl = [r for r in _d if r["strategy"] == "one per line"]
    _cor = [r for r in _d if r["strategy"] == "COR only"]
    _opl_wins = sum(r["lo"] > 0 for r in _opl)
    _cor_wins = sum(r["lo"] > 0 for r in _cor)
    _chart = (_cells + _text).properties(
        width=560,
        height=390,
        title=title(
            f"One per line beats random in {_opl_wins}/6 repos; COR alone in {_cor_wins}/6",
            "Blue beats random, red loses (30-seed mean Δ dominator score). Faded: 95% range crosses 0 (tie). Hover for range.",
        ),
    )
    _ties = ", ".join(f"{r['repo']} ({r['dominators']} dominators, {r['lo']:+.3f} to {r['hi']:+.3f})" for r in sorted(_opl, key=lambda r: r["repo"]) if r["lo"] <= 0)
    mo.vstack(
        [
            mo.md("## 2. Which strategies beat random picks?"),
            _chart,
            mo.md(rf"""
            - **One per line** ties random in {_ties}. `shlex` has only 2 dominators, so all strategies tie there. `glob` is a real tie (interval crosses 0).
            - **COR only:** Likely wins because it flips whole branches (not measured directly).
            - **Other single operators** mostly lose. ROR piles redundant mutants on a few lines; AOR and ERR cover too few lines.
            - **All but repaired** loses to random in most repos. Dropping repaired mutants loses more dominators than dropping random ones (§5).
            - **Seeds** vary only the simulation; other tests or repos would shift the dots (see Zhang et al., ICSE 2010).
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, rows, title):
    _s = rows(db.sql("""
        with per_repo as (
            select repo, strategy, avg(score) score, avg(cost) cost
            from strategies where not control and mutants > 0
            group by all
        ),
        agg as (
            select strategy, avg(score) score, min(score) lo, max(score) hi, avg(cost) cost
            from per_repo group by strategy
        )
        select *,
            strategy in ('one per line', 'COR only') picked,
            printf('%s (%.0f%%, %.2f)', strategy, cost * 100, score) lbl
        from agg
        where not starts_with(strategy, 'all but') or strategy = 'all but ROR'
    """))
    _x_enc = alt.X("cost:Q", title="mean share of the full run's build and test time", axis=alt.Axis(format="%"), scale=alt.Scale(domain=[0, 1.02]))
    _base = alt.Chart(data(_s)).encode(x=_x_enc)
    _color = alt.condition("datum.picked", alt.value("#2563eb"), alt.value("#64748b"))
    _range = _base.mark_rule(strokeWidth=1.5, opacity=0.25).encode(y=alt.Y("lo:Q", title="dominator score", scale=alt.Scale(domain=[0, 1.02])), y2="hi:Q", color=_color)
    _pts = _base.mark_point(filled=True, size=110, opacity=1).encode(
        y="score:Q",
        color=_color,
        tooltip=["strategy:N", alt.Tooltip("cost:Q", format=".0%"), alt.Tooltip("score:Q", format=".2f"), alt.Tooltip("lo:Q", format=".2f"), alt.Tooltip("hi:Q", format=".2f")],
    )
    _lbl_left = alt.Chart(data([r for r in _s if r["strategy"] != "all"])).mark_text(align="left", dx=9, dy=-5, fontSize=11).encode(
        x=_x_enc,
        y="score:Q",
        text="lbl:N",
        color=_color,
    )
    _lbl_all = alt.Chart(data([r for r in _s if r["strategy"] == "all"])).mark_text(align="right", dx=-9, dy=4, fontSize=11, color="#64748b").encode(
        x=_x_enc,
        y="score:Q",
        text="lbl:N",
    )
    _cue = alt.Chart(data([{"x": 0.02, "y": 0.97, "t": "↖ faster & better"}])).mark_text(
        align="left", fontSize=11, fontWeight=600, color="#2563eb", opacity=0.8
    ).encode(x="x:Q", y="y:Q", text="t:N")
    _opl = next(r for r in _s if r["strategy"] == "one per line")
    _chart = (_range + _pts + _lbl_left + _lbl_all + _cue).properties(
        width=560,
        height=340,
        title=title(
            f"One per line keeps {_opl['score']:.2f} of the score at {_opl['cost']:.0%} of the cost",
            "Dot: 6-repo mean; faint bar: min–max. Blue beats random (§2). Cost includes 8-way build contention.",
        ),
    )
    mo.vstack([mo.md("## 3. What does each strategy cost?"), _chart])
    return


@app.cell
def _(alt, data, db, dumbbell, mo, rows, span, title):
    # k: per compiled mutant, whether the suite killed it, killed it or timed out, and its kill vector.
    _ = db.sql("""
        create or replace temp table k as
        select m.repo, m.pkg, m.file, m.line, m.id, m.equivalent <> '' eq,
            coalesce(bool_or(r.status = 'killed'), false) killed,
            coalesce(bool_or(r.status in ('killed', 'timeout')), false) killed_or_timeout,
            coalesce(string_agg(r.test_id::varchar, ',' order by r.test_id) filter (where r.status = 'killed'), '') vec
        from mutants m left join results r on r.repo = m.repo and r.mutant_id = m.id
        where m.compiled group by all
    """)
    _ = db.sql("""
        create or replace temp table fate as
        with lng as (
            select 'all share the fate' def, repo, pkg, file, line, killed o from k
            union all select 'timeouts count as killed', repo, pkg, file, line, killed_or_timeout from k
            union all select 'equivalent-tagged left out', repo, pkg, file, line, killed from k where not eq
        ),
        lines as (select def, repo, pkg, file, line, count(*) n, sum(o::int) s from lng group by all having count(*) >= 2),
        rate as (select def, repo, avg(o::int) p from lng group by all)
        select def, repo, count(*) lines, avg((s = 0 or s = n)::int) measured, avg(pow(p, n) + pow(1 - p, n)) expected, avg(greatest(s, n - s) / n) majority
        from lines join rate using (def, repo) group by all
    """)
    _main = rows(db.sql("""
        select repo, lines, measured, expected, majority,
            printf('%.0f%% (chance %.0f%%)', measured * 100, expected * 100) label
        from fate where def = 'all share the fate' order by measured desc
    """))
    _db = dumbbell(
        _main,
        y="repo",
        x0="expected",
        x1="measured",
        names=("expected by chance", "measured"),
        colors=("#94a3b8", "#2563eb"),
        x_title="lines whose mutants all die or all survive",
        x_fmt="%",
        x_scale=alt.Scale(domain=[0, 1], nice=False),
        sort=[r["repo"] for r in _main],
        label="label",
        tooltip=["repo:N", "_series:N", "lines:Q", alt.Tooltip("_val:Q", format=".1%")],
    )
    _ref = alt.Chart(data([{"x": 0.9, "t": "Google > 90%"}]))
    _rule = _ref.mark_rule(strokeDash=[4, 4], color="#64748b").encode(x="x:Q")
    _rule_text = _ref.mark_text(align="right", dx=-4, y=-8, fontSize=10, color="#64748b").encode(x="x:Q", text="t:N")
    _chart = (_db + _rule + _rule_text).properties(
        width=540,
        height=220,
        title=title(
            f"{span(r['measured'] * 100 for r in _main)}% of lines share one fate; {span(r['expected'] * 100 for r in _main)}% would by chance",
            "Lines with ≥ 2 mutants. Gray: rate expected by chance if mutants on a line were independent.",
        ),
    )
    _tbl = rows(db.sql("""
        with vec as (
            select repo, avg((v = 1)::int) same_vector
            from (select repo, pkg, file, line, count(distinct vec) v from k group by all having count(*) >= 2)
            group by repo
        ),
        piv as (
            select repo,
                any_value(lines) filter (where def = 'all share the fate') lines,
                any_value(measured) filter (where def = 'all share the fate') all_share,
                any_value(measured) filter (where def = 'timeouts count as killed') tmo_killed,
                any_value(measured) filter (where def = 'equivalent-tagged left out') eq_out,
                any_value(majority) filter (where def = 'all share the fate') majority,
                any_value(expected) filter (where def = 'all share the fate') expected
            from fate group by repo
        )
        select p.repo, p.lines, p.all_share, p.tmo_killed, p.eq_out, v.same_vector, p.majority, p.expected
        from piv p join vec v using (repo) order by p.repo
    """))
    _md = (
        "| repo | lines | all share the fate | timeouts count as killed | equivalent-tagged left out | same kill vector | mean majority fate | expected if independent |\n"
        "|---|---:|---:|---:|---:|---:|---:|---:|\n"
        + "".join(
            f"| {r['repo']} | {r['lines']} | {r['all_share']:.0%} | {r['tmo_killed']:.0%} | {r['eq_out']:.0%} | {r['same_vector']:.0%} | {r['majority']:.0%} | {r['expected']:.0%} |\n"
            for r in _tbl
        )
    )
    mo.vstack(
        [
            mo.md("## 4. Do mutants on the same line share their fate?"),
            _chart,
            mo.md(_md),
            mo.md(r"""
            - **Google baseline:** Petrović et al. (ICSE 2021) found >90% of bug-fix lines had all mutants killed or all survive, using Google's operators and arid filtering.
            - **Definitions:** First column matches Google's (killed vs not, build errors dropped, ≥2 mutants/line). *Same kill vector* is strictest (exact same tests kill all); *mean majority fate* is loosest.
            - **Test granularity matters:** Fine-grained suites (`glob`, `uuid`) agree ~2× more than chance. `go-version` (33 top-level tests, few subtests) sits near chance.
            - **Why lower than Google (likely):** Exhaustive ROR puts 5 mutants per comparison, and boundary mutants (`>` → `>=`) often survive alone. Google also makes fewer mutants per line.
            """),
        ]
    )
    return


@app.cell
def _(alt, db, dumbbell, mo, rows, title):
    # Before repair: the first corpus run (commit 8cb5706), the same mutants without repairs, built with vet.
    _ops = rows(db.sql("""
        with before(operator, n, before) as (
            values ('COR', 1131, 0.135::double), ('SDL', 674, 0.111), ('AOR', 801, 0.022), ('ERR', 242, 0.012), ('ROR', 2041, 0.0)
        ),
        after as (
            select operator, avg((not compiled)::int) after from mutants semi join summary using (repo) group by operator
        )
        select b.operator, b.n, b.before, a.after,
            printf('%.1f%% → %.1f%%', b.before * 100, a.after * 100) label
        from before b join after a using (operator) order by b.before desc
    """))
    _failed_after = int(db.sql("select count(*) from mutants semi join summary using (repo) where not compiled").fetchall()[0][0])
    _op_chart = dumbbell(
        _ops,
        y="operator",
        x0="before",
        x1="after",
        names=("before repair", "after repair"),
        colors=("#94a3b8", "#2563eb"),
        x_title="mutants that fail to compile",
        x_fmt="%",
        x_scale=alt.Scale(domain=[0, 0.17]),
        sort=[r["operator"] for r in _ops],
        label="label",
        tooltip=["operator:N", "_series:N", "n:Q", alt.Tooltip("_val:Q", format=".1%")],
    ).properties(
        width=540,
        height=200,
        title=title(
            f"Build repair cuts compile errors from 249 to {_failed_after} (of 4,889 mutants)",
            "Adds _ = x for unused vars and _ = pkg.Name for imports in COR, SDL, ERR. Builds also skip vet.",
        ),
    )

    _eq = db.sql("""
        select count(*) tagged,
            count(*) filter (where exists (select 1 from results r where r.repo = m.repo and r.mutant_id = m.id and r.status in ('killed', 'timeout'))) killed
        from mutants m semi join summary using (repo) where equivalent <> '' and compiled
    """).fetchall()[0]
    _surv = int(db.sql("""
        select count(*) from mutants m semi join summary using (repo) where compiled
        and not exists (select 1 from results r where r.repo = m.repo and r.mutant_id = m.id and r.status = 'killed')
    """).fetchall()[0][0])
    _repaired_sum = int(db.sql("select sum(repaired) from summary").fetchall()[0][0])
    _gain_txt = ", ".join(
        f"{r['repo']} {r['dominators']}→{r['dominators_unrepaired']}"
        for r in rows(db.sql("select repo, dominators, dominators_unrepaired from summary where dominators <> dominators_unrepaired order by repo"))
    )
    mo.vstack(
        [
            mo.md("## 5. Do build repair and equivalence rules pay off?"),
            _op_chart,
            mo.md(rf"""
            - **Repair vs drop:** {_repaired_sum} mutants needed repair. Dropping them loses dominators ({_gain_txt}) and loses to random (§2).
            - **Still failing:** Constant-overflow AOR (`TByte * 1000` → `-`), ERR returning `nil` for non-nilable types, and type/generic-only imports (type-only imports were fixed later with `(*pkg.T)(nil)`).
            - **Equivalence rule** (non-negative value vs 0: `!=` → `>`, `==` → `<=`): {_eq[0]} tagged, {_eq[1]} killed or timed out. Catches {_eq[0]}/{_surv:,} survivors ({_eq[0] / _surv:.0%}). Cheap, small win.
            """),
        ]
    )
    return


@app.cell
def _(PHASE, alt, data, db, dumbbell, mo, rows, span, title):
    _ = db.sql("""
        create or replace temp table cost6 as
        with runs as (
            select 'j8' jobs, r.repo, r.mutant_id, split_part(t.name, '/', 1) top, any_value(r.ms) ms, bool_or(r.status = 'timeout') tmo
            from results r join tests t on t.repo = r.repo and t.id = r.test_id group by all
            union all
            select 'j1', r.repo, r.mutant_id, split_part(t.name, '/', 1), any_value(r.ms), bool_or(r.status = 'timeout')
            from j1_results r join j1_tests t on t.repo = r.repo and t.id = r.test_id group by all
        ),
        builds as (
            select 'j8' jobs, repo, sum(build_ms) b from mutants group by all
            union all select 'j1', repo, sum(build_ms) from j1_mutants group by all
        )
        select jobs, repo, any_value(b) / 1000.0 build_s, sum(ms) / 1000.0 run_s,
            (any_value(b) + sum(ms)) / 1000.0 total_s,
            any_value(b) / (any_value(b) + sum(ms))::double build_share,
            sum(ms) filter (where tmo) / sum(ms)::double timeout_share
        from runs join builds using (jobs, repo) group by all
    """)
    _j8 = rows(db.sql("select * from cost6 where jobs = 'j8' order by build_share desc"))
    for _r in _j8:
        _r["label"] = f"{_r['build_share']:.0%} build · {_r['total_s']:,.0f}s total"
    _order6 = [r["repo"] for r in _j8]
    _long = [
        {**r, "phase": "build", "x0": 0.0, "x1": r["build_share"], "s": r["build_s"], "share": r["build_share"]} for r in _j8
    ] + [
        {**r, "phase": "test runs", "x0": r["build_share"], "x1": 1.0, "s": r["run_s"], "share": 1.0 - r["build_share"]} for r in _j8
    ]
    _bars = (
        alt.Chart(data(_long))
        .mark_bar(cornerRadiusEnd=0)
        .encode(
            x=alt.X("x0:Q", title="share of total time (summed over mutants, -j 8)", axis=alt.Axis(format="%"), scale=alt.Scale(domain=[0, 1])),
            x2="x1:Q",
            y=alt.Y("repo:N", sort=_order6, title=None),
            color=alt.Color("phase:N", scale=PHASE, title=None),
            tooltip=["repo:N", "phase:N", alt.Tooltip("share:Q", format=".0%"), alt.Tooltip("s:Q", format=",.0f", title="seconds")],
        )
    )
    _tot_lbl = alt.Chart(data(_j8)).mark_text(align="left", dx=8, fontSize=11, color="#374151").encode(
        x=alt.value(520), y=alt.Y("repo:N", sort=_order6), text="label:N"
    )
    _time_chart = (_bars + _tot_lbl).properties(
        width=520,
        height=230,
        title=title(
            f"Builds take {span(r['build_share'] * 100 for r in _j8)}% of naive runner time at -j 8",
            "One go test -c per mutant; one process per top-level test per mutant. Sorted by build share.",
        ),
    )
    _j1 = rows(db.sql("select * from cost6 where jobs = 'j1' order by repo"))
    _both_w = rows(db.sql("""
        select a.repo, a.build_share j8, b.build_share j1,
            printf('%.0f%% → %.0f%%', a.build_share * 100, b.build_share * 100) label
        from cost6 a join cost6 b using (repo)
        where a.jobs = 'j8' and b.jobs = 'j1' order by a.repo
    """))
    _j_chart = dumbbell(
        _both_w,
        y="repo",
        x0="j8",
        x1="j1",
        names=("-j 8", "-j 1"),
        colors=("#94a3b8", "#0d9488"),
        x_title="build share of total time",
        x_fmt="%",
        x_scale=alt.Scale(domain=[0, 1]),
        label="label",
    ).properties(
        width=520,
        height=100,
        title=title(
            f"Without contention, builds are {span(r['build_share'] * 100 for r in _j1)}% of time",
            "go-version and shlex rerun with -j 1.",
        ),
    )
    mo.vstack(
        [
            mo.md("## 6. Where does the naive runner's time go?"),
            _time_chart,
            _j_chart,
            mo.md(rf"""
            - **Timeouts:** Under 0.5% of runs, but {span(r['timeout_share'] * 100 for r in _j1)}% of test time at `-j 1` (each waits 3× baseline + 1 s).
            - **Next cuts:** Schemata removes build time; test selection cuts test runs. Both must match this matrix (§7 sets the noise floor).
            """),
        ]
    )
    return


@app.cell
def _(db, mo, rows):
    _cells = """
        select m.repo, m.pkg, m.file, m.line, m.col, m.mutated, t.name, r.status
        from {p}mutants m join {p}results r on r.repo = m.repo and r.mutant_id = m.id join {p}tests t on t.repo = r.repo and t.id = r.test_id
    """
    _ = db.sql(f"""
        create or replace temp table diff as
        select a.repo, a.pkg, a.file, a.line, a.col, a.mutated, a.name, a.status a_status, b.status b_status
        from ({_cells.format(p="")}) a join ({_cells.format(p="rerun_")}) b using (repo, pkg, file, line, col, mutated, name)
    """)
    _cmp = db.sql("""
        select count(*), count(*) filter (where a_status <> b_status),
            count(*) filter (where a_status <> b_status and 'timeout' in (a_status, b_status)),
            count(distinct (repo, pkg, file, line, col, mutated)) filter (where a_status <> b_status and 'timeout' not in (a_status, b_status))
        from diff
    """).fetchall()[0]
    _flips = rows(db.sql("""
        select repo, file || ':' || line loc, left(mutated, 40) mutated, count(*) cells from diff
        where a_status <> b_status and 'timeout' not in (a_status, b_status) group by all order by cells desc, loc
    """))
    _j = db.sql("select count(*), count(*) filter (where a.status <> b.status) from results a join j1_results b using (repo, mutant_id, test_id)").fetchall()[0]
    _md = "| repo | where | mutant | cells |\n|---|---|---|---:|\n" + "".join(
        f"| {r['repo']} | `{r['loc']}` | `{r['mutated'] or '(deleted)'}` | {r['cells']} |\n" for r in _flips
    )
    _j_txt = f"all {_j[0]:,} cells (0 diffs)" if _j[1] == 0 else f"all but {_j[1]} of {_j[0]:,} cells"
    mo.vstack(
        [
            mo.md("## 7. How reproducible is the naive matrix?"),
            mo.md(rf"""
            Two `-j 8` runs agree on {_cmp[0] - _cmp[1]:,} of {_cmp[0]:,} cells ({1 - _cmp[1] / _cmp[0]:.3%}). Of the {_cmp[1]} diffs, {_cmp[2]} hit the timeout boundary. The rest come from {_cmp[3]} flaky mutants:
            """),
            mo.md(_md),
            mo.md(rf"""
            - `-j 1` and `-j 8` agree on {_j_txt} (`go-version`, `shlex`). Parallelism does not change kills there.
            - **Takeaway for schemata:** Rerun disagreeing cells before calling them bugs.
            - **Likely causes:** `glob` pools arenas with `sync.Pool` (GC timing); `uuid` v6/v7 reads the system clock.
            """),
        ]
    )
    return


@app.cell
def _(alt, db, dumbbell, mo, one, rows, title):
    _ = db.sql("""
        create or replace temp table ab as
        select a.repo, a.mutant_id, a.test_id, a.status naive, b.status sch, c.status rerun
        from results a
        join sch_results b using (repo, mutant_id, test_id)
        left join rerun_results c using (repo, mutant_id, test_id)
    """)
    _same_ids = db.sql("select count(*) from mutants a join sch_mutants b using (repo, id) where a.mutated <> b.mutated").fetchall()[0][0]
    _kinds = db.sql("""
        select count(*) cells,
            count(*) filter (where naive <> sch) differ,
            count(*) filter (where naive <> sch and 'timeout' in (naive, sch)) timeouts,
            count(*) filter (where naive <> sch and 'timeout' not in (naive, sch) and naive <> rerun) naive_flips,
            count(*) filter (where naive <> sch and 'timeout' not in (naive, sch) and naive = rerun) other,
            count(*) filter (where naive <> rerun) noise
        from ab
    """).fetchall()[0]
    _other = rows(db.sql("""
        select m.repo, m.file || ':' || m.line loc, m.operator, left(m.mutated, 40) mutated, ab.naive, ab.sch, count(*) cells
        from ab join sch_mutants m on m.repo = ab.repo and m.id = ab.mutant_id
        where naive <> sch and 'timeout' not in (naive, sch) and naive = rerun
        group by all order by cells desc, loc
    """))
    _emb = db.sql("select avg(schema::int) from sch_mutants").fetchall()[0][0]
    _ = db.sql("""
        create or replace temp table cost8 as
        with repos as (select distinct repo from sch_mutants),
        runs as (
            select 'naive' setup, r.repo, r.mutant_id, split_part(t.name, '/', 1) top, any_value(r.ms) ms
            from results r semi join repos using (repo)
            join tests t on t.repo = r.repo and t.id = r.test_id group by all
            union all
            select 'schemata', r.repo, r.mutant_id, split_part(t.name, '/', 1), any_value(r.ms)
            from sch_results r join sch_tests t on t.repo = r.repo and t.id = r.test_id group by all
        ),
        builds as (
            select 'naive' setup, repo, sum(build_ms) b from mutants semi join repos using (repo) group by all
            union all select 'schemata', repo, sum(build_ms) from sch_mutants group by all
        )
        select setup, repo, any_value(b) / 1000.0 build_s, sum(ms) / 1000.0 run_s
        from runs join builds using (setup, repo) group by all
    """)
    _fmt_s = lambda v: f"{v:.1f}s" if v < 1 else f"{v:.0f}s"
    _b_df = rows(db.sql("""
        select a.repo, a.build_s naive, b.build_s schemata
        from cost8 a join cost8 b using (repo)
        where a.setup = 'naive' and b.setup = 'schemata' order by a.build_s desc
    """))
    _r_df = rows(db.sql("""
        select a.repo, a.run_s naive, b.run_s schemata
        from cost8 a join cost8 b using (repo)
        where a.setup = 'naive' and b.setup = 'schemata'
    """))
    for _r in _b_df:
        _r["label"] = f"{_fmt_s(_r['naive'])} → {_fmt_s(_r['schemata'])}"
    for _r in _r_df:
        _r["label"] = f"{_fmt_s(_r['naive'])} → {_fmt_s(_r['schemata'])}"
    _order8 = [r["repo"] for r in _b_df]
    _b_panel = dumbbell(
        _b_df, y="repo", x0="naive", x1="schemata",
        names=("build per mutant", "schemata"), colors=("#94a3b8", "#2563eb"),
        x_title="build seconds", sort=_order8, label="label",
    ).properties(width=250, height=200, title="Build time")
    _r_panel = dumbbell(
        _r_df, y="repo", x0="naive", x1="schemata",
        names=("build per mutant", "schemata"), colors=("#94a3b8", "#2563eb"),
        x_title="test-run seconds", sort=_order8, label="label",
    ).properties(width=250, height=200, title="Test-run time")
    _b = one(db.sql("select sum(build_s) build_s, sum(run_s) run_s from cost8 where setup = 'naive'"))
    _s = one(db.sql("select sum(build_s) build_s, sum(run_s) run_s from cost8 where setup = 'schemata'"))
    _chart = alt.hconcat(_b_panel, _r_panel, spacing=28).properties(
        title=title(
            f"Schemata cuts build time {_b['build_s'] / _s['build_s']:.0f}× ({_b['build_s'] / 60:.0f} → {_s['build_s'] / 60:.1f} min)",
            f"Gray: build per mutant; color: schemata. {_emb:.1%} embedded. Test runs: {_b['run_s'] / 60:.0f} → {_s['run_s'] / 60:.0f} min.",
        ),
    )
    _md = "| repo | where | operator | mutant | build per mutant | schemata | cells |\n|---|---|---|---|---|---|---:|\n" + "".join(
        f"| {r['repo']} | `{r['loc']}` | {r['operator']} | `{r['mutated']}` | {r['naive']} | {r['sch']} | {r['cells']} |\n" for r in _other
    )
    mo.vstack(
        [
            mo.md("## 8. Does schemata keep the matrix, and how much faster is it?"),
            mo.md(rf"""
            Schemata matches build-per-mutant on {_kinds[0] - _kinds[1]:,} of {_kinds[0]:,} cells ({1 - _kinds[1] / _kinds[0]:.3%}); mutant IDs match 1-to-1 ({_same_ids} text diffs). Of {_kinds[1]} diffs, {_kinds[2]} are timeouts and {_kinds[3]} also flip between naive reruns. That leaves {_kinds[4]} (vs {_kinds[5]} noise between naive reruns, §7).
            """),
            mo.md(_md) if _other else mo.md("No other cell differs."),
            _chart,
            mo.md(r"""
            - **Bug caught:** First run disagreed on `semver/constraints.go:503` and `go-humanize/bytes.go:174`. Text swap of `&&` → `||` broke precedence (`a || b && c`). `Find` now adds parentheses.
            - **Remaining diffs:** All sit on the flaky lines from §7 (`uuid` clock, `glob` pool, `go-humanize/si.go`).
            - **Faster tests too:** Less CPU contention from builds on 8 cores.
            - **Wall clock (`-j 8`):** ~15 min → ~6 min across the corpus.
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, rows, title):
    _ = db.sql("""
        create or replace temp table sel as
        select a.repo, a.mutant_id, a.test_id, a.status naive, s.status sel, coalesce(s.skipped, false) skipped, c.status rerun
        from results a join sel_results s using (repo, mutant_id, test_id)
        left join rerun_results c using (repo, mutant_id, test_id)
    """)
    _k = db.sql("""
        select count(*), count(*) filter (where skipped),
            count(*) filter (where skipped and naive <> sel),
            count(*) filter (where skipped and naive <> sel and naive = rerun),
            count(*) filter (where naive <> sel),
            count(*) filter (where naive <> sel and 'timeout' not in (naive, sel) and naive = rerun)
        from sel
    """).fetchall()[0]
    # Wall clock of one corpus run at -j 8, from its time output.
    _runs = rows(db.sql("""
        with repos as (select distinct repo from sel_mutants),
        wall(setup, wall_min) as (values ('build per mutant', 14.6::double), ('schemata', 5.9), ('schemata + selection', 2.9)),
        runs as (
            select 'build per mutant' setup, r.repo, r.mutant_id, split_part(t.name, '/', 1) top, any_value(r.ms) ms, false sk
            from results r semi join repos using (repo)
            join tests t on t.repo = r.repo and t.id = r.test_id group by all
            union all
            select 'schemata', r.repo, r.mutant_id, split_part(t.name, '/', 1), any_value(r.ms), false
            from sch_results r semi join repos using (repo)
            join sch_tests t on t.repo = r.repo and t.id = r.test_id group by all
            union all
            select 'schemata + selection', r.repo, r.mutant_id, split_part(t.name, '/', 1), any_value(r.ms), bool_and(coalesce(r.skipped, false))
            from sel_results r join sel_tests t on t.repo = r.repo and t.id = r.test_id group by all
        ),
        builds as (
            select 'build per mutant' setup, sum(build_ms) b from mutants semi join repos using (repo)
            union all select 'schemata', sum(build_ms) from sch_mutants semi join repos using (repo)
            union all select 'schemata + selection', sum(build_ms) from sel_mutants
        )
        select w.setup, w.wall_min,
            count(*) filter (where not sk) processes,
            sum(ms) filter (where not sk) / 60000.0 run_min,
            any_value(b) / 60000.0 build_min
        from runs join builds using (setup) join wall w using (setup)
        group by w.setup, w.wall_min
    """))
    _order = ["build per mutant", "schemata", "schemata + selection"]
    _base = next(r["wall_min"] for r in _runs if r["setup"] == "build per mutant")
    for _r in _runs:
        _r["label"] = f"{_r['wall_min']:.1f} min" + ("" if _r["setup"] == "build per mutant" else f" ({_base / _r['wall_min']:.1f}× faster)")
    _bars = (
        alt.Chart(data(_runs))
        .mark_bar()
        .encode(
            x=alt.X("wall_min:Q", title="minutes for the whole corpus, -j 8", scale=alt.Scale(domain=[0, 17])),
            y=alt.Y("setup:N", sort=_order, title=None),
            color=alt.Color("setup:N", scale=alt.Scale(domain=_order, range=["#cbd5e1", "#60a5fa", "#2563eb"]), legend=None),
            tooltip=["setup:N", alt.Tooltip("wall_min:Q", format=".1f"), "processes:Q", alt.Tooltip("run_min:Q", format=".0f", title="test-run minutes"), alt.Tooltip("build_min:Q", format=".1f", title="build minutes")],
        )
    )
    _text = alt.Chart(data(_runs)).mark_text(align="left", dx=6, fontSize=11, color="#111827").encode(
        x="wall_min:Q",
        y=alt.Y("setup:N", sort=_order),
        text="label:N",
    )
    _proc = {r["setup"]: r["processes"] for r in _runs}
    _sel_wall = next(r["wall_min"] for r in _runs if r["setup"] == "schemata + selection")
    _chart = (_bars + _text).properties(
        width=520,
        height=130,
        title=title(
            f"Schemata + test selection runs {_base / _sel_wall:.0f}× faster",
            f"Test processes: {_proc['build per mutant']:,} → {_proc['schemata + selection']:,}. Same matrix (below).",
        ),
    )
    mo.vstack(
        [
            mo.md("## 9. Does test selection keep the matrix?"),
            _chart,
            mo.md(rf"""
            - **Skipped:** {_k[1]:,} of {_k[0]:,} cells ({_k[1] / _k[0]:.0%}) where the test never reached the mutant's function in the baseline. {_k[2]} skipped cells differ ({_k[2] - _k[3]} also flip in naive reruns).
            - **Function-level, not site-level:** Site-level selection missed 6 real kills in `uuid`'s `getV7Time`, where a clock-collision branch never ran in baseline but did run under mutants.
            - **Overall:** {_k[4]} diffs total; {_k[5]} non-timeout, non-noise diffs, all on §7's flaky lines or non-schema mutants.
            - **Fallback:** Mutants outside functions or not embedded run all tests.
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, dumbbell, mo, one, rows, title):
    _dir = mo.notebook_dir() / "data-faults"
    _ = db.sql(f"create or replace temp view faults10 as select * from read_json_auto('{_dir}/*.ndjson', union_by_name=true)")
    _rows = rows(db.sql("""
        with ok as (select * from faults10 where status = 'ok')
        select 'the fix''s lines' "where",
            avg(chance_on_fix) filter (where chance >= 0) random,
            avg((coupled_on_fix > 0)::int) revealing,
            count(*) faults
        from ok
        union all
        select 'any line',
            avg(chance) filter (where chance >= 0),
            avg((coupled > 0)::int),
            count(*)
        from ok
    """))
    for _r in _rows:
        _r["label"] = f"{_r['random']:.0%} → {_r['revealing']:.0%}"
    _db = dumbbell(
        _rows,
        y="where",
        x0="random",
        x1="revealing",
        names=("as many random tests", "fix's revealing tests"),
        colors=("#94a3b8", "#2563eb"),
        x_title="bugs coupled to a mutant",
        x_fmt="%",
        x_scale=alt.Scale(domain=[0, 1], nice=False),
        sort=["the fix's lines", "any line"],
        label="label",
        tooltip=["where:N", "_series:N", alt.Tooltip("_val:Q", format=".1%"), "faults:Q"],
    )
    _ref = alt.Chart(data([{"x": 0.70, "t": "Google 70%, Just et al. 73%"}]))
    _rule = _ref.mark_rule(strokeDash=[4, 4], color="#64748b").encode(x="x:Q")
    _rule_text = _ref.mark_text(align="left", dx=4, y=-8, fontSize=10, color="#64748b").encode(x="x:Q", text="t:N")
    _fix = {r["where"]: r for r in _rows}
    _on_fix = _fix["the fix's lines"]
    _meta = one(db.sql("""
        select count(*) filter (where status = 'ok') n_ok,
            count(distinct commit) n_commits,
            count(*) filter (where status = 'ok' and coupled > 0) n_coupled
        from faults10
    """))
    _chart = (_db + _rule + _rule_text).properties(
        width=540,
        height=130,
        title=title(
            f"{_on_fix['revealing']:.0%} of real bugs link to a mutant on fix lines (random tests: {_on_fix['random']:.0%})",
            f"{_meta['n_ok']} bugs from {_meta['n_commits']} commits in 6 repos. Random: 200 equal-sized non-revealing test sets.",
        ),
    )
    _ops = {
        r["op"]: r
        for r in rows(db.sql("""
            select op, count(*) filter (where n > 0) "with", count(*) filter (where n > 0 and n = coupled) "only"
            from (
                select coupled, unnest(['ROR', 'COR', 'AOR', 'SDL', 'ERR']) op,
                    unnest([coalesce(coupled_operators.ROR, 0), coalesce(coupled_operators.COR, 0), coalesce(coupled_operators.AOR, 0),
                            coalesce(coupled_operators.SDL, 0), coalesce(coupled_operators.ERR, 0)]) n
                from faults10 where status = 'ok'
            ) group by op
        """))
    }
    _funnel = ", ".join(
        f"{r['n']} {r['status']}"
        for r in rows(db.sql("select status, count(*) n from faults10 group by status order by n desc"))
    )
    _tbl = rows(db.sql("""
        select repo, left(commit, 10) commit, left(subject, 50) subject, len(revealing) revealing,
            on_fix, coupled_on_fix, chance_on_fix, coupled, chance
        from faults10 where status = 'ok' order by repo, coupled_on_fix
    """))
    _md = "| repo | commit | subject | revealing tests | mutants on fix | coupled on fix | chance on fix | coupled | chance |\n|---|---|---|---:|---:|---:|---:|---:|---:|\n" + "".join(
        f"| {r['repo']} | `{r['commit']}` | {r['subject']} | {r['revealing']} | {r['on_fix']} | {r['coupled_on_fix']} | {r['chance_on_fix']:.0%} | {r['coupled']} | {r['chance']:.0%} |\n"
        for r in _tbl
    )
    mo.vstack(
        [
            mo.md("## 10. Are real bugs linked to mutants?"),
            _chart,
            mo.md(rf"""
            - **Protocol:** Pick fix/bug commits touching code and tests in one package. A revealing test passes on the fix and fails before it. A bug is coupled if a mutant on the fixed code is killed only by revealing tests (`adequacy.Matrix.Coupled`, Just et al. FSE 2014).
            - **Candidates:** {_funnel}. Fixes that change an API cannot run new tests on old code.
            - **Why fix lines matter:** On any line, {_fix['any line']['random']:.0%} of random tests look coupled. On fix lines, random tests almost never do. That gap is the real signal.
            - **Limits:** Small sample ({_meta['n_ok']} bugs); API-changing fixes are excluded; two-package commits count twice.
            - **ERR operator** (`err != nil`, `return err`): {_ops['ERR']['with']} of {_meta['n_coupled']} coupled bugs include ERR, {_ops['ERR']['only']} by ERR alone (COR: {_ops['COR']['with']}/{_ops['COR']['only']}; ROR: {_ops['ROR']['with']}/{_ops['ROR']['only']}). Cheap and clear, though other operators cover the same bugs here.
            """),
            mo.accordion({"Every fault": mo.md(_md)}),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, one, rows, title):
    _dir = mo.notebook_dir() / "labels"
    _ = db.sql(f"""
        create or replace temp view labels11 as
        select s.key, s.repo, s.operator, s.original, s.mutated, c.label claude, g.label gemini, a.label final, a.how
        from read_json_auto('{_dir}/sample.ndjson') s
        join read_json_auto('{_dir}/claude.ndjson') c using (key)
        join read_json_auto('{_dir}/gemini.ndjson') g using (key)
        join read_json_auto('{_dir}/adjudicated.ndjson') a using (key)
    """)
    _cats = ["useful", "equivalent", "unproductive"]
    _counts = rows(db.sql("""
        with lng as (
            select 'Claude' rater, claude label from labels11
            union all select 'Gemini 4 Neon', gemini from labels11
            union all select 'adjudicated', final from labels11
        ),
        c as (
            select rater, label, count(*) size,
                count(*) / sum(count(*)) over (partition by rater)::double share,
                case label when 'useful' then 0 when 'equivalent' then 1 else 2 end ord
            from lng group by rater, label
        ),
        pos as (
            select *, sum(share) over (partition by rater order by ord) x1 from c
        )
        select rater, label, size, share, x1 - share x0, x1, x1 - share / 2 mid,
            if(share >= 0.08, printf('%.0f%%', share * 100), '') pct
        from pos order by rater, ord
    """))
    _st = one(db.sql("""
        select count(*) n,
            avg((claude = gemini)::int) po,
            avg((claude = 'useful')::int) * avg((gemini = 'useful')::int)
            + avg((claude = 'equivalent')::int) * avg((gemini = 'equivalent')::int)
            + avg((claude = 'unproductive')::int) * avg((gemini = 'unproductive')::int) pe,
            count(*) filter (where final = 'useful') useful,
            count(*) filter (where final = 'equivalent') equivalent,
            count(*) filter (where final = 'unproductive') unproductive
        from labels11
    """))
    _n, _po, _pe = _st["n"], _st["po"], _st["pe"]
    _kappa = (_po - _pe) / (1 - _pe)
    _bars = (
        alt.Chart(data(_counts))
        .mark_bar(cornerRadiusEnd=0)
        .encode(
            x=alt.X("x0:Q", title="share of 50 surviving mutants", axis=alt.Axis(format="%"), scale=alt.Scale(domain=[0, 1])),
            x2="x1:Q",
            y=alt.Y("rater:N", sort=["adjudicated", "Gemini 4 Neon", "Claude"], title=None),
            color=alt.Color("label:N", scale=alt.Scale(domain=_cats, range=["#2563eb", "#cbd5e1", "#f59e0b"]), title=None),
            tooltip=["rater:N", "label:N", "size:Q", alt.Tooltip("share:Q", format=".0%")],
        )
    )
    _lbls = (
        alt.Chart(data(_counts))
        .mark_text(fontSize=11, fontWeight=600)
        .encode(
            x="mid:Q",
            y=alt.Y("rater:N", sort=["adjudicated", "Gemini 4 Neon", "Claude"]),
            text="pct:N",
            color=alt.condition("datum.label == 'useful'", alt.value("white"), alt.value("#111827")),
        )
    )
    _chart = (_bars + _lbls).properties(
        width=540,
        height=120,
        title=title(
            f"{_st['useful'] / _n:.0%} of survivors are real test gaps; {_st['equivalent'] / _n:.0%} are equivalent",
            f"50 survivors (5 from shlex, 9 per other repo). Two blind raters agreed on {_po:.0%} (κ = {_kappa:.2f}); diffs settled by running.",
        ),
    )
    _dis = rows(db.sql("select * from labels11 where claude <> gemini"))
    _md = "| mutant | change | Claude | Gemini | settled as | by |\n|---|---|---|---|---|---|\n" + "".join(
        f"| {r['key']} | `{r['original'][:30]}` → `{(r['mutated'] or '(deleted)')[:30]}` | {r['claude']} | {r['gemini']} | **{r['final']}** | {r['how'].removeprefix('run: ')} |\n"
        for r in _dis
    )
    mo.vstack(
        [
            mo.md("## 11. What are the surviving mutants?"),
            _chart,
            mo.md(rf"""
            - **Raters:** Claude and Gemini 4 Neon labeled 50 survivors blind (`labels/prompt.md`): *useful* (worth a test), *equivalent* (same behavior for all inputs), *unproductive* (behavior changes, not worth testing).
            - **Disagreements:** All {len(_dis)} were settled by fuzzing original vs mutant (150k–200k inputs each). Gemini was right in all {len(_dis)}.
            - **Cheap rules for the {_st['equivalent']} equivalents:** Non-negative vs 0 catches 2. `!= ""` → `> ""` catches 4 (72 across the corpus, 0 killed). Deleting `_ = a[15]` catches 1. The remaining 12 need deeper reasoning.
            - **Unproductive ({_st['unproductive']}/{_n}):** Rare in pure libraries. Service code with logging/metrics needs arid filtering (§13).
            """),
            mo.accordion({"Disagreements and how they were settled": mo.md(_md)}),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, one, rows, title):
    _ = db.sql("""
        create or replace temp table fx as
        select e.repo, e.pkg, e.file, e.line from_line,
            e.line + len(e.original) - len(replace(e.original, chr(10), '')) to_line, e.compiled,
            coalesce((select bool_or(r.status = 'killed') from ext_results r where r.repo = e.repo and r.mutant_id = e.id), false) killed,
            coalesce((select bool_or(r.status = 'timeout') from ext_results r where r.repo = e.repo and r.mutant_id = e.id), false) timeout
        from ext_mutants e
    """)
    _ = db.sql("""
        create or replace temp table fine as
        select m.repo, m.pkg, m.file, m.line, m.id,
            exists (select 1 from results r where r.repo = m.repo and r.mutant_id = m.id and r.status = 'killed') killed,
            coalesce((select bool_or(not coalesce(s.skipped, false)) from sel_results s where s.repo = m.repo and s.mutant_id = m.id), false) covered
        from mutants m semi join (select distinct repo from ext_mutants) using (repo)
        where m.compiled
    """)
    _fn = one(db.sql("""
        with f as (
            select x.*, coalesce((select bool_or(covered) from fine f where f.repo = x.repo and f.pkg = x.pkg and f.file = x.file and f.line between x.from_line and x.to_line), false) covered
            from fx x
        )
        select count(*) total,
            count(*) filter (where not killed and not timeout and compiled and covered) pseudo
        from f
    """))
    _k = rows(db.sql("""
        with j as (
            select f.*, x.from_line, x.killed fn_killed, x.timeout fn_timeout, x.compiled fn_compiled,
                (select bool_or(covered) from fine g where g.repo = x.repo and g.pkg = x.pkg and g.file = x.file and g.line between x.from_line and x.to_line) fn_covered
            from fine f left join fx x on x.repo = f.repo and x.pkg = f.pkg and x.file = f.file and f.line between x.from_line and x.to_line
        ),
        agg as (
            select case when from_line is null then 'outside any function'
                        when fn_killed then 'body removal fails a test'
                        when fn_timeout or not fn_compiled then 'timed out or did not build'
                        when fn_covered then 'pseudo-tested function'
                        else 'no test reaches the function' end kind,
                count(*) mutants, count(*) filter (where killed) killed, count(*) filter (where not killed) survived
            from j group by all
        )
        select kind, mutants, killed, survived,
            survived / sum(survived) over ()::double share,
            printf('%d (%.0f%%); %d of %d killed', survived, 100.0 * survived / sum(survived) over (), killed, mutants) label
        from agg
    """))
    _order = ["body removal fails a test", "pseudo-tested function", "no test reaches the function", "timed out or did not build", "outside any function"]
    _max_surv = max(r["survived"] for r in _k)
    _bars = (
        alt.Chart(data(_k))
        .mark_bar()
        .encode(
            x=alt.X("survived:Q", title="surviving fine-grained mutants", scale=alt.Scale(domain=[0, int(_max_surv * 1.45)])),
            y=alt.Y("kind:N", sort=_order, title=None),
            color=alt.condition("datum.kind == 'body removal fails a test'", alt.value("#2563eb"), alt.value("#cbd5e1")),
            tooltip=["kind:N", "mutants:Q", "killed:Q", "survived:Q", alt.Tooltip("share:Q", format=".0%")],
        )
    )
    _text = alt.Chart(data(_k)).mark_text(align="left", dx=6, fontSize=11, color="#374151").encode(
        x="survived:Q",
        y=alt.Y("kind:N", sort=_order),
        text="label:N",
    )
    _p = {r["kind"]: r for r in _k}
    _pt = _p["pseudo-tested function"]
    _tot_muts = sum(r["mutants"] for r in _k)
    _chart = (_bars + _text).properties(
        width=480,
        height=190,
        title=title(
            f"{_p['body removal fails a test']['share']:.0%} of survivors sit in functions where body removal fails a test",
            f"{_fn['total']} functions, 1 body-removal mutant each. Pseudo-tested: tests run the function but pass without its body.",
        ),
    )
    mo.vstack(
        [
            mo.md("## 12. Does extreme mutation find the same gaps?"),
            _chart,
            mo.md(rf"""
            - **Pseudo-tested:** {_fn['pseudo']} of {_fn['total']} functions. Ran in 83 s at `-j 8` ({_fn['total']} mutants vs {_tot_muts:,}).
            - **Not a prefilter:** {_pt['killed']} of {_pt['mutants']} fine mutants in pseudo-tested functions are still killed (body removal returns zero values tests accept; finer mutants return wrong values or panic). Skipping them saves only {_pt['mutants'] / _tot_muts:.0%}.
            - **Most gaps are elsewhere:** Most survivors sit in functions where body removal already fails (matches Maton et al. 2024 for Java).
            - **Decision:** Dropped. Fine-grained runs already catch pseudo-tested functions.
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, one, rows, title):
    _dir = mo.notebook_dir() / "labels"
    _ = db.sql(f"""
        create or replace temp view arid13 as
        select s.key, s.repo, if(s.arid <> '', 'tagged arid', 'not tagged') grp,
            c.label claude, g.label gemini, a.label final, a.how
        from read_json_auto('{_dir}/arid-sample.ndjson') s
        join read_json_auto('{_dir}/arid-claude.ndjson') c using (key)
        join read_json_auto('{_dir}/arid-gemini.ndjson') g using (key)
        join read_json_auto('{_dir}/arid-adjudicated.ndjson') a using (key)
    """)
    _cats = ["useful", "equivalent", "unproductive"]
    _counts = rows(db.sql("""
        with c as (
            select grp "group", final, count(*) size,
                count(*) / sum(count(*)) over (partition by grp)::double share,
                case final when 'useful' then 0 when 'equivalent' then 1 else 2 end ord
            from arid13 group by grp, final
        ),
        pos as (
            select *, sum(share) over (partition by "group" order by ord) x1 from c
        )
        select "group", final, size, share, x1 - share x0, x1, x1 - share / 2 mid,
            if(share >= 0.08, printf('%.0f%%', share * 100), '') pct
        from pos order by "group", ord
    """))
    _st = one(db.sql("""
        select avg((claude = gemini)::int) po,
            avg((claude = 'useful')::int) * avg((gemini = 'useful')::int)
            + avg((claude = 'equivalent')::int) * avg((gemini = 'equivalent')::int)
            + avg((claude = 'unproductive')::int) * avg((gemini = 'unproductive')::int) pe,
            count(*) filter (where grp = 'tagged arid') n_t,
            count(*) filter (where grp = 'tagged arid' and final = 'unproductive') t_unprod,
            count(*) filter (where grp = 'not tagged') n_u,
            avg((final = 'useful')::int) filter (where grp = 'not tagged') u_useful
        from arid13
    """))
    _bars = (
        alt.Chart(data(_counts))
        .mark_bar(cornerRadiusEnd=0)
        .encode(
            x=alt.X("x0:Q", title="share of sampled surviving mutants", axis=alt.Axis(format="%"), scale=alt.Scale(domain=[0, 1])),
            x2="x1:Q",
            y=alt.Y("group:N", sort=["tagged arid", "not tagged"], title=None),
            color=alt.Color("final:N", scale=alt.Scale(domain=_cats, range=["#2563eb", "#cbd5e1", "#f59e0b"]), title=None),
            tooltip=["group:N", "final:N", "size:Q", alt.Tooltip("share:Q", format=".0%")],
        )
    )
    _lbls = (
        alt.Chart(data(_counts))
        .mark_text(fontSize=11, fontWeight=600)
        .encode(
            x="mid:Q",
            y=alt.Y("group:N", sort=["tagged arid", "not tagged"]),
            text="pct:N",
            color=alt.condition("datum.final == 'useful'", alt.value("white"), alt.value("#111827")),
        )
    )
    _chart = (_bars + _lbls).properties(
        width=520,
        height=95,
        title=title(
            f"All {_st['t_unprod']}/{_st['n_t']} arid-tagged survivors are noise; {_st['u_useful']:.0%} of untagged are useful",
            f"go-retryablehttp and robfig/cron. Two blind raters agreed on {_st['po']:.0%} (κ = {(_st['po'] - _st['pe']) / (1 - _st['pe']):.2f}).",
        ),
    )
    _v = rows(db.sql("""
        with agg as (
            select m.repo, m.id, bool_or(r.status = 'killed') k, count(r.status) n
            from ver_mutants m left join ver_results r on r.repo = m.repo and r.mutant_id = m.id group by all
        ),
        flaky as (select repo, count(*) flaky from ver_results where status = 'flaky' group by repo)
        select m.repo, count(*) mutants, count(*) filter (where m.arid <> '') arid,
            count(*) filter (where m.arid <> '' and a.k) arid_killed,
            count(*) filter (where m.compiled and not coalesce(a.k, false) and a.n > 0) survived,
            count(*) filter (where m.arid <> '' and m.compiled and not coalesce(a.k, false) and a.n > 0) arid_survived,
            coalesce(any_value(f.flaky), 0) flaky
        from ver_mutants m join agg a using (repo, id) left join flaky f using (repo)
        group by m.repo order by m.repo
    """))
    _rows_md = "".join(f"| {r['repo']} | {r['mutants']} | {r['arid']} | {r['arid_killed']} | {r['survived']} | {r['arid_survived']} | {r['flaky']} |\n" for r in _v)
    _md = "| repo | mutants | arid | arid, killed | survived | arid, survived | runs ruled flaky |\n|---|---:|---:|---:|---:|---:|---:|\n" + _rows_md
    _miss = [r["key"] for r in rows(db.sql("select key from arid13 where grp = 'not tagged' and final = 'unproductive'"))]
    mo.vstack(
        [
            mo.md("## 13. Do arid rules hide only noise?"),
            _chart,
            mo.md(_md),
            mo.md(rf"""
            - **Repos:** 3 service libraries with loggers: `go-retryablehttp`, `robfig/cron`, `hashicorp/yamux`. Slow suites (25–40 s), so we used schemata + selection + fail-fast.
            - **Arid rules (`Mutant.Arid`):** Logging calls (never Fatal/Panic), metrics, tracing, `if`/`switch` blocks doing only those, slice/map capacity hints, and `//alel:ignore`.
            - **Precision / recall:** 100% precision (both blind raters called every tagged survivor noise). {len(_miss)}/{_st['n_u']} untagged survivors were noise too ({", ".join(_miss)}).
            - **Tested logs:** Some tests assert on log lines and kill those arid mutants. Skipping them loses nothing, since killed mutants are never reported.
            - **Flake check:** Under `-j 8`, timing tests failed randomly and hid real gaps. Now a kill must fail twice on the mutant and pass on the original (`Runner.Confirm`). Last column counts rejected flaky runs.
            - **Decision:** Skip arid mutants by default (`-arid` includes them).
            """),
        ]
    )
    return


@app.cell
def _(alt, db, dumbbell, mo, rows, title):
    _docs = mo.notebook_dir()
    _wild = "coalesce((to_json(coupled_on_fix_operators)->>'LIT')::int, 0) + coalesce((to_json(coupled_on_fix_operators)->>'CPY')::int, 0) + coalesce((to_json(coupled_on_fix_operators)->>'PNC')::int, 0)"
    _f = rows(db.sql(f"""
        with f as (
            select 'corpus (operators derived here)' grp, *, {_wild} wild from read_json_auto('{_docs}/data-faults-wild/*.ndjson', union_by_name=true) where status = 'ok'
            union all by name
            select 'held out (five other repositories)' grp, *, {_wild} wild from read_json_auto('{_docs}/data-faults-heldout/*.ndjson', union_by_name=true) where status = 'ok'
        ),
        agg as (
            select grp, count(*) faults,
                count(*) filter (where coupled_on_fix - wild > 0) old_ops,
                count(*) filter (where coupled_on_fix > 0) with_wild,
                avg(chance_on_fix) filter (where chance_on_fix >= 0) chance
            from f group by grp
        )
        select *, old_ops / faults::double old_share, with_wild / faults::double new_share,
            if(old_ops <> with_wild, printf('%.0f%% → %.0f%%', 100.0 * old_ops / faults, 100.0 * with_wild / faults), printf('%.0f%% (no gain)', 100.0 * old_ops / faults)) label
        from agg
    """))
    _gained = rows(db.sql(f"""
        select repo, left(subject, 60) subject, to_json(coupled_on_fix_operators) ops
        from read_json_auto('{_docs}/data-faults-wild/*.ndjson', union_by_name=true)
        where status = 'ok' and coupled_on_fix > 0 and coupled_on_fix = {_wild}
    """))
    _h = next(r for r in _f if r["grp"] == "held out (five other repositories)")
    _chart = dumbbell(
        _f,
        y="grp",
        x0="old_share",
        x1="new_share",
        names=("old operators", "with LIT, CPY, PNC"),
        colors=("#94a3b8", "#2563eb"),
        x_title="real bugs coupled to a mutant on fix lines",
        x_fmt="%",
        x_scale=alt.Scale(domain=[0, 1], nice=False),
        sort=["corpus (operators derived here)", "held out (five other repositories)"],
        label="label",
        tooltip=["grp:N", "_series:N", "faults:Q", alt.Tooltip("_val:Q", format=".1%")],
    ).properties(
        width=520,
        height=115,
        title=title(
            f"Fix-derived operators add 0 held-out bugs ({_h['old_ops']}/{_h['faults']} either way)",
            "LIT (string/regexp literals), CPY (defensive copies), PNC (panic instead of returning error).",
        ),
    )
    _md = "| repo | fix | operator that couples it |\n|---|---|---|\n" + "".join(
        f"| {r['repo']} | {r['subject']} | `{r['ops']}` |\n" for r in _gained
    )
    mo.vstack(
        [
            mo.md("## 14. Do operators inverted from real fixes help?"),
            _chart,
            mo.md(rf"""
            - **Idea:** Turn uncoupled §10 fixes into operators (Beller et al., ICSE SEIP 2021): LIT (string/regexp), CPY (copies), PNC (panic vs error).
            - **Training set:** Coupled {len(_gained)} more bugs they were designed from. Proves nothing.
            - **Held-out set** (`blang/semver`, `cast`, `mapstructure`, `mux`, `strcase`): Coupled 0 new bugs. (`govalidator` timed out at 71 min.)
            - **Cost:** +770 mutants (+15%) on the 6 libraries.
            - **Decision:** Dropped (kept at tag `experiment/wild-caught`).
            """),
            mo.accordion({"Faults coupled only by the new operators": mo.md(_md)}),
        ]
    )
    return


@app.cell
def _(alt, db, dumbbell, mo, one, rows, title):
    _dir = mo.notebook_dir() / "data-fast-failfast"
    _ = db.sql(f"""
        create or replace temp view ff15 as
        select cmd, repo, mode, median(wall_s) med
        from read_json_auto('{_dir}/timings.ndjson') group by all
    """)
    _w = rows(db.sql("""
        select repo,
            any_value(med) filter (where mode = 'before') before,
            any_value(med) filter (where mode = 'after') after,
            printf('%.1fs → %.1fs (%.1f×)', any_value(med) filter (where mode = 'before'), any_value(med) filter (where mode = 'after'),
                any_value(med) filter (where mode = 'before') / any_value(med) filter (where mode = 'after')) label
        from ff15 where cmd = 'killmatrix_all' group by repo order by before desc
    """))
    _tot = one(db.sql("select sum(med) filter (where mode = 'before') before, sum(med) filter (where mode = 'after') after from ff15 where cmd = 'killmatrix_all'"))
    _def = one(db.sql("select sum(med) filter (where mode = 'before') before, sum(med) filter (where mode = 'after') after from ff15 where cmd = 'mutant_default'"))
    _sem = next(r for r in _w if r["repo"] == "semver")
    _chart = dumbbell(
        _w,
        y="repo",
        x0="before",
        x1="after",
        names=("before", "after"),
        colors=("#94a3b8", "#2563eb"),
        x_title="median wall seconds over 3 interleaved runs (-j 8)",
        x_scale=alt.Scale(domain=[0, max(r["before"] for r in _w) * 1.3]),
        sort=[r["repo"] for r in _w],
        label="label",
        tooltip=["repo:N", "_series:N", alt.Tooltip("_val:Q", format=".2f")],
    ).properties(
        width=540,
        height=210,
        title=title(
            f"Batching + p/t ordering cuts FailFast {_tot['before']:.0f} → {_tot['after']:.0f} s ({_tot['before'] / _tot['after']:.2f}×); semver {_sem['before']:.1f} → {_sem['after']:.1f} s ({_sem['before'] / _sem['after']:.1f}×)",
            "All mutants (-schemata -select -failfast -j 8), 3 rounds. go-version and glob are bound by timeouts.",
        ),
    )
    _v = db.sql(f"""
        with ff as (
            select split_part(parse_path(filename)[-2], '/', 1) repo, id, compiled
            from read_json_auto('{_dir}/*/mutants.ndjson.gz', filename=true)
        ),
        ff_res as (
            select split_part(parse_path(filename)[-2], '/', 1) repo, mutant_id id,
                bool_or(status = 'killed') k, bool_or(status = 'timeout') tmo, bool_or(not coalesce((to_json(r)->>'skipped')::boolean, false)) ran
            from read_json_auto('{_dir}/*/results.ndjson.gz', filename=true) r group by all
        ),
        sel_res as (
            select repo, mutant_id id,
                bool_or(status = 'killed') k, bool_or(status = 'timeout') tmo, bool_or(not coalesce(skipped, false)) ran
            from sel_results group by all
        ),
        paired as (
            select m.repo, m.id,
                case when not m.compiled then 'build error' when f.k then 'killed' when f.tmo then 'timeout' when f.ran then 'survived' else 'not covered' end ff_v,
                case when not m.compiled then 'build error' when s.k then 'killed' when s.tmo then 'timeout' when s.ran then 'survived' else 'not covered' end sel_v
            from ff m left join ff_res f using (repo, id) left join sel_res s using (repo, id)
        )
        select count(*) total,
            count(*) filter (where ff_v <> sel_v) differ,
            count(*) filter (where ff_v = 'timeout' and sel_v in ('killed', 'survived')) false_tmo
        from paired
    """).fetchall()[0]
    mo.vstack(
        [
            mo.md("## 15. Does batching fast tests speed up FailFast?"),
            _chart,
            mo.md(rf"""
            - **Change:** Fast tests (`baseline < 50 ms`) run in batches of up to 32 with `-test.failfast`, saving process startup. Tests are ordered site-reached first, then by `kill_rate / baseline_ms`. Slow tests (`≥ 50 ms`) still run alone.
            - **Speed (`-j 8`, 3 rounds):** All mutants `{_tot['before']:.1f} → {_tot['after']:.1f} s` (`{_tot['before'] / _tot['after']:.2f}×`); default mode `{_def['before']:.1f} → {_def['after']:.1f} s` (`{_def['before'] / _def['after']:.2f}×`). Without timeouts (`semver`), `{_sem['before']:.1f} → {_sem['after']:.1f} s` (`{_sem['before'] / _sem['after']:.1f}×`).
            - **Why `go-version` and `glob` barely moved:** One infinite loop in `go-version` timed out 32 times (`32.6 s` of `33.6 s`). `glob` had 79 timed-out mutants (`165.7 CPU-s`).
            - **Fidelity vs `data-select/`:** {_v[0] - _v[1]:,}/{_v[0]:,} match; **{_v[2]} false timeouts**. All {_v[1]} diffs are in `uuid` (2 clock-dependent, 2 shared package state).
            """),
        ]
    )
    return


@app.cell
def _(alt, db, dumbbell, mo, one, rows, title):
    _dir = mo.notebook_dir() / "data-speed"
    _ = db.sql(f"""
        create or replace temp view sp16 as
        select cmd, repo, mode, median(wall_s) med
        from read_json_auto('{_dir}/timings.ndjson') group by all
    """)
    _w = rows(db.sql("""
        select repo,
            any_value(med) filter (where mode = 'before') before,
            any_value(med) filter (where mode = 'after') after,
            printf('%.1fs → %.1fs (%.1f×)', any_value(med) filter (where mode = 'before'), any_value(med) filter (where mode = 'after'),
                any_value(med) filter (where mode = 'before') / any_value(med) filter (where mode = 'after')) label
        from sp16 where cmd = 'killmatrix_all' group by repo order by before desc
    """))
    _tot = one(db.sql("select sum(med) filter (where mode = 'before') before, sum(med) filter (where mode = 'after') after from sp16 where cmd = 'killmatrix_all'"))
    _def = one(db.sql("select sum(med) filter (where mode = 'before') before, sum(med) filter (where mode = 'after') after from sp16 where cmd = 'mutant_default'"))
    _gv = next(r for r in _w if r["repo"] == "go-version")
    _chart = dumbbell(
        _w,
        y="repo",
        x0="before",
        x1="after",
        names=("before", "after"),
        colors=("#94a3b8", "#2563eb"),
        x_title="median wall seconds over 3 interleaved runs (-j 8)",
        x_scale=alt.Scale(domain=[0, max(r["before"] for r in _w) * 1.3]),
        sort=[r["repo"] for r in _w],
        label="label",
        tooltip=["repo:N", "_series:N", alt.Tooltip("_val:Q", format=".2f")],
    ).properties(
        width=540,
        height=210,
        title=title(
            f"Parallel baseline + stop-on-timeout cuts wall time {_tot['before']:.0f} → {_tot['after']:.0f} s ({_tot['before'] / _tot['after']:.2f}×); go-version {_gv['before']:.1f} → {_gv['after']:.1f} s ({_gv['before'] / _gv['after']:.0f}×)",
            "All mutants (-j 8, 3 rounds). 18/4,889 shift killed→timeout; 0 false timeouts; 0 flaky baseline tests.",
        ),
    )
    _v = db.sql(f"""
        with sp as (
            select split_part(parse_path(filename)[-2], '/', 1) repo, id, compiled
            from read_json_auto('{_dir}/*/mutants.ndjson.gz', filename=true)
        ),
        sp_res as (
            select split_part(parse_path(filename)[-2], '/', 1) repo, mutant_id id,
                bool_or(status = 'killed') k, bool_or(status = 'timeout') tmo, bool_or(not coalesce((to_json(r)->>'skipped')::boolean, false)) ran
            from read_json_auto('{_dir}/*/results.ndjson.gz', filename=true) r group by all
        ),
        ff_res as (
            select split_part(parse_path(filename)[-2], '/', 1) repo, mutant_id id,
                bool_or(status = 'killed') k, bool_or(status = 'timeout') tmo, bool_or(not coalesce((to_json(r)->>'skipped')::boolean, false)) ran
            from read_json_auto('{mo.notebook_dir()}/data-fast-failfast/*/results.ndjson.gz', filename=true) r group by all
        ),
        paired as (
            select m.repo, m.id,
                case when not m.compiled then 'build error' when s.k then 'killed' when s.tmo then 'timeout' when s.ran then 'survived' else 'not covered' end sp_v,
                case when not m.compiled then 'build error' when f.k then 'killed' when f.tmo then 'timeout' when f.ran then 'survived' else 'not covered' end ff_v
            from sp m left join sp_res s using (repo, id) left join ff_res f using (repo, id)
        )
        select count(*) total,
            count(*) filter (where ff_v = 'killed' and sp_v = 'timeout') k2t,
            count(*) filter (where ff_v = 'survived' and sp_v = 'timeout') false_tmo,
            count(*) filter (where sp_v <> ff_v and not (ff_v = 'killed' and sp_v = 'timeout')) other
        from paired
    """).fetchall()[0]
    _non_ok = db.sql(f"select count(*) from read_json_auto('{_dir}/*/tests.ndjson.gz') where state <> 'ok'").fetchall()[0][0]
    mo.vstack(
        [
            mo.md("## 16. Do parallel baseline and stop-on-timeout help?"),
            _chart,
            mo.md(rf"""
            - **Changes:** (1) Parallel baseline across workers, rechecking any non-OK test alone. (2) `FailFast` stops on the first confirmed timeout (a timed-out mutant cannot survive). (3) Non-schema mutants start first so builds overlap with fast runs.
            - **Speed (`-j 8`, 3 rounds):** All mutants `{_tot['before']:.1f} → {_tot['after']:.1f} s` (`{_tot['before'] / _tot['after']:.2f}×`, `2.5×` faster than pre-§15). Default mode `{_def['before']:.1f} → {_def['after']:.1f} s` (`{_def['before'] / _def['after']:.2f}×`, `2.8×` faster than pre-§15). `go-version`: `{_gv['before']:.1f} → {_gv['after']:.1f} s`.
            - **Fidelity vs §15:** {_v[1]}/{_v[0]:,} mutants stop at `timeout` instead of a later `killed` (both pass `-strict`); **{_v[2]} false timeouts**; {_v[3]} other diff (`uuid`); **{_non_ok} flaky baseline tests**.
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, one, rows, title):
    _docs = mo.notebook_dir()
    # One event per (top-level test, mutant) that failed against the mutant:
    # killed if the failure was confirmed, flaky if Confirm threw it out.
    # Mutant ids stand in for run order, which -j 8 only roughly follows.
    _ = db.sql(f"""
        create or replace temp table sim17 as
        with r as (
            select split_part(filename, '/', -2) repo, * from read_json_auto('{_docs}/data-verdicts/*/results.ndjson.gz', filename=true)
            where status in ('killed', 'flaky')
        ), t as (
            select split_part(filename, '/', -2) repo, id, split_part(name, '/', 1) top from read_json_auto('{_docs}/data-verdicts/*/tests.ndjson.gz', filename=true)
        ), e as (
            select r.repo, t.top, r.mutant_id, if(bool_or(status = 'flaky'), 'flaky', 'killed') status
            from r join t on r.repo = t.repo and r.test_id = t.id group by all
        ), s as (
            select *, row_number() over w i, sum((status = 'flaky')::int) over w grp
            from e window w as (partition by repo, top order by mutant_id)
        ), s2 as (
            select *, row_number() over (partition by repo, top, grp order by i) - (grp > 0 and status = 'flaky')::int streak from s
        ), only_flaky as (
            select repo, mutant_id from e group by all having not bool_or(status = 'killed')
        ), n(n) as (values (1), (2), (3), (5), (10), (20)),
        tp as (select n, repo, top, min(i) filter (where status = 'killed' and streak >= n) trust from s2, n group by all),
        x as (select n, s2.*, trust is not null and i > trust trusted from s2 join tp using (repo, top))
        select n, count(*) filter (where not trusted) / count(*) confirmed,
            count(distinct (repo, mutant_id)) filter (where trusted and status = 'flaky' and (repo, mutant_id) in (select (repo, mutant_id) from only_flaky)) wrong,
            (select count(*) from only_flaky) flaky_mutants
        from x group by n order by n
    """)
    _long = rows(db.sql("""
        with l as (
            select n, 'kills still confirmed (cost)' what, confirmed share from sim17
            union all
            select n, 'flaky-only mutants called killed (gaps hidden)', wrong / flaky_mutants from sim17
        )
        select *, printf('%.0f%% %s', share * 100, what) tag, n = max(n) over () last from l
    """))
    _scale17 = alt.Scale(domain=["kills still confirmed (cost)", "flaky-only mutants called killed (gaps hidden)"], range=["#2563eb", "#dc2626"])
    _lines = (
        alt.Chart(data(_long))
        .mark_line(strokeWidth=2.5, point=alt.OverlayMarkDef(size=55))
        .encode(
            x=alt.X("n:O", title="trust a test after N clean confirmations in a row", axis=alt.Axis(labelAngle=0)),
            y=alt.Y("share:Q", title=None, axis=alt.Axis(format="%"), scale=alt.Scale(domain=[0, 1])),
            color=alt.Color("what:N", legend=None, scale=_scale17),
            tooltip=["n:O", "what:N", alt.Tooltip("share:Q", format=".1%")],
        )
    )
    _end_lbl = alt.Chart(data([r for r in _long if r["last"]])).mark_text(align="left", dx=8, fontSize=11, fontWeight=600).encode(
        x="n:O", y="share:Q", text="tag:N", color=alt.Color("what:N", legend=None, scale=_scale17)
    )
    _n10 = alt.Chart(data([{"n": 10}])).mark_rule(strokeDash=[3, 3], color="#94a3b8").encode(x="n:O")
    _chart = (_n10 + _lines + _end_lbl).properties(
        width=400,
        height=220,
        title=title(
            "Skipping confirmation for reliable tests hides gaps before it saves time",
            "Simulated on 3 services' confirmed verdicts (§13). Dashed line: N = 10.",
        ),
    )
    _10 = one(db.sql("from sim17 where n = 10"))
    mo.vstack(
        [
            mo.md("## 17. Can we stop confirming reliable tests?"),
            _chart,
            mo.md(rf"""
            - **Idea:** Confirming a kill adds 2 runs (mutant again, then original). Stop confirming a test after N clean kills in a row.
            - **Result:** Flakiness comes from CPU load, not specific tests. `yamux` timing tests confirm cleanly many times, then flake under load. At N = 10, {_10['confirmed']:.0%} of kills still get confirmed, yet {_10['wrong']}/{_10['flaky_mutants']} flaky-only mutants turn into fake kills.
            - **Decision:** Dropped. Every kill is confirmed.
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, rows, title):
    _docs = mo.notebook_dir()
    # One row per build and run of cmd/bench: M, and the errors behind F.
    _ = db.sql(f"""
        create or replace temp table pad18 as
        with r as (select split_part(split_part(filename, '/', -1), '.', 1) run, * from read_json_auto('{_docs}/data-bench/pad-*.ndjson', filename=true, union_by_name=true))
        select run, bin,
            case bin when 'main' then 1000 when 'pad500' then 500 when 'pad250' then 250 when 'pad100' then 100 when 'pr21' then 100 else 1 end pad_ms,
            max(m) m, max(t) t, sum(hidden)::int hidden, sum(timeout)::int timeout
        from r group by all having max(m) is not null order by run, pad_ms
    """)
    _lib = rows(db.sql("from pad18 where run not in ('pad-services', 'pad-final')"))
    _by_bin = lambda run: {r["bin"]: r for r in rows(db.sql("from pad18 where run = $run", params={"run": run}))}
    _fin = _by_bin("pad-final")
    _svc = _by_bin("pad-services")
    _q = _by_bin("pad-quiet-2")
    _base = _by_bin("pad-quiet-1")["main"]
    _lines = (
        alt.Chart(data(_lib))
        .mark_line(strokeWidth=2.2, point=alt.OverlayMarkDef(size=55))
        .encode(
            x=alt.X("pad_ms:Q", title="timeout pad over 3× a test's baseline (ms, log)", scale=alt.Scale(type="log", domain=[1, 1000])),
            y=alt.Y("m:Q", title="M", scale=alt.Scale(domain=[1.5, 1.8])),
            color=alt.Color("run:N", title=None, scale=alt.Scale(range=["#2563eb", "#0d9488", "#ea580c"])),
            tooltip=["run:N", "bin:N", alt.Tooltip("m:Q", format=".3f"), alt.Tooltip("t:Q", format=".1f", title="T (s)"), "hidden:Q", "timeout:Q"],
        )
    )
    _pick = alt.Chart(data([{"x": 100, "t": "chosen: 100 ms"}]))
    _pick_rule = _pick.mark_rule(strokeDash=[4, 4], color="#2563eb").encode(x="x:Q")
    _pick_lbl = _pick.mark_text(align="left", dx=5, y=10, fontSize=10, fontWeight=600, color="#2563eb").encode(x="x:Q", text="t:N")
    _chart = (_pick_rule + _pick_lbl + _lines).properties(
        width=520,
        height=230,
        title=title(
            "100 ms timeout pad scores best: half the time, 0 hidden gaps",
            "6 libraries, -j 8, worst of 3 reps. pad-stress ran beside 4 busy loops. 1 ms causes false timeouts.",
        ),
    )
    mo.vstack(
        [
            mo.md("## 18. What timeout pad works best?"),
            _chart,
            mo.md(rf"""
            - **Metric:** `M = D · F · ((876 + 2) / (T + 2))^0.18` from `cmd/bench` (combines detection, fidelity, and speed).
            - **Why pad matters:** Timeout = 3× baseline + pad (was 1 s). Fast tests pay the pad twice on every hang because `Confirm` reruns timeouts.
            - **Result:** Cutting pad from 1 s to 100 ms drops T `{_base['t']:.1f} → {_q['pad100']['t']:.1f} s` and lifts M `{_base['m']:.3f} → {_q['pad100']['m']:.3f}` with 0 extra errors (even under load). At 1 ms, {_q['pad1']['hidden']} gaps hide behind false timeouts.
            - **Held out (`cron`, `retryablehttp`):** 100 ms hides 0 gaps ({_svc['pad100']['hidden']} hidden, {_svc['pad100']['timeout']} kills→timeouts vs {_svc['main']['timeout']} at 1 s).
            - **Guards:** Batch timeout now sums test baselines (not max), and timeout confirmation gets 3× the limit. Final build: M `{_fin['pr21']['m']:.3f}` vs `{_fin['main']['m']:.3f}` (T `{_fin['pr21']['t']:.1f}` vs `{_fin['main']['t']:.1f} s`), 0 extra errors.
            - **Decision:** `alel` uses 100 ms pad; `killmatrix` keeps 1 s for reference runs.
            """),
        ]
    )
    return


@app.cell
def _(alt, db, dumbbell, mo, rows, title):
    _src = f"read_json_auto('{mo.notebook_dir()}/data-bench/infect.ndjson', union_by_name=true)"
    _w = rows(db.sql(f"""
        with p as (
            pivot (select bin, repo, wall_s from {_src} where wall_s is not null)
            on bin in ('main', 'infect') using median(wall_s) group by repo
        )
        select *, printf('%.1fs → %.1fs', main, infect) label from p order by main desc
    """))
    _m = {r["bin"]: r for r in rows(db.sql(f"select bin, m, t, f from {_src} where m is not null"))}
    _chart = dumbbell(
        _w,
        y="repo",
        x0="main",
        x1="infect",
        names=("main", "infect"),
        colors=("#94a3b8", "#2563eb"),
        x_title="median wall time over 5 reps (s)",
        x_scale=alt.Scale(domain=[0, max(r["main"] for r in _w) * 1.25]),
        sort=[r["repo"] for r in _w],
        label="label",
        tooltip=["repo:N", "_series:N", alt.Tooltip("_val:Q", format=".2f")],
    ).properties(
        width=520,
        height=200,
        title=title(
            f"Skipping non-infecting tests: M {_m['main']['m']:.3f} → {_m['infect']['m']:.3f}",
            "6 libraries, -j 8, 5 reps. Main win is uuid, where survivors skip a 1 s test.",
        ),
    )
    mo.vstack(
        [
            mo.md("## 19. Can we skip tests that never infect a mutant?"),
            _chart,
            mo.md(rf"""
            - **How it works:** A mutant affects a test only if it computes a different value (weak mutation; Howden 1982, Just et al. ISSTA 2014). Baseline helpers already see both operands and log which mutants differ. Tests that never infect a mutant are skipped. Statements, op-assigns, div-by-zero, short-circuited sides, and skipped calls/receives (`if s.Scan()` → `true`) always count as infected.
            - **Result:** T `{_m['main']['t']:.1f} → {_m['infect']['t']:.1f} s`, F unchanged (`{_m['infect']['f']:.4f}`). Gain is modest (+1.1–1.5% M) because most survivors do infect state, they just fail to fail an assertion.
            - **Risk:** A wrong skip (e.g. clock-dependent) can only cause a false gap, never hide a real one.
            - **Decision:** Enabled by default (`Infect`).
            """),
        ]
    )
    return


@app.cell
def _(alt, db, dumbbell, mo, rows, title):
    _src = f"read_json_auto('{mo.notebook_dir()}/data-bench/v2-clone.ndjson', union_by_name=true)"
    _w = rows(db.sql(f"""
        with p as (
            pivot (select bin, repo, wall_s from {_src} where wall_s is not null)
            on bin in ('main', 'clone') using median(wall_s) group by repo
        )
        select *, printf('%.1fs → %.1fs', main, clone) label from p order by main desc
    """))
    _m = {r["bin"]: r for r in rows(db.sql(f"select bin, m, t, f from {_src} where m is not null"))}
    _chart = dumbbell(
        _w,
        y="repo",
        x0="main",
        x1="clone",
        names=("main", "clone"),
        colors=("#94a3b8", "#2563eb"),
        x_title="median wall time over 3 reps (s)",
        x_scale=alt.Scale(domain=[0, max(r["main"] for r in _w) * 1.25]),
        sort=[r["repo"] for r in _w],
        label="label",
        tooltip=["repo:N", "_series:N", alt.Tooltip("_val:Q", format=".2f")],
    ).properties(
        width=520,
        height=270,
        title=title(
            f"Running unmutated functions as written: M v2 {_m['main']['m']:.3f} → {_m['clone']['m']:.3f}",
            "10 libraries (M v2), -j 8, 3 reps. Hot loops in sjson and decimal benefit most.",
        ),
    )
    mo.vstack(
        [
            mo.md("## 20. Should unmutated functions run without helpers?"),
            _chart,
            mo.md(rf"""
            - **Problem:** Even with no mutant active, the schema binary ran `sjson`'s fuzz test 4.5× slower. Helper calls block inlining and bounds-check elimination.
            - **Fix:** `Embed` clones each mutated function: `if _mutOff(lo, hi) {{ <original> }} else {{ <with helpers> }}`. Only the active mutant's function (or baseline) enters the helper path. Functions with labels or top-level `:=` reusing params/receivers/results are not cloned.
            - **Result:** T `{_m['main']['t']:.1f} → {_m['clone']['t']:.1f} s`, F unchanged (`{_m['clone']['f']:.4f}`). `sjson`: 45 → 27 s, same verdicts.
            - **Decision:** Enabled in `Embed`.
            """),
        ]
    )
    return


@app.cell
def _(alt, data, db, mo, rows, title):
    _docs = mo.notebook_dir()
    _order = ["R2b", "hash", "uninfected first", "fewest infected (>0)", "tiered", "most infected"]
    _ = db.sql(f"""
        create or replace temp table sel21 as
        select s.split, s.rule, s.j, s.dj, s.dj_se, s.r5, s.reached_line_hit, d.d, d.corpus_survivors,
            s.dj - 2 * s.dj_se lo, s.dj + 2 * s.dj_se hi
        from read_json_auto('{_docs}/data-selection/selection.ndjson') s
        left join read_json_auto('{_docs}/data-selection/selection-d.ndjson') d using (rule)
    """)
    _sp = rows(db.sql("from sel21 where split <> 'all'"))
    _xhi = max(0.15, max(r["hi"] for r in _sp) + 0.02)
    _base = alt.Chart(data(_sp)).encode(
        y=alt.Y("rule:N", title=None, sort=_order),
        yOffset=alt.YOffset("split:N"),
        color=alt.Color("split:N", title=None, scale=alt.Scale(range=["#2563eb", "#ea580c"])),
    )
    _shade = alt.Chart(data([{"x0": 0, "x1": _xhi}])).mark_rect(color="#eff6ff", opacity=0.7).encode(x="x0:Q", x2="x1:Q")
    _zero = alt.Chart(data([{"x": 0}])).mark_rule(color="#64748b", strokeDash=[3, 3]).encode(x="x:Q")
    _cue = alt.Chart(data([{"x": 0.005, "t": "beats hash →"}])).mark_text(align="left", y=-8, fontSize=10, color="#2563eb").encode(x="x:Q", text="t:N")
    _chart = (
        (_shade + _zero + _cue + _base.mark_rule(strokeWidth=2).encode(x=alt.X("lo:Q", title="ΔJ against hash, ± 2 SE (paired over faults)"), x2="hi:Q") + _base.mark_point(filled=True, size=65).encode(x="dj:Q", tooltip=["split:N", "rule:N", alt.Tooltip("dj:Q", format="+.3f"), alt.Tooltip("dj_se:Q", format=".3f")]))
        .properties(width=520, height=240, title=title(
            "Only R2b gains J on both tuning and held-out bugs",
            "79 real bugs (44 tuning, 35 held-out), one mutant per line, tested with pre-fix suites.",
        ))
    )
    _a = {r["rule"]: r for r in rows(db.sql("from sel21 where split = 'all'"))}
    _t = rows(db.sql("""
        select rule, round(d, 3) "D (corpus)", corpus_survivors "survivors (corpus)", round(j, 3) "J", round(r5, 3) "R5", round(reached_line_hit, 3) "reached-line hit"
        from sel21 where split = 'all' order by list_position($order, rule)
    """, params={"order": _order}))
    mo.vstack(
        [
            mo.md("## 21. Which mutant should each line keep?"),
            _chart,
            mo.ui.table(_t, selection=None),
            mo.md(rf"""
            - **Question:** Each line keeps one mutant. Should we pick using baseline reach and infection counts instead of a fixed hash?
            - **Data:** `cmd/faults -detail` logged per-mutant fault coupling and old-suite reach/infection across 79 real fixes (`data-faults/detail.ndjson.gz`; scored by `docs/faultsel.py`).
            - **One-sided metrics mislead:** D misses untested code ("fewest infected" raises D to {_a['fewest infected (>0)']['d']:.3f} but catches fewer real bugs). R5 rewards hiding survivors ("most infected" beats hash). Hit rate ignores noise ("uninfected first" adds +56% survivors).
            - **Youden's J** weights hits and noisy lines equally (λ = 1), so neither hiding everything nor showing everything wins. At n=79, J resolves differences of ~8–10 points.
            - **R2b** (prefer unreached site → uninfected non-nil `if` → fewest infected > 0) gains J on both splits (+{_a['R2b']['dj']:.3f} ± {_a['R2b']['dj_se']:.3f} overall), with D {_a['R2b']['d']:.3f} vs hash {_a['hash']['d']:.3f} and fewer survivors. Caveat: held-out gain alone is within noise.
            - **Decision:** Keep M v2 as the main metric; use R2b as the selection candidate, checked with M v2 and J.
            """),
        ]
    )
    return


@app.cell
def _(mo):
    mo.accordion(
        {
            "Reproduce": mo.md(r"""
    From the repo root.

    ```sh
    # Kill matrices: about 15 minutes per full run; -j 8 by default
    go run ./tool/corpus -o docs/data
    go run ./tool/corpus -o docs/data-rerun
    go run ./tool/corpus -schemata -o docs/data-schemata
    go run ./tool/corpus -schemata -select -o docs/data-select
    go run ./tool/corpus -j 1 -o docs/data-j1 go-version shlex

    # Sections 1-3: simulate the strategies, about 15 seconds
    go run ./cmd/simulate -o docs/data docs/data/*/

    # Section 10: real faults, about 25 minutes over the corpus' history
    for d in shlex go-version glob uuid go-humanize semver; do
      git -C "$CORPUS_CACHE/$d" fetch --unshallow origin   # tool/corpus clones at depth 1
      go run ./cmd/faults -name $d -o docs/data-faults/$d.ndjson "$CORPUS_CACHE/$d"
    done

    # Section 11: sample to label, then label (Gemini: agy -p "$(cat docs/labels/prompt.md)" --model gemini-4-neon-high)
    uv run python docs/labels/sample.py "$CORPUS_CACHE" > docs/labels/sample.ndjson

    # Section 12: extreme mutation, about 90 seconds, with the code as of
    # commit ff8bb8e (removed since; see ROADMAP.md), run with that commit's docs/corpus.sh
    EXTREME=1 OUT=docs/data-extreme docs/corpus.sh

    # Section 13: service verdicts (about an hour), then the arid sample to label
    go run ./tool/corpus -schemata -select -failfast -confirm -o docs/data-verdicts retryablehttp cron yamux
    uv run python docs/labels/sample_arid.py "$CORPUS_CACHE" > docs/labels/arid-sample.ndjson

    # Section 14: with the code at tag experiment/wild-caught, cmd/faults
    # over the corpus (data-faults-wild/) and over held-out repositories
    # (data-faults-heldout/)

    # Section 21: per-mutant fault detail (about 6 hours over corpus and
    # held-out history), then score the selection rules
    go run ./cmd/faults -name $d -detail detail.ndjson -o rows.ndjson "$CORPUS_CACHE/$d"
    python3 docs/faultsel.py docs/data-faults/detail.ndjson.gz > docs/data-selection/selection.ndjson

    # View everything
    make measurements
    ```
    """)
        }
    )
    return


if __name__ == "__main__":
    app.run()
