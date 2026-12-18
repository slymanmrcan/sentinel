# Sentinel üretim değerlendirmesi

**12 Aralık 2026 · Kaynak sürümü `58bb7c8`** · [Görev panosu](KANBAN.md) · [Geliştirme rehberi](development.md)

İlk inceleme depo kodunu, testleri ve örnek dağıtımı kapsar. S09 için operatör
ölçümleri eklendi. İmajın kaynak commit'i, proxy zinciri ve harici izleme doğrulanmadı. İş sırası,
öncelik ve durum için [panoyu](KANBAN.md) kullan.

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

**Kod ve ortam.** [İstemci IP seçimi](../internal/auth/auth.go#L326) varsayılan
olarak bağlantı adresini kullanır. Tek proxy arkasında ziyaretçiler aynı 15
dakikalık kilidi paylaşabilir. Güven açıldığında IP için son `X-Forwarded-For`
öğesi, [origin kontrolünde](../internal/auth/auth.go#L283) ise ilk iletilen host
ve protokol kullanılır. [Giriş testleri](../internal/httpapi/login_test.go)
gerçek proxy zincirini kapsamıyor. Genel giriş bütçesi de 429 üretebilir.

**Kabul.** Önce [proxy ayarlarını](configuration.md#https-ve-proxy), doğrudan
erişimi, CDN dahil başlıkların her geçişte nasıl yazıldığını ve HTTPS'i doğrula.
İzole testte iki istemcinin IP sayaçları bağımsız kalmalı. Güvenilmeyen
başlıklar kararı değiştirmemeli. Secure çerez, origin ve CSRF kontrolleri
geçmeli. Yapılandırma yeterliyse kodu değiştirme.

**İzole doğrulama · 12 Aralık 2026 · `4e3df01`.** Linux arm64 üzerinde geçici
DuckDB, test sertifikası ve Nginx 1.28 ile iki farklı istemci IP'si kullanıldı.
Nginx TLS'i sonlandırdı, `Host` ve `X-Forwarded-Host` için `$host`, protokol
için `$scheme`, XFF için `$proxy_add_x_forwarded_for` gönderdi. Geçici testte
ilk istemciye karşılık gelen IP kilidi doğrudan veritabanına yazıldı.

| `TRUST_PROXY_HEADERS` | Kilit anahtarı | İlk istemci | İkinci istemci |
|---|---|---|---|
| `false` | Nginx IP'si | 429 | 429 |
| `true` | İlk istemcinin IP'si | 429 | 200 |

Her iki durumda da çerezde `Secure`, `HttpOnly` ve `SameSite=Strict` doğrulandı.
İstemcinin eklediği başlıklar sonucu değiştirmedi. Farklı origin ile giriş ve
çıkış, ayrıca CSRF belirteci olmadan çıkış 403 döndü. Geçerli çıkış 200 döndü.
Depodaki Go testleri de geçti.

**Engel.** Canlı Nginx kuralları ve ağ erişimi depodan doğrulanamadı.
[Salt okunur kontroller](configuration.md#s04-salt-okunur-kontrol) bekleniyor.
Uygulama ve dağıtım ayarları değiştirilmedi.

**Opus taraması.** [Proxy güven modeli ve açık ortam soruları](#opus-s04-proxy-güven-modeli).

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

**Önceki kurulum.** Ölçümler kapalıyken de root olarak çalışan Sentinel'e
Docker soketi, Docker grubu ve host PID alanı veriliyordu. Salt okunur
dosya sistemi [Docker API yetkisini](https://docs.docker.com/engine/security/)
sınırlamıyordu.

**Değişiklik.** [Compose](../docker-compose.yml) ve [imaj](../Dockerfile)
`65532:65532` kullanır. Host PID paylaşımı, doğrudan Docker, systemd ve
D-Bus bağlantıları kaldırıldı. Docker ölçümleri için operatörün sağladığı
kısıtlı proxy seçildi. [Geçiş](configuration.md#mevcut-docker-kurulumunu-taşıma)
öncesinde dizin izinlerini ve etkin özellikleri kontrol et.

| Özellik | İncelenecek erişim |
|---|---|
| [Container toplama](container-metrics.md) | Compose yalnız kısıtlı proxy üzerinden iki GET isteği yapar. Doğrudan Unix soketi yerel binary'de desteklenir. |
| [Ağ ve portlar](../internal/monitor/host_network.go) | Host PID 1 ağ alanı, süreç dosya tanımlayıcıları. `pid: host` tek başına host ağ alanını seçmez. |
| [Diskler](../internal/monitor/filesystems_linux.go) ve [sistem bilgisi](../internal/monitor/system.go) | Mount listesi, aygıt kimliği, host kökü, süreçler, sıcaklık, işletim sistemi ve yeniden başlatma işareti |
| [Servisler](../internal/monitor/systemd.go#L87) ve [SSH](../internal/monitor/ssh.go) | Host kökü altındaki sistem veri yolu, systemd dizini ve isteğe bağlı `JOURNAL_GID` ile journal erişimi |

**İzole Linux arm64.** Etkin capability kümesi boştu, `NoNewPrivs=1` idi.
Salt okunur birime yerleştirilen test soketine erişim veren grubu ve grup
0'ı [başlangıç denetimi](../docker-entrypoint.sh) reddetti. Sentetik journal
kaydı yalnız ek grupla okundu. Docker proxy adresi olmadan 30 saniye arayla
iki yeni host örneği alındı. Geçici DuckDB ile iki açılışta sağlık kontrolü
geçti. [Proxy testi](../internal/monitor/containers_test.go) iki GET yolunu
ve yönlendirmelerin reddini doğruladı.

**Açık doğrulama.** Üretime dağıtılmadı. Host kökü erişimi sürüyor.
Gerçek proxy, dolaylı soket izinleri, D-Bus, journal, port sahipleri,
diskler ve canlı ölçümler [S09 listesiyle](linux-validation.md) karşılaştırılmalı.
Kayıpları açıklamadan görevi kapatma.

**Opus taraması.** [Yetki envanteri ve en az yetkili öneri](#opus-s01-yetki-envanteri).

### S03 Parola değişimi ve oturum iptali

**Düzeltme · 12 Aralık 2026.** Önceden parola değişimi ile oturum iptali
ayrı kaydediliyordu. Ayrıca eski parolayı doğrulayan bir giriş, iptalden sonra
oturum açabiliyordu. [Panelden değişiklik](../internal/auth/auth.go#L225) ve
[açılış eşitlemesi](../internal/auth/auth.go#L126) artık aynı
[DuckDB işlemini](../internal/store/auth.go#L57) kullanıyor. Oturum silinemezse
parola ve profil güncellemesi de geri alınır. Yalnızca profil değişirse
mevcut oturumlar korunur.

Parola değişikliği bcrypt işlemlerinden sonra giriş kilidini alır. Devam eden
giriş bitince o oturum da iptal edilir. Doğrulama sırasında parola değişmişse
eski özete dayanan güncelleme reddedilir. Şema ve API sözleşmesi değişmedi.

**Doğrulama.** [Eşzamanlı giriş testi](../internal/auth/auth_test.go) eski kodda
üç denemede de geçerli oturum buldu. Düzeltmeden sonra beş tekrar geçti.
Geçici DuckDB ile iki parola yolu, profil değişimi, [silme hatasından sonra
yeniden açılış ve tekrar deneme](../internal/store/auth_test.go) ve
[çıkış hatası](../internal/httpapi/login_test.go) sınandı. macOS arm64 üzerinde
`make test`, yarış testleri, vet ve derleme geçti. `make vulncheck` bulgu vermedi.
Bu kontrol sırasında S16'daki 12 lint bulgusu sürüyordu. Değişen satırlarda yeni bulgu yoktu.
İzole Linux arm64 ortamında tüm Go testleri ve derleme geçti. Üretime dağıtılmadı.

**Çıkış düzeltmesi.** Doğrulamadan sonra bağlantı kapandığında eski kod
silme işlemini iptal ediyor ve aynı çerezle yeni isteği kabul ediyordu.
[Çıkış](../internal/auth/auth.go#L215) artık kendi iki saniyelik süresini
kullanıyor. [Store](../internal/store/auth.go#L95) kalıcı silme tamamlanana
kadar ilgili oturumun özetini bellekte engelliyor. Saatlik bakımda ve
normal kapanışta silme tekrar deneniyor. Kalıcı silme gerçekleşmeden süreç
sonlanırsa eski çerez kalan süresi boyunca yeniden geçerli olabilir.

**Regresyon testleri.** Bağlantı koptuğunda ve normal çıkışta eski çerez
401 aldı, diğer oturum 200 aldı. Başarısız silmede DuckDB satırı hâlâ
varken oturum reddedildi. Bakım ve kapanış sonrası aynı veritabanı
yeniden açıldığında her iki silme de kalıcıydı.

**Opus taraması.** [Yarış durumu, atomiklik ve çıkış](#opus-s03-oturum-bulguları).

## Ölçüm doğruluğu

### S05 Canlı grafik ve zaman aralığı

**İlk inceleme.** Canlı ekleme yalnız `1h` için çalışıyordu. Dakika etiketi
son etiketle aynıysa yeni örnek atlanıyordu. 360 nokta sınırı geçen süreyi
ölçmüyordu. Daha uzun aralıklar yalnız ilk yüklemede ve aralık seçiminde
geçmişi okuyordu.

Boş grafiğe tam dakika başından itibaren her 30 saniyede bir dönüşümlü %10 ve
%97 CPU örnekleri verildi. Tarayıcı saati her adımda örnek zamanına eşitlendi.
İki saatte **240 girdiden 120 nokta** eklendi. Görünen en yüksek değer **%10**
oldu. Deney yalnız canlı eklemeyi kapsadı. DuckDB veri kaybına dair kanıt yok.

**Düzeltme ve doğrulama.** [Panel](../web/app.js) zaman damgasına göre
son saati tutuyor. Canlı örnekleri geçmişle birleştiriyor ve geç dönen
eski sorguları yok sayıyor. Aynı deneyde son saatin 120 noktası ve %97
zirvesi korundu. Dört aralığın yenilenmesi, eksik değerler, yinelenen
örnekler ve geçmiş kesintisi [test edildi](../tests/dashboard.test.cjs).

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
kullanılamaz. [Hız gösterimi](../web/app.js) 1 B/s altındaki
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

**Yerel deney.** [Panel](../web/app.js) güncel örnekte `unavailable: ["host"]`
ve eksik `uptime` için `0d 0h 0m` gösterdi. Üç dakika eski bir örnekte genel
durum eski olarak işaretlense de çalışma süresi ve süreç sayısı görünür kaldı.
İlk deneyde yük, ağ ve disk I/O çubukları da eski değerlerle doldu.
S07 ağ ve disk I/O çubuklarını geçersiz örneklerde sıfırlar.

**Düzeltme ve doğrulama.** Eski veya alınamayan host ölçümlerinde çalışma
süresi ve süreç sayısı temizleniyor. Yük ölçümü yoksa çubuk da boşalıyor.
[Panel testleri](../tests/dashboard.test.cjs) geçerli sıfırları, kesintiyi ve
yeni ölçüm geldiğinde değerlerin yeniden gösterildiğini doğruladı.

**Kabul.** Panel testlerinde eksik, eski, geçerli sıfır ve yeniden güncel
örnekleri ayır. Metin ve çubuklar aynı geçerlilik durumunu yansıtmalı. Bu kart
ilk 14 görevin sırasına eklenmedi.

### S16 Mevcut lint bulguları

**Yerel deney.** Kurulu golangci-lint v2.12.2, Go 1.26 ile derlendiğinden
Go 1.27 hedefini kabul etmedi. Geçici dizinde Go 1.27.5 ile derlenen v2.16.0,
`176f387` ve S02 kopyalarında aynı 12 bulguyu üretti. Yedi `Close` sonucu
denetlenmiyor, üç hata metni büyük harfle başlıyor ve iki yerde kullanımdan
kaldırılan `cpuTimes.Total()` çağrılıyor.

**Düzeltme.** Tekrarlanan uyarıların sınırı kaldırılınca macOS'ta 15 bulgu
göründü. Yedi kapanış uyarısı testlere aitti. Linux'a özgü disk keşfinde
de bir kapanış hatası denetlenmiyordu. Testler kapanış hatalarını raporluyor.
Uygulama okuma sonuçlarını koruyarak kapanış hatalarını günlüğe yazıyor.
İşlemci hesabında süreç başına kullanıcı, sistem ve Linux I/O bekleme
süreleri toplanıyor. Yeni regresyon testi bu hesabı kapsıyor.

**Doğrulama.** Yerelde `make check`, `go test -race ./...` ve derleme geçti.
macOS ve Linux arm64 üzerinde lint sıfır bulgu verdi. İzole Linux imajında
`go test -count=1 ./...` ve CGO ile derleme de geçti.
[CI](../.github/workflows/ci.yml) ve yerel `make lint` aynı sabit sürümle
çalışıyor. Kurulu linter sürümüne bağlı olarak kontrol atlanmıyor.

### S17 Panel okunabilirliği

**Yerel deney · 18 Aralık 2026.** 1440 px genişlikte panelde metin içeren
357 öğe 7–8 px idi. Kart alt bilgileri, durum rozetleri, tablo başlıkları ve
olay satırları bu boyuttaydı. `.metric-meta` metninin yüzeye karşı kontrastı
yaklaşık 2,7:1 idi. 768 px genişlikte üst çubuk sayfayı 35 px yatay kaydırıyordu.

**Çözüm.** [Stil dosyasında](../web/style.css) en küçük yazı boyutu 11 px.
Büyük harfli etiketler ve rozetler 11 px, veri metinleri 12 px, panel ve bölüm
başlıkları 13–15 px. `--muted` #858b8b oldu, sabit koyu metin grileri bu
değişkene bağlandı. [Grafik eksenleri](../web/app.js) aynı boyut ve rengi
kullanıyor. Üst çubuk eylemleri küçülmüyor. 1050 px altında sayfa başlığı,
900 px altında container etiketi gizleniyor. Ölçüm ve API davranışı değişmedi.

**Doğrulama.** Geçici DuckDB ve test ayarlarıyla macOS arm64 üzerinde çalıştırıldı.
1440 px'te tüm metinler 11 px veya üzerinde. 4,5:1 altında kontrastlı metin yok.
1440, 1280, 1024, 960, 901, 768, 761, 600, 375 ve 320 px genişliklerde sayfa
yatay taşmadı. 320 px'te sağlık rozeti kapsayıcısını 2 px aşıyor, sayfa
genişliği değişmiyor. Giriş sayfası ve parola penceresi kontrol edildi.
[Panel testi](../tests/dashboard.test.cjs) stil dosyasında ve grafik
eksenlerinde 11 px altını reddediyor. Test eski stillerle başarısız oldu.
`go test ./...` ve 14 panel testi geçti. Linux sunucudaki disk listesiyle
görünüm doğrulanmadı. Üretime dağıtılmadı.

**Kabul.** Panel ve giriş sayfasında 11 px altında metin kalmamalı. Bilgi
taşıyan metinler 4,5:1 kontrastı geçmeli. 320 px ve üzerinde yatay kaydırma
olmamalı. Mevcut panel testleri korunmalı.

### S18 Rota yetkilendirme testi

**Kod · 18 Aralık 2026.** 25 HTTP rotasından 18'inin HTTP düzeyinde testi
yoktu. Yeni bir rotanın `requireAuth` olmadan eklenmesini yakalayan kontrol
de yoktu.

**Çözüm.** [Rota testi](../internal/httpapi/routes_test.go) kayıtlı rotaları
[sunucu kaynağındaki](../internal/httpapi/server.go) `routes()` kayıtlarından
okur. Açık listede yalnız `/healthz`, giriş ve statik dosyalar var. Diğer 23
rota oturumsuz ve sahte çerezle 401 döndürmeli. Altı yazma rotası eksik veya
yanlış CSRF belirteci ve farklı origin ile 403 döndürmeli. Reddedilen istekler
oturumu ve olay geçmişini değiştirmemeli. Geçerli oturumla 17 okuma rotası
yanıt vermeli. Oturumsuz panel isteği `/login` adresine yönlenmeli. Uygulama
kodu değişmedi.

**Doğrulama.** 46 alt test geçti. Üç hata geçici olarak denendi: mevcut bir
rotadan `requireAuth` kaldırıldı, korumasız yeni rota eklendi ve CSRF
kontrolü kapatıldı. Test üçünü de yakaladı. Yeni testler yarış testiyle beş
kez tekrarlandı.

**Kabul.** Açık listeye bilinçli eklenmeyen her yeni rota oturum ve yazma
koruması testinden geçmeli. Rota kaydı `server.go` dışına taşınırsa test de
güncellenmeli.

### S19 Arka plan görevlerinde panic

**Yerel deney · 18 Aralık 2026.** Arka plan döngülerinde panic koruması
yoktu. Regresyon testleri düzeltmeden önce üç farklı sonuç gösterdi.

| Döngü | Düzeltme öncesi |
|---|---|
| Container toplama | Süreç çöktü. |
| Host ölçümü | Süreç çökmedi. Kapanış beklemesi panic'i tuttu ve döngü durdu. `/healthz` 90 saniye sonra 503 döner. Docker sağlıksız container'ı yeniden başlatmaz. |
| Telegram | Aynı nedenle bildirimler sessizce durdu. Panic yalnız kapanışta görüldü. |

**Çözüm.** [Kurtarma paketi](../internal/recovery/recovery.go) bir adımı
çalıştırır, panic'i yakalar ve yığın bilgisiyle loglar. Aynı döngü için log
dakikada en fazla bir kez yazılır. Sonraki kayıt atlanan sayıyı verir. Host
ölçümü, veri temizliği, container toplama, container istatistik istekleri,
Telegram olay döngüsü ve gönderimi korunur. Gönderimdeki panic tekrar
denenebilir hataya dönüşür ve gönderim sırası serbest kalır. Telegram
loglarında bot token'ı maskelenir. Container istatistik kilidi `defer` ile
bırakılır. Ölçüm, API ve veri biçimi değişmedi. HTTP handler panic'lerini
Go'nun HTTP sunucusu zaten yakalıyor.

**Doğrulama.** Container döngüsü, host ölçümü, Telegram başlangıcı, olay
döngüsü ve gönderimi için testler eklendi. Düzeltmeden önce container ve host
testleri süreci çökertti. Telegram testi teslimat beklerken başarısız oldu.
Düzeltmeden sonra panic'ten sonraki tur çalıştı ve panic logda görüldü.
`gofmt`, `go vet`, `go test ./...`, yarış testleri, 14 panel testi ve
`make build` macOS arm64 üzerinde geçti. Yeni testler yarış testiyle beş kez
tekrarlandı. Linux ve Docker imajında denenmedi. Üretime dağıtılmadı.

**Kalan risk.** Tekrarlayan panic süreci açık tutar, ölçümü veya bildirimi
düzeltmez. Host ölçümünde `/healthz` 503 döner. Telegram için ayrı bir durum
alanı yok. Yalnız log ve teslimat zamanları görünür. Bağımsız izleme
[S14](#s14-bağımsız-erişilebilirlik-takibi) kapsamında.

**Kabul.** Bir turdaki panic süreci kapatmamalı ve döngüyü durdurmamalı.
Sonraki tur çalışmalı. Panic yığın bilgisiyle loglanmalı. Tekrarlar logu
doldurmamalı. Token loga yazılmamalı.

### S20 Container log sınırı

**Kod · 18 Aralık 2026.** Compose dosyasında log ayarı yoktu. Docker'ın
varsayılan `json-file` sürücüsü sunucuda başka ayar yoksa logu sınırsız
büyütür. Sentinel `/healthz` dışındaki her API isteğini logluyor. Açık bir
panel sekmesi dakikada yaklaşık 14 istek gönderir. Docker'ın JSON satırıyla bu
günde yaklaşık 3 MB, yılda yaklaşık 1 GB eder. Bu, kaynak koddan yapılmış bir
tahmindir. Üretimdeki log boyutu ölçülmedi.

**Çözüm.** [Compose dosyası](../docker-compose.yml) Sentinel için `json-file`
sürücüsünü `max-size: 10m` ve `max-file: 3` ile kullanır. Docker bu container
için en fazla yaklaşık 30 MB log tutar ve en eski dosyayı siler. Bir sekme
sürekli açıksa bu, yaklaşık 10 günlük istek logu demektir. Servis ayarı,
sunucudaki Docker varsayılanlarından önce gelir. Uygulama kodu ve log biçimi
değişmedi. [Dağıtım testi](../tests/deployment.test.cjs) bu ayarı ve 100 MB
üst sınırını denetler. Test `make test` ve CI'da çalışır.

**Doğrulama.** Test düzeltmeden önce `logging` bölümü bulunamadığı için
başarısız oldu. Tek dosya, 100 MB üstü toplam ve `none` sürücüsü geçici olarak
denendi. Test üçünü de yakaladı. İzole kopyada örnek ayarlar ve `DOCKER_GID=999`
ile `docker compose config --quiet` geçti. Aynı kopyadan oluşturulan, hiç
başlatılmayan test container'ında Docker 29.8.2 `json-file`, `max-size=10m` ve
`max-file=3` değerlerini uyguladı. Test container'ı ve geçici ağı silindi.
Dosya dönüşümü uzun log yazılarak ayrıca denenmedi. Üretime uygulanmadı.

**Dağıtım.** Ayar yalnız yeniden oluşturulan container'a uygulanır.
`docker compose up -d --build` değişen ayar nedeniyle container'ı yeniden
oluşturur. Eski container'ın log dosyası da silinir. Gerekirse önce
`docker compose logs --no-color sentinel` çıktısını sakla. Geri dönüş için
`logging` bölümünü kaldırıp container'ı yeniden oluştur.

**Kabul.** Sentinel container'ının logu sınırlı olmalı ve en az iki dosyayla
dönmeli. `docker compose logs` çalışmaya devam etmeli. Toplam sınır 100 MB'ı
geçmemeli.

### S21 Panel ve hesap formları

**Düzeltme.** [Giriş formu](../web/login.html) oturum kontrolünü beklerken
tarayıcının varsayılan GET davranışına dönebiliyordu. Form POST kullanıyor
ve [gönderim işleyicisi](../web/login.js) bağlanınca etkinleşiyor.
[Parola penceresinde](../web/index.html) iptal ve kapatma düğmeleri formu
göndermiyor. Pencere kapandığında iki parola alanı da temizleniyor.

**Yerel doğrulama.** Chromium'da örnek verilerle 320–1440 px arasında 14
genişlikte yatay taşma görülmedi. Mobilde altı grafik serisi de seçilebilir.
İptal, kapatma ve Escape ile parola isteği gönderilmedi. Giriş isteği POST
olarak gönderildi. API ve veri şeması değişmedi. Üretime dağıtılmadı.

### S22 Panel dosyaları ve önbellek

**Bulgu.** Panel güncellenince HTML yeni ikonları içeriyordu. CSS ve JavaScript
adresleri aynı kaldığından önbellekteki eski dosyalar kullanılabiliyordu.
Eski CSS ikonlara boyut ve çizgi rengi vermiyor, eski JavaScript örnek sayısının
yanına `1h window` yazıyordu. Üretimde hangi katmanın eski dosyaları verdiği bilinmiyor.

**Düzeltme.** [HTTP sunucusu](../internal/httpapi/server.go) başlangıçta giriş ve
panel sayfalarındaki statik dosya adreslerine içerikten hesaplanan bir özet ekler.
Yalnız eşleşen dosyaları tarayıcı uzun süre saklayabilir. HTML, API yanıtları
ve geriye uyumluluk için korunan eski dosya adresleri `no-store` kullanır.

**Yerel doğrulama.** Chromium'da `134c116` sürümünün CSS ve JavaScript dosyaları
önbellekteyken siyah menü ikonları 300×150 px ölçüldü. Aynı sekmede yeni
adreslerle 18×18 px ölçüldü. 320, 390, 1094 ve 1440 px genişlikte yatay taşma
görülmedi. [HTTP testleri](../internal/httpapi/static_test.go) giriş, oturum
denetimi, dosya içeriği ve hatalı adresleri kapsıyor. Üretime dağıtılmadı.

## Opus taraması

**12 Aralık 2026 · Claude Opus 5.5 · Kaynak `241b32d` · Statik inceleme.**
S01, S03 ve S04 için kod, Compose ve belgeler bağımsız olarak incelendi.
Önceki kart metinleri doğru kabul edilmedi. Kod değiştirilmedi. Test, container
veya üretim erişimi kullanılmadı. Bu bölüm karar önerisidir. Kart durumları
değişmedi.

**Kod** kaynaktan doğrudan çıkan davranışı gösterir. **Olası** Linux veya Docker
davranışına dayanır ve izole Linux'ta doğrulanmalıdır. **Ortam** üretim
yapılandırması görülmeden kesinleşmez.

### Opus S01 yetki envanteri

| Erişim | Kullanan kod | Gereklilik |
|---|---|---|
| [`/proc:/host/proc:ro`](../docker-compose.yml#L73) | [Host ağ sayaçları](../internal/monitor/host_network.go#L24), [mount listesi](../internal/monitor/filesystems_linux.go#L21), [portlar](../internal/monitor/host_network.go#L61). gopsutil `HOST_PROC` ile CPU, RAM, süreç ve yükü de buradan okur. | Gerekli |
| [`/sys:/host/sys:ro`](../docker-compose.yml#L74) | [Donanım kartı ve disk seçimi](../internal/monitor/devices.go#L18), [sıcaklık](../internal/monitor/system.go#L106) | Gerekli. Container'ın kendi `/sys` dizini kendi ağını gösterir. |
| [`/:/host/root:ro`](../docker-compose.yml#L75) | [Kök disk](../internal/monitor/collector.go#L262), [ek diskler](../internal/monitor/filesystems.go#L28), [os-release ve yeniden başlatma işareti](../internal/monitor/system.go#L86), [SSH](../internal/monitor/ssh.go#L44) ve [servis](../internal/monitor/systemd.go#L238) journal'ı, [D-Bus yolu](../internal/monitor/systemd.go#L94) | Gerekli. Disk dolulukları bu olmadan ölçülemez. |
| [`pid: "host"`](../docker-compose.yml#L5) | Kodda doğrudan kullanılmıyor. Süreç ve sayaç okumaları `/host/proc` üzerinden yapılıyor. | Büyük olasılıkla gereksiz. S09 ile doğrula. |
| [`docker.sock`](../docker-compose.yml#L77) ve [`DOCKER_GID`](../docker-compose.yml#L89) | Yalnız [container listesi](../internal/monitor/containers.go#L134) ve [istatistik](../internal/monitor/containers.go#L164) için iki GET | Container paneli için gerekli. Tam API gerekmez. |
| [`/run/systemd:ro`](../docker-compose.yml#L80) | `systemctl`, systemd'nin çalıştığını `/run/systemd/system` ile denetler | Muhtemelen gerekli |
| [`/run/dbus/system_bus_socket`](../docker-compose.yml#L81) | [Kod](../internal/monitor/systemd.go#L93) önce host kökündeki veri yolunu seçer | Bugün fiilen kullanılmıyor. Zararsız. |

**Sınıf.** Tek başına sömürülebilir bir açık değil. Önce Sentinel'de kod
çalıştırma gerekir. Mevcut korumalar gerçek: `cap_drop: ALL`,
`no-new-privileges`, salt okunur kök, yayınlanmayan port, girişten önce yalnız
login, statik dosyalar ve sağlık kontrolü. Sorun etki alanında. Uygulamanın her
ihtiyacı salt okunur, verilen yetki host root'a eşdeğer.

**Root'a giden yollar.** Kod çalıştırma durumunda üç ayrı yol var:

1. **Kod.** Doğrudan `docker.sock`. `:ro` Docker API'yi kısıtlamaz.
2. **Olası.** `/host/root/run/docker.sock`. Docker bind mount'u alt mount'ları
   da bağlar. Salt okunur mount socket bağlantısını engellemez. Socket
   `root:docker 0660`. Süreç uid 0 olarak sahip izniyle bağlanır.
3. **Olası.** D-Bus ve `/run/systemd/private`. Yetenekleri düşürülmüş uid 0 da
   systemd ve polkit tarafından root sayılabilir. Bu durumda `StartUnit` veya
   `systemd-run` ile host'ta komut çalıştırılabilir.

**Ek kod ve olası etkiler.** [İmaj](../Dockerfile) kullanıcı belirtmez. Dosya
sahibi root olduğundan uid 0, DAC_OVERRIDE olmadan da `/etc/shadow`, SSH host
anahtarları ve `/var/lib/docker/volumes` altındaki root verilerini okuyabilir.
`pid: host`, host süreçlerine sinyal göndermeyi mümkün kılar. AppArmor'ın
docker-default profili bunu büyük olasılıkla engeller. Bu ortama bağlıdır.

**Nginx'in etkisi.** Doğrudan portu ve TLS'i yönetir, olasılığı azaltır. Kod
çalıştırma sonrasındaki etkiyi değiştirmez. infra_net üzerindeki her container
`sentinel:8000` adresine Nginx'i atlayarak ulaşabilir.

**Socket proxy.** Tek başına yetersiz. Süreç root kaldıkça 2. ve 3. yol açık
kalır. Yol önekine göre filtreleyen genel proxy'ler, ör. `CONTAINERS=1`,
`GET /containers/{id}/json` ile diğer container'ların ortam değişkenlerini,
`export` ve `archive` ile dosya sistemlerini de açar. Proxy yalnız iki yola izin
vermeli. [Yapılandırma](../internal/config/config.go#L205) ve
[istemci](../internal/monitor/containers.go#L114) bunu Go değişikliği olmadan
destekler. Proxy public Nginx değil, yalnız Sentinel ile paylaşılan `internal`
ağdaki ayrı bir container olmalı.

**Non-root.** Süreç docker grubunda değilse host kökü üzerinden socket erişimi
kapanır. Mount'ları daraltmak gerekmez. Beklenen etkiler:

- `/proc`, `/sys`, os-release ve disk doluluk sorguları herkese açık dosyalar.
- `systemctl show` yetkisiz kullanıcıya açık.
- Journal için host'taki `systemd-journal` GID'i `group_add` ile eklenmeli.
- `./data` sahipliği değişmeli.
- [Port ve süreç eşlemesi](../internal/monitor/host_network.go#L98), tam
  yetenekli root süreçleri için `cap_drop: ALL` nedeniyle bugün de büyük
  olasılıkla "Unknown". Üretim panelinde kontrol et.
- Üst dizini 0700 olan bir mount noktasının doluluğu okunamayabilir.

**En az yetkili öneri.** `pid: host` kaldırılır. Sentinel non-root çalışır.
Socket mount'u ve `DOCKER_GID` kaldırılır. Docker API'ye iki yollu proxy ile
ulaşılır. `/proc`, `/sys` ve `/` mount'ları kalır. İki adım birlikte
yapılmalı. Yalnız proxy veya yalnız non-root kod çalıştırma sonucunu değiştirmez.
Container paneli kullanılmıyorsa proxy yerine özelliği kapatıp socket'i kaldırmak
daha basittir.

**Maliyet.** En fazla 64 container için 30 saniyede bir yaklaşık 1 ms ek
gecikme ve proxy için 5–15 MB RAM. Bakımda güncel tutulacak bir container daha.
İşletimde tek seferlik `chown`, GID ayarı ve S09 tekrarı.

### Opus S03 oturum bulguları

Bu bölüm düzeltme öncesindeki durumu anlatır. [Güncel sonuç](#s03-parola-değişimi-ve-oturum-iptali) yukarıdadır.

**Kod · yarış durumu.** [Giriş](../internal/auth/auth.go#L132) kullanıcıyı
okuma, bcrypt ve [oturum oluşturma](../internal/auth/auth.go#L192) adımlarını
`loginMu` altında yapar. [Parola değişimi](../internal/auth/auth.go#L222) bu
kilidi almaz. Giriş eski hash'i okur, değişim parolayı yazıp oturumları siler,
ardından giriş oturum oluşturur. Bu oturum TTL dolana kadar kalır.
[Oturum sorgusu](../internal/store/auth.go#L95) parola sürümünü denetlemez.
Eski parolayı bilen ve üç saniyede bir giriş yapan biri için olasılık
değişim başına yaklaşık %2–3. Parola sızıntısından şüphelenilen anda önemlidir.

**Kod · atomiklik.** [Parola yazımı ve oturum silme](../internal/auth/auth.go#L242)
iki ayrı ifadedir. İkinci yazma başarısızsa parola değişmiş olsa da
[API 500 döner](../internal/httpapi/server.go#L239). [Açılış eşitlemesinde](../internal/auth/auth.go#L126)
süreç kapanır. Sonraki açılışta parola eşleştiği için iptal tekrar denenmez.

**Öneri.** Tek bir store metodu iki ifadeyi `BeginTx` içinde çalıştırmalı ve
iki parola yolu bunu kullanmalı. [Tek bağlantı sınırı](../internal/store/store.go#L128)
nedeniyle transaction içinde `s.db` kilitlenme yaratır. Tüm ifadeler `tx`
üzerinden yazılmalı. Yarış için `ChangePassword`, yazma ve silme sırasında
`loginMu.Lock()` almalı. Bcrypt işlemleri kilidin dışında kalmalı. Bu sırada
gelen girişler bir saniyelik 429 alır. Oturum tablosuna parola sürümü eklemek
gereksiz karmaşıklık.

**Kod · çıkış.** [Çıkış](../internal/httpapi/server.go#L206) silme hatasında
çerezi temizleyip 200 döner. Kalan oturum yalnız token önceden çalındıysa
kullanılabilir ve TTL ile biter. Hata durumunda çerezi korumak önerilmez. Asıl
iptal aracı parola değişimidir. İsteğe bağlı olarak silme işlemi
[giriş hatası kaydındaki](../internal/auth/auth.go#L173) gibi
`context.WithoutCancel` kullanabilir.

**Eşzamanlılık.** `TryLock` ve [genel bütçe](../internal/auth/login_budget.go)
doğru tasarlanmış ve testli. İki eşzamanlı parola değişiminde son yazan kazanır.
Tek admin için önemsiz. Parola değişimi ve çıkış için test yok.

### Opus S04 proxy güven modeli

| Konu | Değerlendirme |
|---|---|
| `TRUST_PROXY_HEADERS=false` | **Kod.** Nginx arkasında tüm istemciler [Nginx IP'sini](../internal/auth/auth.go#L336) paylaşır. İnternetten beş hatalı deneme admini 15 dakika kilitler ve tekrarlanabilir. Üretim değeri bilinmiyor. |
| `true` ve son XFF öğesi | **Kod.** Tek Nginx geçişi ve `$proxy_add_x_forwarded_for` için [doğru](../internal/auth/auth.go#L330). [Testli](../internal/httpapi/login_test.go#L94). |
| `true` ve kaynak denetimi | **Olası.** XFF bağlantı kaynağına bakılmadan kabul edilir. infra_net'teki ele geçirilmiş bir container IP kilidini atlatabilir veya başka bir IP'yi kilitleyebilir. Önce ağ envanteri çıkarılmalı. |
| CDN | **Ortam.** Son XFF öğesi CDN uç sunucusu olur. Nginx'te `real_ip` gerekir. |
| CSRF | **Kod.** Oturuma bağlı token, [sabit zamanlı karşılaştırma](../internal/auth/auth.go#L280), [SameSite=Strict](../internal/auth/auth.go#L258) ve Origin denetimi. Ek önlem gereksiz. |
| `X-Forwarded-Host` ilk öğesi | **Kod.** Nginx ezmezse [origin denetimi](../internal/auth/auth.go#L308) yanıltılabilir. Tarayıcıda özel başlık CORS ön denetimi gerektirir, Sentinel buna yanıt vermez. CSRF token'ı da gerekir. Değişiklik gereksiz. |
| Hız sınırı | **Kod.** IP başına 5 deneme ve 15 dakika kilit, genel 10 deneme ve 3 saniyede bir dolum. IPv6 kilidi tam adres başına tutulur. Genel bütçe tahmini günde yaklaşık 28.800 ile sınırlar. Bütçeyi tüketerek admin girişini engellemek teorik. Çözümü `limit_req` değil, VPN veya IP izin listesi. |
| Çerez ve HSTS | **Ortam.** `AUTH_COOKIE_SECURE` varsayılanı `false`. [Uygulama](../internal/httpapi/server.go#L283) HSTS göndermez. Nginx'in işi. `__Host-` öneki gereksiz. |

**Üretimde doğrulanacaklar.** `TRUST_PROXY_HEADERS`, `AUTH_COOKIE_SECURE` ve
`AUTH_ALLOWED_ORIGINS` değerleri. Nginx'teki Host, XFF, X-Forwarded-Proto ve
X-Forwarded-Host başlıkları. CDN ve HSTS. infra_net üyeleri. Panelin IP veya
VPN ile kısıtlanması. AppArmor, Docker sürümü, kalıcı journal ve `SYSTEMD_UNITS`.

### Opus karar tablosu

| Bulgu | Gerçek risk | Mevcut korumalar | Zorunlu | Minimum değişiklik | Bozabileceği | Zorluk |
|---|---|---|---|---|---|---|
| S01 · Kod çalıştırma sonrası root'a üç yol | Orta. Düşük olasılık, tam host etkisi. P0 yerine P1. | `cap_drop`, `no-new-privileges`, salt okunur kök, port yok | Evet, non-root ve sıkı proxy birlikte | `user:`, journal GID, `chown data`, socket ve `DOCKER_GID` kaldırma, iki yollu proxy ve `CONTAINER_API_URL` | Sahiplik değişmezse DuckDB yazımı, izinsiz mount doluluğu, grup eksikse journal | Orta, S09 dahil yaklaşık 1 gün |
| S01 · Root'a ait host dosyaları | Orta | Salt okunur mount | Non-root ile çözülür | Yukarıdaki | — | — |
| S01 · `pid: host` | Düşük | AppArmor, ortama bağlı | Hayır, ucuz | Satırı kaldırmak | Süreç listesi ve sayısı. Beklenmiyor, S09 ile doğrula. | Kolay |
| S01 · Genel socket proxy | Yanlış güven hissi | — | Önerilmez | Yalnız sıkı izin listesi | — | — |
| S01 · Fazladan D-Bus mount'u | Çok düşük | — | Hayır | Bırak | — | — |
| S03 · Parola değişimi ve giriş yarışı | Düşük-orta | Yalnız girişler arası kilit | Evet | Değişimde `loginMu.Lock()` | Değişim sırasında bir saniyelik 429 | Kolay |
| S03 · Atomik olmayan iptal | Düşük | — | Evet | Transaction'lı store metodu | Yanlış uygulamada kilitlenme | Kolay |
| S03 · Çıkış hatası | Düşük | Çerez temizliği, TTL | Hayır | İsteğe bağlı `WithoutCancel` | — | Çok kolay |
| S04 · `false` iken ortak kilit | Orta, ortama bağlı | — | Değer yanlışsa evet | `TRUST_PROXY_HEADERS=true` | Nginx XFF yazmazsa yanlış IP | Kolay |
| S04 · XFF kaynağı denetimsiz | Düşük, teorik | Genel bütçe | Şimdilik hayır | infra_net envanteri, gerekirse Nginx ile ayrı ağ | Ağ değişikliği | Kolay-orta |
| S04 · `X-Forwarded-Host` | Çok düşük | CSRF, SameSite | Hayır | Bırak | — | — |
| S04 · Secure çerez ve HSTS | Ortama bağlı | HttpOnly, Strict | Doğrulama gerekli | `.env` ve Nginx kontrolü | — | Kolay |
| S04 · IPv6 ve bütçe tüketme | Düşük | Genel bütçe, bcrypt | Hayır | Gerekirse VPN veya IP izin listesi | — | — |

### Opus önerisi

**Yapılmalı.** Üretimde proxy ayarları ve başlıklar doğrulanmalı. Bu sıfır kodla
dışarıdan admin kilitleme riskini kapatır. S03 kilit ve transaction düzeltmesi
yaklaşık 30 satır ve iki testle yapılmalı. S01'de `pid: host` kaldırılmalı,
non-root ve iki yollu proxy birlikte uygulanmalı, S09 tekrarlanmalı. Uygulamanın
ihtiyacı salt okunur. Bugün tek bir hata sunucudaki tüm servisleri etkiler.

**Kalmalı.** `/proc`, `/sys` ve `/` mount'ları. Çıkış davranışı, origin ve CSRF
tasarımı. Uygulama içi HSTS ve `__Host-` öneki eklenmemeli. IPv6 gruplaması ve
güvenilir proxy CIDR kodu, infra_net envanteri sorun gösterirse yeniden
değerlendirilmeli.

**Doğrulanmalı.** D-Bus yolu ve `/host/root/run/docker.sock` erişimi S01
uygulamasından önce izole Linux'ta salt okunur komutlarla sınanmalı.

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
- 12 Aralık 2026'da `241b32d` üzerinde S01, S03 ve S04 için statik
  [Opus taraması](#opus-taraması) yapıldı. Test, container ve üretim erişimi
  kullanılmadı. **Olası** etiketli bulgular izole Linux doğrulaması bekliyor.
