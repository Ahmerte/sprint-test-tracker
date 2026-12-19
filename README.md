# Okan Üniversitesi Bilgisayar Mühendisliği: öğrenci tanıtım sitesi 

> Unofficial student demo. Not affiliated with Okan University.

Go (yalnızca standart kütüphane) ile yazılmış, VibeHub'da çalışacak durumsuz (stateless) bir web uygulaması.

## Çalıştırma

```bash
go vet ./...
go test ./...
go run .                      # http://localhost:8080
curl -i localhost:8080/healthz
curl -i localhost:8080/readyz
```

Docker:

```bash
docker build -t okan-demo .
docker run --rm -p 8080:8080 okan-demo
```

## Sayfalar

| Yol | Ne yapar |
|---|---|
| `/` | Hero (PCB görseli), sahte canlı konsol, bölüm tanıtımı |
| `/chat` | AI sohbet. `VK_LLM_*` yoksa "AI not configured" gösterir |
| `/mail` | İletişim formu. `VK_MAIL_*` yoksa form kapalı görünür |
| `/app` | Bağlı bileşenler (`DATABASE_URL`, `REDIS_URL`, `RUSTFS_*`), yalnızca var/yok |
| `/login`, `/logout` | VibeHub girişi, yalnızca `VK_AUTH_URL`, `VK_AUTH_PATH` ve `VK_APP_URL` varsa |
| `/healthz`, `/readyz` | 200 döner, auth'tan önce kayıtlı |

Dil: varsayılan Türkçe. `?lang=en` veya `?lang=tr` seçimi `lang` çerezine yazılır.

## Ortam değişkenleri

Hepsi isteğe bağlıdır; hiçbiri yokken uygulama yine açılır.

| Değişken | Anlamı |
|---|---|
| `PORT` | Dinlenecek port (varsayılan 8080) |
| `VK_LLM_API_KEY`, `VK_LLM_BASE_URL`, `VK_AVAILABLE_LLM_MODELS` | VibeHub AI geçidi (OpenAI uyumlu). Platform AI açılınca kendisi ekler |
| `LLM_MODEL` | İsteğe bağlı model tercihi; `VK_AVAILABLE_LLM_MODELS` içinde değilse ilk model kullanılır |
| `VK_MAIL_API_URL`, `VK_MAIL_TOKEN` (`VK_MAIL_USER`) | VibeHub e-posta geçidi. Platform mail açılınca kendisi ekler |
| `CONTACT_TO` | İletişim formunun gideceği adres (bizim ayarımız, VibeHub'da servis ortam değişkeni olarak girilir) |
| `VK_AUTH_URL`, `VK_AUTH_PATH`, `VK_APP_URL` | VibeHub giriş proxy'si. "Require authentication" açılınca platform kendisi ekler |
| `SESSION_SECRET` | Giriş çerezini imzalayan gizli anahtar (servis ortam değişkeni, secret). Yoksa her yeniden başlatmada oturumlar sıfırlanır |
| `DATABASE_URL` | PostgreSQL bağlantısı (secret). Varsa açılışta bağlanır ve şemayı uygular; değeri hiç gösterilmez veya loglanmaz |
| `REDIS_URL`, `RUSTFS_*` | Yalnızca var/yok kontrol edilir, değerleri gösterilmez |

`VK_*` adları platforma ayrılmıştır; elle eklenmez.

Giriş akışı (VibeHub `vibehub-app-auth` belgesine göre): oturum yoksa `{VK_AUTH_URL}/auth/{VK_AUTH_PATH}/login?return_to=…` adresine yönlendirilir, dönüşteki `?code=` sunucudan `POST …/token` ile takas edilir, kullanıcı `user_key` ile imzalı bir çerezde tutulur ve adres `code` olmadan temizlenir. Sunucuda oturum deposu yoktur.

## Sprint Test Tracker geliştirme (ekip)

Takip uygulaması bu repoda adım adım yazılıyor. Ortak iskelet:

| Dosya | Ne |
|---|---|
| `migrations/001_schema.sql` | Ortak şema. Açılışta `Store.Migrate` uygular (`schema_migrations` tablosu). Değişiklik yeni numaralı dosyayla |
| `db.go` | `Store`, `OpenStore`, `Migrate`, `ProjectArchived`, `ErrNotFound`, `isUniqueViolation` |
| `models.go` | Ortak tipler ve sabitler |
| `api.go` | `writeJSON`, `writeError`, `writeInternal`, `decodeJSON`, `pathID`, `needStore`, `currentUserName` |
| `status.go` | Türetilen durum fonksiyonları (sahibi Murat) ve `statusPill` |
| `projects.go`, `testcases.go`, `sprints.go`, `runs.go` | Kişi başına rota dosyaları (Adnan, Umut, Emirhan, Murat) |
| `web/templates/pages/*.html` | Kendiliğinden yüklenen sayfalar, `a.renderPage(w, r, "ad", data)` |
| `docs/ai-log/` | Kişi başına AI günlüğü |

`DATABASE_URL` yoksa uygulama yine açılır; veri ekranları 503 ve "Database not configured" döner.

Yerelde veritabanıyla:

```bash
docker run --rm -d --name stt-db -e POSTGRES_PASSWORD=devonly -p 5432:5432 postgres:17-alpine
export TEST_DATABASE_URL='postgres://postgres:devonly@localhost:5432/postgres?sslmode=disable'
export DATABASE_URL="$TEST_DATABASE_URL"
go test ./...   # TEST_DATABASE_URL yoksa veritabanı testleri atlanır
go run .
```

`devonly` sadece yerel geliştirme parolasıdır; gerçek bağlantı adresi hiçbir dosyaya yazılmaz.

## Platform kuralları

- Durumsuz; SIGTERM gelince `/readyz` 503 döner ve 20 saniyelik zarif kapanış yapılır.
- Gizli bilgi kaynak kodda veya Dockerfile'da yok; hepsi ortam değişkeninden.
- Dockerfile: çok aşamalı, `golang:1.26-alpine` → `alpine:3.21`, `USER 65532`, `HEALTHCHECK /healthz`.
- Fontlar (Red Hat Display/Text, SIL OFL) `web/static/fonts` içinde; CDN kullanılmaz. CSP yalnızca `'self'`.

## AI kullanım günlüğü

Bkz. [docs/AI-LOG.md](docs/AI-LOG.md).

## VibeHub seed dosyaları

Repo boş açıldığı için `AGENTS.md` ve `.vibehub/samples/` yok. Ortam değişkeni adları ve giriş akışı VibeHub'ın kendi belgelerinden (bootstrap, `vibehub-app-auth`, `ai-gateway-app-integration`, `mail-app-integration`, içerik v139) alındı. Dockerfile `.vibehub/samples/` içinden hiçbir şey kopyalamaz.
