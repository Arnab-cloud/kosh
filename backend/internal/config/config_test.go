package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL":   "postgres://kosh:kosh@localhost:5432/kosh",
		"KOSH_API_TOKEN": "secret",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if !cfg.AutoMigrate {
		t.Error("AutoMigrate should default to true")
	}
	if cfg.CORSAllowedOrigin != "" {
		t.Errorf("CORSAllowedOrigin = %q, want empty", cfg.CORSAllowedOrigin)
	}
}

func TestLoadValues(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"PORT":                "9090",
		"DATABASE_URL":        "  postgres://x  ",
		"KOSH_API_TOKEN":      " tok\r\n",
		"CORS_ALLOWED_ORIGIN": "https://kosh.arnabsantra.dev",
		"AUTO_MIGRATE":        "false",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "9090" || cfg.DatabaseURL != "postgres://x" || cfg.APIToken != "tok" ||
		cfg.CORSAllowedOrigin != "https://kosh.arnabsantra.dev" || cfg.AutoMigrate {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadErrors(t *testing.T) {
	valid := map[string]string{
		"DATABASE_URL":   "postgres://x",
		"KOSH_API_TOKEN": "tok",
	}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for kk, vv := range valid {
			m[kk] = vv
		}
		m[k] = v
		return m
	}

	tests := []struct {
		name    string
		env     map[string]string
		wantSub string
	}{
		{"missing everything", map[string]string{}, "DATABASE_URL is required"},
		{"missing token", map[string]string{"DATABASE_URL": "postgres://x"}, "KOSH_API_TOKEN is required"},
		{"blank token", with("KOSH_API_TOKEN", "   "), "KOSH_API_TOKEN is required"},
		{"port not a number", with("PORT", "abc"), "PORT"},
		{"port zero", with("PORT", "0"), "PORT"},
		{"port too large", with("PORT", "70000"), "PORT"},
		{"origin without scheme", with("CORS_ALLOWED_ORIGIN", "kosh.example.com"), "CORS_ALLOWED_ORIGIN"},
		{"origin with trailing slash", with("CORS_ALLOWED_ORIGIN", "https://kosh.example.com/"), "CORS_ALLOWED_ORIGIN"},
		{"origin with path", with("CORS_ALLOWED_ORIGIN", "https://kosh.example.com/app"), "CORS_ALLOWED_ORIGIN"},
		{"origin with wrong scheme", with("CORS_ALLOWED_ORIGIN", "ftp://kosh.example.com"), "CORS_ALLOWED_ORIGIN"},
		{"bad auto migrate", with("AUTO_MIGRATE", "maybe"), "AUTO_MIGRATE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Fatalf("error %q does not contain %q", err, tt.wantSub)
			}
		})
	}
}

func TestLoadReportsAllProblemsTogether(t *testing.T) {
	_, err := Load(env(map[string]string{"PORT": "nope"}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"PORT", "DATABASE_URL", "KOSH_API_TOKEN"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %s", err, want)
		}
	}
}
