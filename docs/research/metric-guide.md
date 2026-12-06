# Metrik tasarım rehberi

Ibrahim Koz'un rehberi. M v3 bundan geçerek tasarlanır (`docs/backlog/done/m-v3-review.md`).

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

## Kısım 2: Saldır, kapat, tekrar saldır

Saldırılara dayanıklı bir metrik tek seferde yazılmaz. Biri saldırır, açığı kapatırsın, sonra yine saldırır. M v3'te (2026-12-05) bu tuzaklara düştük. Gördüğümüz sırayla:

| # | Tuzak | Nerede gördük | Savunma |
|---|---|---|---|
| 1 | **Kötüyü saklamak.** Metrik sadece raporlananı puanlar. Kötü sonucu raporlamamak puanı artırır. | Survivor'ları hiç raporlamamak M v2'yi %23 artırdı. | Puanı sabit bir kümede ver. Araç bu kümeyi seçemesin. |
| 2 | **İki taraf farklı hızda büyür.** Kazanç baştan hızlı artıp yavaşlar. Ceza düz artar. Yarısını atmak kârlı olur. | Satırların yarısını atmak puanı %28 artırdı. | Kazancı da cezayı da aynı kümede, aynı birimle say. |
| 3 | **Sayılan ama puana girmeyen alan.** Böyle bir alan saklanma yeridir. | `Unknown` sayılıyor ama puana girmiyor. Mutantın adını değiştiren onu gizler. | Sayılan her alan ya puana ya bir barajın içine girsin. Artarsa kapı kalsın. |
| 4 | **Hakemi aday değiştirir.** Ölçen kod ya da veri PR'daysa, PR kendi notunu yazar. | Sabitler ve etiketler PR'da değişebiliyordu. Sayılmayan ilk tur cache'i ısıtıyordu. | Hakemi base commit'ten al. Hakeme dokunan PR'ı insan merge etsin. Her tur boş cache ile başlasın. |
| 5 | **Toplamı birkaç büyük parça belirler.** | Sürenin %63'ü iki repodan geliyor. | Her parçayı kendi içinde oranla. Sonra geometrik ortalama al. |
| 6 | **Düz tavan, dik yokuş.** Tavanda yavaşlamak bedava. Yokuşta hız, kaliteyi satın alır. | Hız eğrisi tavanda düz, ortada dik. | Eğri hiç düzleşmesin. Her yavaşlama biraz puan götürsün, ama hiçbir yerde çok değil. |
| 7 | **Etiketler az ve görünür.** Ajan etiketleri okur, ezberler. Tek etiket gerçek bir kazanç kadar puan oynatır. | Etiketleri koda yazmak %31 kazandırdı. Tek etiket %1,6, gerçek kazanç %1,8. | Gizli etiketleri repo dışında tut. Sadece CI görsün. Etiket azken bu kısım puan vermesin, sadece kapı olsun. |
| 8 | **Şansla kazanmak.** Döngüde gürültüden şanslı çıkan değişiklikler birikir. | 3 tekrar az. F tek satırda ±0,002 oynuyor. | Sonuç sınıra yakınsa daha çok tekrarla yeniden ölç. Karşılaştırılan değer her merge'de kaymasın. |
| 9 | **Tasarımcı kendi açığını görmez.** | agy 27 açığın hepsi kapalı dedi. 9'u elle yazılmış `False` ile kapalıydı. Başka bir model ilk turda 6 açık buldu. | Saldırıyı başka bir model yapsın. "Kapalı" hesapla gösterilsin. Olmayan bir hakeme dayanan satır "kanıtlanmadı" sayılsın. |
| 10 | **Türetilmiş gibi duran sayı.** | λ, örnek seçme kotasından hesaplanmıştı. Gerçek hata oranı farklı. Onunla M sıfıra düşüyor. | Sayıyı bir karar olarak yaz. Onu gerçekten sınayan bir test ekle. |
| 11 | **Tek makinenin sayısı her yerde geçerli sanılır.** | `go test` süresi yazarın makinesinden alınmış. İki kat yavaş makinede M %4,5 düşüyor. | Karşılaştırılan süreyi aynı makinede, aynı turda ölç. |
| 12 | **Dosya yoluna bakan kapı atlatılır.** | Ağır kontrol sadece belli klasörlerde çalışıyor. Kodu başka yere taşımak yetiyor. | Kapı değişikliğin etkisine baksın: puan artarsa ağır kontrol çalışsın. |
| 13 | **Hakemin görmediği yerler.** | Gerçek hata verisi 10 repodan 6'sında var. Kalan 4'ü sürenin %74'ü. | Hakemin görmediği her yerde "eskisinden kötü olamaz" kuralı koy. |
| 14 | **Tablo kendi kuralını çiğner.** | Kural en az 5 örnek istiyor. 4 örnekli satır "kazandı" yazıyor. | Kuralı koda yaz, her satıra uygula. Tabloyu elle yazma. |

Süreç:

1. Saldırı listesi kod olsun (`docs/m_v3.py`). Her saldırı bir satır, sonucu hesaplansın.
2. Tasarımcı kendi tasarımına saldırsın. Son sözü başka bir model söylesin.
3. Saldıran önce tabloyu kendisi üretsin. Sonra saldırsın.
4. Düzeltme de itiraz da sayıyla yapılsın.
5. Başka bir modelin turu yeni açık bulmayana kadar devam et. Kalan her açığı nedeniyle "kabul edilen risk" diye yaz.
