# Sentinel üretim değerlendirmesi

**12 Aralık 2026 · Kaynak sürümü `58bb7c8`** · [Görev panosu](../KANBAN.md) · [Geliştirme rehberi](development.md)

İlk inceleme depo kodunu, testleri ve örnek dağıtımı kapsar. S09 için operatör
ölçümleri eklendi. İmajın kaynak commit'i, proxy zinciri ve harici izleme doğrulanmadı. İş sırası,
öncelik ve durum için [panoyu](../KANBAN.md) kullan.

**Kod** kaynakta izlenen davranışı, **yerel deney** örnek girdilerle tekrarlanan
sonucu, **ortam** ise kuruluma bağlı açık soruyu gösterir. Her kartın **kabul**
bölümü görevin sonunda aranacak kanıtı tanımlar.

## Güvenlik ve mevcut durum

### S02 Go sürümü ve güvenlik taraması

**Karar · 12 Aralık 2026.** Go 1.25 serisinin desteği sona erdi.
[Resmî sürüm geçmişine](https://go.dev/doc/devel/release) göre desteklenen
1.26 ve 1.27 serilerinin 8 Aralık yamaları 1.26.12 ve 1.27.5. Yerelde
kullanılan 1.27 serisinin son yamasını seçtik. Eski derleyiciler yamaları
içermeyen standart kitaplığı uygulamaya bağladığı için minimumu da yükselttik.

| Ortam | Önce | S02 ile |
|---|---|---|
| [Minimum](../go.mod) | 1.25.12 | 1.27.5 |
| Yerel macOS arm64 | 1.27.3 | Modül içinde `go version` ve derlenen dosyada `go version -m` ile 1.27.5 doğrulandı. Sistem kurulumu değişmedi. |
| [CI](../.github/workflows/ci.yml) | go.mod üzerinden 1.25.12 | `setup-go` aynı dosyadan 1.27.5 seçer. Uzak CI çalıştırılmadı. |
| [Docker derleyicisi](../Dockerfile) | golang:1.25.12-bookworm | golang:1.27.5-bookworm, Linux, CGO açık. Çalışma imajının tabanı hâlâ Debian 12. |

**Başlangıç taraması.** `176f387` üzerinde macOS arm64 ile `make vulncheck`
çalıştırıldı. Ayrıntılar için `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 -show verbose,version ./...`
kullanıldı. [Go açık veritabanının](https://vuln.go.dev) güncelleme zamanı
11 Aralık 2026 21:51 UTC. Çağrı izi statik erişimi gösterir. Bu sonuçlar
üretim imajını veya belirli bir saldırının mümkün olduğunu doğrulamaz.

| Eşleşme | Bulgu | Örnek iz veya kapsam | Çözüm |
|---|---|---|---|
| Çağrı | GO-2026-7052 | `app.Run → http.Server.ListenAndServe`, HTTP/2 | Go 1.27.5 |
| Çağrı | GO-2026-7051 | `getJSON → http.Client.Do`, alan adı işleme | Go 1.27.5 |
| Çağrı | GO-2026-7049 | `getJSON → http.Client.Do`, HTTPS proxy bağlantı havuzu | Go 1.27.5 |
| Çağrı | GO-2026-7038 | `getJSON → json.Decoder.Decode`, bellek tüketimi | Go 1.27.5 |
| Çağrı | GO-2026-6859 | `app.Run → http.Server.ListenAndServe`, HTTP/1 | 1.27.4 düzeltmesi 1.27.5'te var |
| Paket | GO-2026-7039, GO-2026-7037 | `mime/multipart` ve `net/http`, çağrı izi yok | Go 1.27.5 |
| Modül | GO-2026-5005, GO-2026-5006, GO-2026-5013–5021, GO-2026-5023, GO-2026-5033, GO-2026-6303, GO-2026-6354, GO-2026-6355 | `x/crypto/ssh` ve alt paketleri kullanılmıyor | x/crypto v0.59.0 |
| Modül | [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932) | `x/crypto/openpgp` kullanılmıyor | x/crypto v0.59.0 |
| Modül | [GO-2026-5024](https://pkg.go.dev/vuln/GO-2026-5024) | Yalnız `x/sys/windows` | x/sys v0.50.0 |

`x/crypto` v0.48.0'dan tüm eşleşmeleri kapatan ilk kararlı sürüme yükseldi.
Sentinel [bcrypt](../internal/auth/auth.go) kullanıyor. `x/sys` v0.41.0'dan
yeni `x/crypto` sürümünün gerektirdiği v0.50.0'a çıktı. [Linux disk ölçümü](../internal/monitor/filesystems_linux.go)
`unix` paketini doğrudan kullandığı için `go mod tidy` bu modülü doğrudan
bağımlılıklar arasına taşıdı.

**Yerel doğrulama.** Güncellemeden sonra aynı veritabanıyla `make vulncheck`,
ayrıntılı tarama ve `cmd/api` içinden `-scan module` sıfır bulgu verdi.
[Eylül taramasındaki](telegram-validation.md) beş eski kimlik de tekrar çıkmadı.
`go mod verify`, `go mod tidy -diff`,
`gofmt -l .`, `make test` (Go ve 11 panel testi), `go test -race -coverprofile=coverage.out ./...`,
`go vet ./...` ve `make build` geçti. `go-m1cpu` iki C derleyici uyarısı verdi.
Lint başarısız oldu. [S16](#s16-mevcut-lint-bulguları) başlangıçla karşılaştırmayı içeriyor.

**İzole Linux doğrulaması.** Üretim mimarisi belirtilmediği için yerel Docker
motorunda arm64 ve emülasyonla amd64 derlendi. Her iki ikilide `go version -m`
ile Go 1.27.5 ve `CGO_ENABLED=1` doğrulandı. Örnek ayarlar ve `DOCKER_GID=1000`
ile `docker compose config --quiet` geçti. `docker build -t sentinel:validation .`
arm64 çalışma imajını üretti. Üretim verileri ve host bağlantıları kullanılmadı.

Her iki mimaride `go test ./...` geçti ve `make vulncheck` sıfır bulgu verdi.
[Geçici DuckDB testleri](../internal/store/store_test.go)
ayrıca `-count=1` ile çalıştırıldı. `TestSettingRoundTrip` yazılan değeri
okudu. `TestSwapBaselineAndAlertRuleAreAvailable` metriklerin ortalamasını
doğruladı, dosyayı kapatıp açtı ve alarm kurallarını yeniden okudu.

**Dağıtım ve geri dönüş.** DuckDB sürücüsü v2.10504.0 ve bağlayıcıları
v0.10504.0 korunuyor. Şema ve veri dosyası dönüşümü yok. Düzeltmeler için
imajın yeniden derlenip dağıtılması gerekir. Önceki imaja dönüş eski Go
risklerini geri getirir. Üretimde dağıtım veya geri dönüş yapılmadı.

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

**İlk kayıt · 12 Aralık 2026 · Kısmi.** Operatörün gönderdiği üç sayaç
okumasından iki aralığın CPU, yük, disk ve ağ değerleri çıkarıldı. RAM, swap,
disk doluluğu ve Docker istatistikleri tek seferlik ölçümler. SSH takip ayarı
kontrol edildi. S10'un öne alınması gerekmiyor. Sayısal özet yalnız yerel
`docs/s09.local.md` dosyasında tutuluyor. Sunucuya doğrudan bağlanılmadı.

**Kapsam farkı.** Her iki aralıkta disk ve bölüm yazma farkları eşleşti.
Toplamları [S06](#s06-disk-trafiğinde-çift-sayım) için çift sayımı gösteriyor.
[S08](#s08-ağ-kapsamı-ve-düşük-hızlar) için tüm arayüzlerin toplamı ana
arayüzden yüksek. Sayaçlar tek başına aynı paketin kaç kez sayıldığını göstermez.

**Panel karşılaştırması.** Etkin toplama aralığı panelden okundu. Çalışan
container sayısı, toplam RAM, swap ve disk dolulukları önceki çıktıyla
yuvarlama payı içinde uyumlu. Panel daha geç örneklendiği için CPU ve hız
farklarından ölçüm hatası sonucu çıkarılamaz. Genişletilmiş paneldeki tüm
çalışan container'lar önceki Docker listesiyle ad ve bellek limiti açısından
eşleşti. Sentinel satırında PIDS aynı ve sağlık durumu olumlu. Tam listenin
zamanı görünmediğinden ayrı bir toplama aralığı doğrulanamadı.

**Dağıtım sonrası · 12 Aralık 2026.** Operatör çalışan imaj kimliğini ve
Docker sağlığını kaydetti. Sunucu deposu `4598e59` üzerindeydi. İki ardışık
aralıkta CPU, bir dakikalık yük, disk ve ağ hızları [bir saatlik geçmişle](../internal/store/telemetry.go#L38)
karşılaştırıldı. Disk yazmaları ana disklerin toplamıyla, ağ hızları donanım
kartıyla uyumlu. Geçmiş zamanı on saniyelik dilimin başlangıcını gösterdiği
için örnekleme anları arasındaki fark kesin olarak bilinmiyor. RAM ve swap
hesapları, kök ve ek disk dolulukları kontrol edildi. RAM için `free` ve
gopsutil sonuçları kendi hesaplama yöntemleriyle yeniden üretildi.

**Dağıtım sonrası container örnekleri.** İki farklı `collected_at` için
toplama tamdı. Çalışan tüm satırlarda CPU ve bellek istatistikleri mevcuttu.
Sentinel'in sağlık durumu, PIDS ve bellek limiti iki turda da Docker ile
eşleşti. Canlı host örneğinde yalnız CPU sıcaklığı eksikti.

**Eksik karşılaştırma.** Docker ve API farklı anlarda okundu. Bellek
farkının nedeni belirlenemedi. CPU yüzdeleri de farklı süreleri kapsıyor.
[Aynı zaman aralığında](linux-validation.md) cgroup v2 sayaçlarını ve
geçmişte bulunmayan 5 ve 15 dakikalık yükleri canlı örneklerle karşılaştır.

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
silme hatasında çerezi temizleyip 200 döner. [Panel](../web/app.js#L1170)
sonuçtan bağımsız olarak giriş sayfasına yönlendirir.

**Karar ve kabul.** Parola yazımı ile oturum iptalinin atomikliğini değerlendir.
API hata davranışını değiştirmeden önce kullanıcıyla kararlaştır. Geçici DuckDB'de
iki parola yolunu, profil değişikliğini, ikinci yazmanın hatasını, yeniden açılışı,
eşzamanlı giriş ve çıkış hatasını sına. Yarım güncelleme kalmamalı. Eski parola
ile yarışan bir giriş değişimden sonra geçerli oturum bırakmamalı.

## Ölçüm doğruluğu

### S05 Canlı grafik ve zaman aralığı

**Kod ve yerel deney.** [Canlı ekleme](../web/app.js#L495) yalnız `1h` için
çalışır. [Dakika etiketi](../web/app.js#L1303) son etiketle aynıysa yeni örnek
atlanır. 360 nokta sınırı geçen süreyi ölçmez. Daha uzun aralıklar ilk yüklemede
ve aralık seçiminde [geçmişi okur](../web/app.js#L384).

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

**Çözüm.** [Hız hesabı](../internal/monitor/collector.go#L347) her arayüz ve
disk için ardışık sayaçları ayrı karşılaştırır. Böylece bir cihazdaki artış
diğerinin sıfırlanmasını gizlemez. Eksik kaynak diğer kaynağın hızını bozmaz.
[Toplayıcı testleri](../internal/monitor/collector_test.go) ilk okuma,
kesinti, cihaz değişimi, sıfırlanma, toparlanma ve gerçek sıfırı kapsar.
[Geçici DuckDB](../internal/store/store_test.go) ve [panel testleri](../tests/dashboard.test.cjs)
geçersiz hızın sıfır görünmediğini doğruladı. [API etkisi](reference.md#ölçümler-ve-geçmiş)
mevcut işaret listesiyle sınırlı. Geçmiş kayıtlar yeniden hesaplanmadı.

**S09 üretim gözlemi.** Başlangıç diliminde geçmiş yanıtı ağ ve disk
hızlarını eksik işaretledi. Sonraki dilimde hızlar geçerliydi. Host disk
okuma sayaçlarının değişmediği iki aralıkta geçmiş geçerli sıfır gösterdi.

**Kabul.** S06 ve S08 öncesinde ağ ve disk geçerliliğini bağımsız sına.
İlk okuma, tek kaynak hatası, eksik arayüz, sayaç sıfırlanması, normale dönüş
ve gerçek sıfır hız için regresyon testleri ekle. İki karşılaştırılabilir
örnek yokken hız boş kalmalı. Geçerli toplamlar korunmalı. Panel, geçmiş
ve API etkisini kontrol et. Sözleşme değişikliği gerekirse önce karar al.

### S06 Disk trafiğinde çift sayım

**Karar.** Linux'ta hostun gördüğü her ana diski bir kez say.
[Disk seçimi](../internal/monitor/devices.go) sysfs üzerinden aygıta bağlı
ana diskleri bulur. Bölüm, LVM, yazılımsal RAID ve loop katmanları toplama
eklenmez. Disk doluluk hesabı değişmez.

**Doğrulama.** [S09](#s09-linux-ve-container-karşılaştırması) örneğinde
bölümleri çıkarmak iki aralıktaki yazma toplamını yarıya indiriyor.
[Linux testi](../internal/monitor/devices_linux_test.go) iki bağımsız diskle
aynı sayaçları içeren bölümleri ve sanal katmanları ayırır. Eksik sysfs
durumunda filtresiz toplam kullanılmaz. Dağıtım sonrası iki S09 aralığında
yazma hızları ana disk toplamına yakındı. İki aralıkta da okuma sıfırdı.

### S08 Ağ kapsamı ve düşük hızlar

**Karar.** Linux'ta [otomatik seçim](../internal/monitor/devices.go)
donanıma bağlı tüm kartları sayar. Docker bridge, veth ve loopback
varsayılan toplamı artırmaz. Açıkça belirtilen `NETWORK_INTERFACES`
listesi sanal arayüzler dahil önceliklidir. Uygun kart yoksa ağ verisi
kullanılamaz. [Hız gösterimi](../web/app.js#L1288) 1 B/s altındaki
değerlerde `undefined/s` yerine kesirli değer veya `<0.01 B/s` gösterir.

**Doğrulama.** Linux arm64 testinde iki kart, sanal arayüzler, boş donanım
seçimi ve elle seçim sınandı. [Panel testleri](../tests/dashboard.test.cjs)
sıfır, düşük hız ve birim geçişlerini kapsıyor. S09'daki iki aralığın ve
tam dakikanın sayaç farkları yerelde yeniden işlendi. Ana kart ve iki disk
için hesaplanan hızlar referansla eşleşti. Dağıtım sonrası iki S09 aralığında
geçmişteki RX ve TX hızları otomatik seçilen donanım kartıyla uyumluydu.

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
yazımından önce yapılır. [Kural okuması](../internal/monitor/collector.go#L468)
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
İlk deneyde yük, ağ ve disk I/O çubukları da eski değerlerle doldu.
S07 ağ ve disk I/O çubuklarını geçersiz örneklerde sıfırlar.

**Kabul.** Panel testlerinde eksik, eski, geçerli sıfır ve yeniden güncel
örnekleri ayır. Metin ve çubuklar aynı geçerlilik durumunu yansıtmalı. Bu kart
ilk 14 görevin sırasına eklenmedi.

### S16 Mevcut lint bulguları

**Yerel deney.** Kurulu golangci-lint v2.12.2, Go 1.26 ile derlendiğinden
Go 1.27 hedefini kabul etmedi. Geçici dizinde Go 1.27.5 ile derlenen v2.16.0,
`176f387` ve S02 kopyalarında aynı 12 bulguyu üretti. Yedi `Close` sonucu
denetlenmiyor, üç hata metni büyük harfle başlıyor ve iki yerde kullanımdan
kaldırılan `cpuTimes.Total()` çağrılıyor.

**Kabul.** İlgili testleri ve ölçüm davranışını koruyarak bulguları gider.
Go hedefiyle uyumlu `golangci-lint run ./...` ve `make check` geçmeli.

## Doğrulama kaydı

- Aşama 0'da Go ve JavaScript kaynakları, testler ve dağıtım tanımları incelendi.
  Node.js 26.12.1 ile `node --test tests/dashboard.test.cjs` çalıştırıldı.
  11 test geçti. S05, S08 ve S15 gözlemleri ayrı, geçici Node deneyleridir.
- Markdown bağlantıları, kart sırası, bağımlılıklar ve kabul ölçütleri kontrol
  edildi. Teknik referanstaki 25 HTTP rotası ve örnek dosyadaki 32 değişken
  ilgili belgelerle eşleşti.
- Aşama 0'da Go testleri, derleme, Compose çalıştırması, güvenlik taraması ve üretim
  kontrolleri yapılmadı. [Önceki Telegram sonuçları](telegram-validation.md)
  yalnız kendi tarih ve ortamları için geçerlidir.
