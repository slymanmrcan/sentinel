# Ortam değişkenleri

[Quick start'a dön](../README.md#quick-start-kendi-linux-sunucuna-kurulum) ·
[Örnek dosya](../.env.example) · [Telegram rehberi](telegram.md)

İlk kurulumda `.env.example` dosyasını `.env` olarak kopyala. `.env` Git tarafından
yok sayılır. Uygulama çalışma dizinindeki `.env` dosyasını başlangıçta okur;
süreç ortamında zaten tanımlı değişkenler dosyadaki değerlerden önceliklidir.

Docker Compose, `.env` değerlerini `docker-compose.yml` içindeki `environment`
listesi üzerinden container'a aktarır. Dosyanın kendisi container'a bağlanmaz.
Shell'de export edilmiş değerler Compose'da da `.env` değerlerini geçersiz kılabilir.

Değişiklikten sonra:

```sh
docker compose config --quiet
docker compose up -d --build --force-recreate sentinel
```

Yalnız `docker compose restart` yeni ortamı yüklemez. Yerel binary'yi kullanıyorsan
süreci yeniden başlat. `docker compose config` komutunu `--quiet` olmadan
çalıştırmak parola ve token değerlerini çıktıya dahil edebilir.

## İlk kurulum ve oturum

Tablolardaki varsayılanlar kodun varsayılanlarıdır; `.env` içine yazılan değerler
bunların yerine geçer.

| Değişken | Varsayılan | Kullanım |
|---|---|---|
| `ADMIN_LOGIN` | `admin` | Kullanıcı adı; küçük harfe dönüştürülür. |
| `ADMIN_NAME` | `Sentinel Admin` | Görünen ad. |
| `ADMIN_PASSWORD` | boş | İlk açılışta gerekli: en az 8 karakter, en fazla 72 byte. Doluysa her açılışta admin hesabını senkronlar. |
| `AUTH_COOKIE_SECURE` | `false` | Tarayıcı HTTPS ile bağlanıyorsa `true`; yerel HTTP için `false`. |
| `AUTH_SESSION_TTL` | `12h` | Oturum süresi; `15m`–`720h`. |
| `AUTH_ALLOWED_ORIGINS` | boş | Virgülle ayrılmış tarayıcı origin'leri; ör. `https://sentinel.example.com`. Path/query ekleme. |
| `TRUST_PROXY_HEADERS` | `false` | Yalnız güvenilir proxy/ağ istemcileri erişebiliyorsa aç. Giriş limitlerinde en sağdaki `X-Forwarded-For` IP'sini kullanır. |

`ADMIN_PASSWORD` boşken mevcut admin hesabı değiştirilmez. Panelden değiştirdiğin
parolanın restart sonrası korunması için bu değeri boş bırak. Kurtarma/reset için
tekrar doldurup yeniden başlat; parola değişirse mevcut oturumlar kapatılır.

Eski kurulumlarda `ADMIN_EMAIL` ve `AUTH_USER`, `ADMIN_LOGIN` boşsa;
`AUTH_PASSWORD`, `ADMIN_PASSWORD` boşsa fallback olarak okunur. Compose yalnızca
`ADMIN_EMAIL` eski değişkenini aktarır; container kurulumu için `ADMIN_LOGIN` ve
`ADMIN_PASSWORD` kullan. Shell'de eski `AUTH_PASSWORD` tanımlıysa yerel çalışmada
`ADMIN_PASSWORD` değerini boşaltmak tek başına parola senkronlamasını kapatmaz.

## Docker ve host ölçümleri

| Değişken | Kod varsayılanı | Compose / açıklama |
|---|---|---|
| `DOCKER_GID` | yok | Yalnız Compose kullanır. Linux sunucuda `stat -c '%g' /var/run/docker.sock` çıktısını yaz. Örnek dosyada bilerek boş bırakılmıştır. |
| `PORT` | `8000` | Compose sabit `8000` geçirir; `.env` üzerinden değiştirilmez. |
| `DB_PATH` | `metrics.db` | Compose sabit `/data/metrics.db` geçirir; hostta `./data` içinde kalıcıdır. |
| `HOST_PROC` | boş | Compose: `/host/proc`. Host PID 1 ağ sayaçları ve disk keşfi için kullanılır. |
| `HOST_SYS` | boş | Compose: `/host/sys`. |
| `HOST_ROOT` | boş | Compose: `/host/root`. Host disk kapasitesi ve systemd/journal erişimi. |
| `NETWORK_INTERFACES` | boş | Boşsa tüm arayüzler toplanır. Belirli arayüzler için ör. `eth0,ens3`; gerçek isimleri hostta `ip -br link` ile bul. |
| `CONTAINER_METRICS_ENABLED` | `false` | Docker container ölçümlerini açar. |
| `CONTAINER_COLLECTION_INTERVAL` | `30s` | `15s`, `30s`, `45s`, `1m`, `2m`. Panelde kaydedilen seçim restart sonrası bu başlangıç değerinin önüne geçer. |
| `CONTAINER_API_URL` | boş | Korumalı HTTP(S) Docker API proxy adresi. Boşsa Unix socket kullanılır. URL içinde kullanıcı/parola, query veya fragment kabul edilmez. |
| `DOCKER_SOCKET` | `/var/run/docker.sock` | API URL boşken kullanılan socket yolu. Farklı yol için Compose mount'unu da eşleştir. |
| `SYSTEMD_UNITS` | boş | En fazla 20 `.service` adı; ör. `fail2ban.service,ssh.service`. Sunucudaki gerçek unit adlarını seç. |
| `SYSTEMD_LOG_LINES` | `8` | Servis başına son journal satırları; `1`–`50`. |

Ağ sayaçları bridge, veth ve loopback trafiğini de içerebilir; ISP faturası ölçümü
değildir. Seçilen bir ağ arayüzü bulunamazsa ölçüm kullanılamıyor olarak gösterilir.

Compose varsayılan olarak `docker.sock` bağlar. Container ölçümleri kapalı olsa da
mount devam eder; `:ro` Docker API yetkilerini kısıtlamaz. Kısıtlı API proxy'sine
geçersen socket mount'unu kaldır. [Container rehberi](container-metrics.md).

## HTTPS ve proxy

Quick start'ta public origin açıkça tanımlanır:

```dotenv
AUTH_COOKIE_SECURE=true
AUTH_ALLOWED_ORIGINS=https://sentinel.example.com
```

Origin tarayıcının gördüğü **şema + alan adı + varsa port** olmalıdır; Docker
servis adı veya URL path'i değildir. `AUTH_COOKIE_SECURE` yalnız cookie güvenliğini
yönetir, origin kontrolünün şemasını değiştirmez. Proxy `Host` başlığını koruyorsa
origin listesi boş bırakılabilir; upstream'e `Host: sentinel:8000` gibi farklı
bir değer gönderiyorsa public origin'i açıkça yaz.

Nginx Proxy Manager ile tek güvenilir proxy geçişinde:

```dotenv
TRUST_PROXY_HEADERS=true
```

Bu ayarı yalnız doğrudan erişim güvenilir proxy/ağ istemcileriyle sınırlıysa aç.
Standart NPM `X-Forwarded-For` sonuna bağlanan istemcinin IP'sini ekler; Sentinel
önceki, istemcinin ekleyebileceği adreslere güvenmez. Kapalıysa bütün ziyaretçiler
proxy IP'sini paylaşır; bir ziyaretçinin hatalı girişleri diğerlerini de kilitleyebilir.
NPM önünde CDN/başka proxy varsa gerçek istemci IP'sinin NPM'de güvenilir biçimde
çözüldüğünü doğrula. Özel NPM ayarları bu başlığın davranışını değiştirebilir.

## Telegram

`TELEGRAM_ENABLED=false` olduğunda Telegram'a ait diğer ayarlar doğrulanmaz;
bildirim çalışanları ve SSH journal taraması başlatılmaz. Açıldığında token ve
sayısal chat ID gereklidir. [Kurulum, test ve bildirim davranışı](telegram.md).

| Değişken | Varsayılan | Kullanım / sınır |
|---|---|---|
| `TELEGRAM_ENABLED` | `false` | Bildirimleri açar. |
| `TELEGRAM_BOT_TOKEN` | boş | BotFather token'ı; yalnız sunucuda tutulur. |
| `TELEGRAM_CHAT_ID` | boş | Sayısal sohbet kimliği; gruplarda negatif olabilir. |
| `TELEGRAM_TIMEZONE` | `Europe/Istanbul` | Geçerli IANA saat dilimi. |
| `TELEGRAM_SUMMARY_TIMES` | `09:00,15:00,21:00` | En fazla 6 benzersiz `HH:MM`. Açıkça boş bırakmak günlük özetleri kapatır. |
| `TELEGRAM_ALERT_HOLD` | `2m` | CPU dışındaki metrikler için alarm/toparlanma beklemesi; `30s`–`1h`. |
| `TELEGRAM_RECOVERY_MARGIN` | `5` | CPU dışı eşiklerden düşülecek yüzde puanı; `1`–`30`. |
| `TELEGRAM_CPU_WARNING` | `35` | Uyarı tabanı (%); `1`–`99`. |
| `TELEGRAM_CPU_MULTIPLIER` | `3` | Normal düşük yük medyanına uygulanacak çarpan; `2`–`10`. |
| `TELEGRAM_CPU_WARNING_HOLD` | `5m` | Uyarı beklemesi; `30s`–`1h`. |
| `TELEGRAM_CPU_CRITICAL` | `80` | Kritik eşik (%); `2`–`100`. |
| `TELEGRAM_CPU_CRITICAL_HOLD` | `2m` | Kritik beklemesi; `30s`–`1h`. |
| `TELEGRAM_CPU_RECOVERY` | `20` | Toparlanma eşiği (%); `0`–`98`. Toparlanma < uyarı < kritik olmalı. |
| `TELEGRAM_CPU_RECOVERY_HOLD` | `3m` | Toparlanma beklemesi; `30s`–`1h`. |
| `TELEGRAM_BRUTE_WINDOW` | `5m` | Başarısız giriş sayma penceresi; `1m`–`1h`. |
| `TELEGRAM_BRUTE_THRESHOLD` | `5` | Pencere içindeki ret eşiği; `3`–`1000`. |
| `TELEGRAM_SSH_ENABLED` | `false` | İsteğe bağlı OpenSSH journal takibi; `journalctl` ve okuma izni gerekir. |
