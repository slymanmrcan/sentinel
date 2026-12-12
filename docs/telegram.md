# Telegram bildirimleri

Telegram isteğe bağlıdır ve varsayılan olarak kapalıdır. Yeni izleme servisi, Redis,
ayrı veritabanı veya bot SDK'sı gerektirmez. Collector'ın mevcut 30 saniyelik
ölçümlerini, DuckDB `alert_rules` eşiklerini, mevcut login kilidini ve ortak systemd
önbelleğini kullanır. Telegram üzerinden komut veya sunucu yönetimi yoktur.

Sunucu tarafındaki `.env` dosyasında örnek etkinleştirme:

```dotenv
TELEGRAM_ENABLED=true
TELEGRAM_BOT_TOKEN=<BotFather tarafından verilen token>
TELEGRAM_CHAT_ID=<sayısal özel sohbet veya grup kimliği>
TELEGRAM_TIMEZONE=Europe/Istanbul
TELEGRAM_SUMMARY_TIMES=09:00,15:00,21:00
TELEGRAM_ALERT_HOLD=2m
TELEGRAM_RECOVERY_MARGIN=5
TELEGRAM_BRUTE_WINDOW=5m
TELEGRAM_BRUTE_THRESHOLD=5
TELEGRAM_SSH_ENABLED=false
SYSTEMD_UNITS=fail2ban.service,ssh.service
```

