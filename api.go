package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// Shared helpers for the JSON API and HTML handlers. Ask Mert before changing.

// maxJSONBody caps request bodies so a client cannot send huge payloads.
const maxJSONBody = 1 << 20 // 1 MB

// writeJSON sends v as JSON with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json", "err", err)
	}
}

// writeError sends {"error": msg}. For 500 errors pass a generic message and
// log the real error yourself; never show internal details to the user.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeInternal logs err and sends a generic 500.
func writeInternal(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("internal error", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

// decodeJSON reads the request body into dst. It rejects bodies over 1 MB,
// unknown fields and trailing data. The returned error is safe to show (400).
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return errors.New("request body is empty")
		case errors.As(err, &maxErr):
			return errors.New("request body is too large")
		default:
			return fmt.Errorf("invalid JSON: %v", err)
		}
	}
	if dec.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

// pathID reads a positive integer path value, e.g. pathID(r, "id") for
// a route registered as "GET /projects/{id}".
func pathID(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid %s: %q", name, raw)
	}
	return id, nil
}

// isAPI reports whether the request is for the JSON API (/api/...).
func isAPI(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/") }

// needStore returns true when the database is connected. Otherwise it writes
// 503 (JSON for /api, an HTML page for screens) and returns false:
//
//	if !a.needStore(w, r) { return }
func (a *App) needStore(w http.ResponseWriter, r *http.Request) bool {
	if a.store != nil {
		return true
	}
	if isAPI(r) {
		writeError(w, http.StatusServiceUnavailable, "database is not configured")
		return false
	}
	a.renderPageStatus(w, r, "db_missing", nil, http.StatusServiceUnavailable)
	return false
}

// currentUserName is the signed-in user's display name, or "" when login is
// off. Used for test_runs.executed_by.
func (a *App) currentUserName(r *http.Request) string {
	u, ok := a.currentUser(r)
	if !ok {
		return ""
	}
	return u.display()
}
