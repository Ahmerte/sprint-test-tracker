package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func newTestApp(t *testing.T, env map[string]string) *App {
	t.Helper()
	names := make([]string, 0, len(env))
	for k := range env {
		names = append(names, k)
	}
	old := envNames
	envNames = func(func(string) string) []string { return names }
	t.Cleanup(func() { envNames = old })
	a, err := NewApp(LoadConfig(envFrom(env)))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func do(t *testing.T, h http.Handler, method, target string, body io.Reader, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDefaultPort(t *testing.T) {
	if p := LoadConfig(envFrom(nil)).Port; p != "8080" {
		t.Fatalf("port = %q, want 8080", p)
	}
	if p := LoadConfig(envFrom(map[string]string{"PORT": "9000"})).Port; p != "9000" {
		t.Fatalf("port = %q, want 9000", p)
	}
}

func TestHealthProbesBypassAuth(t *testing.T) {
	a := newTestApp(t, map[string]string{"VK_AUTH_URL": "https://sso.example", "VK_AUTH_PATH": "p/web", "VK_APP_URL": "https://app.example"})
	h := a.Routes()
	for _, p := range []string{"/healthz", "/readyz"} {
		if rec := do(t, h, "GET", p, nil, nil); rec.Code != 200 {
			t.Fatalf("%s = %d, want 200", p, rec.Code)
		}
	}
	// a protected page does redirect, proving auth is on
	if rec := do(t, h, "GET", "/app", nil, nil); rec.Code != http.StatusFound {
		t.Fatalf("/app without user = %d, want 302", rec.Code)
	}
}

func TestReadyzFailsDuringShutdown(t *testing.T) {
	a := newTestApp(t, nil)
	a.SetNotReady()
	if rec := do(t, a.Routes(), "GET", "/readyz", nil, nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz = %d, want 503", rec.Code)
	}
}

func TestPagesWorkWithNoConfig(t *testing.T) {
	h := newTestApp(t, nil).Routes()
	for _, p := range []string{"/", "/chat", "/mail", "/app", "/static/css/site.css", "/static/img/seal.svg", "/static/fonts/red-hat-text-latin-400-normal.woff2"} {
		if rec := do(t, h, "GET", p, nil, nil); rec.Code != 200 {
			t.Fatalf("%s = %d, want 200", p, rec.Code)
		}
	}
	if rec := do(t, h, "GET", "/login", nil, nil); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/app" {
		t.Fatalf("/login without SSO should skip to /app, got %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestFooterNoteOnEveryPage(t *testing.T) {
	h := newTestApp(t, nil).Routes()
	for _, p := range []string{"/", "/chat", "/mail", "/app", "/?lang=en"} {
		body := do(t, h, "GET", p, nil, nil).Body.String()
		if !strings.Contains(body, "Unofficial student demo. Not affiliated with Okan University.") {
			t.Fatalf("%s is missing the footer note", p)
		}
	}
}

func TestLanguage(t *testing.T) {
	h := newTestApp(t, nil).Routes()
	if body := do(t, h, "GET", "/", nil, nil).Body.String(); !strings.Contains(body, `lang="tr"`) || !strings.Contains(body, "Bilgisayar Mühendisliği") {
		t.Fatal("default language should be Turkish")
	}
	rec := do(t, h, "GET", "/?lang=en", nil, nil)
	if !strings.Contains(rec.Body.String(), `lang="en"`) || !strings.Contains(rec.Header().Get("Set-Cookie"), "lang=en") {
		t.Fatal("?lang=en should switch to English and set a cookie")
	}
	if body := do(t, h, "GET", "/", nil, map[string]string{"Cookie": "lang=en"}).Body.String(); !strings.Contains(body, "Department of Computer Engineering") {
		t.Fatal("lang cookie should be honoured")
	}
	if body := do(t, h, "GET", "/?lang=xx", nil, nil).Body.String(); !strings.Contains(body, `lang="tr"`) {
		t.Fatal("unknown lang should fall back to Turkish")
	}
}

func TestMessageKeysMatch(t *testing.T) {
	for k := range messages[langTR] {
		if _, ok := messages[langEN][k]; !ok {
			t.Errorf("missing EN key %q", k)
		}
	}
	for k := range messages[langEN] {
		if _, ok := messages[langTR][k]; !ok {
			t.Errorf("missing TR key %q", k)
		}
	}
}

func TestControlPanelNeverShowsSecrets(t *testing.T) {
	secrets := map[string]string{
		"DATABASE_URL":            "postgres://u:SuperSecretDB@db:5432/x",
		"REDIS_URL":               "redis://:SuperSecretRedis@r:6379",
		"RUSTFS_ACCESS_KEY":       "SuperSecretRustKey",
		"RUSTFS_SECRET_KEY":       "SuperSecretRustSecret",
		"VK_LLM_BASE_URL":         "http://llm.local",
		"VK_LLM_API_KEY":          "SuperSecretLLM",
		"VK_AVAILABLE_LLM_MODELS": `["m1"]`,
	}
	body := do(t, newTestApp(t, secrets).Routes(), "GET", "/app", nil, nil).Body.String()
	for k, v := range secrets {
		if strings.Contains(body, v) {
			t.Fatalf("value of %s leaked into /app", k)
		}
	}
	for _, want := range []string{"DATABASE_URL", "REDIS_URL", "RUSTFS_ACCESS_KEY"} {
		if !strings.Contains(body, want) {
			t.Fatalf("/app should list %s", want)
		}
	}
	if strings.Count(body, "pill-on") < 4 { // db, redis, rustfs, llm
		t.Fatal("linked components should show as linked")
	}
}

func TestComponentsNotLinked(t *testing.T) {
	cfg := LoadConfig(envFrom(nil))
	for _, c := range cfg.Components {
		if c.Linked {
			t.Fatalf("%s should not be linked", c.Name)
		}
	}
}

func TestChatNotConfigured(t *testing.T) {
	h := newTestApp(t, nil).Routes()
	if body := do(t, h, "GET", "/chat", nil, nil).Body.String(); !strings.Contains(body, "AI not configured") {
		t.Fatal("chat page should say AI not configured")
	}
	rec := do(t, h, "POST", "/api/chat", strings.NewReader(`{"message":"hi"}`), map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("chat api = %d, want 503", rec.Code)
	}
}

func TestChatCallsGateway(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Merhaba!"}}]}`))
	}))
	defer llm.Close()
	h := newTestApp(t, map[string]string{"VK_LLM_BASE_URL": llm.URL, "VK_LLM_API_KEY": "k1", "VK_AVAILABLE_LLM_MODELS": `["m0","m1"]`, "LLM_MODEL": "m1"}).Routes()
	rec := do(t, h, "POST", "/api/chat", strings.NewReader(`{"message":"selam"}`), nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Merhaba!") {
		t.Fatalf("chat = %d %s", rec.Code, rec.Body.String())
	}
	if gotAuth != "Bearer k1" || gotBody["model"] != "m1" {
		t.Fatalf("auth=%q model=%v", gotAuth, gotBody["model"])
	}
	if rec := do(t, h, "POST", "/api/chat", strings.NewReader(`{"message":"   "}`), nil); rec.Code != 400 {
		t.Fatalf("empty message = %d, want 400", rec.Code)
	}
}

