-- Paired timing noise of an A/A run: d = ln(new / base) for one rep of
-- one repository, both builds being the same commit. The rows are those
-- of cmd/bench -o, one file per run. Rep numbers repeat from file to
-- file, so a pair is made inside a file.
--
-- G is the mean of d over the repositories: the log of the geometric mean
-- of the per-repository ratios, which is the metric's speed term.
-- T is the summed wall time over the repositories of a rep. The metric's
-- margin uses G (docs/research/the-metric.md, sections 5.1 and 7); T is
-- what the gate's ln T sees. G and T count only reps where both builds
-- timed every repository that any build timed in that file.
-- mad_sd is 1.4826 times the median absolute deviation: it equals sd for
-- a normal sample and stays small when a few reps are heavy outliers, so
-- sd well above mad_sd (or kurt above 0) says the tail is heavy.
with rows as (
    select filename as run, bin, repo, rep, wall_s
    from read_json($rows, format = 'newline_delimited', filename = true,
                   columns = {bin: 'VARCHAR', repo: 'VARCHAR', rep: 'INTEGER', wall_s: 'DOUBLE'})
    where wall_s is not null
),
per_repo as (
    select run, repo, rep,
           ln(max(wall_s) filter (bin = 'new') / max(wall_s) filter (bin = 'base')) as d
    from rows
    group by run, repo, rep
),
complete as (
    select run, rep
    from rows
    group by run, rep
    having count(*) filter (bin = 'base') = count(*) filter (bin = 'new')
       and count(*) = 2 * count(distinct repo)
),
total as (
    select run, 'T' as repo, rep,
           ln(sum(wall_s) filter (bin = 'new') / sum(wall_s) filter (bin = 'base')) as d
    from rows
    where (run, rep) in (select run, rep from complete)
    group by run, rep
),
geo as (
    select run, 'G' as repo, rep, avg(d) as d
    from per_repo
    where (run, rep) in (select run, rep from complete)
    group by run, rep
),
pairs as (
    select * from per_repo where d is not null
    union all
    select * from geo
    union all
    select * from total where d is not null
),
centered as (
    select *, median(d) over (partition by repo) as mid
    from pairs
)
select repo,
       count(*) as n,
       stddev_samp(d) * 100 as sd,
       avg(d) * 100 as mean,
       max(abs(d)) * 100 as max,
       1.4826 * median(abs(d - mid)) * 100 as mad_sd,
       kurtosis(d) as kurt
from centered
group by repo
order by case repo when 'G' then 1 when 'T' then 2 else 0 end, repo
