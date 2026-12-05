# Metrik tasarım rehberi

Ibrahim Koz'un rehberi. M v3 bundan geçerek tasarlanır (`docs/backlog/m-v3-review.md`).

Kural: her adımda sezgisel hamleyi savun, sonra 2-3 satırlık bir sayı tablosuyla kendin çökert, en küçük düzeltmeyi yaz. Çöküşü göstermeden sonraki adıma geçme.

## Kısım 1: 12 adım

| # | Sezgisel hamle | Kırılma sorusu | Kilit |
|---|---|---|---|
| 1 | En hızlı ölçtüğüm sayıyı hedef yaparım. | Optimizasyoncu asıl işi bozarak vekilde nasıl +%10 kasar? | Vekil yelpazesi, Goodhart |
| 2 | Sadece yakalamayı ölçerim, olmadı Kazanç/Maliyet. | Ceza yokken "her şeye alarm" nasıl kazanır? Oranda kötü strateji paydayı küçülterek nasıl kazanır? | Bölme değil çıkarma |
| 3 | Yakalanan − Yanlış Alarm. | 20 hata / 1000 temiz satırda %80 yakalayıp %3 yanlış alarm veren model, hiçbir şey yapmayana (0 − 0) neden yenilir? İki taraf kendi havuzuna oranlanınca hangi 3 akılsız strateji 0'da kilitlenir? | Youden J = TPR − FPR |
| 4 | Kaçırmak 2 kat pahalı: TPR − 0,5·FPR. | λ = 0,5'te "her şeye alarm" nasıl +0,50 alır? Hangi taban kilidi her λ için geri getirir? | Skill Score, taban max(0, 1 − λ) |
| 5 | 5 hedefin hepsini tek formüle koyarım. | Hangi hedefler takas edilemez, kapıda geçti/kaldı olmalı? Ağırlık bilmeden kötü adaylar nasıl elenir? | Sert barajlar, Pareto cephesi |
| 6 | w₁A + w₂B + w₃C. | (a) Birim/varyans 100 katsa? (b) İki kazanç aynı şeyi ölçüyorsa? (c) Birbirinin yerini tutmayan iki hedefte kolayı şişirmek neden kazandırır? | Ölçek baskınlığı, çift sayım, ikame testi |
| 7 | Ham değer ya da z-skoruyla birleştiririm. | Yeterince hızlı sistemi daha da hızlandırıp kaliteden çalmak nasıl engellenir? Her birim tabanda 0, tavanda 1 olan tek eğriye nasıl iner? | Derringer–Suich arzu edilebilirlik (L, U, s) |
| 8 | Normalize d'leri toplarım. | Çarpımda (∏dᵢ^wᵢ) bir hedefin 0'a inmesi neden her şeyi kilitler? Birimi 100'le çarpınca kazanan neden değişmez? | Ağırlıklı geometrik ortalama, Nash pazarlığı |
| 9 | Ağırlıkları oynatıp Pareto'da istediğim noktayı seçerim. | İçbükey cephede düz toplam neden ortayı hiç seçemez? Saf min-max eşit en kötü iki aday arasında neden kör kalır? +ρΣ bunu nasıl kapatır? | Artırılmış Tchebycheff (ASF) |
| 10 | Youden J ile hızı yan yana koyarım. | 1 saniyede biten ama hep alarm çalan (ya da susan) hileci, hız puanıyla gerçek modelleri nasıl ezemez? | İç katman max(0, S) × dış katman |
| 11 | w₁ = 0,6, w₂ = 0,4 makul görünüyor. | Ağırlık "X'i şu kadar artırmak için Y'den ne kadar feda ederim?" pazarlığından nasıl çıkar? Birim maliyet ve prevalans biliniyorsa λ nasıl türetilir? | İkili pazarlık, Bayes karar sınırı |
| 12 | Formül temiz, optimizasyona başlayalım. | Hangi 5 saldırı: 3 aptal strateji, bilerek kötü ters kontrol, holdout, örneklem hata payı / çözünürlük? Hızlı vekil kapı ile yavaş hakem birlikte nasıl çalışır? | OEC stres testleri, hızlı kapı + yavaş hakem |

## Kısım 2: Adversarial süreç

Bağışık metrik bir kerede yazılmaz. Saldır, kapat, tekrar saldır. M v3'te (2026-12-05) yaşadığımız tuzaklar, karşılaştığımız sırayla:

