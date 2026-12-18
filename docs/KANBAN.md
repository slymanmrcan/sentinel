# Sentinel görev panosu

[Çalışma rehberi](development.md) · [Bulgular ve kabul ölçütleri](assessment.md) · [Linux kontrol listesi](linux-validation.md) · [Kurulum](README.tr.md)

**Aşama 0 · Hazırlık — Tamamlandı.** Yol haritası, kaynak incelemesi ve çalışma
süreci belgelendi. [Yerel doğrulama kaydı](assessment.md#doğrulama-kaydı)
üretim ortamını kapsamıyor. **Aşama 1 · S02 ve S03 tamamlandı. S09 için eşzamanlı cgroup ve yük ölçümü bekleniyor.**

## Uygulama sırası

Numara çalışma sırasını, öncelik risk düzeyini gösterir. P0 kritik, P1 yüksek,
P2 normal önceliktir. Kart başlığı ilgili bulguya ve kabul ölçütlerine gider.
Son sütundaki çizgi, görevin henüz doğrulama sonucu veya commit'i olmadığını belirtir.

| Sıra | Görev | Öncelik | Tür | Durum | Bağımlılık veya karar | Sonuç / commit |
|---:|---|---|---|---|---|---|
| **1. aşama** | **Güvenlik ve mevcut durum** | | | | | |
| 1 | [S02 · Go sürümü, bağımlılıklar ve güvenlik taraması](assessment.md#s02-go-sürümü-ve-güvenlik-taraması) | P0 | Güvenlik | Tamamlandı | Hazırlık tamamlandı | `9198fbe` · Go 1.27.5 · 3 ortamda 0 bulgu · Linux arm64 ve amd64 DuckDB testleri geçti |
| 2 | [S09 · Linux sunucusu referans ölçümleri](assessment.md#s09-linux-ve-container-karşılaştırması) | P1 | Ölçüm | Doğrulama | Eşzamanlı cgroup ve yük ölçümü | `78e1997` · Host sayaçları geçmişle uyumlu. İki turda Sentinel sağlığı, PIDS ve bellek limiti Docker ile eşleşti. |
| 3 | [S04 · Reverse proxy, istemci IP ve giriş güvenliği](assessment.md#s04-proxy-ve-giriş-kilidi) | P1 | Yapılandırma | Engellendi | [Üretim ayarları ve ağ erişimi](configuration.md#s04-salt-okunur-kontrol) | İzole Nginx testinde güven açıkken iki IP ayrı, kapalıyken aynı kilidi kullandı. |
| 4 | [S14 · Bağımsız erişilebilirlik takibi](assessment.md#s14-bağımsız-erişilebilirlik-takibi) | P1 | İşletim | Karar bekliyor | Mevcut izleyici ve bildirim kanalı | — |
| 5 | [S01 · Docker socket ve host yetkileri](assessment.md#s01-docker-ve-host-yetkileri) | P0 | Güvenlik | Doğrulama | Operatörün kısıtlı proxy'si ve S09 karşılaştırması | `2e4352a` · İzole Linux'ta root olmadan iki ölçüm, journal grubu, soket denetimi ve yeniden açılış doğrulandı. |
| 6 | [S03 · Oturum ve parola yönetimi](assessment.md#s03-parola-değişimi-ve-oturum-iptali) | P1 | Güvenlik | Tamamlandı | Kalıcı silmeden önceki ani kapanış riski belgelendi | `1e430a2` · Parola ve oturum iptali tek işlemde. Çıkışta bağlantı kesilmesi, silme hatası, bakım ve yeniden açılış testleri geçti. |
| **2. aşama** | **Ölçüm doğruluğu** | | | | | |
| 7 | [S05 · Canlı grafik örnekleri ve zaman penceresi](assessment.md#s05-canlı-grafik-ve-zaman-aralığı) | P1 | Panel | Tamamlandı | Dört zaman aralığı | Son saatte 120 ölçüm ve %97 zirve korundu. Dört aralık yerelde doğrulandı. |
| 8 | [S07 · Sayaç kesintileri ve sahte hız sıçramaları](assessment.md#s07-sayaç-kesintisi-ve-hız-hesabı) | P1 | Ölçüm | Tamamlandı | Hız ve toplam geçerliliği | `ffea1d0` · İlk okuma, kesinti, toparlanma, geçmiş ve panel testleri geçti |
| 9 | [S06 · Disk I/O çift sayımı](assessment.md#s06-disk-trafiğinde-çift-sayım) | P1 | Ölçüm | Tamamlandı | S07 ve ana diskler | `856d8f2` · Linux arm64 testinde iki disk birer kez sayıldı |
| 10 | [S08 · Ağ arayüzleri ve düşük hızlar](assessment.md#s08-ağ-kapsamı-ve-düşük-hızlar) | P1 | Ölçüm ve panel | Tamamlandı | S07 ve donanım kartları | `4598e59` · Linux otomatik ve elle seçim, düşük hız ve S09 sayaç testleri geçti |
| **3. aşama** | **Alarm güvenilirliği** | | | | | |
| 11 | [S11 · Ek disk alarmlarının bağımsızlığı](assessment.md#s11-ek-disk-alarmlarının-bağımsızlığı) | P1 | Alarm | Sırada | Kök ve ek disk senaryoları | — |
| 12 | [S10 · SSH journal ve systemd uyumu](assessment.md#s10-ssh-journal-takibi) | P1 | Uyumluluk | Sırada | S09 sonrası koşullu öncelik | — |
| 13 | [S13 · DuckDB yazma hataları ve bildirimler](assessment.md#s13-veritabanı-kesintisi-ve-bildirimler) | P2 | Dayanıklılık | Sırada | S14 ve izole test ortamı | — |
| **4. aşama** | **Performans** | | | | | |
| 14 | [S12 · CPU, RAM, DuckDB ve kaynak sınırları](assessment.md#s12-kaynak-sınırları-ve-duckdb) | P2 | Performans | Sırada | S09 verileri ve temsili yük | — |

- **S09** için S01 öncesi referansı sakla. S01 sonrasında ve ölçüm düzeltmelerinden
  sonra aynı kontrolleri tekrarla. Her karşılaştırmayı ilgili görevle ilişkilendir.
- **S10** üretimde `TELEGRAM_SSH_ENABLED=true` ise ilk S09 kaydının hemen
  ardından, S04'ten önce yapılır. Bu durumda 12. sırada tekrarlanmaz.
  İlk S09 kaydına göre sıra değişmedi. Ayar değişirse önceliği tekrar değerlendir.

## Henüz sıralanmamış bulgular

- [S15 · Eksik ve eski host verilerinin panelde gösterimi](assessment.md#s15-eksik-ve-eski-host-verileri)
  · P1 · Panel · Tamamlandı · Eski ve eksik örnekler, gerçek sıfır ve toparlanma testleri geçti.
- [S16 · Mevcut lint bulguları](assessment.md#s16-mevcut-lint-bulguları)
  · P2 · Kod kalitesi · Tamamlandı · `9bb32c6` · macOS ve Linux arm64 üzerinde lint temiz. CI aynı sürümü kullanıyor.
- [S17 · Panel okunabilirliği](assessment.md#s17-panel-okunabilirliği)
  · P2 · Panel · Tamamlandı · En küçük yazı 11 px, metin kontrastı en az 4,5:1,
  320 px ve üzerinde yatay taşma yok. `8d268c7` · Yerelde doğrulandı, üretime dağıtılmadı.
- [S18 · Rota yetkilendirme testi](assessment.md#s18-rota-yetkilendirme-testi)
  · P2 · Test · Tamamlandı · 23 korumalı rota oturumsuz 401, altı yazma rotası
  CSRF veya origin hatasında 403. Üç bozma denemesi yakalandı. `a7b169c` · Yerelde doğrulandı.
- [S19 · Arka plan görevlerinde panic](assessment.md#s19-arka-plan-görevlerinde-panic)
  · P1 · Dayanıklılık · Tamamlandı · Panic sonrası host, container ve Telegram
  döngüleri sürüyor. Log dakikada bir, token maskeli. `cb1bfff` · macOS'ta doğrulandı,
  Linux'ta denenmedi, üretime dağıtılmadı.
- [S20 · Container log sınırı](assessment.md#s20-container-log-sınırı)
  · P2 · İşletim · Tamamlandı · Compose logu en fazla 3 × 10 MB tutuyor. Docker
  ayarı test container'ında uyguladı. Üretime uygulanmadı.
- [S21 · Panel ve hesap formları](assessment.md#s21-panel-ve-hesap-formları)
  · P1 · Panel · Tamamlandı · `9a45797` · Giriş ve iptal davranışları ile mobil menü
  yerelde doğrulandı. Üretime dağıtılmadı.
- [S22 · Panel dosyaları ve önbellek](assessment.md#s22-panel-dosyaları-ve-önbellek)
  · P1 · Panel · Tamamlandı · Chromium'da eski CSS ve JavaScript önbellekteyken
  aynı sekmede menü ikonları 300×150 px yerine 18×18 px gösterildi. Yerelde doğrulandı.

## Güncelleme kuralı

Aynı anda tek kart üzerinde çalış. Durumlar **Karar bekliyor**, **Sırada**,
**Devam ediyor**, **Doğrulama**, **Engellendi** ve **Tamamlandı**.
Kararı veya engeli ilgili bulguya, kısa doğrulama sonucunu ve varsa commit
referansını karta yaz. [Kapanış adımlarını](development.md#görev-akışı) izle.
