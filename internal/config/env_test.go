package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_FromEnvFile(t *testing.T) {
	// Гарантируем, что в окружении нет этих переменных до старта теста
	clearEnv(t, "NETBOX_URL", "NETBOX_TOKEN", "INSECURE_TLS")

	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	content := `
	# Комментарий
NETBOX_URL="https://example.com"
NETBOX_TOKEN='secret-token-123'
INSECURE_TLS=false
	`
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write temp env file: %v", err)
	}

	cfg, err := Load(envPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.NetBoxURL != "https://example.com" {
		t.Errorf("got NetBoxURL %q, want %q", cfg.NetBoxURL, "https://example.com")
	}
	if cfg.NetBoxToken != "secret-token-123" {
		t.Errorf("got NetBoxToken %q, want %q", cfg.NetBoxToken, "secret-token-123")
	}
	if cfg.InsecureTLS != false {
		t.Errorf("got InsecureTLS %v, want false", cfg.InsecureTLS)
	}
}

func TestLoad_EnvOverridesFile(t *testing.T) {
	clearEnv(t, "NETBOX_URL", "NETBOX_TOKEN", "INSECURE_TLS")

	// Задаём переменную в ОС до загрузки файла — она должна победить
	t.Setenv("NETBOX_TOKEN", "os-env-token")

	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	content := "NETBOX_URL=https://netbox.local"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write temp env file: %v", err)
	}

	cfg, err := Load(envPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.NetBoxToken != "os-env-token" {
		t.Errorf("got NetBoxToken %q, want %q", cfg.NetBoxToken, "os-env-token")
	}
	// Проверка значения InsecureTLS по умолчанию (true)
	if !cfg.InsecureTLS {
		t.Errorf("got InsecureTLS false, want true by default")
	}
}

func TestLoad_EmptyEnvVarBlocksFileFallback(t *testing.T) {
	clearEnv(t, "NETBOX_URL", "NETBOX_TOKEN", "INSECURE_TLS")

	// Переменная явно задана в ОС как пустая — loadEnvFile не должен её перезаписать
	t.Setenv("NETBOX_TOKEN", "")

	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	content := "NETBOX_URL=https://netbox.local"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write temp env file: %v", err)
	}

	_, err := Load(envPath)
	if err == nil {
		t.Fatal("expected error when NETBOX_TOKEN is explicitly empty in OS env, got nil")
	}
}

func TestLoad_MissingRequiredVars(t *testing.T) {
	clearEnv(t, "NETBOX_URL", "NETBOX_TOKEN", "INSECURE_TLS")

	if _, err := Load("non-existent-file.env"); err == nil {
		t.Fatal("expected error when NETBOX_URL is missing, got nil")
	}

	t.Setenv("NETBOX_URL", "https://netbox.local")
	if _, err := Load("non-existent-file.env"); err == nil {
		t.Fatal("expected error when NETBOX_TOKEN is missing, got nil")
	}
}

// clearEnv временно очищает переменные на время теста и восстанавливает их после
func clearEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if val, ok := os.LookupEnv(k); ok {
			t.Cleanup(func() { _ = os.Setenv(k, val) })
		} else {
			t.Cleanup(func() { _ = os.Unsetenv(k) })
		}
		_ = os.Unsetenv(k)
	}
}
