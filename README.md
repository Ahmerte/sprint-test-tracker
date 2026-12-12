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
| `/login`, `/logout` | SSO, yalnızca `VK_AUTH_URL` ve `VK_AUTH_PATH` ikisi de varsa |
| `/healthz`, `/readyz` | 200 döner, auth'tan önce kayıtlı |

Dil: varsayılan Türkçe. `?lang=en` veya `?lang=tr` seçimi `lang` çerezine yazılır.

## Ortam değişkenleri

Hepsi isteğe bağlıdır; hiçbiri yokken uygulama yine açılır.

| Değişken | Anlamı |
|---|---|
| `PORT` | Dinlenecek port (varsayılan 8080) |
| `VK_LLM_URL` (veya `VK_LLM_BASE_URL`), `VK_LLM_API_KEY` (veya `VK_LLM_KEY`), `VK_LLM_MODEL` | OpenAI uyumlu AI geçidi |
| `VK_MAIL_URL`, `VK_MAIL_API_KEY` (veya `VK_MAIL_KEY`), `VK_MAIL_TO`, `VK_MAIL_FROM` | JSON kabul eden e-posta geçidi |
| `VK_AUTH_URL`, `VK_AUTH_PATH` | SSO geçidi; giriş `{URL}/{PATH}/start?rd=…`, çıkış `{URL}/{PATH}/sign_out?rd=/` |
| `DATABASE_URL`, `REDIS_URL`, `RUSTFS_*` | Yalnızca var/yok kontrol edilir, değerleri gösterilmez |

**Not:** `VK_LLM_*`, `VK_MAIL_*` ve `VK_AUTH_*` değişkenlerinin tam adları ve SSO'nun kullanıcıyı hangi başlıkla ilettiği, VibeHub'ın `.vibehub/` ve `docs/` dosyalarına göre doğrulanmalı. Kod şu başlıklardan birini okur: `X-Auth-Request-Email`, `X-Forwarded-Email`, `X-Auth-Request-User`, `X-Forwarded-User`.

## Platform kuralları

- Durumsuz; SIGTERM gelince `/readyz` 503 döner ve 20 saniyelik zarif kapanış yapılır.
- Gizli bilgi kaynak kodda veya Dockerfile'da yok; hepsi ortam değişkeninden.
- Dockerfile: çok aşamalı, `golang:1.26-alpine` → `alpine:3.21`, `USER 65532`, `HEALTHCHECK /healthz`.
- Fontlar (Red Hat Display/Text, SIL OFL) `web/static/fonts` içinde; CDN kullanılmaz. CSP yalnızca `'self'`.

## AI kullanım günlüğü

Bkz. [docs/AI-LOG.md](docs/AI-LOG.md).

## VibeHub seed dosyaları (eksik)

Bu repo boş açıldı: `AGENTS.md`, `.vibehub/` ve VibeHub'ın `docs/` şablonları henüz yok. Bu yüzden `VK_*` değişken adları ve SSO başlıkları tahmindir. VibeHub örnek dosyaları eklenince bu adlar onlarla karşılaştırılıp düzeltilmeli. Dockerfile `.vibehub/samples/` içinden hiçbir şey kopyalamaz.
