# Sprint Test Tracker

Gereksinimleri, sprintleri ve testleri birbirine bağlı olarak takip eden web uygulaması. CENG413 dönem projesi, 5 kişilik grup.

> Unofficial student demo. Not affiliated with Okan University.

![Ana sayfa](docs/screenshots/home.png)

## Ne yapar

Kayıtlar bir zincir oluşturur: **proje → epic → gereksinim → test case → adım → sonuç**. Bir gereksinimin durumu elle girilmez, bağlı testlerin sonuçlarından türetilir:

| Koşul | Durum |
|---|---|
| Testin bir adımı fail | Test **failed** |
| Testin tüm adımları pass | Test **passed** |
| Testin sonucu eksik veya hiç çalıştırılmamış | Test **not run** |
| Gereksinimin bir testi failed | Gereksinim **failed** |
| Gereksinimin tüm testleri passed | Gereksinim **verified** |
| Failed test yok, ama çalıştırılmamış test var ya da hiç test yok | Gereksinim **waiting for tests** |

Üç rol düşünülerek tasarlandı: manager proje, epic ve sprintleri; business analyst gereksinimleri; QA analyst testleri yönetir. Uygulamada henüz rol bazlı yetki kontrolü yoktur.

## Özellikler ve durum

FR numaraları ekibin kendi dağılımıdır. FR numarası olmayan satırlar, bütün özelliklerin üzerine kurulduğu ortak kısımdır.

| FR | Özellik | Sorumlu | Durum |
|---|---|---|---|
| – | Ortak iskelet: veritabanı şeması ve migration'lar, ortak tipler, API yardımcıları, sayfa düzeni | Mert | Hazır |
| – | Altyapı: Docker imajı, build içinde testler, PostgreSQL ve VibeHub kurulumu | Mert | Hazır |
| – | PR'ların birleştirilmesi, yayın, README ve ana sayfa | Mert | Hazır |
| 01–04 | Proje oluşturma, düzenleme, arşivleme; öncelikli epic'ler | Adnan | Hazır |
| 05–08 | Gereksinimler, kabul kriterleri, filtreleme, bağlı testler | Adnan | Hazır |
| 09–13 | Test case'ler, sıralı adımlar, kopyalama | Umut | Hazır |
| 14–17 | Sprintler, gereksinim ekleme/çıkarma, planned → active → completed | Emirhan | Hazır |
| 18–24 | Test çalıştırma, türetilen durum, sprint panosu, geçmiş | Murat | Hazır |

## Çalıştırma

Gerekenler: Go 1.26 veya üstü ve yerel PostgreSQL için Docker.

```bash
git clone https://github.com/ahmerte/sprint-test-tracker.git
cd sprint-test-tracker

docker run --rm -d --name stt-db -e POSTGRES_PASSWORD=devonly -p 5432:5432 postgres:17-alpine
export DATABASE_URL='postgres://postgres:devonly@localhost:5432/postgres?sslmode=disable'
go run .
```

Uygulama <http://localhost:8080> adresinde açılır. Şema açılışta kendiliğinden kurulur. `devonly` yalnızca yerel geliştirme parolasıdır.

`DATABASE_URL` olmadan da uygulama açılır, ama proje ekranları 503 ve "Database not configured" döner. Adres verilip bağlantı kurulamazsa uygulama başlamaz.

İmajı yerelde denemek için (veritabanı olmadan):

```bash
docker build -t sprint-test-tracker .
docker run --rm -p 8080:8080 sprint-test-tracker
```

## Testler

```bash
go vet ./...
go test ./...
```

Veritabanı testleri `TEST_DATABASE_URL` yoksa atlanır. Testler tabloları temizlediği için ayrı bir veritabanı kullanın:

```bash
docker exec stt-db createdb -U postgres stt_test
export TEST_DATABASE_URL='postgres://postgres:devonly@localhost:5432/stt_test?sslmode=disable'
go test ./...
```

## Sayfalar

