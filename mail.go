package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

const maxMailBody = 16 << 10

func (a *App) mailPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, "mail", a.data(w, r, "mail"), http.StatusOK)
}

// sameOrigin blocks cross-site form posts without needing a server-side CSRF token store.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = r.Header.Get("Referer")
	}
	if origin == "" {
		return true // non-browser client; nothing to forge
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return strings.EqualFold(u.Host, host)
}

type contactForm struct{ Name, Email, Message string }

func (f contactForm) valid() bool {
	if f.Name == "" || len(f.Name) > 120 || f.Message == "" || len([]rune(f.Message)) > 4000 || strings.ContainsAny(f.Name+f.Email, "\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(f.Email)
	return err == nil && addr.Address == f.Email
}

func (a *App) mailSubmit(w http.ResponseWriter, r *http.Request) {
	d := a.data(w, r, "mail")
	if !a.cfg.Mail.Enabled() {
		d.Flash, d.FlashErr = d.T("mail.off"), true
		a.render(w, "mail", d, http.StatusServiceUnavailable)
		return
	}
	if !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMailBody)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.PostForm.Get("website") != "" { // honeypot field, hidden from humans
		d.Flash = d.T("mail.ok")
		a.render(w, "mail", d, http.StatusOK)
		return
	}
	f := contactForm{
		Name:    strings.TrimSpace(r.PostForm.Get("name")),
		Email:   strings.TrimSpace(r.PostForm.Get("email")),
		Message: strings.TrimSpace(r.PostForm.Get("message")),
	}
	d.Form = map[string]string{"name": f.Name, "email": f.Email, "message": f.Message}
	if !f.valid() {
		d.Flash, d.FlashErr = d.T("mail.invalid"), true
		a.render(w, "mail", d, http.StatusUnprocessableEntity)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := a.sendMail(ctx, f); err != nil {
		slog.Warn("mail send failed", "err", err)
		d.Flash, d.FlashErr = d.T("mail.fail"), true
		a.render(w, "mail", d, http.StatusBadGateway)
		return
	}
	d.Flash, d.Form = d.T("mail.ok"), map[string]string{}
	a.render(w, "mail", d, http.StatusOK)
}

// sendMail posts a message to the VibeHub mail gateway (VK_MAIL_API_URL).
// The platform picks the sender, so there is no "from" field; the visitor's
// address goes in the text so the team can reply.
func (a *App) sendMail(ctx context.Context, f contactForm) error {
	payload := map[string]any{
		"to":      []string{a.cfg.Mail.To},
		"subject": "Contact form: " + f.Name,
		"text":    fmt.Sprintf("From: %s <%s>\n\n%s", f.Name, f.Email, f.Message),
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.Mail.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.cfg.Mail.Token)
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mail status %d", resp.StatusCode)
	}
	return nil
}
