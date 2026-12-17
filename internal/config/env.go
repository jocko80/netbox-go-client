package config

import (
	"fmt"
	"os"
	"strings"
)

// Config хранит параметры подключения к NetBox
type Config struct {
	NetBoxURL   string
	NetBoxToken string
	InsecureTLS bool
}

// Load читает переменные из файла .env (если он есть) и возвращает готовую конфигурацию
func Load(envFile string) (*Config, error) {
	loadEnvFile(envFile)

	nbURL := strings.TrimRight(os.Getenv("NETBOX_URL"), "/")
	if nbURL == "" {
		return nil, fmt.Errorf("NETBOX_URL environment variable is not set")
	}

	nbToken := os.Getenv("NETBOX_TOKEN")
	if nbToken == "" {
		return nil, fmt.Errorf("NETBOX_TOKEN environment variable is not set")
	}

	// По умолчанию допускаем самоподписанный SSL, если явно не указано INSECURE_TLS=false
	insecure := strings.ToLower(os.Getenv("INSECURE_TLS")) != "false"

	return &Config{
		NetBoxURL:   nbURL,
		NetBoxToken: nbToken,
		InsecureTLS: insecure,
	}, nil

}

func loadEnvFile(filename string) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return // Если файла нет — работаем с переменными окружения ОС
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if key, val, ok := strings.Cut(line, "="); ok {
			key = strings.TrimSpace(key)
			val = strings.Trim(strings.TrimSpace(val), `"'`)
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, val)
			}
		}
	}
}
