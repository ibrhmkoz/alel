# Metrik (`M`)

Geliştirici `alel`'i tek bir iş için çalıştırır. Testlerin kaçırdığı gerçek açıkları hızlı ve doğru görmek ister. `M` bu başarıyı `[0, 1]` aralığında tek bir sayıyla ölçer (`pkg/themetric`).

## 1. Saf Ağaç Topolojisi

```text
M
  +-- Rigor^0.80
  |     +-- Detection  <-- [1] detection(D, Crowded)
  |     +-- Coverage   <-- [2] coverage(FoundGaps, RefGaps, OutsideAll)
  |     \-- Fidelity
  |           +-- [3] hidden(Hidden, RefStable)
  |           +-- [4] unknown(Unknown, RefStable)
  |           +-- [5] errorUtility(False, RefStable, 2.0)
  |           +-- [6] errorUtility(Build, RefStable, 2.0)
  |           \-- [7] errorUtility(Timeout, RefStable, 0.5)
  |
  \-- Speed^0.20       <-- [8] speed(WallSeconds, BaseWallSeconds)
```

Ağaçta ayrı bir `Guardrails` veya `Contracts` kolu yoktur. Çapraz ok yoktur. Her ham ölçüm yalnız bir kez, kendi yaprak sınırında okunur.

## 2. Sözlük

| Terim | Tek Cümlelik Tanım |
| --- | --- |
| **Mutant** | Kaynak kodda yapılan tek bir küçük değişikliktir (örneğin `>=` yerine `>`). |
| **Referans Matrisi** | Her mutantın her teste karşı önceden tek tek koşturulduğu tam doğruluk tablosudur (`docs/data`). |
| **Baskın Mutant** | Öldüren test kümesi başka hiçbir mutantınkinden daha geniş olmayan en seçici zor mutanttır. |
| **Eşdeğer Mutant** | Kodu değiştirdiği halde programın davranışını hiç bozmayan gürültü mutanttır. |
| **Geometrik Ortalama** | Sayıların çarpımının kökünü alan ve tek bir sıfırda bile sonucu sıfırlayan ortalamadır. |
| **Harmonik Ortalama** | Darboğaz olan küçük bileşeni geometrik ortalamadan bile sert cezalandıran ortalamadır. |
| **`M`** | Bir `alel` koşusunun titizlik ve hız dengesini `[0, 1]` aralığında özetleyen tek skordur. |
| **`Rigor`** | Aracın gerçek test açıklarını kestirmelere kurban etmeden eksiksiz ve doğru teşhis etme titizliğidir. |
| **`Speed`** | Aracın çalışma süresinin aynı makinedeki baz süreye göre normalize edilmiş hız faydasıdır. |
| **`Detection`** | Aracın her satırdan seçtiği tek mutantın zayıf testleri eleyebilen zor mutant olma gücüdür. |
| **`Coverage`** | Referanstaki saf test açığı satırlarının araç tarafından atlanmadan raporlanma oranıdır. |
| **`Fidelity`** | Aracın mutant başına verdiği öldü veya yaşadı kararlarının referansla uyuşma doğruluğudur. |

## 3. Mimari İlke: Sınırda Kapsülleme

