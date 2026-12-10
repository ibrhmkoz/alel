# 002 — M v4 Baseline & Optimization Bottlenecks (10-Repo Corpus)

Measured on `alel` (`HEAD` after wiring `pkg/benchmetric` into `cmd/bench`, 2026-12-11) across the 10-repository corpus (`-j 8`).

- **Standalone `M_v4` (`30s` midpoint):** **`0.9069`**
- **Paired gate anchor `M_v4` (`T == T_base`, hardware-invariant `S = 0.5000`):** **`0.8272`**
- **Guardrails:** **`1.00` (7/7 `OK`)**

## Branch Breakdown

| Branch | Score | Measured Summary |
| --- | ---: | --- |
| **`M_v4` (Standalone / Paired)** | **`0.9069` / `0.8272`** | `Guardrails = 1.00` (all 7 guardrails `OK`) |
| **Quality (`w = 0.80`)** | `0.9382` | `harmonic(D, F) * C^0.30` |
| ├─ **Detection `D`** | `0.9065` | Verdict-aware (only reported `"killed"` mutants enter `picks`) |
| ├─ **Coverage `C`** | `0.9984` | **446 / 448** reference pure-gap lines covered (9 of 10 repos at `100%`) |
| └─ **Fidelity `F`** | `0.9732` | Fixed `3,221` reference stable lines (`0` hidden, `4` false, `21` timeout, `26` unknown) |
| **Speed `S` (`w = 0.20`)** | `0.7917` / `0.5000` | Total `88.71s` (`30s` curve standalone; `T / T_base = 1.0` paired) |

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

---

## 1. Güçlü Olan Taraf (Güvenilirlik Tam)

- **Sıfır gizli açık (`Hidden = 0 / 3,221`):** Bir mutasyon aracındaki en tehlikeli hata gerçek test açığını "öldü" göstermektir. 10 repoda tek bir gizli açık bile yok.
- **Kapsam (`446 / 448`, `C = 0.9984`):** 10 reponun 9'unda saf açık satırlarının tamamı yakalanıyor.
- **Tavan boşluğu:** `0.9069` (eşleşmiş kapıda `0.8272`) ne `0.999`'a yapışıp körleşmiş ne de ezilmiş. Her alt daldaki `%1` iyileşmenin skoru ne kadar oynatacağı belli.

## 2. Puanı Kesen 3 Gerçek Darboğaz (Odak Noktaları)

1. **`glob` (`D = 0.7985`) ve `bloom` (`D = 0.8205`) seçimi:** `shlex` ve `sjson` tam `1.0000`, diğerleri `0.94+`. `D`'yi aşağı çeken şey bu iki repoda satır başına tek mutant seçilirken (`Pick`) zor mutant yerine kolay ölen kardeşinin seçilmesi. Kalite tarafındaki en net ürün kazancı burada.
2. **`F = 0.9732` kaybının çoğu bayat referanstan geliyor:** Ceza puanının büyük kısmı `alel`'in hatası değil, eski `docs/data` referans matrisinde olmayan **`26 Unknown`** mutant (`glob: 8`, `uuid: 6`, `go-humanize: 4`). Referans matrisi güncel operatörlerle yenilendiğinde `Unknown = 0` olur ve `F` doğrudan `~0.99` bandına çıkar. Gerçek çalışma zamanı gürültüsü sadece `decimal` (`11 Timeout, 2 False`) ve `uuid` (`7 Timeout, 2 False`) üzerinde.
3. **Sürenin %62'si iki repoda:** `sjson` (`27.56s`) ve `decimal` (`27.25s`) toplam `88.71` saniyenin `54.81` saniyesini yiyor. Kalan 8 reponun tamamı `1.3s – 8.1s` arasında zaten çok hızlı.

## 3. Bilinen Sınır (Yaşayan Mutant Gürültüsü / Eşdeğerlik)

- Şu an `C` dalı açık yakalamayı (recall) koruyor ama yaşayan mutantların gürültü/eşdeğerlik oranını (precision) ölçmüyor.
- Bu yüzden gürültülü/eşdeğer yaşayan mutantları eleyen yeni bir kural yazıldığında (ör. `pkg/arid`), repo dışında tutulan gizli bir etiket seti (blind labels) bağlanana kadar `C` ufak miktar düşer. Az sayıda gürültü elemesinde `%0.5` bandı içinde kalıp geçer, ama agresif bir eşdeğer mutant filtresi yazacağımız zaman CI tarafında repo dışı ~300+ gizli etiketli gürültü eksenini eklememiz gerekecek.
