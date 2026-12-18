# Ortam değişkenleri

[Quick start'a dön](README.tr.md#quick-start-kendi-linux-sunucuna-kurulum) ·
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
| `TRUST_PROXY_HEADERS` | `false` | Yalnızca [proxy zincirini doğruladıktan](#https-ve-proxy) sonra aç. İstemci IP ve origin denetimini etkiler. |

`ADMIN_PASSWORD` ve eski `AUTH_PASSWORD` boşken mevcut admin hesabı değiştirilmez. Panelden değiştirdiğin
parolanın restart sonrası korunması için bu değeri boş bırak. Kurtarma/reset için
tekrar doldurup yeniden başlat. Parola değişimi ve [oturum iptali](assessment.md#s03-parola-değişimi-ve-oturum-iptali)
aynı işlemde kaydedilir. Yalnızca ad veya giriş adı değişirse oturumlar korunur.

Eski kurulumlarda `ADMIN_EMAIL` ve `AUTH_USER`, `ADMIN_LOGIN` boşsa;
`AUTH_PASSWORD`, `ADMIN_PASSWORD` boşsa fallback olarak okunur. Compose yalnızca
`ADMIN_EMAIL` eski değişkenini aktarır; container kurulumu için `ADMIN_LOGIN` ve
`ADMIN_PASSWORD` kullan. Shell'de eski `AUTH_PASSWORD` tanımlıysa yerel çalışmada
`ADMIN_PASSWORD` değerini boşaltmak tek başına parola senkronlamasını kapatmaz.

## Docker ve host ölçümleri

| Değişken | Kod varsayılanı | Compose / açıklama |
|---|---|---|
| `JOURNAL_GID` | yok | Yalnız Compose kullanır. Gerekiyorsa hosttaki `systemd-journal` grubunun sayısal kimliği. Boş bırakınca ek grup yetkisi verilmez. |
| `PORT` | `8000` | Compose sabit `8000` geçirir; `.env` üzerinden değiştirilmez. |
| `DB_PATH` | `metrics.db` | Compose sabit `/data/metrics.db` geçirir; hostta `./data` içinde kalıcıdır. |
| `HOST_PROC` | boş | Compose: `/host/proc`. Host PID 1 ağ sayaçları ve disk keşfi için kullanılır. |
| `HOST_SYS` | boş | Compose: `/host/sys`. |
| `HOST_ROOT` | boş | Compose: `/host/root`. Host disk kapasitesi ve systemd/journal erişimi. |
| `NETWORK_INTERFACES` | boş | Linux'ta boşsa donanıma bağlı ağ kartları seçilir. Doluysa yalnız belirtilen arayüzler ölçülür. Örnek olarak `eth0,ens3` kullanılabilir. Gerçek isimleri hostta `ip -br link` ile bul. |
| `CONTAINER_METRICS_ENABLED` | `false` | Docker container ölçümlerini açar. |
| `CONTAINER_COLLECTION_INTERVAL` | `30s` | `15s`, `30s`, `45s`, `1m`, `2m`. Panelde kaydedilen seçim restart sonrası bu başlangıç değerinin önüne geçer. |
| `CONTAINER_API_URL` | boş | Compose ile Docker ölçümleri için gerekli [kısıtlı proxy adresi](container-metrics.md#docker-api-erişimi). Doğrudan HTTP(S) adresini ver. Yönlendirme izlenmez. |
| `DOCKER_SOCKET` | `/var/run/docker.sock` | Yerel binary, API adresi yoksa bu yolu kullanır. `disabled` soketi devre dışı bırakır. Compose bu değeri `disabled` olarak sabitler. |
| `SYSTEMD_UNITS` | boş | En fazla 20 `.service` adı; ör. `fail2ban.service,ssh.service`. Sunucudaki gerçek unit adlarını seç. |
| `SYSTEMD_LOG_LINES` | `8` | Servis başına son journal satırları; `1`–`50`. |

Linux'ta otomatik seçim `/sys/class/net` altında `device` bağlantısı arar.
Docker bridge, veth ve loopback varsayılan kapsamın dışında kalır. Yalnız
sanal arayüzleri olan sistemlerde listeyi açıkça belirt. Otomatik seçim
sonuç vermezse veya listedeki bir arayüz eksikse ağ verisi kullanılamaz.
Diğer işletim sistemlerinde boş liste tüm arayüzleri kapsar.

### Mevcut Docker kurulumunu taşıma

**Çalışan sürümü durdurmadan önce** [Linux referansını](linux-validation.md)
kaydet. Docker ölçümleri açıksa kısıtlı proxy'yi ve iki okuma iznini doğrula.
`CONTAINER_API_URL` olmadan yalnız Docker ölçümleri kullanılamaz.
Eski `DOCKER_GID` ayarı artık kullanılmıyor.

Servis günlükleri veya Telegram SSH takibi için `getent group systemd-journal | cut -d: -f3`
çıktısını kontrol et. Gerekiyorsa bu sayıyı `JOURNAL_GID` olarak ayarla.
Bu grup tüm sistem günlüğüne okuma izni verebilir. Docker grubunu veya
`0` kullanma. Hostta `65532` kimliklerinin ayrıcalıklı bir hesaba veya
gruba ait olmadığını kontrol et. Rootless Docker veya kullanıcı eşlemesi
varsa dizinin sahibi için eşlenmiş host kimliklerini kullan.

Kesintiyi kısa tutmak için imajı mevcut sürüm çalışırken hazırla. Çalışan
imajın kimliğini ve eski ayarları geri dönüş için sakla.

```sh
docker compose config --quiet
docker compose build sentinel
```

### DuckDB için Permission denied

`/data/metrics.db` açılamıyorsa önce çalışan veya durmuş container'ın
kullanıcısını ve gerçek veri dizinini kontrol et.

```sh
docker inspect sentinel --format '{{.Config.User}} {{range .Mounts}}{{if eq .Destination "/data"}}{{.Source}} rw={{.RW}}{{end}}{{end}}'
sudo stat -c '%u:%g %a %n' ./data ./data/metrics.db
```

Standart Linux Docker'da yeni kullanıcı `65532:65532` ve bağlanan kaynak bu
projenin yalnız Sentinel'e ayrılmış `./data` dizini olmalı. `rw=false`, farklı
kaynak, rootless Docker veya kullanıcı eşlemesi varsa bu komutları uygulama.
Eski sürümden geçişte durdurulacak container hâlâ root olabilir.

**Planlı bakım sırasında** `docker compose stop sentinel` ile Sentinel'i durdur.
`./data` dizininin tamamını izinleriyle yedekle ve yedeği doğrula.
Mevcut [WAL dosyasını](https://www.duckdb.org/docs/current/operations_manual/footprint_of_duckdb/files_created_by_duckdb)
silme. Yalnızca dizinin ve DuckDB dosyalarının izinlerini değiştir.

```sh
(
  set -eu
  test -d ./data
  test ! -L ./data
  sudo test -f ./data/metrics.db
  sudo test ! -L ./data/metrics.db
  sudo chmod 0700 ./data
  sudo find ./data -maxdepth 1 -type f -links 1 \( -name metrics.db -o -name metrics.db.wal \) \
    -exec chmod 0600 {} + -exec chown 65532:65532 {} +
  sudo chown 65532:65532 ./data
)
```

Başarılıysa mevcut container için `docker compose start sentinel` yeterli.
Eski sürümden geçerken yeni imajı başlatmak için `docker compose up -d --no-build sentinel` kullan.

İlk örnek için 30 saniye tanı. `docker compose exec sentinel /app/sentinel healthcheck`
ile durumu kontrol et. Eski ölçümleri, iki yeni örneği, diskleri,
portları, Docker satırlarını ve etkin günlükleri [yeniden kontrol et](linux-validation.md).
Sağlık kontrolü tek başına isteğe bağlı özellikleri doğrulamaz. Geri dönüşte
önceki imajı, Compose dosyasını, ayarları ve özgün dizin izinlerini kullan.

Compose disk keşfi ve systemd için host kökünü salt okunur tutar.
Bu bağlantı [alt bağlama noktalarını da içerebilir](https://docs.docker.com/engine/storage/bind-mounts/#recursive-mounts).
Linux 5.12 öncesinde alt bağlamalar yazılabilir kalabilir. Hostta herkese
açık dosyalar ve izin verilen soketler hâlâ erişilebilir. Başlangıç denetimi
standart Docker soket yollarını kontrol eder. Özel daemon yollarının ve
ACL'lerin erişimini ayrıca doğrula. Korumalı dizinlerde kapasite, diğer
kullanıcıların portlarında süreç adı veya PID eksik olabilir.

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

Bu ayarı yalnızca doğrudan erişimi güvenilir proxy ile sınırladıktan ve
başlıkları doğruladıktan sonra aç. Aynı Docker ağındaki diğer istemcileri de
hesaba kat. Kapalıyken tek proxy arkasındaki ziyaretçiler aynı IP kilidini paylaşabilir.

- [İstemci IP](../internal/auth/auth.go#L326) için son `X-Forwarded-For`
  öğesi kullanılır. Eksik veya geçersizse bağlantı adresine dönülür. CDN
  varsa proxy'nin gerçek istemci adresini güvenilir biçimde belirlediğini doğrula.
- [Origin kontrolü](../internal/auth/auth.go#L283) güven açıkken
  `X-Forwarded-Host` ve `X-Forwarded-Proto` başlıklarının **ilk** öğelerini
  kullanır. Proxy bu alanları kendisi yazmalı. `AUTH_ALLOWED_ORIGINS` ek izin
  sağlar. Listede eşleşme yoksa istek adresiyle karşılaştırma devam eder.
  `Origin` yoksa bu kontrol geçer. Oturum gerektiren yazmalarda CSRF denetimi sürer.

### S04 salt okunur kontrol

Çalışan Sentinel'in ayarlarını sunucuda kontrol et. Aşağıdaki komutlar
origin değerini, parolaları ve diğer container adlarını göstermez.

```sh
docker exec sentinel sh -c '
  printf "TRUST_PROXY_HEADERS=%s AUTH_COOKIE_SECURE=%s\n" \
    "${TRUST_PROXY_HEADERS:-false}" "${AUTH_COOKIE_SECURE:-false}"
  if [ -n "${AUTH_ALLOWED_ORIGINS:-}" ]; then
    echo AUTH_ALLOWED_ORIGINS=set
  else
    echo AUTH_ALLOWED_ORIGINS=empty
  fi
'
docker inspect --format 'host_network={{eq .HostConfig.NetworkMode "host"}} networks={{len .NetworkSettings.Networks}} published_8000={{if index .NetworkSettings.Ports "8000/tcp"}}yes{{else}}no{{end}}' sentinel
docker network inspect --format 'driver={{.Driver}} members={{len .Containers}}' infra_net
```

- HTTPS için `AUTH_COOKIE_SECURE=true` olmalı. Origin tanımlıysa tarayıcıdaki
  adresle eşleştiğini yerinde doğrula. Nginx'te HTTPS yönlendirmesini ve HSTS durumunu kaydet.
- `published_8000=no` tek başına yeterli değildir. Sentinel'in bağlı olduğu
  [Docker ağlarında](https://docs.docker.com/engine/network/drivers/bridge/) hangi
  servislerin doğrudan erişebildiğini yerinde kontrol et. Üye sayısı güveni kanıtlamaz.
- Sentinel'e giden etkin [Nginx kurallarında](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_set_header)
  `Host`, `X-Forwarded-Host` ve `X-Forwarded-Proto` değerlerinin nasıl yazıldığını
  kontrol et. Son `X-Forwarded-For` öğesi gerçek istemciyi göstermeli. Önünde CDN
  varsa [gerçek IP ayarındaki güvenilir kaynakları](https://nginx.org/en/docs/http/ngx_http_realip_module.html#set_real_ip_from)
  ayrıca doğrula. Bu koşullar belirsizken başlık güvenini açma.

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
| `TELEGRAM_SSH_ENABLED` | `false` | OpenSSH journal takibi için okuma izni gerekir. [Debian 12 uyumluluk sorununu](assessment.md#s10-ssh-journal-takibi) kontrol et. |
