# Yol haritası: parçalardan, saldırıya dayanıklı metrik kurmak

Kendi hızında öğrenmek için. 10 durak var, sırayla git. Her durakta dört şey var: ne öğrenirsin, ana sonuç, ne okursun, hangi alıştırmayı yaparsın.

Kaynak: `docs/research/the-metric.md` ve onun okuduğu metinler. Bir sonuç orada okunmadıysa "okunmadı" diye işaretli.

Makaleler: `make papers` hepsini `docs/papers/`'a indirir. Her makalenin okunacak kısmı `docs/papers/README.md`'de.

Alıştırmalar alel'in gerçek verisiyle yapılır: `uv run python docs/the_metric.py --section ...`

---

## Durak 1: Metrik bir vekildir

- **Öğren:** Asıl istediğimizi doğrudan ölçemeyiz. Onun yerine bir vekil ölçeriz. Vekili zorlayan, asıl işi bozabilir.
- **Ana sonuç:** Goodhart'ın dört türü var. Gürültü, sınırın dışına çıkmak, nedensellik ve düşmanca kullanım.
- **Oku:** Manheim & Garrabrant 2018, "Categorizing Variants of Goodhart's Law" ([arXiv 1803.04585](https://arxiv.org/abs/1803.04585)).
- **Alıştırma:** `docs/research/m-v3-abuse.md`'den 3 saldırı seç. Her birinin hangi türe girdiğini yaz.

## Durak 2: Ölçek türleri

- **Öğren:** Her sayı aynı değildir. Oran ölçeğinde gerçek bir sıfır var: süre, sayı. Aralık ölçeğinde sıfır keyfi: sıcaklık. Sıra ölçeği sadece sıra verir.
- **Ana sonuç:** Bir işlem ancak birim değişince sonucu değişmiyorsa anlamlıdır. Oran ölçekli parçaları birleştiren simetrik ve anlamlı tek yol geometrik ortalamadır. Aralık ölçeğinde böyle bir yol yok.
- **Oku:** Luce 1996, J. Math. Psych., Eq. 28–32 ve Cor. 3.5. Derin okuma: Krantz, Luce, Suppes, Tversky, *Foundations of Measurement*, cilt I (araştırmada okunmadı).
- **Alıştırma:** M v2'nin parçalarını (D, F, T) tek tek al. Her birinin ölçek türünü yaz. Sonra sor: çarpmak anlamlı mı?

## Durak 3: Parça, yani tek eksenli değer fonksiyonu

- **Öğren:** Her ekseni ayrı ayrı 0 ile 1 arasında bir değere çevir. "Bu hız ne kadar iyi?" gibi.
- **Ana sonuç:** Parçanın bir sözleşmesi olmalı: yönü (hep artan ya da hep azalan), ölçeği, birimi, okuduğu veri ve o veriyi kimin değiştirebildiği.
- **Oku:** Keeney & Raiffa 1975, IIASA WP-75-053, tek boyutlu fayda bölümü.
- **Alıştırma:** `the_metric.py`'deki `value_speed_geo` ve `value_fault_j`'yi oku. Her birinin sözleşmesini beş satırda yaz.

## Durak 4: Parçaları birleştirme koşulları

- **Öğren:** Parçaları toplamak ne zaman doğru, ne zaman yanlış?
- **Ana sonuçlar:**
  - İki eksen arasındaki takas diğer eksenlerin seviyesine bağlı değilse, değer bir toplamdır. Buna tercih bağımsızlığı denir. (K&R Thm 3.3, 3.6)
  - Bağımsızlık kontrolleri birleşir. n eksen için n−1 kontrol yeter. (K&R Thm 3.7, Gorman)
  - Sadece iki eksen varsa koşul farklıdır: "karşılıklı takaslar". (K&R Thm 3.2)
  - Daha zayıf bir bağımsızlıkta toplam yerine çarpım gelir. (Fishburn Thm 6, eq. 7.13)
  - Eksenler gruplar halinde bir ağaç oluşturabilir. Bunun ayrı koşulları var. (K&R Thm 6.18)
  - "Hiçbir hız bir hatayı satın alamaz" gibi bir kural, toplamın istediği Arşimet özelliğini bozar. Buna sözlük sırası (lexicographic) denir.
- **Oku:** Keeney & Raiffa 1975, Thm 3.2, 3.3, 3.6, 3.7, 6.18. Luce & Suppes, *Representational Measurement Theory* bölüm 1, toplamsal conjoint ölçüm.
- **Alıştırma:** Kendine sor: "Hız ile hata bulma arasındaki takasım, doğruluk düşükken de aynı mı?" Cevap değişiyorsa toplam yanlış.

## Durak 5: Takas oranlarını bir kere sormak

- **Öğren:** Ağırlık "önem" değildir, takas oranıdır. Karar verene bir kere sorulur.
- **Ana sonuç:** Ağırlıklar kayıtsızlık soruları ile bulunur. "%10 hız için ne kadar hata bulmadan vazgeçerim?" Aynı soru bir de diğer eksenler en iyi ve en kötü seviyedeyken sorulur. Cevap değişirse bağımsızlık yoktur.
- **Oku:** OECD/JRC 2008, *Handbook on Constructing Composite Indicators*, ağırlıklar ve birleştirme. Keeney'nin Bell–Keeney–Raiffa 1977 kitabındaki balıkçılık örneği.
- **Alıştırma:** `the-metric.md` 6. bölümdeki üç soruyu kendin cevapla.

## Durak 6: Tek bakışta sıralama

- **Öğren:** Bir sayı, A'nın B'den iyi olduğunu ne zaman tutarlı biçimde söyler?
- **Ana sonuçlar:**
  - Sabit bir referansa göre ağırlıklı geometrik oran "döngüseldir". A→B ile B→C'yi birleştirmek, A→C ile aynı sonucu verir. Bu yüzden döngü çıkmaz. (CPI Manual §15.77–15.89)
  - Sadece sıralama veren parçalar diktatörsüz birleştirilemez. Bu Arrow'un teoremidir. Parçalar sayısal bilgi taşıyorsa bu sorun kalkar. (Nisan Thm 9.3, Reny 2001)
- **Oku:** ILO/IMF, *Consumer Price Index Manual* 2004, bölüm 15–16. Reny 2001, "Arrow's theorem and the Gibbard-Satterthwaite theorem: a unified approach".
- **Alıştırma:** `the_metric.py`'de rastgele üçlülerde döngü sayısına bak. Araştırmada 4000 üçlüde 0 çıktı.

## Durak 7: Kandırılamazlık

- **Öğren:** Bir vekil ne zaman kandırılamaz?
- **Ana sonuçlar:**
  - **Tanım:** Vekil A'yı B'den iyi bulurken gerçek değer tersini söylüyorsa, vekil kandırılabilir. (Skalse Def. 1)
  - Değişiklik uzayı açıksa, yani her şey değiştirilebiliyorsa, kandırılamaz bir vekil gerçek değerle aynı sıralamayı vermek zorundadır. (Skalse Thm 1)
  - Uzay sonluysa, gerçek değerden farklı ama kandırılamaz vekiller vardır. (Skalse Thm 2) Yani formel tek yol, değiştirilebilecek şeyleri sınırlamaktır.
  - Vekilin dışarıda bıraktığı bir ekseni optimizasyon en dibe iter. (Zhuang & Hadfield-Menell Thm 1)
  - O ekseni bir kapıyla sabit tutarsan, vekildeki kazanç gerçek kazanca eşit olur. (Zhuang & Hadfield-Menell Prop. 2) Kapı da bir parçadır.
  - İki görev birbirinin yerine geçiyorsa ve biri ölçülmüyorsa, ölçülen görevi ödüllendirmek ölçülmeyeni boşaltır. (Holmström & Milgrom, s. 33–34)
- **Oku:** Skalse vd. 2022 ([arXiv 2209.13085](https://arxiv.org/abs/2209.13085)). Zhuang & Hadfield-Menell 2020 ([arXiv 2102.03896](https://arxiv.org/abs/2102.03896)). Holmström & Milgrom 1991, JLEO.
- **Alıştırma:** alel'de dışarıda kalan eksenleri listele. `the-metric.md` 8. bölüm 10. madde bir başlangıç.

## Durak 8: Dürüstlüğü ödüllendiren skorlar

- **Öğren:** Bazı skorlarda en iyi strateji dürüst olmaktır. Bunlara proper skor denir.
- **Ana sonuçlar:**
  - Bir skor proper ise, maliyet ağırlıklı temel skorların negatif olmayan bir karışımıdır. (Gneiting & Raftery Thm 3, Schervish)
  - Bu yüzden negatif olmayan ağırlıklarla toplanan proper skorlar yine proper kalır.
  - Referansı tahmin edilen beceri oranları genelde proper değildir. (Gneiting & Raftery §2.3)
- **Oku:** Gneiting & Raftery 2007, "Strictly Proper Scoring Rules, Prediction, and Estimation", JASA.
- **Alıştırma:** M v3'teki `TPR − λ·FPR`'ın neden bir oran değil de fark olduğunu kendi cümlenle yaz.

## Durak 9: Az veri ve tekrar tekrar kullanmak

- **Öğren:** Aynı test verisine bakıp tekrar tekrar değişiklik yaparsan, veriyi ezberlersin.
- **Ana sonuçlar:**
  - k sorgu ve n örnekle, hiçbir yöntem hatayı yaklaşık √(log k / n)'nin altına indiremez. (Blum & Hardt Thm 3.3)
  - Ladder yöntemi sadece gerçek bir iyileşme olunca yeni skor açıklar. Hatası daha küçüktür. (Blum & Hardt Thm 3.1)
  - Diferansiyel gizlilik, birleşince garantisi korunan tek araçtır. Mekanizmalar birleştikçe ε toplanır. (Dwork vd. Thm 25, 26)
- **Oku:** Blum & Hardt 2015, "The Ladder" ([arXiv 1502.04585](https://arxiv.org/abs/1502.04585)). Dwork vd. 2015 ([arXiv 1411.2664](https://arxiv.org/abs/1411.2664)).
- **Alıştırma:** `--section ladder` çalıştır. 92 etiketle ne kadar küçük bir farkın görülebildiğine bak.

## Durak 10: Birleştirme kontrol listesi

- **Öğren:** Parçalardan kurulan bir metrik her kriteri korur mu?
- **Ana sonuç:** Kısmen. Tek bir teorem yok, özellik özellik kontrol edilir:

| Özellik | Birleşince korunur mu? | Dayanak |
|---|---|---|
| Takas oranları formülde | Evet, bağımsızlık varsa | K&R Thm 3.3, 3.6, 3.7 |
| Birim değişince anlam | Evet, oran ölçeği ve geometrik ortalama ile | Luce Eq. 32 |
| Tek bakışta tutarlı sıra | Evet, sabit referansa geometrik oranla | CPI §15.77–15.89 |
| Proper skor | Evet, negatif olmayan toplamla | Gneiting & Raftery Thm 3 |
| Dışarıda kalan eksen | Evet, bir kapı onu sabit tutarsa | Zhuang Prop. 2 |
| Tekrar kullanımda geçerlilik | Evet, her parça diferansiyel gizliyse | Dwork Thm 25, 26 |
| Strateji geçirmezlik, sıralı parçalar | Bazen bozulur | Sikdar vd. 2021 Prop. 1 |
| Teşvikler, görevler birbirinin yerine geçiyorsa | Bozulabilir | Holmström & Milgrom |
| Kandırılamazlık, toplam ya da çarpım | **Bilinmiyor** | Skalse; teorem bulunamadı |

- **Test sırası:** önce her parça tek başına, sonra her ek yeri, sonra bütün. Yazılımdaki unit, integration ve end-to-end gibi.
- **Oku:** Sikdar vd. 2021 ([arXiv 2101.12522](https://arxiv.org/abs/2101.12522)). `the-metric.md` 3. ve 4. bölüm.
- **Alıştırma:** `--section parts` çalıştır. Hangi saldırıları tek bir parça kabul ediyor, toplam reddediyor?

---

## Bitirme projesi

alel'in metriğini kendin kur:

1. Dört parçayı sözleşmeleriyle yaz.
2. Bağımsızlık sorularını kendine sor.
3. Birleştiriciyi seç ve nedenini yaz.
4. Kapıları ekle.
5. Gürültü payını ölç.
6. Saldırı tablosunu çalıştır.

Sonra kendi sonucunu `docs/the_metric.py` ile karşılaştır. Takıldığın yerde `metric-guide.md`'nin 2. kısmındaki tuzaklara bak.
