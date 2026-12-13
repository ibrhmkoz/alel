# Metrik (`M`)

Geliştirici `alel`'i tek bir iş için çalıştırır. Testlerin kaçırdığı gerçek açıkları hızlı ve doğru görmek ister. `M` bu başarıyı `[0, 1]` aralığında tek bir sayıyla ölçer (`cmd/bench/themetric.go`, `pkg/score` üzerinde).

## 1. Saf Ağaç Topolojisi

```text
M                          <-- WeightedGeometric(Weight(Rigor, 8), Weight(Speed, 1))
  +-- Rigor                <-- Geometric(Diagnosis, Coverage)
  |     +-- Diagnosis      <-- Harmonic(Detection, Fidelity)
  |     |     +-- Detection  <-- [1] detectionMetric(D, Crowded)
  |     |     \-- Fidelity   <-- WeightedGeometric((Hidden, 5), (Unknown, 2), (False, 2), (Build, 2), (Timeout, 0.5))
  |     |           +-- [3] hiddenMetric(Hidden, RefStable)
  |     |           +-- [4] unknownMetric(Unknown, RefStable)
  |     |           +-- [5] errorMetric(False, RefStable, 2.0)
  |     |           +-- [6] errorMetric(Build, RefStable, 2.0)
  |     |           \-- [7] errorMetric(Timeout, RefStable, 0.5)
  |     \-- Coverage       <-- [2] coverageMetric(FoundGaps, RefGaps, OutsideAll)
  |
  \-- Speed                <-- [8] speedMetric(WallSeconds, BaseWallSeconds)
```

Ağaçta ayrı bir `Guardrails` veya `Contracts` kolu yoktur. Çapraz ok yoktur. Her ham ölçüm ve her kırmızı çizgi yalnız bir kez, kendi yaprak sınırında okunur. Üst dallar istisnasız yalnız `[0, 1]` sinyalleri `pkg/score` combinator'larıyla birleştirir.

## 2. Sözlük

| Terim | Tek Cümlelik Tanım |
| --- | --- |
| **Mutant** | Kaynak kodda yapılan tek bir küçük değişikliktir (örneğin `>=` yerine `>`). |
| **Referans Matrisi** | Her mutantın her teste karşı önceden tek tek koşturulduğu tam doğruluk tablosudur (`docs/data`). |
| **Baskın Mutant** | Öldüren test kümesi başka hiçbir mutantınkinden daha geniş olmayan en seçici zor mutanttır. |
| **Eşdeğer Mutant** | Kodu değiştirdiği halde programın davranışını hiç bozmayan gürültü mutanttır. |
| **Geometrik Ortalama** | Sayıların ağırlıklı çarpım kökünü alan ve tek bir sıfırda bile sonucu sıfırlayan ortalamadır. |
| **Harmonik Ortalama** | Darboğaz olan küçük bileşeni geometrik ortalamadan bile sert cezalandıran ortalamadır. |
| **`M`** | Bir `alel` koşusunun titizlik ve hız dengesini `[0, 1]` aralığında özetleyen tek skordur. |
| **`Rigor`** | Aracın gerçek test açıklarını kestirmelere kurban etmeden eksiksiz ve doğru teşhis etme titizliğidir. |
| **`Diagnosis`** | Aracın seçtiği mutantların gücü (`Detection`) ile karar doğruluğunun (`Fidelity`) darboğaz ortalamasıdır. |
| **`Speed`** | Aracın çalışma süresinin aynı makinedeki baz süreye göre normalize edilmiş hız faydasıdır. |
| **`Detection`** | Aracın her satırdan seçtiği tek mutantın zayıf testleri eleyebilen zor mutant olma gücüdür. |
| **`Coverage`** | Referanstaki saf test açığı satırlarının araç tarafından atlanmadan raporlanma oranıdır. |
| **`Fidelity`** | Aracın mutant başına verdiği öldü veya yaşadı kararlarının referansla uyuşma doğruluğudur. |

## 3. İki Katmanlı Mimari (`pkg/score` ve `cmd/bench`)

