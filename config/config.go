package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

type Config struct {
	Port            string
	DatabasePath    string
	SessionSecret   string
	SessionLifetime time.Duration
	ShutdownTimeout time.Duration
}

const (
	defaultSessionLifetime = 24 * time.Hour
	defaultShutdownTimeout = 3 * time.Second
)

func Load() (Config, error) {
	loadDotFile(".env")

	cfg := Config{
		Port:          getEnv("PORT", "8080"),
		DatabasePath:  getEnv("DB_PATH", "expenses.db"),
		SessionSecret: getEnv("SESSION_SECRET", ""),
	}

	sessionLifetime, err := getDuration("SESSION_LIFETIME", defaultSessionLifetime)
	if err != nil {
		return Config{}, err
	}
	cfg.SessionLifetime = sessionLifetime

	shutdownTimeout, err := getDuration("SHUTDOWN_TIMEOUT", defaultShutdownTimeout)
	if err != nil {
		return Config{}, err
	}
	cfg.ShutdownTimeout = shutdownTimeout

	if cfg.SessionSecret == "" {
		secret, err := randomSecret()
		if err != nil {
			return Config{}, err
		}
		cfg.SessionSecret = secret
		log.Println("SESSION_SECRET не задан, генерирую случайный: сессии не переживут перезапуск сервера")
	}

	return cfg, nil
}

func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("настройка %s: %s", key, err)
	}

	if parsed <= 0 {
		return 0, fmt.Errorf("настройка %s: значение должно быть больше нуля", key)
	}

	return parsed, nil
}

func getEnv(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func loadDotFile(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)

		if key != "" && os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}

	if err := scanner.Err(); err != nil {
		log.Println("не удалось прочитать", path, ":", err)
	}
}

func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
