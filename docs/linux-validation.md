# Linux ölçümlerini doğrulama

[S09 bulgusu](assessment.md#s09-linux-ve-container-karşılaştırması) · [Pano](../KANBAN.md) · [Yerel testler ve derleme](development.md#kapsama-göre-kontroller)

Bu liste mevcut kurulumu **salt okunur** incelemek içindir. İlk kaydı S01
öncesinde al. Yetkiler değiştikten ve ölçüm düzeltmeleri yapıldıktan sonra
aynı listeyle yeni kayıtlar oluştur. Önceki sonuçları koru. Bu belge canlı
sunucuda doğrulama yapıldığı anlamına gelmez.

## Referans koşulları

- Tarih, saat dilimi, dağıtım, çekirdek, Docker ve cgroup sürümünü yaz. Çalışan
  imaj kimliğini geliştirme dalındaki commit'ten ayrı tut. Komutlar mevcut
  Compose servisinin adını kullanır. Yalnız yetkili olduğun ortamda çalıştır.
- Panelden host ve container örnek zamanlarını, etkin ölçüm aralığını, seçili
  arayüzleri, diskleri ve kullanılan özellikleri kaydet. SSH takibi ayarını
  yetkili operatörle doğrula. `.env` veya tüm container ayarlarını dökme.
- Mevcut yükü gözle. Özellik açma, servis başlatma, mount değiştirme veya
  yeniden oluşturma. Erişilemeyen kontrolleri gerekçeleriyle işaretle.

```sh
date -u
uname -r
grep '^PRETTY_NAME=' /etc/os-release
docker info --format '{{.ServerVersion}} cgroup={{.CgroupVersion}}'
docker inspect --format '{{.Image}}' sentinel
docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{else}}health-unknown{{end}}' sentinel
docker exec sentinel sh -c '
  printf "TELEGRAM_ENABLED=%s TELEGRAM_SSH_ENABLED=%s CONTAINER_METRICS_ENABLED=%s\n" \
    "${TELEGRAM_ENABLED:-false}" "${TELEGRAM_SSH_ENABLED:-false}" "${CONTAINER_METRICS_ENABLED:-false}"
'
```

SSH takibi için hem [Telegram](../internal/config/telegram.go) hem de
`TELEGRAM_SSH_ENABLED` açık olmalı. Paneldeki SSH durumunu ayrıca kaydet.
Ayarın açık olması journal kayıtlarının okunabildiğini tek başına göstermez.

### Yetki değişikliği sonrası

Yeni imajda UID ve birincil GID `65532`, etkin yetenekler sıfır ve
`NoNewPrivs` değeri `1` olmalı. Ek grup yalnız gerekliyse journal grubu
olmalı. Aşağıdaki kontroller sokete bağlanmaz ve veri yazmaz.

```sh
docker compose exec -T sentinel sh -ec '
  id
  grep -E "^(CapEff|NoNewPrivs):" /proc/self/status
  test -w /data && test -w /data/metrics.db || exit 1
  for socket in /run/docker.sock /var/run/docker.sock /host/root/run/docker.sock /host/root/var/run/docker.sock; do
    if [ -S "$socket" ] && [ -w "$socket" ]; then
      echo "Beklenmeyen Docker erişimi $socket"
      exit 1
    fi
  done
'
```

Gerçek servis durumunu ve varsa son journal zamanını panelden karşılaştır.
Özel soket yollarını ayrıca denetle. Günlük içeriklerini paylaşma.

## Host ölçümleri

En az iki tam toplama aralığı gözle. İlk CPU çıktısını atla. Sonraki iki
çıktıyı aynı zaman dilimindeki panel örnekleriyle karşılaştır. Ayrı bir
terminalde aşağıdaki sayaç döngüsünü eşzamanlı başlat. Ardışık okumalar
arasındaki gerçek süreyi kullan.

```sh
top -b -n 3 -d 30 | grep -E 'Cpu|CPU'
df -B1 /
if mountpoint -q /mnt/block; then df -B1 /mnt/block; fi
lsblk -o NAME,TYPE,PKNAME,MOUNTPOINTS
ip -s link
```

```sh
for sample in 1 2 3; do
  date -u +%FT%T.%NZ
  cut -d' ' -f1 /proc/uptime
  head -1 /proc/stat
  cut -d' ' -f1-3 /proc/loadavg
  free -b
  grep -E '^(MemTotal|MemFree|MemAvailable|Buffers|Cached|SReclaimable|SwapTotal|SwapFree):' /proc/meminfo
  cat /proc/net/dev
  cat /proc/diskstats
  if [ "$sample" -lt 3 ]; then sleep 30; fi
done
```

Her turda [panelin kullandığı](reference.md#ölçümler-ve-geçmiş)
`/api/metrics/realtime` yanıtındaki `ts` ve `unavailable` değerlerini not et.
Süre için `/proc/uptime` ilk alanının farkını kullan. Aynı `ts` değerini
iki örnek sayma. CPU için `/proc/stat` toplam satırında ilk sekiz sayacın
farkları toplamından idle ve iowait farklarını çıkar, toplam farka böl ve
100 ile çarp. Geçersiz aralıkları karşılaştırma dışında tut.

| Alan | Karşılaştırma |
|---|---|
| CPU ve yük | Host toplam CPU yüzdesini ve 1, 5, 15 dakikalık yük ortalamalarını ayrı kaydet. CPU için ilk örneği referans alma. |
| RAM | [gopsutil v3.24.5](https://github.com/shirou/gopsutil/blob/v3.24.5/mem/mem_linux.go#L316-L327) Linux'ta toplamdan boş bellek, Buffers, Cached ve SReclaimable değerlerini çıkarır. [free](https://man7.org/linux/man-pages/man1/free.1.html) toplamdan kullanılabilir belleği çıkarır. Aynı birime çevirerek iki hesabı da kaydet. |
| Swap | Toplam ve boş alan farkını, yüzdeyi ve swap tanımlı olup olmadığını ayır. |
| Ağ | `NETWORK_INTERFACES` kapsamındaki RX ve TX bayt farklarını saniyeye böl. Liste boşsa S08 sonrasında yalnız `/sys/class/net/<ad>/device` bağlantılı kartları say. S08 öncesi toplamı ayrıca sakla. |
| Disk I/O | [Sayaçlardaki](https://github.com/shirou/gopsutil/blob/v3.24.5/disk/disk_linux.go#L372-L442) okunan ve yazılan sektör farklarını ayrı ayrı 512 ile çarp ve saniyeye böl. Fiziksel disk, bölüm ve LVM değerlerini ayrı tut. |
| Kesinti | Sayaç gerilediyse, aygıt değiştiyse veya okumalardan biri geçersizse o aralıktan hız çıkarma. |

### Ağ alanı ve diskler

Mevcut Compose kurulumunda izin varsa aşağıdaki okumaları yap. Container içinde
`/host/proc/net` çağıranın ağ alanını gösterebilir. [Toplayıcı](../internal/monitor/host_network.go)
host PID 1 altındaki `net/dev`, `net/tcp` ve varsa `net/tcp6` tablolarını kullanır.
Erişim kaybında container verisine geçmemeli. Dosya tanımlayıcılarına erişim
yoksa dinleyen portun sahibi belirlenemeyebilir.

```sh
docker compose exec -T sentinel sh -c 'readlink /host/proc/net; cat /host/proc/1/net/dev; cat /host/proc/net/dev'
docker compose exec -T sentinel df -B1 /host/root
if mountpoint -q /mnt/block; then docker compose exec -T sentinel df -B1 /host/root/mnt/block; fi
```

[Disk keşfi](../internal/monitor/filesystems_linux.go) host PID 1'in
`mountinfo` kaydını kullanır ve eşlenen aygıt kimliğini denetler. `/`, ek
diskler ve varsa `/boot`, `/boot/efi` için cihaz, bağlama noktası, toplam,
kullanılan ve kullanılabilir baytları karşılaştır. Kullanım oranı
`kullanılan / (kullanılan + kullanılabilir)` şeklindedir. Ayrılmış bloklar ve
`df` yuvarlaması fark yaratabilir. Eşleşmeyen diskin kapasitesi gizlenmeli.
Panel geçmişi kök diske aittir. [Telegram ek diskleri de değerlendirir](assessment.md#s11-ek-disk-alarmlarının-bağımsızlığı).

## Container ölçümleri

Yalnız özellik zaten açıksa çalıştır. [Kaydedilen aralık](container-metrics.md#toplama-aralığı)
ortam değerini geçersiz kılabilir. `/api/containers` yanıtından
`interval_seconds`, `collected_at`, `available` ve `partial` değerlerini kaydet.
Farklı yüklerdeki container'ları aynı zaman diliminde karşılaştır. İki ayrı
`collected_at` için aşağıdaki okumayı tekrarla. CPU karşılaştırmasında yalnız
`stats_available` ve `cpu_available` doğru olan örnekleri kullan.

```sh
date -u +%FT%TZ
docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}} {{.PIDs}} {{.NetIO}}'
date -u +%FT%TZ
```

- [Docker stats](https://docs.docker.com/reference/cli/docker/container/stats/)
  sütunundaki `PIDS` süreç ve iş parçacıklarını kapsar. `docker inspect` içindeki
  `.State.Pid` yalnız ana sürecin kimliğidir.
- Docker CLI bellek hesabında cgroup v1 için `total_inactive_file`, v2 için
  `inactive_file` kullanır. [Sentinel'in alan seçimini](container-metrics.md#ölçümlerin-anlamı)
  ve bellek sınırını kaydet. CPU pencereleri farklıysa bunu belirt. Ağ
  değerlerini birikimli sayaç olarak karşılaştır.

## Karşılaştırma kaydı

Her tur için tabloyu kopyala. Koşulları ve turu belirt. Ham çıktıları, çerezleri,
IP adreslerini ve özel tanımlayıcıları paylaşma. Temizlenmiş kaydı panoya bağla.

| Kontrol | Referans ve zaman aralığı | Sentinel | Fark, açıklama veya engel |
|---|---|---|---|
| CPU ve yük ortalamaları | | | |
| RAM ve swap | | | |
| Disk kapasitesi ve kullanılabilir alan | | | |
| Disk okuma ve yazma B/s | | | |
| Ağ RX/TX B/s | | | |
| Container CPU, RAM, PIDS ve cgroup | | | |
| Sağlık, kısmi ölçümler ve etkin özellikler | | | |

## İzole doğrulama

Giriş, parola değişimi, çıkış, Docker API kesintisi, disk ekleme veya çıkarma
ve yeniden başlatma senaryolarını yalnız geçici verilerle ayrı ortamda sına.
[Testler](../internal/monitor/collector_test.go) kısmi kayıt ve yazma hatalarını,
[panel testleri](../tests/dashboard.test.cjs) eski ve eksik verileri kapsar.
6 Eylül 2026 tarihli önceki yerel kayıtta macOS arm64 ve Linux arm64 üzerinde
Go 1.25.12 ile kontroller yapılmıştı. Linux ağ testi için `SENTINEL_LINUX_TEST=1`,
host PID alanı ve ayrı container ağı kullanılmıştı. Bu sonuçlar üretim
sunucusundaki güncel erişimleri doğrulamaz.
