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
    Monitor --> DB
    Monitor --> Host["/proc · /sys · host root"]
    Monitor -. opt-in .-> Docker["Docker Engine API"]
```

## Auth modeli

- Tarayıcı yalnızca rastgele, opaque bir `sentinel_session` cookie’si alır.
- Cookie `HttpOnly` ve `SameSite=Strict` olarak ayarlanır.
- Sunucuda session token’ın kendisi değil SHA-256 özeti tutulur.
- Yazma istekleri session’a bağlı `X-CSRF-Token` ister.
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
- Parola değişimi kullanıcının tüm aktif oturumlarını kapatır.
- `/healthz` public; dashboard ve `/api/*` auth korumalıdır.

`AUTH_COOKIE_SECURE=true` yalnızca servis gerçekten HTTPS üzerinden
yayınlanıyorsa kullanılmalıdır. Sentinel’i ağ üzerinden HTTP ile açmayın; HTTPS
reverse proxy arkasında tutun.

## API

| Method | Route | Auth | Açıklama |
|---|---|---|---|
| `GET` | `/healthz` | Hayır | DB + telemetry freshness |
| `POST` | `/api/auth/login` | Hayır | Oturum aç |
| `GET` | `/api/auth/me` | Evet | Kullanıcı + CSRF token |
| `POST` | `/api/auth/logout` | Evet + CSRF | Oturumu kapat |
| `POST` | `/api/auth/password` | Evet + CSRF | Parola değiştir |
| `GET` | `/api/metrics/realtime` | Evet | Son host snapshot |
| `GET` | `/api/metrics/history?range=1h` | Evet | `1h`, `6h`, `24h`, `7d` |
| `GET` | `/api/metrics/summary` | Evet | Rolling baseline |
| `GET` | `/api/anomalies` | Evet | Anomaly geçmişi |
| `GET` | `/api/alerts/rules` | Evet | Aktif threshold kuralları |
| `GET` | `/api/alerts/events` | Evet | Alert geçmişi |
| `GET/POST/DELETE` | `/api/logs` | Evet | Event akışı |
| `GET` | `/api/system/details` | Evet | Process, port, kernel |
| `GET` | `/api/system/services` | Evet | Allowlist'teki systemd servislerinin cache'li status bilgisi |
| `GET` | `/api/system/services/{unit}/logs` | Evet | Allowlist'teki tek servis için on-demand journal özeti |
| `GET` | `/api/notifications/telegram` | Evet | Telegram durumu |
| `POST` | `/api/notifications/telegram/test` | Evet + CSRF | Test bildirimini kuyruğa alır |
| `GET` | `/api/containers` | Evet | Opsiyonel container snapshot'ı |
| `PUT` | `/api/containers/settings` | Evet + CSRF | Container ölçüm aralığını değiştirir |
| `GET` | `/api/export/*.csv` | Evet | CSV export |

Network kartı anlık inbound/outbound hızını ve host açılışından beri biriken
inbound, outbound ve toplam byte sayaçlarını gösterir. Bu host seviyesinde tüm
ağ arayüzlerinin toplamıdır; bridge, veth ve loopback trafiğini içerebileceği
için internet sağlayıcısı fatura ölçümü olarak değerlendirilmemelidir.
`NETWORK_INTERFACES=eth0,wlan0` gibi açık bir liste verilerek hangi sayaçların
dahil olacağı sınırlandırılabilir.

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
`systemctl` ve `journalctl` PATH'te olmalıdır. Docker image bu araçları içerir;
Compose kurulumu mevcut read-only host root mount'u üzerinden host system bus
ve journal'ını okur. Erişim yoksa
API boş/yanıltıcı durum üretmek yerine özelliği `unavailable` olarak işaretler.

## Container telemetrisi

Container görünümü aynı dashboard içinde ayrı bir bölümdür ve varsayılan olarak
kapalıdır. En güvenli tercih, sadece gerekli read-only route'ları açan,
kimlik doğrulamalı ve ağ ile sınırlandırılmış bir Docker API proxy'sidir:

```env
CONTAINER_METRICS_ENABLED=true
CONTAINER_API_URL=http://docker-metrics-proxy:2375
```

Doğrudan `/var/run/docker.sock` bağlantısı da desteklenir. Mevcut Compose dosyası
socket'i bağlar; bu erişim host üzerinde yüksek yetki verir. Kısıtlı HTTP proxy'ye
geçerseniz socket mount'unu kaldırın. Ayrı bir override dosyası gerekmez.
Kurulum ve ölçüm anlamları için [container metrics rehberine](container-metrics.md) bakın.

Header'daki interval seçici `15s`, `30s`, `45s`, `1m` ve `2m` seçeneklerini
gerçek collector timer'ına uygular. Seçim DuckDB'ye kaydedilir ve restart sonrası
korunur; `.env` değeri yalnız henüz kayıtlı bir UI seçimi yokken başlangıç
varsayılanıdır.

Cookie ve CSRF ile örnek:

```bash
curl -c /tmp/sentinel.cookies \
  -H 'Content-Type: application/json' \
  -d '{"login":"admin","password":"YOUR_LONG_PASSWORD"}' \
  http://localhost:8000/api/auth/login
```

Login response içindeki `csrf_token`, `POST`/`PUT`/`DELETE` isteklerinde
`X-CSRF-Token` header’ı olarak gönderilir. Parolayı shell history’ye yazmamak
için gerçek kullanımda güvenli bir secret yöntemi tercih edin.

## Disk görünümü

Overview içindeki **Storage**, `/` ve `/mnt/block` gibi bağlı diskleri 30 saniyede bir
ayrı kartlarda gösterir. Ana disk **System disk**, `/mnt/block` **Block storage**
olarak adlandırılır; kullanım, toplam kapasite ve kullanılabilir alan öne çıkar.
`/boot`, `/boot/efi` ve `/efi` bölümleri açılır **System partitions** detayındadır. Linux'ta `HOST_PROC/1/mountinfo` üzerinden
diskler keşfedilir; kapasiteleri `HOST_ROOT` altındaki karşılıklarından okunur.
`tmpfs`, sanal dosya sistemleri, container overlay'leri ve loop diskleri listelenmez.
Okunamayan veya Docker içinden doğru cihaza ulaşılmayan disk `Unavailable` görünür.
Disk sunucuda bağlıyken konteyneri oluşturun; sonradan eklenen mount görünmüyorsa
`docker compose up -d --force-recreate sentinel` ile yeniden oluşturun.

**Root disk /** kartı, geçmiş grafikler ve mevcut disk alarm kuralları `/` diskine
aittir. Ek diskler canlı listede gösterilir; disk bazlı geçmiş ve alarm kuralı
henüz tutulmaz. Canlı genel sağlık göstergesi ek disklerin doluluğunu da dikkate alır.

## Kalite kontrolleri

```bash
make test
make vet
make build
docker compose config --quiet
```

CI her push/PR için format, race detector, coverage, vet, Go build ve Docker
image build kontrollerini çalıştırır. Gerçek Linux host ve Docker karşılaştırma
adımları [Linux validation checklist](linux-validation.md) içinde yer alır.

`make vulncheck` güncel vulnerability verisi için ağ erişimi ister.

## Veri ve retention

- Metrics: 30 gün
- Anomalies: 30 gün
- Alert events: 30 gün
- System events/logs: 7 gün
- Süresi biten sessions: saatlik temizlenir

`data/`, `metrics.db`, DuckDB WAL dosyaları, `.env` ve binary çıktıları Git’e
alınmaz.

## Telemetry correctness

- Docker inventory includes stopped containers. Stopped/paused/restarting items
  remain visible without stats requests. A failed stats request marks only that
  container unavailable; totals are withheld when incomplete. CPU is unavailable
  until two valid samples exist. Metadata remains visible beyond the 64-running-
  container stats budget. Removed containers are not a persistent expected-service
  inventory; intentionally stopped jobs can also appear as not running.
- Host and Docker collection run independently. Host data older than 90 seconds
  is stale; `/healthz` returns 503 before the first sample, on stale collection or
  on failed metric persistence. Partial optional sensors do not fail healthchecks.
- Valid fields in partial samples are retained. Missing fields are SQL NULL,
  excluded from statistical baselines, and shown as gaps in charts. Other valid
  metrics continue to trigger alerts. Persistence failures are logged; writing an
  alert to a full/unavailable database cannot be guaranteed.
- With `HOST_PROC` set to a host proc mount, counters and TCP listeners explicitly
  use the host PID 1 network namespace. They never silently fall back to the
  container namespace. Without it, native OS readers are used. Unreadable socket
  ownership is shown as unknown. System details share a 60-second cache.
- `NETWORK_INTERFACES` remains an explicit selector. Empty means the sum of all
  interfaces, including bridges/veth/loopback, not ISP traffic. A missing selected
  interface marks the measurement unavailable.

See [Linux validation](linux-validation.md) for deployment comparisons.