Bot ile önce sohbet başlatın veya botu hedef gruba ekleyin; gruplarda chat ID negatif
olabilir. Token ve chat ID yalnızca sunucuda tutulur; API/panel bu değerleri göstermez.
Token içeren URL'ler ve Telegram'ın ham hata açıklamaları loglanmaz. Sunucunun
`api.telegram.org:443` adresine erişebilmesi gerekir. Gönderimler standart Go HTTP
istemcisiyle [Telegram Bot API](https://core.telegram.org/bots/api#sendmessage)
üzerinden yapılır. Ortam değişkenleri yalnızca başlangıçta okunur. `.env`
değişikliğinden sonra yerel servisi yeniden başlatın. Docker Compose kullanırken
`docker compose up -d --build --force-recreate sentinel` çalıştırın; yalnızca
`docker compose restart` yeni ortam değişkenlerini container'a aktarmaz.

Proje dizininden gerçek gönderimi hemen sınamak için:

```sh
make telegram-test
# Güncel imajla yeniden oluşturulmuş container içinde:
docker compose exec sentinel /app/sentinel telegram-test
```

Bu komut `.env`/ortam ayarlarını okuyup normal bildirimlerle aynı gönderim kodunu
kullanarak tek bir test mesajı yollar ve Telegram API yanıtını bekler. Başarısızsa
sıfırdan farklı çıkış kodu verir; token/chat ID yazdırmaz. Veritabanını açmaz,
collector başlatmaz ve paneldeki son gönderim durumunu güncellemez. Yerelde başarılı
olması sunucudaki container'ın ayarlarının yüklendiğini doğrulamaz; sunucuda da
container içindeki komutu çalıştırın. Açılışta otomatik mesaj gönderilmez; normal
bildirimler alarm koşulları oluştuğunda veya ayarlanan özet saatlerinde gönderilir.

Panelde **Telegram bildirimleri** alanı etkinlik durumunu, bekleyen mesaj sayısını,
son başarılı/başarısız gönderim zamanlarını, depolama hatasını ve atlanan olay
sayısını gösterir. Yönetici **Test bildirimi gönder** düğmesini kullanabilir.
İstek mevcut oturum, origin ve CSRF doğrulamasından geçer; kabul yanıtı teslimat
onayı değildir. Testler en fazla dakikada bir işlenir. Durum API'si
`GET /api/notifications/telegram`, test API'si `POST /api/notifications/telegram/test`.

## Alarm ve toparlanma

> **Ek disklerde bilinen sorun** — Tek bir disk okunamadığında diğer ek
> disklerin alarm beklemesi kesilebilir ve günlük özette geçerli değerler
> gizlenebilir. Kök disk ayrı değerlendirilir.
> [S11 ve doğrulama senaryosu](assessment.md#s11-ek-disk-alarmlarının-bağımsızlığı)

CPU Telegram bildirimleri, mevcut collector ölçümleri ve aynı sunucunun DuckDB
geçmişi üzerinden uyarlanır. En az bir mevcut CPU alarm kuralı etkin olmalıdır.
Varsayılan davranış:

- **Erken uyarı:** CPU en az %35 ve normal seviyenin en az üç katı olduğunda,
  koşul beş dakika sürerse bildirim. Eşik `max(35, 3 × normal medyan)` olarak
  hesaplanır. Örneğin normal %10 ise %35; normal %20 ise %60 uyarı eşiğidir.
- **Kritik:** CPU en az %80'de iki dakika kalırsa, normal seviyeden bağımsız
  bildirim. Göreli erken uyarı eşiği %80'den yüksek çıkarsa kritik koruma yine çalışır.
- **Toparlanma:** CPU %20 ve altında üç dakika kalınca tek bildirim. Uyarı ve
  kritik aynı olayın seviyeleridir; her ölçümde veya kritik seviyeden uyarıya
  düşüşte tekrar mesaj gönderilmez. Kritik yükseliş ayrıca bildirilir.

Normal seviye, son **24 saatin medyanından** elde edilir. Öğrenmeye yalnızca
geçerli, %35'in altında kalan CPU kayıtları katılır; bu sınır
`TELEGRAM_CPU_WARNING` ile birlikte değişir. Böylece uzun süreli yüksek kullanım,
başlangıç geçmişinde de normal kabul edilmez. Son beş dakika sorguya katılmaz.
En az 120 geçerli düşük yük örneği ve ilk/son örnek arasında en az bir saat
aranır; sorgu penceresinin sonuna yakın güncel CPU kaydı da bulunmalıdır.
Yetersiz/eski geçmişte sabit %35 uyarı eşiği kullanılır; eksik değerler sıfır sayılmaz.
Bu referans tüm kullanımın ortalaması değil, **düşük yükteki normal seviyedir**.

Referans normal durumda beş dakikada bir, en fazla iki saniyelik DuckDB sorgusuyla
yenilenir; collector veya HTTP/login akışında sorgu yapılmaz. Sorgu başarısızsa
son geçerli referans en fazla 30 dakika kullanılabilir, ardından sabit eşik
uygulanır. CPU %35'e ulaştığında bekleme süresi dolmadan referans dondurulur.
Aktif olay boyunca yeni yüksek değerlerden öğrenilmez; bu durum ve referans
mevcut outbox kaydıyla restart sonrasında da korunur. Kısa bir aday yükseliş
alarma dönüşmeden biterse referans çözülür; aktif olayda ise toparlanma gerekir.
Yeni host adı eski hostun referansını kullanmaz. Sistem kapalıyken CPU geçmişi
sorgulayan ek iş de çalışmaz.

Panelin Telegram bölümünde normal seviye, hesaplanan erken uyarı eşiği, kritik
sınır, donmuş referans ve eksik güncel ölçüm/geçmiş durumu görünür. Mesajlar
"CPU 5 dakikadır yüksek; şu an %40, olağan seviye %10" gibi ölçümü açıklar;
saldırı veya sonsuz döngü teşhisi koymaz.

CPU ayarları: `TELEGRAM_CPU_WARNING=35`, `TELEGRAM_CPU_MULTIPLIER=3`,
`TELEGRAM_CPU_WARNING_HOLD=5m`, `TELEGRAM_CPU_CRITICAL=80`,
`TELEGRAM_CPU_CRITICAL_HOLD=2m`, `TELEGRAM_CPU_RECOVERY=20`,
`TELEGRAM_CPU_RECOVERY_HOLD=3m`. Toparlanma < uyarı < kritik olmalıdır;
çarpan 2–10, süreler 30 saniye–1 saat aralığındadır.

RAM/disk/swap için mevcut DuckDB alarm eşikleri korunur: varsayılan olarak
RAM %90, disk %85, swap %50. `TELEGRAM_ALERT_HOLD=2m` ve
`TELEGRAM_RECOVERY_MARGIN=5` bu metriklerin bekleme/toparlanma davranışını yönetir.
CPU kendi sürelerini kullanır. Mevcut panel alarm geçmişi (CPU %90 kuralı dahil)
ve bir saatlik anomali hesabı değiştirilmez; burada anlatılan yeni CPU politikası
Telegram bildirimlerine aittir. Süreler yalnızca yeni, geçerli ölçümlerle tamamlanır.

Kök diske ek olarak collector'ın izlediği diğer dosya sistemleri aynı disk kuralını
kullanır. Bildirim tarafı en fazla 128 dosya sistemi, 32 kural ve 256 alarm durumu
tutar. `SYSTEMD_UNITS` servisleri panel kapalıyken de dakikada bir ortak önbellekten
kontrol edilir; `inactive`/`failed` sorun, `active` toparlanmadır. Başlatılıyor,
bulunamadı veya okunamıyor durumları sağlıklı kabul edilmez. Eski, eksik ve başarısız
ölçümler toparlanma üretmez ve devam eden bekleme süresini keser. Aktif alarm durumu
restart sonrasında korunur; bekleme süresi yeni ölçümlerle yeniden başlar.

## Günlük özet ve giriş takibi

Özetler varsayılan olarak Europe/Istanbul saat diliminde 09:00, 15:00 ve 21:00'de
üretilir. İki mesaj için `TELEGRAM_SUMMARY_TIMES=09:00,21:00`; yalnızca sorun
bildirimleri için boş bırakın. En fazla altı benzersiz `HH:MM` saati ve geçerli bir
IANA saat dilimi kabul edilir; saat dilimi verisi binary'ye gömülüdür. Özet sunucu,
uptime, CPU/RAM/swap, diskler, servisler ve son başarılı özetten sonraki bildirim
olaylarını içerir. Eski/alınamayan ölçümler açıkça işaretlenir. Uzun listeler mesaj
sınırında kısaltılır; önemli olaylar için ayrı alan ayrılır. Olay geçmişi en çok
50 kayıt / 7 günle sınırlıdır; keyfi panel olay metinleri ve ham loglar gönderilmez.

Zaman dilimi kaydı ve outbox aynı DuckDB kaydında atomik saklanır. Aynı yerel zaman
aralığı restart veya yaz saati geri dönüşünde yeniden üretilmez. Yalnızca planlanan
saatten sonraki iki dakika uygundur; geçmiş saatler telafi edilmez. Kuyruktaki
özet on dakikada sona erer; eski özetler bağlantı geri geldiğinde birikerek gönderilmez.

Sentinel giriş takibi **yalnızca Sentinel paneline** yapılan başarısız parola
kontrollerini ve mevcut IP kilidi nedeniyle reddedilen girişleri sayar. Tek yanlış
parola bildirim üretmez. Varsayılan eşik beş dakikada beş reddedilen denemedir;
aynı IP ve farklı IP'lerden aynı normalize hesaba yönelme ayrı değerlendirilir.
Pencere ilk olayla başlar, sabit sürelidir; her sayaç pencere başına bir bildirim
üretir. Eşik 3–1000, pencere 1 dakika–1 saat olabilir. Mesaj hedefi, zaman aralığını,
sayıyı, kilitli ret sayısını ve en fazla sekiz doğrulanmış kaynak IP'yi içerir.
Hesap adı yerine kısa SHA-256 kimlik izi kullanılır. Parola, cookie, Authorization,
ham istek ve ham servis logu gönderilmez. Global parola bütçesi veya eşzamanlılık
limiti nedeniyle parola kontrolüne girmeyen istekler başarısız parola sayılmaz.

Kaynak IP varsayılan olarak bağlantı adresidir. `TRUST_PROXY_HEADERS` açıkken
[son iletilen IP](configuration.md#https-ve-proxy) kullanılır. Bu ayarı
ancak doğrudan erişim güvenilir proxy ile sınırlandırılmışsa açın. İstemcinin
başlığın başına eklediği sahte IP kullanılmaz. Bu özellik tüm sunucu için saldırı
tespiti veya koruma iddiası taşımaz; otomatik IP engelleme yapmaz.

### SSH takibi

> **Debian 12 uyarısı** — İlk okuma başarılı görünse bile sonraki
> `journalctl` çağrısı uyumsuz seçenekler yüzünden başarısız olabilir.
> Yeni kayıtların işlendiği doğrulanana kadar bu bildirime tek başına güvenmeyin.
> [S10 ve test kapsamı](assessment.md#s10-ssh-journal-takibi)

`TELEGRAM_SSH_ENABLED=true` ayrı ve isteğe bağlı OpenSSH journal takibini açar.
`journalctl`, sistem journal okuma izni ve `ssh.service`/`sshd.service` kayıtları
gerekir; mevcut `HOST_ROOT` desteklenir. İlk okuma son kaydı başlangıç noktası
seçer; sonraki okumalar kayıt cursor'ı ve son iki dakika ile sınırlıdır. Dakikada
bir, en fazla 201 kayıt / 1 MiB çıktı / üç saniye okunur; en fazla 200 tanınan
olay işlenir. Yoğunlukta atlanan kayıtlar panelde **Kısmi** olarak gösterilir.
Yalnızca OpenSSH `Failed password/publickey` kayıtları yorumlanır; başka SSH
sunucuları, özel unit adları ve düz metin auth.log bu sürümde kapsanmaz. Erişim
yoksa veya erişim kayıtla doğrulanamıyorsa panelde **Kullanılamıyor** görünür;
boş journal sağlıklı sunucu kanıtı değildir. Komut hata verirse konum sıfırlanır.
Sonraki okuma yeni bir başlangıç noktası arar. Bu sırada olaylar atlanabilir.

## Sınırlar ve teslimat

- Kapalıyken Telegram çalışanı, zamanlayıcısı, SSH taraması ve Telegram ağ trafiği yoktur.
- Açıkken bir koordinatör ve bir gönderim çalışanı vardır. Girişler beklemez:
  metrik kanalı 2, giriş olayı kanalı 256, test kanalı 1 kayıtla sınırlıdır.
- Outbox mevcut DuckDB `settings` tablosunda tek, sınırlı JSON kaydıdır; en fazla
  128 mesaj tutulur. Mesajlar en fazla 3500 Unicode karakterdir. Alarm/güvenlik
  mesajları özetlerden önce gönderilir; dolulukta düşük öncelikli özet atılabilir.
  Tekrarlanan bekleyen olaylar birleştirilir; henüz teslim edilmemiş alarm yerine
  en son durum geçişi tutulur. Diğer taşmalar yerel sayaçta görünür.
- En fazla üç saniyede bir gönderim, yeniden kullanılan HTTP bağlantısı ve
  10 saniye timeout uygulanır. Geçici hatalarda artan bekleme ve en çok altı
  deneme vardır; 429 `retry_after` tüm gönderimleri bekletir. Kalıcı 4xx hataları
  tekrar edilmez. Alarm/test mesajlarının ömrü en fazla 24 saattir.
- IP/hesap sayaçlarının toplam sınırı 1024, her birinin IP örnek listesi sekizdir.
  Süresi dolan sayaçlar temizlenir; sayaçlar restart'ta sıfırlanır. Kapasite
  sınırında yeni olaylar atlanabilir; bu bir kayıpsız güvenlik kayıt sistemi değildir.
- Olay kabulü ile diske yazma arasındaki kısa aralıkta ani süreç kaybı olay
  kaybettirebilir. Kalıcı kuyruğa alınan mesajlar restart sonrasında korunur.
  Ağ timeout'unda veya Telegram kabulünden sonra süreç/DB arızasında teslimat
  belirsiz olabilir ve yinelenen mesaj mümkündür; **tam olarak bir kez teslimat
  garantisi yoktur**. Başarı, Telegram API kabulünü gösterir; kullanıcının okuduğunu değil.
- DuckDB hatasında gönderim bekletilir, sınırlı bellek durumu korunur ve panel/log
  hata gösterir; Telegram hatası collector'ı veya giriş akışını ağ yanıtı beklemeye
  zorlamaz. Outbox yazımları iki saniyeyle sınırlıdır; mevcut tek DuckDB bağlantısı
  paylaşıldığı için kısa veritabanı çekişmesi mümkündür. Saklanan kayıt sayıları
  sınırlıdır; DuckDB dosyasının fiziksel boyutu WAL/checkpoint davranışına da bağlıdır.

**Sunucu tamamen kapanırsa veya dış ağ bağlantısı kesilirse aynı sunucudaki
Sentinel Telegram mesajı gönderemez.** [Bağımsız izleme](assessment.md#s14-bağımsız-erişilebilirlik-takibi)
ve [depolama hataları](assessment.md#s13-veritabanı-kesintisi-ve-bildirimler) ayrı değerlendirilir.

Test kapsamı, mevcut kontrol bulguları ve kaynak ölçüm koşulları:
[Telegram doğrulama notları](telegram-validation.md).

[Kuruluma dön](../README.md) · [Tüm ortam değişkenleri](configuration.md)
