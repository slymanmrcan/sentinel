# Teknik referans

[Kurulum](../README.md) · [Ortam değişkenleri](configuration.md) · [Telegram](telegram.md)

## Mimari

```text
sentinel/
├── cmd/api/                 # Uygulama entrypoint'i
├── internal/
│   ├── app/                 # Başlatma ve graceful shutdown
│   ├── auth/                # Oturum, parola, CSRF ve login lockout
│   ├── config/              # Ortam değişkeni kontratı
│   ├── httpapi/             # Router, middleware ve HTTP handler'ları
│   ├── monitor/             # Host collector, anomaly ve alert engine
│   ├── notify/              # Telegram outbox, bildirim durumu ve zamanlama
│   ├── recovery/            # Arka plan döngülerinde panic koruması
│   └── store/               # DuckDB migration ve sorguları
├── web/                     # Binary içine gömülen UI dosyaları
├── Dockerfile
└── docker-compose.yml
```

İstek akışı:

```mermaid
flowchart LR
    Browser["Browser UI"] --> API["cmd/api + internal/httpapi"]
    API --> Auth["internal/auth"]
    API --> Monitor["internal/monitor"]
    Auth --> DB[("DuckDB")]
    Auth -. Giriş reddi .-> Notify["internal/notify"]
    Monitor -. Ölçüm ve kurallar .-> Notify
    Notify --> DB
    Notify -. Etkinse .-> Telegram["Telegram Bot API"]
    Monitor --> DB
    Monitor --> Host["/proc · /sys · host root"]
    Monitor -. opt-in .-> Docker["Docker Engine API"]
```

## Auth modeli

- Tarayıcı yalnızca rastgele, opaque bir `sentinel_session` cookie’si alır.
- Cookie `HttpOnly` ve `SameSite=Strict` olarak ayarlanır.
- Sunucuda session token’ın kendisi değil SHA-256 özeti tutulur.
- Oturum gerektiren yazma istekleri oturuma bağlı `X-CSRF-Token` ister.
- Aynı IP'den beş hatalı girişten sonra, kullanıcı adından bağımsız olarak
  15 dakika kilit uygulanır. Kilit restart sonrası da korunur; süresi dolunca
  veya başarılı girişte hata sayacı sıfırlanır.
- Aynı anda bir giriş işlemi yürütülür; diğer girişler kuyrukta bekletilmeden
  `429` alır. Tüm IP'ler için toplam parola kontrol bütçesi ilk anda 10 denemedir,
  her 3 saniyede bir deneme yenilenir (sürekli trafikte dakikada 20).
  Bu kısa süreli toplam bütçe restart ile sıfırlanır.
- Limit yanıtları `Retry-After` başlığında bekleme süresini saniye olarak verir.
  Süresi dolmuş ve bir günden eski giriş denemeleri saatlik temizlenir.
