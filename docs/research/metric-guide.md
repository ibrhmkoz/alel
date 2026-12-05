# Metrik tasarım rehberi

Ibrahim Koz'un rehberi. M v3 bu 12 adımdan geçerek tasarlanır (bkz. `docs/backlog/m-v3-review.md`).

Her adımda önce parantez içindeki **sezgisel hamleyi** savun, ardından **kırılma sorusuyla** onu kendi elinle çökertmeye çalış; formülün neden patladığını kanıtlamadan bir sonraki adıma geçme.

## Faz 1: Ölçümün Doğası ve İkili Kararlar

1. **Vekil ve Kör Nokta** *(Sezgi: "Ölçebildiğim en hızlı sayıyı hedef yaparım.")*
   - **Avlayacağın soru:** Asıl hedefe ulaşamadığın için ucuz bir vekil seçtiğinde, zeki bir optimizasyoncu asıl işi bozarak bu vekilde nasıl +%10 puan kasabilir?
   - **Açılan kilit:** Vekil (proxy) yelpazesi ve Goodhart Yasası.
2. **Tek Taraf ve Bölüm (Oran) Tuzağı** *(Sezgi: "Sadece yakalamayı ölçeyim; olmadı Kazanç / Maliyet yapayım.")*
   - **Avlayacağın soru:** Maliyet cezası yokken "her şeye alarm çal" stratejisi nasıl kazanır? Peki $\text{Kazanç} / \text{Maliyet}$ oranına geçtiğinde, hiç çalışmayan veya kötü bir strateji **paydayı küçülterek** sistemi nasıl hack'ler?
   - **Açılan kilit:** Bölme yerine çıkarma gerekliliği.
3. **Ham Adet ve Dengesizlik Tuzağı** *(Sezgi: "Tamam, Yakalanan − Yanlış Alarm çıkarayım.")*
   - **Avlayacağın soru:** 20 gerçek hata ve 1.000 temiz satır olan bir sistemde %80 yakalayıp %3 yanlış alarm veren harika bir model, hiçbir şey yapmayan ($0 - 0 = 0$) tembel modele neden yenilir? İki tarafı da kendi havuzuna göre orana çevirince hangi 3 akılsız strateji tam $0$'da kilitlenir?
   - **Açılan kilit:** Ölçek/dengesizlik bağışıklığı ve Youden $J = \text{TPR} - \text{FPR}$.
4. **Kayan Taban ($\lambda \neq 1$)** *(Sezgi: "Hata kaçırmak 2 kat pahalıysa $\text{TPR} - 0{,}5 \cdot \text{FPR}$ yazarım.")*
   - **Avlayacağın soru:** $\lambda = 0{,}5$ iken "her şeye alarm çal" stratejisi nasıl $+0{,}50$ gibi pozitif bir puan alıp $0$ kilidini kırar? Hangi referans tabanını ($\max(0,\; 1 - \lambda)$) çıkarırsan kilit tüm $\lambda$ değerleri için geri gelir?
   - **Açılan kilit:** Açık döviz kuru ve Yetenek Skoru (*Skill Score*).

## Faz 2: Çoklu Hedefler ve Doğrusallığın Çöküşü

5. **Pazarlıksız Sınırlar ve Ön Eleme** *(Sezgi: "Elimdeki 5 hedefin hepsini tek formüle koyayım.")*
   - **Avlayacağın soru:** Hangi hedefler ağırlıkla takas edilemez ve kapıda "geçti/kaldı" olarak kesilmelidir? Kalanlar arasında ağırlıkları bilmeden tartışmasız kötü adayları nasıl elersin?
   - **Açılan kilit:** Sert barajlar (*guardrails*) ve Pareto cephesi.
6. **Düz Ağırlıklı Toplamın 3 Açığı** *(Sezgi: "Kalan hedefleri $w_1 A + w_2 B + w_3 C$ diye toplayayım.")*
   - **Avlayacağın soru:** Üç saldırıyı sırayla dene: (a) Bir hedefin birimi veya varyansı diğerinin 100 katıysa ne olur? (b) İki kazanç aslında aynı şeyi ölçüyorsa maliyet cezası nasıl ezilir? (c) Birbirinin yerini tutmayan iki hedefte kolay olanı şişirip zor olanı dibe çekmek neden hâlâ puan kazandırır?
   - **Açılan kilit:** Ölçek baskınlığı, çift sayım ve ikame (substitutability) testi.