| # | Tuzak | Nerede gördük | Savunma |
|---|---|---|---|
| 1 | **Sonuca göre seçim.** Metrik sadece raporlananı puanlıyor. Kötü olanları raporlamamak skoru artırır. | Bütün survivor'ları atmak M v2'yi +%23 artırdı. D ve F etkilenmedi, T düştü. | Skoru, aracın seçemediği sabit bir kümede ölç: etiketli survivor'larda recall. |
| 2 | **Birim uyuşmazlığı.** Kazanç tarafı iç bükey, ceza doğrusal. Rastgele seyreltme kazanır. | D(p) iç bükey, FPR(p) = p. Satırların yarısını atmak S'yi +%28 artırdı. | İki tarafı aynı birimde ve aynı kümede ölç: TPR ve FPR aynı etiketli survivor'larda. |
| 3 | **Sayılan ama kullanılmayan alan.** Ölçülüp skora girmeyen her şey saklanma yeridir. | `Unknown` sayılıyor, `combine` kullanmıyor. Mutantın adını değiştirmek onu D'den ve F'den gizler. | Sayılan her alan ya skorda ya bir barajda olsun. Artarsa kapı kalsın. |
| 4 | **Hakemi aday değiştirir.** Ölçüm aracı ya da veri PR'ın içindeyse PR kendi notunu yazar. | Sabitler, corpus, etiketler PR'da değişebiliyordu. Zamanlanmayan rep 0 cache ısıtıyordu. | Hakem base commit'ten okunur. Hakeme dokunan PR'ı sadece insan merge eder. Her rep boş cache ile çalışır. |
| 5 | **Ham toplam az sayıda birimin elindedir.** | T'nin %63'ü iki repodan. shlex'in 2 dominator'ı geometrik ortalamanın %10'u. | Birim başına normalize et, geometrik ortalama al. Çok küçük birimlere ağırlık sınırı koy. |
| 6 | **Düz tavan ve dik yamaç.** Tavanda yavaşlamak bedava. Yamaçta hız kaliteyi satın alır. | d_T tavanında şişirme, ortasında Confirm'i kapatmak kârlı. | Hiç düzleşmeyen, esnekliği düşük, kesin azalan bir eğri kullan. |
| 7 | **Görünür ve az etiket.** Optimizasyoncu etiketleri okuyup ezberler. Tek etiketin etkisi gerçek bir kazanca eşittir. | Etiketleri koda gömmek +%31. Tek etiket +%1,6, gerçek kazanç +%1,8. | Holdout repo dışında, sadece CI'da. Etiket havuzu küçükken S puan vermesin, sadece kapı olsun. |
| 8 | **Kazananın laneti.** Döngüde gürültünün üstünde şanslı çıkan her nötr değişiklik birikir. | 3 rep, F tek satırda ±0,002 oynuyor. | Banda yakın sonuçta daha çok rep ile yeniden ölç. Baseline donuk olsun, her merge'de kaymasın. |
| 9 | **Tasarımcının kendine saldırısı yetmez.** | agy 3 turda 27 açık "kapalı" dedi. 9'u elle yazılmış `False` bayrağıyla kapalıydı. Farklı bir model ilk turda 6 açık buldu. | Saldırıyı farklı bir model yapsın. "Kapalı" hesaplanmış olmalı. Var olmayan bir hakeme dayanan satır "kanıtlanmadı" sayılır. |
| 10 | **Türetilmiş görünen sabit.** Döngüsel ya da yanlış veriden türetilmiş katsayı. | π = 0,54 örnekleme kotasından geliyordu, gerçek prevalans 0,14. Bununla M baseline'da 0'a çöküyor. TPR = 1 iken veri λ'yı hiç test edemiyor. | Sabiti politika olarak yaz. Onu gerçekten zorlayan bir kontrol ekle, mesela kasıtlı recall kaybı. |
| 11 | **Donmuş ortam sayısı "değişmez" diye sunulur.** | Düz `go test` süresi yazarın makinesinden. 2 kat yavaş runner'da M −%4,5. | Referansı aynı runner'da, aynı rep içinde ölç. |
| 12 | **Yol tetiklemeli kapı atlatılır.** | Ağır hakem sadece belli yollara dokunan PR'larda çalışıyor. Kodu başka pakete taşımak yetiyor. | Tetiği etkiye bağla: S ya da D yükselirse hakem çalışır. Yol listesi elle değil, `go list -deps` ile çıksın. |
| 13 | **Hakemin kör olduğu birimler.** | Fault verisi 10 repodan 6'sında. Kalan 4'ü D'nin %43'ü, sürenin %74'ü. | Hakemin görmediği birimlerde birim başına gerileme tabanı koy. |
| 14 | **Kendi kuralıyla çelişen tablo.** | İşaret testi k ≥ 5 istiyor. k = 4 olan satır WIN yazıyor. | Kuralları script'te kodla ve her satıra uygula. Tablo elle yazılmasın. |

Süreç:

1. Saldırı tablosu koddur (`docs/m_v3.py`). Her saldırı bir satır, sonucu hesaplanır.
2. Tasarımcı kendi tasarımına saldırır, ama son söz bağımsız bir modelindir.
3. Bağımsız saldırgan önce tabloyu yeniden üretir, sonra saldırır.
4. Düzeltme ve itiraz sayıyla yapılır. "Bence" yetmez.
5. Bağımsız bir tur yeni açık bulmayana kadar devam edilir. Kalan her açık gerekçesiyle "kabul edilen risk" olarak yazılır.
