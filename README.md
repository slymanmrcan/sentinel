# Sentinel

Kendi sunucun için CPU, RAM, disk ve ağ izleme paneli. Go + DuckDB ile tek binary
olarak çalışır; web arayüzü dahildir. Docker container ölçümleri, systemd servis
gözetimi ve Telegram bildirimleri isteğe bağlıdır.

[Quick start](#quick-start-kendi-linux-sunucuna-kurulum) ·
[Ortam değişkenleri](docs/configuration.md) ·
[Telegram](docs/telegram.md) ·
[English](docs/README.en.md)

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
cp .env.example .env
chmod 600 .env
```

Mevcut kurulumda `.env` dosyanı örnekle ezme; aşağıdaki ayarları mevcut dosyana ekle.

### 2. `.env` dosyasını düzenle

Önce **Linux sunucunda** Docker socket grubunu öğren:

```sh
stat -c '%g' /var/run/docker.sock
```

`.env` içindeki şu alanları doldur. `DOCKER_GID` için yukarıdaki komutun sayısal
çıktısını; adres için kendi alan adını kullan:

```dotenv
ADMIN_LOGIN=admin
ADMIN_PASSWORD='buraya-uzun-benzersiz-parolanı-yaz'
DOCKER_GID=999
AUTH_COOKIE_SECURE=true
AUTH_ALLOWED_ORIGINS=https://sentinel.example.com
TRUST_PROXY_HEADERS=false
```

`999` örnektir; her sunucuda aynı olmaz. Parola en az 8 karakter, en fazla
72 byte olmalıdır. Tek tırnak `.env` içindeki `$` ve `#` gibi karakterlerin
olduğu gibi okunmasını sağlar; parolan tek tırnak içeriyorsa uygun şekilde kaçır.

**Nginx Proxy Manager:** Sentinel'e erişim yalnızca güvenilir proxy/ağ
istemcileriyle sınırlıysa `TRUST_PROXY_HEADERS=true` kullan. Böylece giriş
limitleri ziyaretçinin IP'sine uygulanır. NPM önünde Cloudflare/CDN varsa gerçek
IP ayarlarını da doğrula. Ayrıntılar: [proxy ayarları](docs/configuration.md#https-ve-proxy).

İlk kurulumda Telegram ve container ölçümlerini kapalı, `SYSTEMD_UNITS` değerini
boş bırakabilirsin. `PORT`, `DB_PATH` ve host mount yollarını Compose zaten ayarlar.

> Mevcut Compose, özellik kapalı olsa da `docker.sock` bağlar. Bu socket host
> üzerinde yüksek yetki verir; salt okunur mount bu yetkiyi kısıtlamaz.
> Kısıtlı Docker API proxy'si kullanacaksan socket mount'unu kaldır.
> [Container rehberi](docs/container-metrics.md)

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

## Güncelleme ve günlük kullanım

| İşlem | Komut |
|---|---|
| `.env` değişikliğini uygula | `docker compose up -d --build --force-recreate sentinel` |
| Kod güncelle | `git pull --ff-only` ardından `docker compose up -d --build` |
| Logları izle | `docker compose logs -f --tail=100 sentinel` |
| Durdur | `docker compose down` |
| Telegram test mesajı | `docker compose exec sentinel /app/sentinel telegram-test` |

`docker compose restart` yeni `.env` değerlerini container'a aktarmaz.
Veriler sunucuda `./data` dizininde saklanır. Yedek alırken önce Sentinel'i durdur,
`data/` dizininin tamamını kopyala, sonra `docker compose up -d` ile başlat.

**Parola davranışı:** `ADMIN_PASSWORD` doluysa her açılışta admin hesabı bu değerle
senkronlanır. Panelden değiştirilen parola restart sonrası `.env` değerine döner.
Paneldeki parolanın korunması için ilk kurulumdan sonra `ADMIN_PASSWORD` değerini
boşalt ve container'ı yeniden oluştur. Kurtarma için tekrar doldurabilirsin.

## Yerelde denemek / geliştirmek

Go `1.25.12` veya daha yeni bir sürüm, CGO için C/C++ toolchain ve testler için
Node.js gerekir. İlk kurulumda:

```sh
cp .env.example .env
# ADMIN_PASSWORD değerini değiştir; yerel HTTP için AUTH_COOKIE_SECURE=false bırak.
make run
```

Panel: `http://localhost:8000`. Bu çalıştırma ortamındaki makineyi izler;
Linux host ölçümlerini gerçek sunucuda ayrıca doğrula.

```sh
make test
make vet
make build
docker compose config --quiet  # Compose için önce DOCKER_GID değerini doldur.
```

## Ayrıntılı rehberler

- [Tüm ortam değişkenleri ve proxy ayarları](docs/configuration.md)
- [Telegram kurulumu, alarmlar ve günlük özetler](docs/telegram.md)
- [Docker container ölçümleri](docs/container-metrics.md)
- [Mimari, güvenlik, API ve veri saklama](docs/reference.md)
- [Gerçek Linux sunucuda ölçüm doğrulama](docs/linux-validation.md)
- [Telegram doğrulama notları](docs/telegram-validation.md)

[MIT lisansı](LICENSE).
