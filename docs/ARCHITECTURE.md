# Architecture

- `main.go`: server, SIGTERM handling, 20 s graceful shutdown.
- `config.go`: reads all config from env vars; components detected by presence only.
- `app.go`: routes. `/healthz` and `/readyz` sit on the outer mux, outside auth and logging.
- `db.go`: PostgreSQL store; applies the numbered files in `migrations/` at startup. Without `DATABASE_URL` the app still starts and tracker screens answer 503.
- `models.go`, `api.go`: types and JSON helpers shared by every part of the tracker.
- `projects*.go`, `epics*.go`, `requirements*.go`, `testcases*.go`, `sprints*.go`: screens, JSON API and SQL for each part. Each part registers its own routes.
- `status.go`: derived test and requirement status, calculated on every read and never stored. `runs.go`, `runs_store.go`: test runs, step results and history. `board.go`, `web/static/js/board.js`: sprint board, refreshed every 5 seconds (FR-18 to FR-24).
- `auth.go`: optional VibeHub login proxy (redirect, `?code=` exchange, logout); the user is kept in an HMAC-signed cookie keyed on `user_key`, so there is no server-side session store.
- `chat.go`: `/api/chat` calls the VibeHub AI gateway (`VK_LLM_BASE_URL` + `/v1/chat/completions`) with a model from `VK_AVAILABLE_LLM_MODELS`.
- `mail.go`: contact form posts `{to, subject, text}` to `VK_MAIL_API_URL` with `VK_MAIL_TOKEN` (no `from`); recipient is `CONTACT_TO`; same-origin check and honeypot.
- `i18n.go`: TR/EN strings; the test suite checks both languages have the same keys.
- `web/`: embedded templates and static files (CSS, JS, SVG, fonts). Strict CSP, no inline scripts.
- Runtime image: `alpine:3.21.10` plus `apk upgrade` so fixed busybox/zlib packages are installed (image scan blocks on high findings).
