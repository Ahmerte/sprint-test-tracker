package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed web/templates/*.html web/templates/pages/*.html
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
	// store is the PostgreSQL store. nil when DATABASE_URL is not set; data
	// screens then show "database is not configured" (see needStore).
	store *Store
}

// templateFuncs are available in every template.
var templateFuncs = template.FuncMap{
	"statusPill": statusPill,
	"cssVersion": func() string { return cssVersion },
}

// cssVersion changes whenever site.css changes. layout.html adds it to the
// address (site.css?v=...), so browsers load a new file after a release
// instead of showing the old one from their cache for a day.
var cssVersion = fileVersion("web/static/css/site.css")

// fileVersion returns a short fingerprint of an embedded static file.
func fileVersion(name string) string {
	content, err := staticFS.ReadFile(name)
	if err != nil {
		panic(err) // the file is embedded at build time, so this is a wrong name
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:4])
}

// NewApp parses templates and marks the app ready.
func NewApp(cfg Config) (*App, error) {
	a := &App{cfg: cfg, pages: map[string]*template.Template{}, http: &http.Client{Timeout: 60 * time.Second}, sessKey: sessionKey(cfg.Auth.SessionSecret)}
	for _, page := range []string{"home", "chat", "mail", "app"} {
		t, err := template.New("layout.html").Funcs(templateFuncs).ParseFS(templateFS, "web/templates/layout.html", "web/templates/"+page+".html")
		if err != nil {
			return nil, err
		}
		a.pages[page] = t
	}
	// Every file in web/templates/pages/ is a page; its name is the file name
	// without ".html" (pages/project_list.html -> "project_list").
	files, err := fs.Glob(templateFS, "web/templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		name := strings.TrimSuffix(path.Base(f), ".html")
		t, err := template.New("layout.html").Funcs(templateFuncs).ParseFS(templateFS, "web/templates/layout.html", f)
		if err != nil {
			return nil, err
		}
		a.pages[name] = t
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

	// Tracker routes: each team member registers theirs in their own file.
	a.registerProjectRoutes(site)  // projects.go  (Adnan)
	a.registerTestCaseRoutes(site) // testcases.go (Umut)
	a.registerSprintRoutes(site)   // sprints.go   (Emirhan)
	a.registerRunRoutes(site)      // runs.go      (Murat)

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
	// Data is the page-specific value passed to renderPage. In templates: {{.Data.Something}}.
	Data any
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

// renderPage renders a page from web/templates/pages/ with status 200.
// data is available in the template as .Data.
func (a *App) renderPage(w http.ResponseWriter, r *http.Request, page string, data any) {
	a.renderPageStatus(w, r, page, data, http.StatusOK)
}

// renderPageStatus is renderPage with an explicit status code (e.g. 400 when
// a form is shown again with a validation error).
func (a *App) renderPageStatus(w http.ResponseWriter, r *http.Request, page string, data any, status int) {
	if _, ok := a.pages[page]; !ok {
		slog.Error("unknown page", "page", page)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	d := a.data(w, r, "tracker")
	d.Data = data
	a.render(w, page, d, status)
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
