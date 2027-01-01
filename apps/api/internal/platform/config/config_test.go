package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFindsParentDotEnvWithoutOverridingProcessEnvironment(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, ".env"), []byte("DATABASE_URL=from-dotenv\nAPI_ADDR=:9090\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(directory, "apps", "api", "bin")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	originalDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(child); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDirectory) })

	originalDatabaseURL, hadDatabaseURL := os.LookupEnv("DATABASE_URL")
	if err := os.Unsetenv("DATABASE_URL"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if hadDatabaseURL {
			_ = os.Setenv("DATABASE_URL", originalDatabaseURL)
		} else {
			_ = os.Unsetenv("DATABASE_URL")
		}
	})
	config, err := Load()
	if err != nil || config.DatabaseURL != "from-dotenv" || config.APIAddress != ":9090" {
		t.Fatalf("loaded config=%+v err=%v", config, err)
	}

	t.Setenv("DATABASE_URL", "from-process")
	config, err = Load()
	if err != nil || config.DatabaseURL != "from-process" {
		t.Fatalf("process environment should win: config=%+v err=%v", config, err)
	}
}

func TestLoadSMTPConfiguration(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "test-db")
	for _, tc := range []struct {
		name, provider, username, password, tls string
		wantTLS, wantError                      bool
	}{
		{name: "Mailpit defaults", provider: "smtp"},
		{name: "authenticated TLS", provider: "smtp", username: "mail-user", password: "test-password", tls: "true", wantTLS: true},
		{name: "TLS without authentication", provider: "smtp", tls: "true", wantTLS: true},
		{name: "missing password", provider: "smtp", username: "mail-user", tls: "true", wantError: true},
		{name: "missing username", provider: "smtp", password: "test-password", tls: "true", wantError: true},
		{name: "insecure credentials", provider: "smtp", username: "mail-user", password: "test-password", tls: "false", wantError: true},
		{name: "invalid TLS value", provider: "smtp", tls: "typo", wantError: true},
		{name: "SES ignores SMTP settings", provider: "ses", username: "unused", tls: "typo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("EMAIL_PROVIDER", tc.provider)
			t.Setenv("SMTP_USERNAME", tc.username)
			t.Setenv("SMTP_PASSWORD", tc.password)
			t.Setenv("SMTP_TLS", tc.tls)
			cfg, err := Load()
			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected config error: %v", err)
			}
			if err == nil && cfg.SMTPTLS != tc.wantTLS {
				t.Fatalf("SMTP TLS = %v, want %v", cfg.SMTPTLS, tc.wantTLS)
			}
			if err == nil && tc.provider == "smtp" && (cfg.SMTPUsername != tc.username || cfg.SMTPPassword != tc.password) {
				t.Fatal("SMTP credentials were not loaded")
			}
		})
	}
}
