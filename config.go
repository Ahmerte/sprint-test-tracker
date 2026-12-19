package main

import (
	"encoding/json"
	"sort"
	"strings"
)

// Config holds everything the app reads from the environment.
// Secret values are kept here only to be used, never to be rendered.
type Config struct {
	Port string
	// DatabaseURL is the PostgreSQL connection string (DATABASE_URL, secret).
	// VibeHub sets it when the PostgreSQL component is linked. Never logged.
	DatabaseURL string
	LLM         LLMConfig
	Mail        MailConfig
	Auth        AuthConfig
	// Components is the presence (never the value) of linked platform components.
	Components []Component
}

// LLMConfig is the VibeHub AI gateway. The platform injects VK_LLM_API_KEY,
// VK_LLM_BASE_URL and VK_AVAILABLE_LLM_MODELS when AI is enabled for the service.
type LLMConfig struct {
	BaseURL string   // VK_LLM_BASE_URL, normalised to end in /v1
	Key     string   // VK_LLM_API_KEY (secret)
	Models  []string // VK_AVAILABLE_LLM_MODELS (JSON array)
	Model   string   // LLM_MODEL if it is in Models, else Models[0]
}

// Enabled reports whether the AI gateway is configured.
func (c LLMConfig) Enabled() bool { return c.Key != "" && c.BaseURL != "" && c.Model != "" }

// MailConfig is the VibeHub mail gateway. The platform injects VK_MAIL_API_URL,
// VK_MAIL_USER and VK_MAIL_TOKEN together. CONTACT_TO is our own setting: the
// address contact form messages go to.
type MailConfig struct {
	URL   string // VK_MAIL_API_URL (cluster-internal, never shown)
	Token string // VK_MAIL_TOKEN (secret)
	To    string // CONTACT_TO
}

// Enabled reports whether the mail gateway is configured.
func (c MailConfig) Enabled() bool { return c.URL != "" && c.Token != "" && c.To != "" }

// AuthConfig is the VibeHub login proxy. VK_AUTH_URL, VK_AUTH_PATH and
// VK_APP_URL are injected on deploy when access control is on.
type AuthConfig struct {
	URL           string // VK_AUTH_URL
	Path          string // VK_AUTH_PATH, used verbatim
	AppURL        string // VK_APP_URL, base for absolute return_to
	SessionSecret string // SESSION_SECRET: HMAC key for the signed session cookie
}

// Enabled reports whether login is configured. All three platform values are required.
func (c AuthConfig) Enabled() bool { return c.URL != "" && c.Path != "" && c.AppURL != "" }

// Component is a linked platform component, detected by env var presence.
type Component struct {
	Name   string
	EnvVar string
	Linked bool
}

// LoadConfig builds the config from an env lookup function (os.Getenv in main).
func LoadConfig(getenv func(string) string) Config {
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(getenv(k)); v != "" {
				return v
			}
		}
		return ""
	}
	cfg := Config{
		Port:        first("PORT"),
		DatabaseURL: first("DATABASE_URL"),
		LLM: LLMConfig{
			BaseURL: llmBase(first("VK_LLM_BASE_URL")),
			Key:     first("VK_LLM_API_KEY"),
			Models:  parseModels(first("VK_AVAILABLE_LLM_MODELS")),
		},
		Mail: MailConfig{
			URL:   first("VK_MAIL_API_URL"),
			Token: first("VK_MAIL_TOKEN"),
			To:    first("CONTACT_TO"),
		},
		Auth: AuthConfig{
			URL:           strings.TrimRight(first("VK_AUTH_URL"), "/"),
			Path:          first("VK_AUTH_PATH"),
			AppURL:        strings.TrimRight(first("VK_APP_URL"), "/"),
			SessionSecret: first("SESSION_SECRET"),
		},
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	cfg.LLM.Model = pickModel(first("LLM_MODEL"), cfg.LLM.Models)
	cfg.Components = detectComponents(getenv, envNames(getenv))
	return cfg
}

// envNames is overridden in tests; in production it lists RUSTFS_* names via os.Environ.
var envNames = func(func(string) string) []string { return environNames() }

func detectComponents(getenv func(string) string, names []string) []Component {
	comps := []Component{
		{Name: "PostgreSQL", EnvVar: "DATABASE_URL", Linked: getenv("DATABASE_URL") != ""},
		{Name: "Redis", EnvVar: "REDIS_URL", Linked: getenv("REDIS_URL") != ""},
	}
	var rust []string
	for _, n := range names {
		if strings.HasPrefix(n, "RUSTFS_") && getenv(n) != "" {
			rust = append(rust, n)
		}
	}
	sort.Strings(rust)
	label := "RUSTFS_*"
	if len(rust) > 0 {
		label = strings.Join(rust, ", ")
	}
	comps = append(comps, Component{Name: "RustFS object storage", EnvVar: label, Linked: len(rust) > 0})
	return comps
}

// llmBase appends /v1 to the gateway root unless it is already there.
func llmBase(u string) string {
	u = strings.TrimRight(u, "/")
	if u != "" && !strings.HasSuffix(u, "/v1") {
		u += "/v1"
	}
	return u
}

func parseModels(raw string) []string {
	var models []string
	if raw == "" || json.Unmarshal([]byte(raw), &models) != nil {
		return nil
	}
	out := models[:0]
	for _, m := range models {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	return out
}

// pickModel uses the preferred model only if the gateway allows it.
func pickModel(pref string, models []string) string {
	for _, m := range models {
		if m == pref {
			return m
		}
	}
	if len(models) > 0 {
		return models[0]
	}
	return ""
}