func TestMailDisabled(t *testing.T) {
	h := newTestApp(t, nil).Routes()
	body := do(t, h, "GET", "/mail", nil, nil).Body.String()
	if !strings.Contains(body, "<fieldset disabled>") {
		t.Fatal("mail form should be disabled without VK_MAIL_*")
	}
	form := url.Values{"name": {"A"}, "email": {"a@b.co"}, "message": {"hi"}}
	rec := do(t, h, "POST", "/mail", strings.NewReader(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("mail post = %d, want 503", rec.Code)
	}
}

func TestMailSends(t *testing.T) {
	var got map[string]any
	var gotAuth string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer gw.Close()
	h := newTestApp(t, map[string]string{"VK_MAIL_API_URL": gw.URL, "VK_MAIL_TOKEN": "t1", "CONTACT_TO": "team@example.com"}).Routes()
	form := url.Values{"name": {"Ayşe"}, "email": {"ayse@example.com"}, "message": {"Merhaba"}}
	hdr := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://example.com"}
	rec := do(t, h, "POST", "/mail", strings.NewReader(form.Encode()), hdr)
	to, _ := got["to"].([]any)
	if rec.Code != 200 || len(to) != 1 || to[0] != "team@example.com" || gotAuth != "Bearer t1" {
		t.Fatalf("mail = %d, payload %v", rec.Code, got)
	}
	if _, ok := got["from"]; ok {
		t.Fatal("mail gateway payload must not set from")
	}
	if !strings.Contains(got["text"].(string), "ayse@example.com") {
		t.Fatal("visitor address should be in the text")
	}
	bad := url.Values{"name": {"x"}, "email": {"not-an-email"}, "message": {"m"}}
	if rec := do(t, h, "POST", "/mail", strings.NewReader(bad.Encode()), hdr); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid form = %d, want 422", rec.Code)
	}
	hdr["Origin"] = "https://evil.example"
	if rec := do(t, h, "POST", "/mail", strings.NewReader(form.Encode()), hdr); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site post = %d, want 403", rec.Code)
	}
}

