package config

import (
	"fmt"
	"net/url"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DBConnString string
	HTTPPort     string
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func LoadConfig() (*Config, error) {
	// .env нужен только при локальном запуске; в Docker переменные приходят из окружения.
	_ = godotenv.Load()

	dbUser := os.Getenv("DB_USER")
	dbHost := os.Getenv("DB_HOST")
	if dbUser == "" || dbHost == "" {
		return nil, fmt.Errorf("required environment variables DB_USER and DB_HOST are missing")
	}

	// Собираем URL через net/url: пароль со спецсимволами (@, :, /) иначе ломает строку.
	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(dbUser, os.Getenv("DB_PASSWORD")),
		Host:   dbHost + ":" + getEnv("DB_PORT", "5432"),
		Path:   "/" + getEnv("DB_NAME", "ticket_engine"),
		// Без значения по умолчанию получалось "sslmode=" — невалидная строка подключения.
		RawQuery: "sslmode=" + getEnv("DB_SSLMODE", "disable"),
	}

	return &Config{
		DBConnString: dsn.String(),
		HTTPPort:     getEnv("HTTP_PORT", "8080"),
	}, nil
}
