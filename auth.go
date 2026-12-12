package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Login uses the VibeHub auth proxy (pack "vibehub-app-auth"):
//
//  1. no session: redirect to {VK_AUTH_URL}/auth/{VK_AUTH_PATH}/login?return_to=<absolute URL>
//  2. the proxy sends the browser back with ?code=; we POST it to .../token and
//     get {user_key, email, name, ...}
//  3. we keep the user in a signed cookie (no server-side store, so any number
//     of replicas works) and redirect to the clean URL
//  4. logout clears the cookie and redirects to .../logout?return_to=...
//
// When VK_AUTH_* is not set (local dev, first deploy) login is skipped.

const (
	sessionCookie = "vh_session"
	sessionTTL    = 8 * time.Hour
)

// sessionUser is what the signed cookie carries. Users are keyed on UserKey,
// never on email or a bare sub.
type sessionUser struct {
	UserKey string `json:"k"`
	Email   string `json:"e,omitempty"`
	Name    string `json:"n,omitempty"`
	Expires int64  `json:"x"`
}

// display is what the UI shows for the signed-in user.
func (u sessionUser) display() string {
	if u.Name != "" {
		return u.Name
	}
	return u.Email
}

// sessionKey returns the HMAC key. SESSION_SECRET keeps sessions valid across
// restarts and replicas; without it a random key is used (sessions reset on restart).
func sessionKey(secret string) []byte {
	if secret != "" {
		sum := sha256.Sum256([]byte(secret))
		return sum[:]
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		panic(err)
	}
	return k
}

func (a *App) sign(payload string) string {
	m := hmac.New(sha256.New, a.sessKey)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *App) setSession(w http.ResponseWriter, u sessionUser) {
	u.Expires = time.Now().Add(sessionTTL).Unix()
	raw, _ := json.Marshal(u)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: payload + "." + a.sign(payload), Path: "/",
		HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Auth.AppURL, "https://"),
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds()),
	})
}

func (a *App) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// currentUser returns the signed-in user from the session cookie, if valid.
func (a *App) currentUser(r *http.Request) (sessionUser, bool) {
	if !a.cfg.Auth.Enabled() {
		return sessionUser{}, false
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return sessionUser{}, false
	}
	payload, sig, ok := strings.Cut(c.Value, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(a.sign(payload))) {
		return sessionUser{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return sessionUser{}, false
	}
	var u sessionUser
	if json.Unmarshal(raw, &u) != nil || u.UserKey == "" || time.Now().Unix() > u.Expires {
		return sessionUser{}, false
	}
	return u, true
}

// loginURL builds the proxy login URL. VK_AUTH_PATH is used verbatim; only
// return_to is encoded, and it is always absolute (VK_APP_URL + local path).
func (a *App) loginURL(pathAndQuery string) string {
	return a.cfg.Auth.URL + "/auth/" + a.cfg.Auth.Path + "/login?return_to=" + url.QueryEscape(a.cfg.Auth.AppURL+safeReturn(pathAndQuery))
}

// safeReturn only allows local paths, so /login cannot be used as an open redirect.
func safeReturn(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/app"
	}
	return p
}

// withCodeExchange handles the ?code= callback before any route or auth gate.
func (a *App) withCodeExchange(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		if !a.cfg.Auth.Enabled() || code == "" || r.Method != http.MethodGet || strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		clean := r.URL.Path
		if q := r.URL.Query(); len(q) > 1 {
			q.Del("code")
			clean += "?" + q.Encode()
		}
		u, err := a.exchangeCode(r.Context(), code)
		if err != nil {
			slog.Warn("login code exchange failed", "err", err)
			http.Redirect(w, r, a.loginURL(clean), http.StatusFound) // restart login, no session
			return
		}
		a.setSession(w, u)
		http.Redirect(w, r, clean, http.StatusFound)
	})
}

type authError string

func (e authError) Error() string { return string(e) }

func (a *App) exchangeCode(ctx context.Context, code string) (sessionUser, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	form := url.Values{"code": {code}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.Auth.URL+"/auth/"+a.cfg.Auth.Path+"/token", strings.NewReader(form))
	if err != nil {
		return sessionUser{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return sessionUser{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sessionUser{}, authError("token status " + resp.Status)
	}
	var out struct {
		UserKey string `json:"user_key"`
		Email   string `json:"email"`
		Name    string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return sessionUser{}, err
	}
	if out.UserKey == "" {
		return sessionUser{}, authError("empty user_key")
	}
	return sessionUser{UserKey: out.UserKey, Email: out.Email, Name: out.Name}, nil
}

// requireAuth protects a page or API route. Pages redirect to login; API
// calls get 401 so fetch() does not follow a redirect to an HTML page.
func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.cfg.Auth.Enabled() {
			next(w, r)
			return
		}
		if _, ok := a.currentUser(r); ok {
			next(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthenticated"})
			return
		}
		http.Redirect(w, r, a.loginURL(r.URL.RequestURI()), http.StatusFound)
	}
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.Auth.Enabled() {
		http.Redirect(w, r, "/app", http.StatusFound)
		return
	}
	http.Redirect(w, r, a.loginURL(r.URL.Query().Get("next")), http.StatusFound)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.Auth.Enabled() {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	a.clearSession(w)
	http.Redirect(w, r, a.cfg.Auth.URL+"/auth/"+a.cfg.Auth.Path+"/logout?return_to="+url.QueryEscape(a.cfg.Auth.AppURL+"/"), http.StatusFound)
}