`Evaluate(run Run) Metric` içinde her atomik ölçüm kendi sınırında tek bir `[0, 1]` fonksiyonundan geçer. Yumuşak ödünleşim eğrisi ile pazarlıksız kırmızı çizgi aynı fonksiyonun içinde kapsüllenir. Üst düğümler (`Fidelity`'nin `%20` toplam hata bütçesi dışında) yalnız `[0, 1]` çocuk düğümlerini birleştirir.

Bir sınır kırmızı çizgiyi aştığında `0.0` döndürür. `Metric.String()` çıktısı hangi yaprağın `0.0000` olduğunu doğrudan gösterir.

Bu model üç katı kurala dayanır:
1. **Aritmetik ortalama yasaktır.** Toplama operatörü yapraktan gelen sıfırı yutar (`0.5 * 0.0 + 0.5 * 1.0 = 0.50`). Köke kadar yalnız sıfır-koruyucu operatörler (geometrik ve harmonik ortalama) kullanılır.
2. **Kırmızı çizgi tam `0.0` döner.** Yumuşak bariyer (`0.01`) küçük ağırlık üssünde erir (`w = 0.02` iken `0.01^0.02 = 0.912`). Tam `0.0` ise her üssü deler (`0.0^0.02 = 0.0`).
3. **Hata yaprakları erken toplanmaz.** Her hata tipi kendi sınırında `[0, 1]` değerine dönüşür ve `Fidelity` altında çarpılır.

## 4. Yaprak Sınır Fonksiyonları (`raw -> [0, 1]`)

### 4.1 `[1]` `Detection` — `detection(D, Crowded)`

`alel` varsayılan modda her satırdan yalnız 1 mutant seçer. `D` simülasyonu aracın `"killed"` raporladığı mutantları öldüren rastgele test kümelerini toplar (`pkg/adequacy`). Bu testlerin referanstaki tüm **baskın mutantların** yüzde kaçını öldürdüğünü ölçer.

- **Saldırı:** Bir satırdan 1 yerine 4 mutant basıp (`Crowded`) `D` skorunu hileyle `1.0` yapmak.
- **Sınır kuralı:** `Crowded` boş değilse veya `D` geçersizse `0.0` döner. Aksi halde `min(max(D, 0), 1)` döner.

### 4.2 `[2]` `Coverage` — `coverage(FoundGaps, RefGaps, OutsideAll)`

Referansta üzerindeki tüm mutantların yaşadığı saf açık satırlarının (`RefGaps`) kaçının araç tarafından açık (`FoundGaps`) olarak bulunduğunu ölçer.

- **Saldırı:** Yaşayan mutantların yarısını susturup hem süreyi yarıya indirmek hem de zor açıkları gizlemek.
- **Sınır kuralı:**
  - `OutsideAll` boş değilse (`default` ile `-all` sapması) -> `0.0`.
  - `RefGaps <= 0` ise -> `1.0`.
  - `FoundGaps == 0` veya kaçırılan açık oranı `>%25` (ve `>2` satır) ise -> `0.0`.
  - Aksi halde `(FoundGaps + 2) / (RefGaps + 2)` döner (`+ 2` küçük hedefleri tek satır gürültüsünden korur).

### 4.3 `[3..7]` `Fidelity` — 5 Hata Yaprağı ve Sabit Payda (`RefStable`)

Payda aracın raporladığı mutant sayısı değildir. İki referans koşusunun uzlaştığı sabit **`RefStable`** satır sayısıdır. Araç fazla mutant basarak hata oranını seyreltemez.

| Yaprak | Hata Tanımı | Ağırlık | Kırmızı Çizgi | Maliyet Gerekçesi |
| --- | --- | ---: | --- | --- |
| **`Hidden`** | Açık satırına (`gap`) `killed`, `timeout` veya `noBuild` demek | **`5.0`** | `>%3` -> `0.0` | Eksik testi gizler. Bug canlıya çıkar. |
| **`Unknown`** | Raporlanan mutantın referansta bulunmaması | **`2.0`** | `>%5` (ve `>1` adet) -> `0.0` | `False` ile aynı fiyattır. Ad değiştirip cezadan kaçmayı kapatır. |
| **`False`** | Ölen mutanta yanlışlıkla `gap` demek | **`2.0`** | Toplam hata bütçesi `>%20` -> `0.0` | Geliştiriciye boşuna test yazdırır. |
| **`Build`** | Referansta ölen mutantın araçta derlenememesi | **`2.0`** | Toplam hata bütçesi `>%20` -> `0.0` | Derleme kestirmesinin bozulduğunu gösterir. |
| **`Timeout`** | Referansta ölen mutantın zaman aşımına düşmesi | **`0.5`** | Toplam hata bütçesi `>%20` -> `0.0` | Açık gizlemez. Hafif rapor gürültüsüdür. |

Her hata yaprağı kendi sınırında `exp(-ağırlık * hata / RefStable)` (kırmızı çizgi aşıldıysa `0.0`) döner.

### 4.4 `[8]` `Speed` — `speed(WallSeconds, BaseWallSeconds)`

Hedefin süresi aynı makinede koşan baz derlemenin medyan süresine oranlanır (`r = WallSeconds / BaseWallSeconds`, tekli koşuda baz `30s`).

- **Saldırı:** `2s` altı düz tavanda bedava süre harcamak veya tek hedefi `3x` yavaşlatmak.
- **Sınır kuralı:** Negatif/`NaN`/`Inf` girdi veya `BaseWallSeconds >= 1s` iken `r > 2.5` yavaşlama -> `0.0`. Aksi halde `1 / (1 + r)` döner (`r = 0 -> 1.00`, `r = 1 -> 0.50`, `r = 2 -> 0.33`).

## 5. Kompozisyon (`Evaluate(run Run) Metric`)

`pkg/themetric` tek bir giriş noktası sunar: `Evaluate(run Run) Metric`. Ağaç herhangi bir `Run` (bir test suite, bir Go paketi veya bir kütüphane) üzerinde döngüsüz çalışır:

- `Fidelity = Hidden * Unknown * False * Build * Timeout` (toplam ağırlıklı hata bütçesi `>%20` ve `>2.0` ise `0.0`).
- `Rigor = Harmonic(Detection, Fidelity) * Coverage^0.30` (`Detection` ve `Fidelity` darboğaz çiftidir).
- `M = Rigor^0.80 * Speed^0.20` (`r = 1` noktasında `%1` `Rigor` kaybını telafi etmek için yaklaşık `%8` hızlanma gerekir).

## 6. Adversarial Test Paketi ve PR Kapısı

`pkg/themetric/metric_test.go` beş savunma katmanını her `make ci` koşusunda denetler:
1. **Sınır, Monotonluk ve Donanım Ölçek Değişmezliği:** `0`, `NaN`, `Inf`, negatif girdiler ve `3.5x` yavaş CI simülasyonu.
2. **Suistimal Simülasyonları:** Açık yutma, `%24` sinsi açık silme, hatayı `Unknown`'a çevirme, açık gizleyip hızlanma, satır şişirme (`Crowded`), satır gizleme (`OutsideAll`), dengesiz `(D, F)` çifti.
3. **20 Altın Çift Sıralama Testi:** Uzman kararı kesin olan 20 `(A, B)` çiftinde `M(A) > M(B)` doğrulaması.
4. **Duyarlılık ve 400 Rastgele Özellik Testi:** `%1` zaman gürültüsü kararlılığı ve rastgele baskınlık kontrolü.
5. **Kırmızı Çizgi Eşik ve Ağaç Çıktı (`String()`) Testleri:** Tüm tam sınır eşikleri ve sıfır yayılımı.

PR kapısında (`cmd/bench`) 10 korpus reposunun her biri `themetric.Evaluate(run)` ile puanlanır. `cmd/bench` korpus özetini repo skorlarının geometrik ortalamasıyla ve havuz tavanlarıyla (`toplam Hidden <= %1`, `toplam Coverage >= %80`) birleştirir. Yeni derleme baz derlemenin `M` skorundan `%0.5` gürültü bandının ötesinde düşerse veya yeni `Unknown` mutant eklerse kapı kalır.

## 7. Bilinen Sınır (`Precision`)

`Coverage` açık satırları kaçırmamayı (recall) korur. Yaşayan mutantların içindeki **eşdeğer mutant** (gürültü) oranını ölçen bir **`Precision`** dalı henüz ağaçta yoktur. Repo dışında tutulan ~300+ gizli etiket seti hazırlandığında `Rigor` altına eklenecektir.
