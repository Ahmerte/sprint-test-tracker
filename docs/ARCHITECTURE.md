# Architecture

- `main.go`: server, SIGTERM handling, 20 s graceful shutdown.
- `config.go`: reads all config from env vars; components detected by presence only.
- `app.go`: routes. `/healthz` and `/readyz` sit on the outer mux, outside auth and logging.
- `auth.go`: optional SSO via a forward-auth gateway; no sessions are stored in the app.
- `chat.go`: `/api/chat` calls an OpenAI-compatible `/chat/completions`.
- `mail.go`: contact form posts JSON to the mail gateway; same-origin check and honeypot.
- `i18n.go`: TR/EN strings; the test suite checks both languages have the same keys.
- `web/`: embedded templates and static files (CSS, JS, SVG, fonts). Strict CSP, no inline scripts.
