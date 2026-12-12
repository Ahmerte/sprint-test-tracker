package main

import (
	"net/http"
	"net/url"
	"strings"
)

// Sign-in is delegated to the platform SSO gateway (VK_AUTH_URL + VK_AUTH_PATH).
// The gateway signs the user in and forwards identity headers to this service,
// so the app itself keeps no session state. When SSO is not configured every
// route is open, so the first deploy works before SSO is linked.

// identityHeaders are the headers a forward-auth gateway sets for a signed-in user.
var identityHeaders = []string{"X-Auth-Request-Email", "X-Forwarded-Email", "X-Auth-Request-User", "X-Forwarded-User"}

func currentUser(r *http.Request) string {
	for _, h := range identityHeaders {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			return v
		}
	}
	return ""
}

// authEndpoint returns VK_AUTH_URL + VK_AUTH_PATH + suffix with an rd (return) parameter.
func (a *App) authEndpoint(suffix, returnTo string) string {
	base := a.cfg.Auth.URL + "/" + strings.Trim(a.cfg.Auth.Path, "/") + suffix
	return base + "?rd=" + url.QueryEscape(returnTo)
}

// safeReturn only allows local paths, so /login cannot be used as an open redirect.
func safeReturn(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/app"
	}
	return p
}

func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.cfg.Auth.Enabled() || currentUser(r) != "" {
			next(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
	}
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.Auth.Enabled() {
		http.Redirect(w, r, "/app", http.StatusFound)
		return
	}
	http.Redirect(w, r, a.authEndpoint("/start", safeReturn(r.URL.Query().Get("next"))), http.StatusFound)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.Auth.Enabled() {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	http.Redirect(w, r, a.authEndpoint("/sign_out", "/"), http.StatusFound)
}
