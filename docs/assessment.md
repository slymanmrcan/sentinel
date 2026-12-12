# Sentinel üretim değerlendirmesi

**12 Aralık 2026 · Kaynak sürümü `58bb7c8`** · [Görev panosu](../KANBAN.md) · [Geliştirme rehberi](development.md)

Bu inceleme depo kodunu, testleri ve örnek dağıtımı kapsar. Çalışan imaj, sunucu
ölçümleri, proxy zinciri, SSH ayarı ve harici izleme doğrulanmadı. İş sırası,
öncelik ve durum için [panoyu](../KANBAN.md) kullan.

**Kod** kaynakta izlenen davranışı, **yerel deney** örnek girdilerle tekrarlanan
sonucu, **ortam** ise kuruluma bağlı açık soruyu gösterir. Her kartın **kabul**
bölümü görevin sonunda aranacak kanıtı tanımlar.

## Güvenlik ve mevcut durum

### S02 Go sürümü ve güvenlik taraması

**Kod.** [go.mod](../go.mod) minimum Go sürümünü `1.25.12` olarak bildiriyor.
[Dockerfile](../Dockerfile) derlemede `golang:1.25.12-bookworm`, Linux ve
`CGO_ENABLED=1` kullanıyor. [CI](../.github/workflows/ci.yml) Go seçimi için
`go.mod` dosyasını okuyor. [Önceki tarama](telegram-validation.md) macOS arm64
ve Go 1.26.5 ile yapılmış. Bu sonuçlardan çalışan imajdaki açık sayısı çıkarılamaz.

