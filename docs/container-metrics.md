# Container ölçümleri

[Kurulum](../README.md) · [Yapılandırma](configuration.md) · [Host yetkileri](assessment.md#s01-docker-ve-host-yetkileri)

Özellik varsayılan olarak kapalıdır. Açıldığında Sentinel'in
[arka plan toplayıcısı](../internal/monitor/collector.go#L121) Docker Engine
API'sini sorgular. Panel son örneği Sentinel'den alır.

## Docker API erişimi

Compose kurulumunda operatörün sağladığı bir proxy gerekir. Örnek adresi
Sentinel'in erişebildiği gerçek proxy adresiyle değiştir.

```dotenv
CONTAINER_METRICS_ENABLED=true
CONTAINER_API_URL=https://docker-metrics.example.com
```

Proxy'de yalnızca [istemcinin](../internal/monitor/containers.go) kullandığı
iki okuma isteğine izin ver. Diğer yöntemleri, yolları ve sorguları reddet.

- `GET /containers/json?all=true`
- `GET /containers/{id}/stats?stream=false&one-shot=true`

HTTP(S) adresinde kullanıcı bilgisi, sorgu veya fragment kabul edilmez.
İstemci yönlendirmeleri izlemez. Adrese doğrudan erişimi doğrula.
İstemci yetkilendirme başlığı veya istemci sertifikası yapılandırmaz.
Proxy'nin erişim denetiminin bu istemciyle çalıştığını doğrula. Docker daemon
için korumasız TCP erişimi açma. Depo ayrı bir proxy kurulumu içermez.

[Compose](../docker-compose.yml) doğrudan soket bağlamaz ve `DOCKER_SOCKET=disabled`
kullanır. Proxy adresi eksikse panelde kurulum uyarısı görünür. Host izleme
devam eder. [Geçiş sırasında](configuration.md#mevcut-docker-kurulumunu-taşıma)
iki toplama aralığında da container listesini ve istatistikleri kontrol et.
Yerel binary'de API adresi boşsa Unix soket desteği sürer. Doğrudan soket
erişimi [Docker daemon üzerinde yüksek yetki verir](https://docs.docker.com/engine/security/).

## Ölçümlerin anlamı

- **CPU** için Sentinel ardışık iki tek seferlik okumadaki container CPU
  farkını sistem CPU farkına böler ve çevrimiçi çekirdek sayısıyla çarpar.
  İlk geçerli okumada yüzde gösterilmez. Çok çekirdekli kullanım %100'ü aşabilir.
- **Bellek** için [hesap](../internal/monitor/containers.go#L302) kullanımdan
  `inactive_file` değerini düşer. Alan yoksa veya sıfırsa `total_inactive_file`
  kullanılır. Seçilen değer kullanımdan büyükse ham kullanım gösterilir.
  [cgroup sürümüyle karşılaştır](linux-validation.md#container-ölçümleri).
- **Ağ** için arayüzler üzerindeki birikimli RX/TX baytları toplanır.
  **PIDS** değeri Docker'ın `pids_stats.current` alanından alınır.
- Envanterde tüm durumlar görünür. Yalnız çalışan ilk 64 container için en
  fazla sekiz eşzamanlı istatistik çağrısı yapılır. Tek bir çağrının hatası
  diğer ölçümleri silmez. Eksik istatistikler ve etkilenen toplamlar gizlenir.
  Boş envanter sağlıklı sayılmaz. Silinen container'lar beklenen servis
  listesi olarak saklanmaz.
- Docker'a ulaşılamadığında panel ölçümleri kullanılamıyor olarak gösterir.
  Örnek yaşı `max(90 saniye, 2 × toplama aralığı + 30 saniye)` sınırını aşınca
  değerler gizlenir.

## Toplama aralığı

Başlangıç değeri `CONTAINER_COLLECTION_INTERVAL=30s` olup desteklenen aralıklar
`15s`, `30s`, `45s`, `1m` ve `2m` değerleridir. Paneldeki seçim sunucudaki
zamanlayıcıyı değiştirir. [Oturum ve CSRF korumalı işlem](../internal/httpapi/telemetry.go#L81)
seçimi DuckDB'ye kaydeder ve sistem günlüğüne olay yazar. Kaydedilmiş seçim
yeniden başlatma sonrasında ortam değerine göre önceliklidir.