7. **Taban Veto ve Tavan Doyum** *(Sezgi: "Metrikleri ham değerleriyle veya basit $z$-skoruyla birleştireyim.")*
   - **Avlayacağın soru:** Zaten "yeterince hızlı" olan bir sistemi daha da hızlandırarak kaliteden çalmayı nasıl engellersin? Farklı birimdeki (ms, %, MB) her hedefi hem **kabul edilemez tabanda $0$**, hem **doyum tavanında $1$** olacak tek bir eğriye nasıl indirgersin?
   - **Açılan kilit:** Derringer–Suich Arzu Edilebilirlik fonksiyonları ($d_i \in [0, 1]$, parametreler: $L_i, U_i, s_i$).

## Faz 3: Evrensel Birleştiriciler ve Geometri

8. **Çarpım ve Ölçek Bağımsızlığı** *(Sezgi: "Normalize ettiğim $d_i$'leri artık toplayabilirim.")*
   - **Avlayacağın soru:** $d_i$'leri toplamak yerine çarptığında ($\prod d_i^{w_i}$), tek bir hedefin $0$'a inmesi neden tüm skoru kilitler? Bir hedefin birimini 100'le çarpsan bile kazananın matematiksel olarak *hiç değişmemesini* sağlayan özellik nedir?
   - **Açılan kilit:** Ağırlıklı Geometrik Ortalama ve Nash Pazarlık Çözümü.
9. **İçbükey (Non-Convex) Pareto Körlüğü** *(Sezgi: "Ağırlıkları oynatarak Pareto cephesindeki istediğim dengeli noktayı seçebilirim.")*
   - **Avlayacağın soru:** İki hedefin sert biçimde çatıştığı içbükey bir Pareto cephesinde, düz ağırlıklı toplam ağırlıkları ne kadar değiştirirsen değiştir ortadaki dengeli çözümü neden **matematiksel olarak asla seçemez** ve sadece aşırı köşelere zıplar? En zayıf halkaya bakan saf $\min\text{-}\max$ bunu nasıl çözer; ama aynı en kötü puana sahip iki aday arasında neden kör kalır (*zayıf Pareto*) ve küçük bir $+\rho \sum$ terimi bu açığı nasıl kapatır?
   - **Açılan kilit:** Artırılmış Tchebycheff Skalarizasyonu (ASF).
10. **İki Katmanlı Çifte Kilit** *(Sezgi: "Youden $J$ ile hızı aynı düzlemde yan yana koyayım.")*
    - **Avlayacağın soru:** 1 saniyede biten ama her şeye alarm çalan (veya susan) bir hilecinin, devasa hız puanıyla gerçek modelleri ezmesini nasıl matematiksel olarak imkânsız kılarsın?
    - **Açılan kilit:** Modüler mimari — İç Katman ($\max(0, S_{\text{yetenek}})$) × Dış Katman (Sistem hedefleri).

## Faz 4: Kalibrasyon ve Metrik Yönetişimi

11. **Katsayıları Kafadan Atmamak** *(Sezgi: "$w_1 = 0{,}6,\; w_2 = 0{,}4$ gözüme makul görünüyor.")*
    - **Avlayacağın soru:** $w_i$ ağırlıklarını tek bir çapa hedefe karşı somut *"X'i şu kadar artırmak için Y'den en fazla ne kadar feda ederim?"* denkleminden nasıl çekersin? İkili kararda birim maliyetler ve gerçek hata sıklığı (*prevalence*) biliniyorsa doğru $\lambda$ sayısı nasıl türetilir?
    - **Açılan kilit:** İkili Pazarlık Kalibrasyonu ve Bayes karar sınırı.
12. **Metriği Koda Sürmeden Çökertmek** *(Sezgi: "Formül temiz duruyor, optimizasyona başlayabiliriz.")*
    - **Avlayacağın soru:** Optimizasyona açmadan önce metriğine hangi **5 saldırıyı** uygularsın? (3 aptal strateji, bilerek kötü ters kontrol, görmediği veri / *holdout*, örneklem hata payı / çözünürlük sınırı.) Gerçek veri yavaş ve azken, hızlı vekil kapı ile yavaş hakemi tek bir sistemde nasıl birlikte çalıştırırsın?
    - **Açılan kilit:** OEC (Overall Evaluation Criterion) stres testleri ve Çift Katmanlı Yönetişim (Hızlı Kapı + Yavaş Hakem).

---

Her adımı çözerken tek kural şu olsun: **Önce kendi karşı-örneğini (2–3 satırlık küçük bir sayı tablosu) kurup mevcut formülü patlat, sonra o deliği kapatan en minimal matematiksel düzeltmeyi yaz.** 12. adıma vardığında nihai çerçeveyi ezberlemiş değil, sıfırdan yeniden icat etmiş olacaksın.
