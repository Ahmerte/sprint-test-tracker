package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const (
	maxChatBody    = 32 << 10
	maxChatMessage = 2000
	maxHistory     = 10
)

func (a *App) chatPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, "chat", a.data(w, r, "chat"), http.StatusOK)
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Message string        `json:"message"`
	History []chatMessage `json:"history"`
	Lang    string        `json:"lang"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) chatAPI(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.LLM.Enabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "AI not configured"})
		return
	}
	var req chatRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxChatBody)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" || len([]rune(req.Message)) > maxChatMessage {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "message length"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	reply, err := a.complete(ctx, buildMessages(req))
	if err != nil {
		slog.Warn("llm call failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"reply": reply})
}

func buildMessages(req chatRequest) []chatMessage {
	lang := "Turkish"
	if req.Lang == langEN {
		lang = "English"
	}
	msgs := []chatMessage{{Role: "system", Content: "You are a friendly assistant on an unofficial student showcase site for the Okan University Computer Engineering Department. " +
		"You are not an official university channel; for official information point users to the university website. Answer briefly in " + lang + "."}}
	hist := req.History
	if len(hist) > maxHistory {
		hist = hist[len(hist)-maxHistory:]
	}
	for _, m := range hist {
		if (m.Role == "user" || m.Role == "assistant") && m.Content != "" {
			c := m.Content
			if r := []rune(c); len(r) > maxChatMessage {
				c = string(r[:maxChatMessage])
			}
			msgs = append(msgs, chatMessage{Role: m.Role, Content: c})
		}
	}
	return append(msgs, chatMessage{Role: "user", Content: req.Message})
}

// complete calls an OpenAI-compatible chat completions endpoint.
func (a *App) complete(ctx context.Context, msgs []chatMessage) (string, error) {
	endpoint := a.cfg.LLM.BaseURL + "/chat/completions"
	body, _ := json.Marshal(map[string]any{"model": a.cfg.LLM.Model, "messages": msgs, "max_tokens": 600})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.cfg.LLM.Key)
	resp, err := a.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		// Log status and model only; 4xx (budget, blocked key) is not retryable.
		return "", fmt.Errorf("llm status %d model %s", resp.StatusCode, a.cfg.LLM.Model)
	}
	var out struct {
		Choices []struct {
			Message chatMessage `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("empty llm reply")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}