func TestSSO(t *testing.T) {
	var gotCode string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/auth/proj-1/web/token" {
			t.Errorf("token call = %s %s", r.Method, r.URL.Path)
		}
		_ = r.ParseForm()
		gotCode = r.PostForm.Get("code")
		if gotCode == "used" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"user_key":"idp1:abc","email":"student@example.com","name":"Öğrenci"}`))
	}))
	defer proxy.Close()
	env := map[string]string{"VK_AUTH_URL": proxy.URL + "/", "VK_AUTH_PATH": "proj-1/web", "VK_APP_URL": "https://app.example", "SESSION_SECRET": "s"}
	h := newTestApp(t, env).Routes()

	want := proxy.URL + "/auth/proj-1/web/login?return_to=" + url.QueryEscape("https://app.example/chat")
	if loc := do(t, h, "GET", "/login?next=/chat", nil, nil).Header().Get("Location"); loc != want {
		t.Fatalf("login redirect = %q, want %q", loc, want)
	}
	if loc := do(t, h, "GET", "/login?next=//evil.example", nil, nil).Header().Get("Location"); strings.Contains(loc, "evil") {
		t.Fatalf("open redirect: %q", loc)
	}
	if rec := do(t, h, "GET", "/app", nil, nil); rec.Code != http.StatusFound {
		t.Fatalf("/app without session = %d, want 302", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/chat", strings.NewReader(`{}`), nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("api without session = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "GET", "/static/css/site.css", nil, nil); rec.Code != 200 {
		t.Fatalf("static assets must not need login, got %d", rec.Code)
	}

	// Callback: ?code= is exchanged, a cookie is set, and the URL is cleaned.
	rec := do(t, h, "GET", "/app?code=c1", nil, nil)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/app" || gotCode != "c1" {
		t.Fatalf("callback = %d %q code=%q", rec.Code, rec.Header().Get("Location"), gotCode)
	}
	cookie := rec.Result().Cookies()[0]
	rec = do(t, h, "GET", "/app", nil, map[string]string{"Cookie": cookie.Name + "=" + cookie.Value})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Öğrenci") {
		t.Fatalf("signed-in /app = %d", rec.Code)
	}
	// A tampered cookie is rejected.
	if rec := do(t, h, "GET", "/app", nil, map[string]string{"Cookie": cookie.Name + "=x" + cookie.Value}); rec.Code != http.StatusFound {
		t.Fatalf("tampered cookie = %d, want 302", rec.Code)
	}
	// A failed exchange restarts login and sets no session.
	rec = do(t, h, "GET", "/app?code=used", nil, nil)
	if !strings.Contains(rec.Header().Get("Location"), "/auth/proj-1/web/login") || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("failed exchange = %q", rec.Header().Get("Location"))
	}
	wantOut := proxy.URL + "/auth/proj-1/web/logout?return_to=" + url.QueryEscape("https://app.example/")
	if loc := do(t, h, "GET", "/logout", nil, nil).Header().Get("Location"); loc != wantOut {
		t.Fatalf("logout redirect = %q", loc)
	}
}

func TestSSORequiresAllVars(t *testing.T) {
	if (AuthConfig{URL: "https://sso.example", Path: "p"}).Enabled() {
		t.Fatal("login must stay off when VK_APP_URL is missing")
	}
}

func TestLLMConfig(t *testing.T) {
	c := LoadConfig(envFrom(map[string]string{"VK_LLM_BASE_URL": "http://gw/", "VK_LLM_API_KEY": "k", "VK_AVAILABLE_LLM_MODELS": `["a","b"]`, "LLM_MODEL": "zzz"})).LLM
	if c.BaseURL != "http://gw/v1" || c.Model != "a" || !c.Enabled() {
		t.Fatalf("llm config = %+v", c)
	}
	if LoadConfig(envFrom(map[string]string{"VK_LLM_BASE_URL": "http://gw/v1"})).LLM.Enabled() {
		t.Fatal("AI must be off without VK_LLM_API_KEY")
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := do(t, newTestApp(t, nil).Routes(), "GET", "/", nil, nil)
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "font-src 'self'") || strings.Contains(csp, "http") {
		t.Fatalf("CSP should only allow self: %q", csp)
	}
}

// Every page must link site.css with its version, and that address must work.
func TestStylesheetHasVersion(t *testing.T) {
	h := newTestApp(t, map[string]string{}).Routes()

	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	address := "/static/css/site.css?v=" + cssVersion
	if cssVersion == "" || !strings.Contains(page.Body.String(), `href="`+address+`"`) {
		t.Fatalf("page does not link %s", address)
	}

	css := httptest.NewRecorder()
	h.ServeHTTP(css, httptest.NewRequest("GET", address, nil))
	if css.Code != http.StatusOK {
		t.Fatalf("stylesheet: got %d, want 200", css.Code)
	}
}
