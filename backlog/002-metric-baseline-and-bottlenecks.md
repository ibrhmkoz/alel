# 002 — Metric Baseline & Optimization Bottlenecks (10-Repo Corpus)

Measured on `alel` across the 10-repository corpus (`-j 8`) with `pkg/themetric` ([`docs/metric.md`](../docs/metric.md)).

- **Standalone `M` (`30s` midpoint):** **`0.9067`**
- **Paired gate anchor `M` (`Wall == BaseWall`, `Speed = 0.5000`):** **`0.8270`**

## Tree Breakdown

| Node | Score | Notes |
| --- | ---: | --- |
| **`M` (Standalone / Paired)** | **`0.9067` / `0.8270`** | `Rigor^0.80 * Speed^0.20` |
| **`Rigor` (`w = 0.80`)** | `0.9379` | `harmonic(Detection, Fidelity) * Coverage^0.30` |
| ├─ **`Detection`** | `0.9065` | Only reported `"killed"` mutants enter `picks` |
| ├─ **`Coverage`** | `0.9984` | **446 / 448** reference pure-gap lines covered (9 of 10 repos at `100%`) |
| └─ **`Fidelity`** | `0.9738` | `Hidden * Unknown * False * Build * Timeout` over `3,221` reference stable lines |
| &nbsp;&nbsp;&nbsp;&nbsp;├─ **`Hidden`** | `1.0000` | `0` hidden gaps |
| &nbsp;&nbsp;&nbsp;&nbsp;├─ **`Unknown`** | `0.9782` | `26` reported mutants absent from older `docs/data` matrices |
| &nbsp;&nbsp;&nbsp;&nbsp;├─ **`False`** | `0.9979` | `4` false gaps (`uuid: 2`, `decimal: 2`) |
| &nbsp;&nbsp;&nbsp;&nbsp;├─ **`Build`** | `1.0000` | `0` build errors |
| &nbsp;&nbsp;&nbsp;&nbsp;└─ **`Timeout`** | `0.9975` | `21` timeouts (`decimal: 11`, `uuid: 7`, `glob: 2`, `sjson: 1`) |
| **`Speed` (`w = 0.20`)** | `0.7917` / `0.5000` | Total `88.71s` (`30s` standalone midpoint; `1.0x` paired) |

## Per-Repository Baseline

| Repo | `Stable / RefStable` | `FoundGaps / RefGaps` | `Unknown` | `Hidden` | `False` | `Timeout` | `D` | `T` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `glob` | 388 / 395 | 124 / 126 | 8 | 0 | 0 | 2 | 0.7985 | 5.04s |
| `go-humanize` | 250 / 258 | 4 / 4 | 4 | 0 | 0 | 0 | 0.8878 | 4.15s |
| `go-version` | 137 / 140 | 11 / 11 | 3 | 0 | 0 | 0 | 0.8368 | 2.34s |
| `semver` | 378 / 381 | 63 / 63 | 3 | 0 | 0 | 0 | 0.9416 | 2.53s |
| `shlex` | 64 / 65 | 24 / 24 | 1 | 0 | 0 | 0 | 1.0000 | 1.33s |
| `uuid` | 249 / 256 | 62 / 62 | 6 | 0 | 2 | 7 | 0.9107 | 8.14s |
| `bloom` | 163 / 164 | 11 / 11 | 1 | 0 | 0 | 0 | 0.8205 | 2.47s |
| `sjson` | 272 / 274 | 69 / 69 | 0 | 0 | 0 | 1 | 1.0000 | 27.56s |
| `decimal` | 776 / 778 | 56 / 56 | 0 | 0 | 2 | 11 | 0.9423 | 27.25s |
| `xstrings` | 506 / 510 | 22 / 22 | 0 | 0 | 0 | 0 | 0.9529 | 7.90s |

## Puanı Kesen 3 Darboğaz

1. **`glob` (`D = 0.7985`) ve `bloom` (`D = 0.8205`) seçimi:** Satır başına tek mutant seçilirken (`Pick`) zor baskın mutant yerine kolay ölen kardeşinin seçilmesi `Detection` dalını aşağı çekiyor.
2. **`Unknown = 0.9782` (bayat referans):** `Fidelity = 0.9738` kaybının neredeyse tamamı eski `docs/data` matrisinde bulunmayan `26` mutanttan geliyor. Referans matrisleri yenilendiğinde `Unknown = 1.0000` olur ve `Fidelity` `0.995+` bandına çıkar.
3. **`sjson` (`27.56s`) ve `decimal` (`27.25s`):** Toplam `88.71s` sürenin `%62`'si bu iki repoda harcanıyor.
