#!/bin/sh
# Downloads the papers of docs/papers/README.md into docs/papers/.
# Only the CC-licensed ones are committed; git ignores the rest, since
# their licenses do not let a public repo redistribute them.
#
#   docs/papers/fetch.sh        fetch what is missing
set -eu
cd "$(dirname "$0")"
while read -r file url; do
	[ -z "$file" ] && continue
	[ -s "$file" ] && continue
	echo "fetch $file"
	curl -sSfL --max-time 300 -o "$file.tmp" "$url" && mv "$file.tmp" "$file" || { rm -f "$file.tmp"; echo "  failed: $url" >&2; }
done <<'LIST'
skalse-2022-reward-hacking.pdf https://arxiv.org/pdf/2209.13085
zhuang-2020-misaligned-ai.pdf https://arxiv.org/pdf/2102.03896
manheim-2018-goodhart.pdf https://arxiv.org/pdf/1803.04585
blum-hardt-2015-ladder.pdf https://arxiv.org/pdf/1502.04585
dwork-2015-adaptive-data-analysis.pdf https://arxiv.org/pdf/1411.2664
hardt-ullman-2014-adaptive-hardness.pdf https://arxiv.org/pdf/1408.1655
sikdar-2021-sequential-mechanisms.pdf https://arxiv.org/pdf/2101.12522
gneiting-raftery-2007-proper-scoring.pdf https://sites.stat.washington.edu/raftery/Research/PDF/Gneiting2007jasa.pdf
holmstrom-milgrom-1991-multitask.pdf https://people.duke.edu/~qc2/BA532/1991%20JLEO%20Holmstrom%20Milgrom.pdf
keeney-raiffa-1975-iiasa-wp-75-053.pdf https://pure.iiasa.ac.at/id/eprint/375/1/WP-75-053.pdf
just-2014-mutants-real-faults.pdf https://homes.cs.washington.edu/~rjust/publ/mutants_real_faults_fse_2014.pdf
petrovic-2021-mutation-at-google.pdf https://arxiv.org/pdf/2102.11378
LIST
