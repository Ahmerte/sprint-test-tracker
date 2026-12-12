package main

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"
)

//go:embed web/templates/*.html
var templateFS embed.FS

//go:embed web/static
var staticFS embed.FS

// App wires config, templates and outbound clients together. It holds no
// per-user state (login lives in a signed cookie), so any number of replicas
// can run side by side.
type App struct {
	cfg   Config
	pages map[string]*template.Template
	ready atomic.Bool
	http  *http.Client
	// sessKey signs the login cookie; see auth.go.
	sessKey []byte
}

// NewApp parses templates and marks the app ready.
func NewApp(cfg Config) (*App, error) {
	a := &App{cfg: cfg, pages: map[string]*template.Template{}, http: &http.Client{Timeout: 60 * time.Second}, sessKey: sessionKey(cfg.Auth.SessionSecret)}
	for _, page := range []string{"home", "chat", "mail", "app"} {
		t, err := template.New("layout.html").ParseFS(templateFS, "web/templates/layout.html", "web/templates/"+page+".html")
		if err != nil {
			return nil, err
		}
		a.pages[page] = t
	}
	a.ready.Store(true)
	return a, nil
}

// SetNotReady makes /readyz fail so the platform stops routing traffic during shutdown.
func (a *App) SetNotReady() { a.ready.Store(false) }

// Routes builds the handler tree. Health probes are registered on the outer
// mux, before (outside) any auth middleware.
func (a *App) Routes() http.Handler {
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", a.healthz)
	root.HandleFunc("GET /readyz", a.readyz)

	site := http.NewServeMux()
	static, _ := fs.Sub(staticFS, "web/static")
	site.Handle("GET /static/", cacheStatic(http.StripPrefix("/static/", http.FileServerFS(static))))
	site.HandleFunc("GET /{$}", a.home)
	site.HandleFunc("GET /chat", a.requireAuth(a.chatPage))
	site.HandleFunc("POST /api/chat", a.requireAuth(a.chatAPI))
	site.HandleFunc("GET /mail", a.mailPage)
	site.HandleFunc("POST /mail", a.mailSubmit)
	site.HandleFunc("GET /app", a.requireAuth(a.appPage))
	site.HandleFunc("GET /login", a.login)
	site.HandleFunc("GET /logout", a.logout)

	root.Handle("/", securityHeaders(logRequests(a.withCodeExchange(site))))
	return root
}

func (a *App) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (a *App) readyz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if !a.ready.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("shutting down"))
		return
	}
	_, _ = w.Write([]byte("ready"))
}

// pageData is what every template receives.
type pageData struct {
	Lang     string
	tr       func(string) string
	Path     string
	Active   string
	User     string
	AuthOn   bool
	LLMOn    bool
	MailOn   bool
	Comps    []Component
	Flash    string
	FlashErr bool
	Form     map[string]string
}

// T translates a UI text key into the page language.
func (d pageData) T(key string) string { return d.tr(key) }

func (a *App) data(w http.ResponseWriter, r *http.Request, active string) pageData {
	lang := detectLang(w, r)
	u, _ := a.currentUser(r)
	return pageData{
		Lang: lang, tr: T(lang), Path: r.URL.Path, Active: active,
		User: u.display(), AuthOn: a.cfg.Auth.Enabled(),
		LLMOn: a.cfg.LLM.Enabled(), MailOn: a.cfg.Mail.Enabled(),
		Comps: a.cfg.Components, Form: map[string]string{},
	}
}

func (a *App) render(w http.ResponseWriter, page string, d pageData, status int) {
	var buf bytes.Buffer
	if err := a.pages[page].Execute(&buf, d); err != nil {
		slog.Error("render failed", "page", page, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func (a *App) home(w http.ResponseWriter, r *http.Request) {
	a.render(w, "home", a.data(w, r, "home"), http.StatusOK)
}

func (a *App) appPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, "app", a.data(w, r, "app"), http.StatusOK)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; font-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}