| Yol | Ne yapar |
|---|---|
| `/` | Ana sayfa |
| `/projects`, `/projects/{id}` | Projeler, proje detayı ve epic'ler |
| `/projects/{id}/requirements` | Gereksinim listesi ve filtreler |
| `/requirements/{id}` | Kabul kriterleri ve bağlı test case'ler |
| `/testcases/{id}` | Test case ve sıralı adımları |
| `/projects/{id}/sprints`, `/sprints/{id}` | Sprintler ve içerdikleri gereksinimler |
| `/chat`, `/mail` | AI sohbet ve iletişim formu; platform servisleri bağlıysa çalışır |
| `/app` | Bağlı bileşenler; yalnızca var/yok bilgisi |
| `/login`, `/logout` | VibeHub girişi |
| `/healthz`, `/readyz` | Sağlık uçları; giriş gerektirmez |

Takip ekranları İngilizcedir. Ana sayfa ve menü Türkçe açılır, `?lang=en` ile İngilizceye döner.

Takip ekranlarındaki işlemler `/api/...` altında JSON olarak da sunulur, örneğin `GET /api/projects`. Hatalar `{"error": "..."}` biçimindedir. Rotaların tam listesi `projects.go`, `epics.go`, `requirements.go`, `testcases.go` ve `sprints.go` dosyalarının başındadır.

## Ortam değişkenleri

Hepsi isteğe bağlıdır.

| Değişken | Anlamı |
|---|---|
| `PORT` | Dinlenecek port (varsayılan 8080) |
| `DATABASE_URL` | PostgreSQL bağlantısı (secret) |
| `SESSION_SECRET` | Giriş çerezini imzalayan anahtar (secret). Yoksa her yeniden başlatmada oturumlar sıfırlanır |
| `VK_AUTH_URL`, `VK_AUTH_PATH`, `VK_APP_URL` | VibeHub girişi; üçü birden varsa açılır |
| `VK_LLM_BASE_URL`, `VK_LLM_API_KEY`, `VK_AVAILABLE_LLM_MODELS` | VibeHub AI geçidi |
| `LLM_MODEL` | Tercih edilen model; listede yoksa ilk model kullanılır |
| `VK_MAIL_API_URL`, `VK_MAIL_TOKEN`, `VK_MAIL_USER` | VibeHub e-posta geçidi |
| `CONTACT_TO` | İletişim formunun gideceği adres |
| `REDIS_URL`, `RUSTFS_*` | Yalnızca `/app` sayfasında var/yok olarak gösterilir |

`VK_*` değişkenlerini VibeHub ekler, elle girilmez.

## Yayın ve güvenlik

- VibeHub `main` dalını izler. Dockerfile imajı üretmeden önce `go vet` ve `go test` çalıştırır; test başarısızsa build de başarısız olur. Ardından platform güvenlik taraması yapar.
- Uygulama durumsuzdur: kayıtlar PostgreSQL'de, giriş bilgisi imzalı çerezde tutulur.
- İmaj sabit sürümlü base image kullanır ve root olmayan kullanıcıyla (`65532`) çalışır.
- Gizli değerler yalnızca ortam değişkenlerinden okunur; repoda, sayfalarda ve loglarda yer almaz.
- Kapanışta `/readyz` 503 döner ve açık isteklere 20 saniye tanınır.

## Kod düzeni

| Dosya | İçerik |
|---|---|
| `main.go`, `app.go`, `config.go` | Başlatma, rotalar, ayarlar |
| `db.go`, `migrations/` | Veritabanı bağlantısı ve numaralı şema dosyaları |
| `models.go`, `api.go` | Ortak tipler ve JSON yardımcıları |
| `projects*.go`, `epics*.go`, `requirements*.go` | FR-01–08 |
| `testcases*.go` | FR-09–13 |
| `sprints*.go` | FR-14–17 |
| `runs.go`, `status.go` | FR-18–24 |
| `web/` | Şablonlar, CSS, JS ve yazı tipleri |

Ayrıntılar: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). Her değişiklik ayrı bir dalda yapılır ve pull request ile `main`'e girer. Şema değişikliği, var olan dosyayı düzenleyerek değil, `migrations/` altına yeni numaralı dosya eklenerek yapılır.

## AI kullanım günlüğü

İlk sürümün günlüğü [docs/AI-LOG.md](docs/AI-LOG.md) dosyasında, ekip üyelerininki [docs/ai-log/](docs/ai-log/) klasöründedir.