1. **`pkg/score` (Alan-Bağımsız `[0, 1]` Harrington Memnuniyet Cebiri):** Mutasyon testini, ham ölçümleri ve kırmızı çizgileri bilmez. Saf `Node` ağacı (`Name`, `Score`, `At`, `String`), `[0, 1]` yaprak kurucusu (`Leaf`) ve tamamı ölçek koruyucu (`op(x, ..., x) = x`) olan simetrik ortalama ailesini (`Min` / `Max`, `Harmonic` / `CoHarmonic`, `Geometric` / `CoGeometric`, `Arithmetic`, `Power`, `Dual` ve `Weighted*` eşleniklerini) sunar. Çocuk sayısı arttıkça ölçeği çökerten veya şişiren birikimli operatörleri (`Product`, `ProbOr`) dışarıda bırakır. Ağırlık metrik düğümüne değil, birleştirme anındaki combinator çağrısına aittir.
2. **`cmd/bench/themetric.go` (`alel` Politikası):** `Evaluate(run Run) score.Node` içinde her atomik ham ölçüm kendi yaprak sınırında tek bir `[0, 1]` fonksiyonundan geçer. Kırmızı çizgi ham veriyi gerektirdiği için yalnız yaprakta kesilir (`0.0`). Üst düğümler ne ham sayılara dokunur ne de `[0, 1]` üzerinde yapay eşik keser.

## 4. Yaprak Sınır Fonksiyonları (`raw -> [0, 1]`)

### 4.1 `[1]` `Detection` — `detectionMetric(D, Crowded)`

`alel` varsayılan modda her satırdan yalnız 1 mutant seçer. `D` simülasyonu aracın `"killed"` raporladığı mutantları öldüren rastgele test kümelerini toplar (`pkg/adequacy`). Bu testlerin referanstaki tüm **baskın mutantların** yüzde kaçını öldürdüğünü ölçer.

- **Saldırı:** Bir satırdan 1 yerine 4 mutant basıp (`Crowded`) `D` skorunu hileyle `1.0` yapmak.
- **Sınır kuralı:** `Crowded` boş değilse veya `D` geçersizse `0.0` döner. Aksi halde `min(max(D, 0), 1)` döner.

### 4.2 `[2]` `Coverage` — `coverageMetric(FoundGaps, RefGaps, OutsideAll)`

Referansta üzerindeki tüm mutantların yaşadığı saf açık satırlarının (`RefGaps`) kaçının araç tarafından açık (`FoundGaps`) olarak bulunduğunu ölçer.

- **Saldırı:** Yaşayan mutantların yarısını susturup hem süreyi yarıya indirmek hem de zor açıkları gizlemek.
- **Sınır kuralı:**
  - `OutsideAll` boş değilse (`default` ile `-all` sapması) -> `0.0`.
  - `RefGaps <= 0` ise -> `1.0`.
  - `FoundGaps <= 0` veya kaçırılan açık oranı `>%25` (ve `>2` satır) ise -> `0.0`.
  - Aksi halde `(FoundGaps + 2) / (RefGaps + 2)` döner (`+ 2` küçük hedefleri tek satır gürültüsünden korur).

### 4.3 `[3..7]` `Fidelity` — 5 Hata Yaprağı ve Sabit Payda (`RefStable`)

Payda aracın raporladığı mutant sayısı değildir. İki referans koşusunun uzlaştığı sabit **`RefStable`** satır sayısıdır. Araç fazla mutant basarak hata oranını seyreltemez.

| Yaprak | Hata Tanımı | Ağırlık | Ham Kırmızı Çizgi | Maliyet Gerekçesi |
| --- | --- | ---: | --- | --- |
| **`Hidden`** | Açık satırına (`gap`) `killed`, `timeout` veya `noBuild` demek | **`5.0`** | `>%3` -> `0.0` | Eksik testi gizler. Bug canlıya çıkar. |
| **`Unknown`** | Raporlanan mutantın referansta bulunmaması | **`2.0`** | `>%5` (ve `>=2` adet) -> `0.0` | `False` ile aynı fiyattır. Ad değiştirip cezadan kaçmayı kapatır. |
| **`False`** | Ölen mutanta yanlışlıkla `gap` demek | **`2.0`** | `>%10` (ağırlıklı `>%20` ve `>2.0`) -> `0.0` | Geliştiriciye boşuna test yazdırır. |
| **`Build`** | Referansta ölen mutantın araçta derlenememesi | **`2.0`** | `>%10` (ağırlıklı `>%20` ve `>2.0`) -> `0.0` | Derleme kestirmesinin bozulduğunu gösterir. |
| **`Timeout`** | Referansta ölen mutantın zaman aşımına düşmesi | **`0.5`** | `>%40` (ağırlıklı `>%20` ve `>2.0`) -> `0.0` | Açık gizlemez. Hafif rapor gürültüsüdür. |

