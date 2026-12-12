package main

import (
	"sort"
	"strings"
)

// Config holds everything the app reads from the environment.
// Secret values are kept here only to be used, never to be rendered.
type Config struct {
	Port string
	LLM  LLMConfig
	Mail MailConfig
	Auth AuthConfig
	// Components is the presence (never the value) of linked platform components.
	Components []Component
}

// LLMConfig is the AI gateway (VK_LLM_*).
type LLMConfig struct {
	URL   string // VK_LLM_URL or VK_LLM_BASE_URL: OpenAI-compatible base URL
	Key   string // VK_LLM_API_KEY or VK_LLM_KEY
	Model string // VK_LLM_MODEL
}

// Enabled reports whether the AI gateway is configured.
func (c LLMConfig) Enabled() bool { return c.URL != "" }

// MailConfig is the mail gateway (VK_MAIL_*).
type MailConfig struct {
	URL  string // VK_MAIL_URL: HTTP endpoint that accepts a JSON message
	Key  string // VK_MAIL_API_KEY or VK_MAIL_KEY
	To   string // VK_MAIL_TO: recipient of contact form messages
	From string // VK_MAIL_FROM
}

// Enabled reports whether the mail gateway is configured.
func (c MailConfig) Enabled() bool { return c.URL != "" && c.To != "" }

// AuthConfig is the platform SSO (VK_AUTH_*).
type AuthConfig struct {
	URL  string // VK_AUTH_URL
	Path string // VK_AUTH_PATH
}

// Enabled reports whether SSO is configured. Both values are required.
func (c AuthConfig) Enabled() bool { return c.URL != "" && c.Path != "" }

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
		Port: first("PORT"),
		LLM: LLMConfig{
			URL:   strings.TrimRight(first("VK_LLM_URL", "VK_LLM_BASE_URL"), "/"),
			Key:   first("VK_LLM_API_KEY", "VK_LLM_KEY"),
			Model: first("VK_LLM_MODEL"),
		},
		Mail: MailConfig{
			URL:  first("VK_MAIL_URL"),
			Key:  first("VK_MAIL_API_KEY", "VK_MAIL_KEY"),
			To:   first("VK_MAIL_TO"),
			From: first("VK_MAIL_FROM"),
		},
		Auth: AuthConfig{
			URL:  strings.TrimRight(first("VK_AUTH_URL"), "/"),
			Path: first("VK_AUTH_PATH"),
		},
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.LLM.Model == "" {
		cfg.LLM.Model = "default"
	}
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
