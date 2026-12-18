# Geliştirme ve doğrulama rehberi

[Görev panosu](../KANBAN.md) · [Üretim değerlendirmesi](assessment.md) · [Teknik referans](reference.md)

## Görev akışı

1. Panodan üzerinde çalışılması istenen tek kartı seç. Geçerli proje talimatlarını,
   `git status --short --branch`, `git diff`, `git diff --cached` ve son commit'leri
   kontrol et. Kullanıcının mevcut değişikliklerini koru.
2. Kabul ölçütünü, ilgili kodu ve testleri oku. Sorunu yeniden üret veya koşulu
   kaynakta izle. Kök nedeni, etkilenen özellikleri ve geriye uyumluluğu yaz.
   Başka bir sorun bulursan ayrı kart aç. Sırasını kendiliğinden değiştirme.
3. Mimari, güvenlik sınırı, yetkilendirme, veri saklama, migration, dış API
   davranışı veya mevcut özellikler konusunda belirsizlik varsa **Karar bekliyor**
   durumunda seçenekleri ve etkilerini kullanıcıyla netleştir. Eksik ortam veya
   erişim işi durduruyorsa **Engellendi** durumunda hangi kanıtın eksik olduğunu yaz.
4. **Devam ediyor** aşamasında mümkünse önce hatayı gösteren regresyon testi
   yaz. Mevcut mimari içinde en küçük değişikliği yap. Testleri zayıflatma.
   Ölçülemeyen değeri gerçek sıfırdan ayır. Performans kararını ölçüme dayandır.
5. **Doğrulama** aşamasında aşağıdaki kontrollerden ilgili olanları çalıştır.
   Tam farkı yeniden incele. Eski hataları, yeni hataları ve çalıştırılamayan
   kontrolleri ayır. Yerel test, izole Linux ve üretim sonuçlarını ayrı kaydet.
6. İlgili belge ve kartı güncelle. Kabul ölçütleri karşılandığında **Tamamlandı**
   olarak işaretle. Yalnız görev dosyalarını seçerek ekle. `git diff --cached`
   ve `git diff --cached --check` ile son kapsamı incele. Her görev için ayrı
   yerel commit oluştur. Commit kimliğini rapora yaz, sonraki pano güncellemesinde
   karta ekle. Bunun için geçmişi yeniden yazma.
7. İnceleme, kök neden, değişen dosyalar, test sonuçları, kalan riskler,
   uyumluluk, dağıtım, geri dönüş, commit ve sıradaki görevi raporla. Dur ve
   sonraki görev için kullanıcıdan talimat bekle.

## Güvenli çalışma ortamı

- Üretimde değişiklik, servis yeniden başlatma veya dağıtım yapma. Git push
  yapma. Harici servis kurma ve gerçek bildirim gönderme işlemleri ayrıca onay gerektirir.
- Testlerde geçici DuckDB ve sentetik veri kullan. `metrics.db`, `data/` ve
  üretim yedeklerini açma. [Başlangıç](../internal/app/app.go) migration ve
  yönetici eşitlemesi yapabilir. `make run` çalışma dizinindeki `.env` dosyasını
  okuyabilir. Yerel denemeyi ayrı bir dizinde, test ayarlarıyla çalıştır.
- Parolaları, token'ları, çerezleri, kişisel bilgileri ve ham günlükleri
  paylaşma. Compose çıktısı için yalnızca `config --quiet` kullan.
- Sürüm ve bağımlılık değişikliklerini gerekçelendir. DuckDB sürümü, dosya
  uyumu ve geri dönüşü ayrı değerlendir. Kaynak limitlerini ölçmeden değiştirme.

## Kapsama göre kontroller

| Kapsam | Kontrol |
|---|---|
| Tüm görevler | `git diff --check`, eklenen dosyalar dahil hazırlanan farkın incelenmesi |
| Belgeler | Dosya, başlık ve satır bağlantılarını kontrol et. Kart sırasını, kimliklerini, bağımlılıkları ve kabul ölçütlerini kaynakla karşılaştır. Uygulama derlemesi gerekmez. |
| Go | `make fmt-check`, ilgili paket testleri, `go test ./...`, `go test -race ./...`, `go vet ./...`, `make lint`, `make build` |
| Panel | `node --test tests/dashboard.test.cjs` ve etkilenen gösterim için regresyon senaryoları |
| Dağıtım | `node --test tests/deployment.test.cjs`, izole kopyada `docker compose --env-file .env.example config --quiet`, ardından `docker build -t sentinel:validation .` |
| Araç zinciri ve güvenlik | `make vulncheck` ile govulncheck, hedef Linux mimarisinde CGO açık derleme ve geçici DuckDB ile okuma/yazma testi |
| Entegrasyon | Göreve göre gerçek journal, cgroup, proxy veya hata senaryolarını izole ortamda sına. Üretim karşılaştırmaları için [salt okunur listeyi](linux-validation.md) kullan. |

[Makefile](../Makefile) içindeki `make test` Go, panel ve dağıtım testlerini çalıştırır.
`make fmt-check` değişiklik yapmadan biçimi kontrol eder. `make fmt` dosyaları düzenler.
`make lint` ve [CI](../.github/workflows/ci.yml) aynı golangci-lint sürümünü
Go ile çalıştırır. İlk çalıştırmada bağımlılıklar indirilir.
`make check` ayrıca ağ erişimi gerektiren `make vulncheck` taramasını yapar.
Yarış testleri ve derleme için ayrıca `go test -race ./...` ve `make build` çalıştır.