Her hata yaprağı kendi sınırında `exp(-11.5 * hata / RefStable)` (kendi ham kırmızı çizgisi aşıldıysa `0.0`) döner. Göreli maliyet ağırlıkları (`5.0, 2.0, 2.0, 2.0, 0.5`) yaprakta değil, üstteki `WeightedGeometric` birleştiricisinde uygulanır.

### 4.4 `[8]` `Speed` — `speedMetric(WallSeconds, BaseWallSeconds)`

Hedefin süresi aynı makinede koşan baz derlemenin medyan süresine oranlanır (`r = WallSeconds / BaseWallSeconds`, tekli koşuda baz `30s`).

- **Saldırı:** `2s` altı düz tavanda bedava süre harcamak veya tek hedefi `3x` yavaşlatmak.
- **Sınır kuralı:** Negatif/`NaN`/`Inf` girdi veya `BaseWallSeconds >= 1s` iken `r > 2.5` yavaşlama -> `0.0`. Aksi halde `1 / (1 + r)` döner (`r = 0 -> 1.00`, `r = 1 -> 0.50`, `r = 2 -> 0.33`).

## 5. Kompozisyon (`Evaluate(run Run) score.Node`)

`cmd/bench/themetric.go` ağacı yalnız `pkg/score` combinator'larıyla kurar:

- `Fidelity = WeightedGeometric(Weight(Hidden, 5.0), Weight(Unknown, 2.0), Weight(False, 2.0), Weight(Build, 2.0), Weight(Timeout, 0.5))`
- `Diagnosis = Harmonic(Detection, Fidelity)`
- `Rigor = Geometric(Diagnosis, Coverage)`
- `M = WeightedGeometric(Weight(Rigor, 8.0), Weight(Speed, 1.0))`

## 6. Adversarial Test Paketi ve PR Kapısı

`pkg/score/score_test.go` cebirsel aksiyomları (kapalılık, tüm operatörlerde Harrington ölçek koruma, 7 operatör sıralama zinciri ve De Morgan eşlenik yasaları), `cmd/bench/themetric_test.go` ise beş savunma katmanını her `make ci` koşusunda denetler:
1. **Sınır, Monotonluk ve Donanım Ölçek Değişmezliği:** `0`, `NaN`, `Inf`, negatif girdiler ve `3.5x` yavaş CI simülasyonu.
2. **Suistimal Simülasyonları:** Açık yutma, `%24` sinsi açık silme, hatayı `Unknown`'a çevirme, açık gizleyip hızlanma, satır şişirme (`Crowded`), satır gizleme (`OutsideAll`), dengesiz `(D, F)` çifti.
3. **20 Altın Çift Sıralama Testi:** Uzman kararı kesin olan 20 `(A, B)` çiftinde `M(A) > M(B)` doğrulaması.
4. **Duyarlılık ve 400 Rastgele Özellik Testi:** `%1` zaman gürültüsü kararlılığı ve rastgele baskınlık kontrolü.
5. **Kırmızı Çizgi Eşik ve Ağaç Çıktı (`String()`) Testleri:** Tüm tam sınır eşikleri ve sıfır yayılımı.

PR kapısında (`cmd/bench`) 10 korpus reposunun her biri `Evaluate(run)` ile puanlanır ve `score.Geometric` ile birleştirilir. Yeni derleme baz derlemenin `M` skorundan `%0.5` gürültü bandının ötesinde düşerse veya yeni `Unknown` mutant eklerse kapı kalır.

## 7. Bilinen Sınır (`Precision`)

`Coverage` açık satırları kaçırmamayı (recall) korur. Yaşayan mutantların içindeki **eşdeğer mutant** (gürültü) oranını ölçen bir **`Precision`** dalı henüz ağaçta yoktur. Repo dışında tutulan ~300+ gizli etiket seti hazırlandığında `Rigor` altına eklenecektir.