**Kabul.** [Resmî Go sürüm geçmişi](https://go.dev/doc/devel/release) üzerinden
desteklenen yamalı sürümü doğrula. Minimum sürümü ve yerel, CI, imaj derleyicilerini
ayrı kaydet. Hedef Linux mimarisinde CGO ve geçici DuckDB ile test et.
`make vulncheck` çıktısında çağrı izi olan bulguları modül ve paket eşleşmelerinden
ayır. Her bulgu için çözümü veya kalan riski yaz. Bağımlılıkları topluca güncelleme.
DuckDB değişikliği gerekirse dosya uyumu ve geri dönüş kararını ayrıca ele al.

### S09 Linux ve container karşılaştırması

**Ortam.** [Toplayıcı](../internal/monitor/collector.go#L231) host RAM'i için
gopsutil, [container belleği](../internal/monitor/containers.go#L282) için
Docker sayaçlarını kullanıyor. Araçlar örnekleme penceresi ve önbellek hesabında
farklılaşabilir. [Linux ağ testi](../internal/monitor/host_network_test.go)
özel koşullarda çalışıyor. Yerel testler mevcut sunucu için referans sağlamıyor.

**İlk kayıt için kabul.** [Kontrol listesini](linux-validation.md) S01 öncesinde
mevcut kurulumda uygula. CPU, RAM, swap, yük
ortalamaları, disk kapasitesi ve I/O, ağ, container CPU/RAM, PID ve cgroup
sonuçlarını karşılaştır. Tanım farkını, zaman farkını ve açıklanamayan sapmayı
ayır. Erişim yoksa eksik doğrulamayı belirt ve salt okunur adımları hazır bırak.
İlk kayıt sırasında üretimde SSH takibinin açık olup olmadığını da netleştir.

**Tekrarlar.** S01 sonrasında ve ölçüm düzeltmelerinin ardından aynı koşullarda
yeniden ölç. Her sonucu ilk kayıtla karşılaştır ve ilgili kartın doğrulamasına ekle.

### S04 Proxy ve giriş kilidi

**Kod ve ortam.** [İstemci IP seçimi](../internal/auth/auth.go#L328) varsayılan
olarak bağlantı adresini kullanır. Tek proxy arkasında ziyaretçiler aynı 15
dakikalık kilidi paylaşabilir. Güven açıldığında IP için son `X-Forwarded-For`
öğesi, [origin kontrolünde](../internal/auth/auth.go#L285) ise ilk iletilen host
ve protokol kullanılır. [Giriş testleri](../internal/httpapi/login_test.go)
gerçek proxy zincirini kapsamıyor. Genel giriş bütçesi de 429 üretebilir.

**Kabul.** Önce [proxy ayarlarını](configuration.md#https-ve-proxy), doğrudan
erişimi, CDN dahil başlıkların her geçişte nasıl yazıldığını ve HTTPS'i doğrula.
İzole testte iki istemcinin IP sayaçları bağımsız kalmalı. Güvenilmeyen
başlıklar kararı değiştirmemeli. Secure çerez, origin ve CSRF kontrolleri
geçmeli. Yapılandırma yeterliyse kodu değiştirme.

### S14 Bağımsız erişilebilirlik takibi

**Ortam.** [İmajın sağlık kontrolü](../cmd/api/main.go#L54) aynı container'da
`GET /healthz` çağırır. [Yanıt](reference.md#sağlık-kontrolü) veritabanı
sorgusuna ve son host örneğine bağlıdır. Host tamamen kapanırsa bu süreç
Telegram uyarısı gönderemez. Depo dışındaki izleme düzeni bilinmiyor.

**Kabul.** S13 öncesinde mevcut bağımsız izleyiciyi, operatörü, bildirim kanalını
ve bekleme süresini belirle. İzole ortamda erişim kaybı, zaman aşımı, 503 ve
toparlanmayı ayrı sistemden doğrula. Panel erişimini genişletme. Kullanıcı
onayı olmadan harici servis kurma.

### S01 Docker ve host yetkileri

**Kod.** [Compose](../docker-compose.yml) container ölçümleri kapalıyken de
`docker.sock`, `/:/host/root:ro`, `/proc`, `/sys`, systemd ve D-Bus yollarını
bağlar. PID alanı host ile paylaşılır. [İmaj](../Dockerfile) ve Compose
ayrı bir kullanıcı belirtmez. Varsayılan root kullanımı ve gerçek erişimler
kurulumda doğrulanmalı. Salt okunur dosya sistemi ve kaldırılan yetenekler
[Docker API yetkisini](https://docs.docker.com/engine/security/) sınırlamaz.

| Özellik | İncelenecek erişim |
|---|---|
| [Container toplama](container-metrics.md) | Unix socket veya iki HTTP GET yolu. URL seçimi mevcut mount'ları kaldırmaz. |
| [Ağ ve portlar](../internal/monitor/host_network.go) | Host PID 1 ağ alanı, süreç dosya tanımlayıcıları. `pid: host` tek başına host ağ alanını seçmez. |
| [Diskler](../internal/monitor/filesystems_linux.go) ve [sistem bilgisi](../internal/monitor/system.go) | Mount listesi, aygıt kimliği, host kökü, süreçler, sıcaklık, işletim sistemi ve yeniden başlatma işareti |
| [Servisler](../internal/monitor/systemd.go#L87) ve [SSH](../internal/monitor/ssh.go) | Host kökü altındaki sistem veri yolu, doğrudan `/run` yolları ve journal erişimi |

**Karar ve kabul.** S09 referansıyla kullanım envanterini çıkar. Kullanıcıyla
özellikleri ve en düşük gerekli yetkileri kararlaştır. İzole Linux'ta doğrudan
ve host kökü üzerinden dolaylı daemon erişimini kontrol et. Kapalı modda ve
kısıtlı proxy seçilirse o modda sınırsız erişim kalmamalı. Mevcut ölçümleri,
servisleri, journal erişimini, veri yazmayı ve yeniden başlatmayı doğrula.
S09 karşılaştırmasındaki kayıpları açıklamadan görevi kapatma.

### S03 Parola değişimi ve oturum iptali

**Kod.** [Açılış eşitlemesi ve parola değişimi](../internal/auth/auth.go)
kullanıcıyı güncelledikten sonra [ayrı sorguyla](../internal/store/auth.go)
oturumları siler. İkinci yazma başarısızsa eski oturumlar kalabilir. Sonraki
açılışta parola zaten eşleşiyorsa iptal yeniden denenmez. Giriş kilidi yalnız
girişleri birbirine karşı sıralar. [Çıkış](../internal/httpapi/server.go#L206)
silme hatasında çerezi temizleyip 200 döner. [Panel](../web/app.js#L1167)
sonuçtan bağımsız olarak giriş sayfasına yönlendirir.

**Karar ve kabul.** Parola yazımı ile oturum iptalinin atomikliğini değerlendir.
API hata davranışını değiştirmeden önce kullanıcıyla kararlaştır. Geçici DuckDB'de
iki parola yolunu, profil değişikliğini, ikinci yazmanın hatasını, yeniden açılışı,
eşzamanlı giriş ve çıkış hatasını sına. Yarım güncelleme kalmamalı. Eski parola
ile yarışan bir giriş değişimden sonra geçerli oturum bırakmamalı.

## Ölçüm doğruluğu

### S05 Canlı grafik ve zaman aralığı

**Kod ve yerel deney.** [Canlı ekleme](../web/app.js#L492) yalnız `1h` için
çalışır. [Dakika etiketi](../web/app.js#L1297) son etiketle aynıysa yeni örnek
atlanır. 360 nokta sınırı geçen süreyi ölçmez. Daha uzun aralıklar ilk yüklemede
ve aralık seçiminde [geçmişi okur](../web/app.js#L381).

Boş grafiğe tam dakika başından itibaren her 30 saniyede bir dönüşümlü %10 ve
%97 CPU örnekleri verildi. Tarayıcı saati her adımda örnek zamanına eşitlendi.
İki saatte **240 girdiden 120 nokta** eklendi. Görünen en yüksek değer **%10**
oldu. Deney yalnız canlı eklemeyi kapsadı. DuckDB veri kaybına dair kanıt yok.

**Kabul.** [Panel testlerinde](../tests/dashboard.test.cjs) aynı dakikadaki ayrı
örnekleri koru, yinelenen zaman damgasını tek kez say. [Geçmiş dilimlerini](reference.md#ölçümler-ve-geçmiş)
canlı örneklerle birleştirirken çift kaydı önle. Kayan son saatte %97 zirvesi
kalmalı ve eski noktalar çıkmalı. `1h`, `6h`, `24h` ve `7d` için pencere,
yenileme ve eksik değer davranışını ayrı doğrula.

### S07 Sayaç kesintisi ve hız hesabı

**Kod.** [Hız hesabı](../internal/monitor/collector.go#L340) hata veya eksik
arayüz durumunda da ortak son örneği değiştirir. Sıfır veya kısmi toplam
sonraki aralıkta sahte sıçrama üretebilir. İlk okumada ve sayaç gerilediğinde
hız sıfır döner. [Mevcut test](../internal/monitor/collector_test.go) yardımcı
hesabı sınar. Panelde aynı `network` işareti hem hızları hem toplamları gizler.

**Kabul.** S06 ve S08 öncesinde ağ ve disk geçerliliğini bağımsız sına.
İlk okuma, tek kaynak hatası, eksik arayüz, sayaç sıfırlanması, normale dönüş
ve gerçek sıfır hız için regresyon testleri ekle. İki karşılaştırılabilir
örnek yokken hız boş kalmalı. Geçerli toplamlar korunmalı. Panel, geçmiş
ve API etkisini kontrol et. Sözleşme değişikliği gerekirse önce karar al.

### S06 Disk trafiğinde çift sayım

**Kod ve ortam.** [Toplayıcı](../internal/monitor/collector.go#L352) filtre
vermeden [gopsutil disk sayaçlarını](https://github.com/shirou/gopsutil/blob/v3.24.5/disk/disk_linux.go#L372)
toplar. [Disk ve bölüm sayaçları](https://www.kernel.org/doc/html/latest/admin-guide/iostats.html)
aynı aktarımı içerebilir. Gerçek sapma aygıt ağacına bağlıdır. Disk doluluk
yüzdesi ayrı hesaplanır.

**Karar ve kabul.** Fiziksel disk, bölüm, sanal aygıt ve LVM ilişkisini çıkar.
Ölçülecek katmanı kullanıcıyla belirle. Aynı aktarımı temsil eden sayaçlar tek
kez sayılmalı, iki bağımsız diskin trafiği korunmalı. S09 ile karşılaştır.

### S08 Ağ kapsamı ve düşük hızlar

**Kod ve yerel deney.** [Arayüz listesi](../internal/monitor/collector.go#L383)
boşsa tüm sayaçlar toplanır. Docker bridge, veth ve loopback aynı trafiği
birden çok kez yansıtabilir. [formatRate](../web/app.js#L1285) ağ ve disk için
ortaktır. `0.5` girdisi negatif birim indeksi nedeniyle `512 undefined/s` üretti.

**Karar ve kabul.** Fiziksel ve sanal arayüz kapsamını belirle. Kullanıcının
`NETWORK_INTERFACES` seçimini koru. Aynı aralıktaki RX/TX farklarını S09 ile
karşılaştır. Sıfır, 1 B/s altı ve birim geçişlerini ağ ve disk için sına.

## Alarm güvenilirliği

### S11 Ek disk alarmlarının bağımsızlığı

**Kod.** [Tek disk hatası](../internal/monitor/filesystems.go#L24) kısmi
sonuç üretir. Toplayıcının `filesystems` işareti [alarm beklemesini](../internal/notify/evaluate.go#L45)
tüm ek diskler için keser ve [günlük özette](../internal/notify/evaluate.go#L261)
geçerli yüzdeleri de gizler. Kök disk ayrı `disk` işaretini kullanır.
[Kaybolan disk testi](../internal/notify/engine_test.go#L380) iki diskin
aynı anda farklı geçerlilik durumunda olmasını kapsamıyor.

**Kabul.** `/boot` okunamazken %99 dolu `/mnt/block` bekleme sonunda tek alarm
üretmeli. Özet geçerli değeri göstermeli. Okunamayan, kaybolan veya eski ölçüm
sahte toparlanma üretmemeli. Kök diski ve ek diskleri ayrı test et.

### S10 SSH journal takibi

**Kod.** [SSH okuyucusu](../internal/monitor/ssh.go#L35) ilk konumdan sonra
`--after-cursor` ve `--since` seçeneklerini birlikte gönderir.
[Debian 12](https://packages.debian.org/bookworm/systemd) paketindeki
[systemd 252 kaynak kodu](https://github.com/systemd/systemd/blob/v252/src/journal/journalctl.c#L986-L988)
bu birleşimi reddeder. Komut hatasında konum sıfırlanır.
[Mevcut sahte çalıştırıcı](../internal/monitor/ssh_test.go) iki seçeneği de
bekler. Çalışan imajın journal davranışı henüz sınanmadı.

**Kabul.** Üretimde SSH takibi açıksa S09'un hemen ardından ele al. Debian 12
ve systemd 252 ile izole gerçek journal üzerinde ilk konum, yeni kayıt, boş
okuma, geçersiz konum ve erişim hatasını doğrula. Yeni olay yalnız bir kez
sayılmalı. Dakikalık tarama, iki dakikalık pencere, 201 kayıt, en çok 200 olay,
1 MiB standart çıktı ve üç saniye sınırlarını koru.

### S13 Veritabanı kesintisi ve bildirimler

**Kod.** [Alarm değerlendirmesi](../internal/monitor/collector.go#L217) ölçüm
yazımından önce yapılır. [Kural okuması](../internal/monitor/collector.go#L487)
başarısızsa gözlemci çağrılmaz. [Bildirim koordinatörü](../internal/notify/engine.go#L358)
kuyruğu ve gönderim denemesini aynı DuckDB'ye kaydetmeden yeni isteği başlatmaz.
[Ölçüm yazma testi](../internal/monitor/collector_test.go) diğer tabloları
yazılabilir bırakır. [Kuyruk testi](../internal/notify/engine_test.go#L328)
bellekte hata üretir. Disk doluluğunda uçtan uca teslimat sonucu bilinmiyor.

**Kabul.** S14 sonrasında yalnız izole, sınırlı test diskinde geçici DuckDB
kullan. Ölçüm yazma, kural okuma, alarm üretimi, outbox kaydı, teslimat ve
toparlanmayı ayrı sına. Panel, log, `/healthz`, kayıp veya yinelenen bildirim
ve bağımsız uyarı kanalının davranışını kaydet.

## Performans

### S12 Kaynak sınırları ve DuckDB

**Ortam.** [Compose](../docker-compose.yml#L19) 0,25 CPU ve `256M` tanımlar.
[DuckDB bağlantı sınırı](../internal/store/store.go#L128) birdir. Giriş,
telemetri, geçmiş ve bildirimler bu bağlantıyı paylaşır. Önceki
[alt sistem ölçümü](telegram-validation.md#kaynak-ölçüm-yöntemi) tam servis
yükünü temsil etmez. Darboğaz henüz gösterilmedi.

**Kabul.** Etkin limitleri doğrula. İzole ortamda temsili veri hacmiyle normal
yükü, eşzamanlı ve uzun geçmiş sorgularını, container toplamayı ve bildirim
yükünü karşılaştır. Tepe bellek, CPU kısıtlaması, bağlantı beklemesi, istek
gecikmesi, kaçan örnekler ve sağlık yanıtlarını kaydet. Ölçüm olmadan limit
veya bağlantı sayısını değiştirme.

## Plan dışı bulgular

### S15 Eksik ve eski host verileri

**Yerel deney.** [Panel](../web/app.js#L211) güncel örnekte `unavailable: ["host"]`
ve eksik `uptime` için `0d 0h 0m` gösterdi. Üç dakika eski bir örnekte genel
durum eski olarak işaretlense de çalışma süresi ve süreç sayısı görünür kaldı.
Yük, ağ ve disk I/O çubukları da eski değerlerle doldu.

**Kabul.** Panel testlerinde eksik, eski, geçerli sıfır ve yeniden güncel
örnekleri ayır. Metin ve çubuklar aynı geçerlilik durumunu yansıtmalı. Bu kart
ilk 14 görevin sırasına eklenmedi.

## Doğrulama kaydı

- Aşama 0'da Go ve JavaScript kaynakları, testler ve dağıtım tanımları incelendi.
  Node.js 26.12.1 ile `node --test tests/dashboard.test.cjs` çalıştırıldı.
  11 test geçti. S05, S08 ve S15 gözlemleri ayrı, geçici Node deneyleridir.
- Markdown bağlantıları, kart sırası, bağımlılıklar ve kabul ölçütleri kontrol
  edildi. Teknik referanstaki 25 HTTP rotası ve örnek dosyadaki 32 değişken
  ilgili belgelerle eşleşti.
- Go testleri, derleme, Compose çalıştırması, güvenlik taraması ve üretim
  kontrolleri yapılmadı. [Önceki Telegram sonuçları](telegram-validation.md)
  yalnız kendi tarih ve ortamları için geçerlidir.