- Parola bcrypt ile hashlenir.
- Parola uzunluğu 8 karakter ile bcrypt sınırı olan 72 byte arasındadır.
- Parola değişimi ve [kullanıcının tüm oturumlarının iptali](assessment.md#s03-parola-değişimi-ve-oturum-iptali)
  tek işlemde kaydedilir. Bu sırada gelen giriş isteği bir saniyelik `Retry-After` ile `429` alabilir.
- Çıkış yalnız mevcut oturumu iptal eder. Silme hatasında çerez temizlenir,
  sunucu oturumu bellekte engeller ve saatlik bakımda veya normal kapanışta
  silmeyi tekrar dener. Silme tamamlanmadan süreç sonlanırsa oturumun süresi
  dolana kadar yeniden kullanılma riski vardır.
- `GET /healthz` ve `POST /api/auth/login` oturum istemez. Panel ve diğer
  API uçları oturum gerektirir. [Rota testi](../internal/httpapi/routes_test.go)
  yeni rotaları da bu kurala göre sınar.

`AUTH_COOKIE_SECURE=true` yalnızca servis gerçekten HTTPS üzerinden
yayınlanıyorsa kullanılmalıdır. Sentinel’i ağ üzerinden HTTP ile açmayın; HTTPS
reverse proxy arkasında tutun.

## API

| Method | Route | Auth | Açıklama |
|---|---|---|---|
| `GET` | `/healthz` | Hayır | Veritabanı ve son host ölçümü |
| `POST` | `/api/auth/login` | Hayır | Oturum aç |
| `GET` | `/api/auth/me` | Evet | Kullanıcı + CSRF token |
| `POST` | `/api/auth/logout` | Evet + CSRF | Oturumu kapat |
| `POST` | `/api/auth/password` | Evet + CSRF | Parola değiştir |
| `GET` | `/api/metrics/realtime` | Evet | Son host snapshot |
| `GET` | `/api/metrics/history?range=1h` | Evet | `1h`, `6h`, `24h`, `7d` |
| `GET` | `/api/metrics/summary` | Evet | Rolling baseline |
| `GET` | `/api/anomalies` | Evet | Anomaly geçmişi |
| `GET` | `/api/alerts/rules` | Evet | Eşik kuralları ve etkinlik durumları |
| `GET` | `/api/alerts/events` | Evet | Alert geçmişi |
| `GET` | `/api/logs` | Evet | Olay geçmişi |
| `POST/DELETE` | `/api/logs` | Evet + CSRF | Olay ekle veya geçmişi temizle |
| `GET` | `/api/system/details` | Evet | Process, port, kernel |
| `GET` | `/api/system/services` | Evet | Allowlist'teki systemd servislerinin cache'li status bilgisi |
| `GET` | `/api/system/services/{unit}/logs` | Evet | Allowlist'teki tek servis için on-demand journal özeti |
| `GET` | `/api/notifications/telegram` | Evet | Telegram durumu |
| `POST` | `/api/notifications/telegram/test` | Yönetici + CSRF | 202 isteğin kabul edildiğini gösterir. Teslimat ayrıca izlenir. |
| `GET` | `/api/containers` | Evet | Opsiyonel container snapshot'ı |
| `PUT` | `/api/containers/settings` | Evet + CSRF | Container ölçüm aralığını değiştirir |
| `GET` | `/api/export/*.csv` | Evet | `metrics`, `anomalies`, `alerts` veya `logs` |

## Sağlık kontrolü

[GET /healthz](../internal/httpapi/server.go#L145) `SELECT 1` sorgusunu ve son host
ölçümünü kontrol eder. Docker imajındaki `sentinel healthcheck` aynı yolu çağırır.

| Yanıt | Anlamı |
|---|---|
| `503 database unavailable` | İki saniye süre tanınan veritabanı kontrolü başarısız oldu. |
| `503 telemetry unavailable` | İlk örnek gelmedi, ölçüm 90 saniyeden eski, saat 5 saniyeden fazla ileride veya son örnek kaydedilemedi. |
| `200 OK` | Veritabanı sorgusu ve son host örneği kontrolleri geçti. |

Kısmi sensör kaybı, Docker, systemd ve Telegram hataları tek başına 503 üretmez.
Host ölçümü, container ve Telegram döngülerindeki panic süreci kapatmaz.
Yığın bilgisi her döngü için dakikada en fazla bir kez `recovered from panic`
ile loglanır. Host ölçümü sürekli başarısız olursa son örnek eskir ve
`503 telemetry unavailable` döner.
Eksik alanlar için `/api/metrics/realtime` yanıtındaki `unavailable` listesini
ve ilgili panel kartını kontrol et.

## Ölçümler ve geçmiş

Host toplayıcısı açılışta ve ardından her 30 saniyede bir çalışır. Docker
toplayıcısının zamanlayıcısı ayrıdır. [Geçmiş sorgusu](../internal/store/telemetry.go#L38)
her zaman dilimindeki geçerli değerlerin ortalamasını verir.

| Seçilen aralık | Gruplama süresi |
|---|---|
| 1 saat | 10 saniye |
| 6 saat | 1 dakika |
| 24 saat | 5 dakika |
| 7 gün | 30 dakika |

Gruplama ölçüm sıklığını artırmaz. Eksik işaretlenen ölçümler SQL `NULL` olarak saklanır.
Bir dilimdeki bütün değerler eksikse o alan grafikte boş gösterilir. Hiç örnek
olmayan dilimler sorguda satır üretmez.

**Performance** grafiğinde `1h` seçiliyken panel her 30 saniyede bir canlı
ölçümü ekler ve beş dakikada bir geçmişi yeniden okur. Aynı zaman damgası
yalnız bir kez sayılır. Canlı ölçüm varsa karşılık gelen 10 saniyelik geçmiş
dilimi ayrıca çizilmez. `6h`, `24h` ve `7d` için panel sırasıyla 1, 5 ve
30 dakikada bir geçmişi yeniler. Grafikteki zamanlar tarayıcının yerel saatidir.

Canlı ölçümde `unavailable` listesindeki `network` hem toplamları hem hızları,
`network_rate` yalnız ağ hızlarını, `disk_io` disk hızlarını geçersiz kılar.
İlk okumada, kesintiden sonra, cihaz kümesi değiştiğinde veya sayaç gerilediğinde
ilgili hız için iki karşılaştırılabilir örnek beklenir. Bu sırada sayısal
alanlardaki sıfırları ölçüm olarak kullanma. Geçmiş yalnız hızları sakladığı
için ağ hızı olmayan dilimler eskisi gibi `network` ile işaretlenir.

Linux'ta disk I/O hostun `/sys/block` altında `device` bağlantısı olan ana
disklerinden alınır. Disk bölümleri ve yazılımsal katmanlar ayrıca toplanmaz.
Uygun disk bulunamazsa hız boş kalır. Bağlama noktalarının kapasitesi ayrı
ölçülür. Önceki sürümün kaydettiği hızlar değişmez.

Ağ kartı alış ve gönderim hızlarıyla arayüzlerin birikimli bayt sayaçlarını
gösterir. Sayaçlar arayüz yeniden oluşturulduğunda sıfırlanabilir. Linux'ta
otomatik seçim donanıma bağlı ağ kartlarını toplar. [NETWORK_INTERFACES](configuration.md)
doluysa yalnız seçilen arayüzler kullanılır. Kapsam değiştiğinde birikimli
toplamlar değişebilir. Bu toplamlar internet faturası ölçümü için uygun değildir.
[Kesintiler hız hesabını etkileyebilir](assessment.md#s07-sayaç-kesintisi-ve-hız-hesabı).

`HOST_PROC` ayarlandığında ağ sayaçları ve dinleyen TCP portları host PID 1
ağ alanından okunur. Bu veriler alınamazsa container sayaçlarına geçilmez.
Portun sahibi belirlenemediğinde süreç adı bilinmiyor olarak gösterilir.
Sistem ayrıntıları 60 saniye önbellekte tutulur.

## Systemd servis gözetimi

Panel yalnız açıkça seçilen `.service` unit'lerini salt-okunur olarak sorgular;
start, stop veya restart endpoint'i sunmaz. Örneğin:

```env
SYSTEMD_UNITS=fail2ban.service,ssh.service,docker.service
SYSTEMD_LOG_LINES=8
```

Services bölümü active/failed durumu, enable durumu, `Restart=` politikası ve
mevcut systemd manager oturumundaki restart sayısını gösterir. Status sorgusu
60 saniye cache'lenir. Son journal kayıtları yalnız servis kartındaki alan
açıldığında ayrı endpoint'ten okunur. Doğrudan hostta çalıştırıldığında
`systemctl` ve `journalctl` PATH'te olmalıdır. Docker imajı bu araçları içerir.
[Komut çalıştırıcısı](../internal/monitor/systemd.go#L87) varsa host kökü
altındaki D-Bus yolunu seçer. İmajda `/run/systemd/system` host kökündeki
dizine bağlanır. Gerekirse [journal grubunu](configuration.md#mevcut-docker-kurulumunu-taşıma)
ayarla. Journal sorgusu `HOST_ROOT` ayarlıysa `--root`
kullanır. Erişilemeyen durumlar panelde kullanılamıyor olarak gösterilir.

## Container telemetrisi

Container ölçümleri varsayılan olarak kapalıdır. Compose ile etkinleştirmek
için kısıtlı proxy gerekir. [Container rehberi](container-metrics.md) erişim
seçeneklerini, toplama aralığını, kapasite sınırlarını ve eksik veri davranışını açıklar.

## Oturum ve CSRF

Yerel test ortamında örnek giriş isteği

```bash
curl -c /tmp/sentinel.cookies \
  -H 'Content-Type: application/json' \
  -d '{"login":"admin","password":"YOUR_LONG_PASSWORD"}' \
  http://localhost:8000/api/auth/login
```

Giriş yanıtındaki `csrf_token`, oturum gerektiren `POST`/`PUT`/`DELETE` isteklerinde
`X-CSRF-Token` header’ı olarak gönderilir. Parolayı shell history’ye yazmamak
için gerçek kullanımda güvenli bir secret yöntemi tercih edin.

## Disk görünümü

Overview içindeki **Storage**, `/` ve `/mnt/block` gibi bağlı diskleri 30 saniyede bir
ayrı kartlarda gösterir. Ana disk **System disk**, `/mnt/block` **Block storage**
olarak adlandırılır; kullanım, toplam kapasite ve kullanılabilir alan öne çıkar.
`/boot`, `/boot/efi` ve `/efi` bölümleri açılır **System partitions** detayındadır. Linux'ta diskler
`HOST_PROC` tanımlıysa o dizindeki `1/mountinfo` üzerinden, aksi halde
`/proc/self/mountinfo` üzerinden keşfedilir. Compose kurulumunda kapasiteleri
`HOST_ROOT` altındaki karşılıklarından okunur.
`tmpfs`, sanal dosya sistemleri, container overlay'leri ve loop diskleri listelenmez.
Okunamayan veya Docker içinden doğru cihaza ulaşılmayan disk `Unavailable` görünür.
Disk sunucuda bağlıyken konteyneri oluşturun; sonradan eklenen mount görünmüyorsa
`docker compose up -d --force-recreate sentinel` ile yeniden oluşturun.

**Root disk** kartı, geçmiş grafikler ve paneldeki disk alarm geçmişi
`/` diskine aittir. Genel sağlık göstergesi ek diskleri de dikkate alır.
Telegram aynı eşiği ek disklere de uygular. [Kısmi disk hatası](assessment.md#s11-ek-disk-alarmlarının-bağımsızlığı)
bu bildirimleri etkileyebilir.

## Kalite kontrolleri

[Geliştirme rehberi](development.md#kapsama-göre-kontroller) yerel kontrolleri
ve [CI](../.github/workflows/ci.yml) kapsamını açıklar. Çalışan kurulumdaki
ölçümler için [Linux kontrol listesini](linux-validation.md) kullan.

## Veri saklama

- Metrics: 30 gün
- Anomalies: 30 gün
- Alert events: 30 gün
- System events/logs: 7 gün
- Container stdout/stderr logu: Docker `json-file`, en fazla 3 × 10 MB
- Süresi biten sessions: saatlik temizlenir

`data/`, `metrics.db`, DuckDB WAL dosyaları, `.env` ve binary çıktıları Git’e
alınmaz.
