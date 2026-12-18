# Sentinel

[English](../README.md) · [Katkı rehberi](../CONTRIBUTING.md) · [Güvenlik bildirimi](../SECURITY.md)

Kendi sunucun için CPU, RAM, disk ve ağ izleme paneli. Go + DuckDB ile tek binary
olarak çalışır; web arayüzü dahildir. Docker container ölçümleri, systemd servis
gözetimi ve Telegram bildirimleri isteğe bağlıdır.

[Quick start](#quick-start-kendi-linux-sunucuna-kurulum) ·
[Ortam değişkenleri](configuration.md) ·
[Telegram](telegram.md)

**Mevcut kurulum için** [Üretim değerlendirmesi](assessment.md) ·
[Görev panosu](KANBAN.md) · [Sorun giderme](#sorun-giderme)

![Örnek verilerle Sentinel paneli ve son bir saatin performans grafiği](dashboard.png)

## Quick start: kendi Linux sunucuna kurulum

Bu adımlar repodaki Docker Compose kurulumu içindir. Linux sunucunda **Docker
Engine + Compose** ve **HTTPS reverse proxy** (ör. Nginx Proxy Manager) gerekir.
Go kurmana gerek yok; binary Docker içinde derlenir.

Compose sunucunun `8000` portunu dışarı açmaz. Proxy, Sentinel ile aynı
`infra_net` Docker ağında olmalı ve `sentinel:8000` adresine bağlanmalıdır.

### 1. Projeyi indir

```sh
git clone https://github.com/slymanmrcan/sentinel.git
cd sentinel
test -f .env || cp .env.example .env
chmod 600 .env
```

Mevcut kurulumda `.env` dosyanı örnekle ezme; aşağıdaki ayarları mevcut dosyana ekle.

### 2. Veri dizinini ve `.env` dosyasını hazırla

Sentinel artık `65532:65532` ile çalışır. Standart Linux Docker kurulumunda
yeni veri dizinini oluştur. Mevcut veriler için önce
[geçiş adımlarını](configuration.md#mevcut-docker-kurulumunu-taşıma) uygula.

```sh
test -e ./data || sudo install -d -m 0700 -o 65532 -g 65532 ./data
```

`.env` içinde kendi alan adını ve benzersiz parolanı kullan.

```dotenv
ADMIN_LOGIN=admin
ADMIN_PASSWORD='buraya-uzun-benzersiz-parolanı-yaz'
AUTH_COOKIE_SECURE=true
AUTH_ALLOWED_ORIGINS=https://sentinel.example.com
TRUST_PROXY_HEADERS=false
```

Parola en az 8 karakter, en fazla
72 byte olmalıdır. Tek tırnak `.env` içindeki `$` ve `#` gibi karakterlerin
olduğu gibi okunmasını sağlar; parolan tek tırnak içeriyorsa uygun şekilde kaçır.

**Nginx Proxy Manager** kullanıyorsan önce doğrudan erişimin güvenilir proxy
ile sınırlı olduğunu ve [iletilen başlıkları](configuration.md#https-ve-proxy)
doğrula. Ancak bu koşullarda `TRUST_PROXY_HEADERS=true` kullan. NPM önünde
Cloudflare veya başka bir proxy varsa gerçek istemci IP'sini ayrıca kontrol et.

İlk kurulumda Telegram ve container ölçümlerini kapalı, `SYSTEMD_UNITS` değerini
boş bırakabilirsin. `PORT`, `DB_PATH` ve host mount yollarını Compose zaten ayarlar.

> **Güncellemeden önce** Docker ölçümleri açıksa operatörün sağladığı
> [kısıtlı proxy adresini](container-metrics.md#docker-api-erişimi)
> `CONTAINER_API_URL` olarak ayarla. Servis veya SSH günlükleri için gerekirse
> `JOURNAL_GID` tanımla. Compose Docker grubunu ve doğrudan soketi kullanmaz.

### 3. Başlat ve HTTPS adresini bağla

```sh
docker network inspect infra_net >/dev/null 2>&1 || docker network create infra_net
docker compose config --quiet
docker compose up -d --build
```

HTTPS reverse proxy'ni de `infra_net` ağına bağla. Nginx Proxy Manager'da bir
**Proxy Host** oluştur:

| Alan | Değer |
|---|---|
| Domain Names | Kendi alan adın, ör. `sentinel.example.com` |
| Scheme | `http` (proxy → Sentinel) |
| Forward Hostname / IP | `sentinel` |
| Forward Port | `8000` |
| SSL | Geçerli sertifika seç/oluştur ve **Force SSL** aç |

Alan adının DNS kaydı proxy'nin bulunduğu sunucuya yönlenmelidir.
Tarayıcıda `https://sentinel.example.com` adresini aç ve `.env` içindeki admin
bilgileriyle giriş yap.

### 4. Çalıştığını kontrol et

```sh
docker compose ps
docker compose logs --tail=100 sentinel
docker compose exec sentinel /app/sentinel healthcheck
```

İlk ölçüm gelene kadar healthcheck başarısız olabilir; yaklaşık 30 saniye bekleyip
tekrar dene. Başarılı healthcheck çıkış kodu `0` döndürür. Kalıcı ölçüm veya
veritabanı sorunu varsa logları kontrol et.

## Sorun giderme

| Belirti | İlk kontrol |
|---|---|
| DuckDB açılırken `/data/metrics.db: Permission denied` | [Veri dizini ve dosya izinlerini kontrol et](configuration.md#duckdb-için-permission-denied). Mevcut container için yeniden derleme gerekmez. |
| Panel açılıyor ama veriler eski | Son ölçüm zamanına bak. 90 saniyeyi geçtiyse servis loglarında ölçüm ve DuckDB hatalarını kontrol et. [Sağlık kontrolü](reference.md#sağlık-kontrolü) |
| Tek kullanıcı hata yaptıktan sonra herkes girişte 429 alıyor | `Retry-After` süresini ve [proxy IP ayarlarını](configuration.md#https-ve-proxy) kontrol et. |
| CPU kartındaki zirve grafikte görünmüyor | **Performance** bölümünde CPU serisini ve `1h` aralığını seç. Uzun aralıklarda [zaman dilimi ortalamaları](reference.md#ölçümler-ve-geçmiş) kısa zirveleri yumuşatabilir. |
| Ağ veya disk hızı beklenenden yüksek | [Linux karşılaştırmasında](linux-validation.md) aynı süreyi, ağ arayüzünü ve disk katmanını kullan. |
| Telegram sessiz | Panelde son teslimat, depolama hatası ve bekleyen mesajlara bak. [Alarm koşullarını](telegram.md#alarm-ve-toparlanma) kontrol et. |

## Güncelleme ve günlük kullanım

Root kullanan sürümden ilk geçişte [veri izinlerini ve izleme ayarlarını](configuration.md#mevcut-docker-kurulumunu-taşıma)
kontrol et. İmajı değiştirmek kısa bir izleme kesintisine yol açar.

| İşlem | Komut |
|---|---|
| `.env` değişikliğini uygula | `docker compose up -d --build --force-recreate sentinel` |
| Kod güncelle | `git pull --ff-only` ardından `docker compose up -d --build` |
| Logları izle | `docker compose logs -f --tail=100 sentinel` |
| Durdur | `docker compose down` |
| Telegram test mesajı | `docker compose exec sentinel /app/sentinel telegram-test` |

`docker compose restart` yeni `.env` değerlerini container'a aktarmaz.
Docker bu container için en fazla 3 × 10 MB log tutar, en eskisini siler.
Container yeniden oluşturulunca eski logları da silinir.
Veriler sunucuda `./data` dizininde saklanır. Yedek alırken önce Sentinel'i durdur,
`data/` dizininin tamamını kopyala, sonra `docker compose up -d` ile başlat.

**Parola davranışı:** `ADMIN_PASSWORD` doluysa her açılışta admin hesabı bu değerle
senkronlanır. Panelden değiştirilen parola restart sonrası `.env` değerine döner.
Paneldeki parolanın korunması için ilk kurulumdan sonra `ADMIN_PASSWORD` değerini
boşalt ve container'ı yeniden oluştur. Kurtarma için tekrar doldurabilirsin.

## Yerelde denemek / geliştirmek

[go.mod](../go.mod) en az Go `1.27.5` ister. Geliştirmede
[desteklenen güncel bir Go sürümü](https://go.dev/doc/devel/release) kullan.
CGO için C/C++ araçları ve panel testleri için Node.js gerekir.

Aşağıdaki adımları yalnızca ayrı bir geliştirme kopyasında, test ayarlarıyla
uygula. `make run` mevcut veritabanını açıp yönetici parolasını eşitleyebilir.
[Geliştirme ve doğrulama rehberi](development.md) test kapsamını ve
görev akışını açıklar.

```sh
test -f .env || cp .env.example .env
# ADMIN_PASSWORD değerini değiştir; yerel HTTP için AUTH_COOKIE_SECURE=false bırak.
make run
```

Panel: `http://localhost:8000`. Bu çalıştırma ortamındaki makineyi izler;
Linux host ölçümlerini [salt okunur kontrollerle](linux-validation.md) ayrıca doğrula.

```sh
make test
make vet
make build
docker compose config --quiet
```

## Ayrıntılı rehberler

- [Tüm ortam değişkenleri ve proxy ayarları](configuration.md)
- [Telegram kurulumu, alarmlar ve günlük özetler](telegram.md)
- [Docker container ölçümleri](container-metrics.md)
- [Mimari, güvenlik, API ve veri saklama](reference.md)
- [Gerçek Linux sunucuda ölçüm doğrulama](linux-validation.md)
- [Telegram doğrulama notları](telegram-validation.md)

[MIT lisansı](../LICENSE).
