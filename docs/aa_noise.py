"""Paired timing noise from A/A rows: uv run python -I docs/aa_noise.py 'docs/data-bench/aa/*.ndjson'

Prints, per repository and for the summed time T, the sd of ln(new/base)
in percent, with the mean, the largest |d|, a robust sd and the excess
kurtosis (docs/data-bench/aa/noise.sql says what each is).
"""

import sys
from pathlib import Path

import duckdb

query = (Path(__file__).parent / "data-bench" / "aa" / "noise.sql").read_text()
rows = duckdb.connect().execute(query, {"rows": sys.argv[1]}).fetchall()
print(f"{'repo':<8}{'n':>3}{'sd%':>7}{'mean%':>7}{'max%':>6}{'mad_sd%':>9}{'kurt':>7}")
for repo, n, sd, mean, largest, mad_sd, kurt in rows:
    print(f"{repo:<8}{n:>3}{sd:>7.3f}{round(mean, 3) + 0.0:>7.3f}{largest:>6.3f}{mad_sd:>9.3f}{kurt:>7.3f}")
