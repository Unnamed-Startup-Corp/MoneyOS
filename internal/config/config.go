package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr              string
	UploadDir             string
	MaxUploadBytes        int64
	DatabaseURL           string
	MigrationsDir         string
	SingleUserAPIKey      string
	OpenAIAPIKey          string
	OpenAIBaseURL         string
	OpenAIExtractionModel string
	OpenAIInsightModel    string
	OpenAITimeout         time.Duration
	LogLevel              slog.Level
}

func FromEnv() Config {
	return Config{
		HTTPAddr:              envString("MONEYOS_HTTP_ADDR", ":8080"),
		UploadDir:             envString("MONEYOS_UPLOAD_DIR", "data/uploads"),
		MaxUploadBytes:        envInt64("MONEYOS_MAX_UPLOAD_BYTES", 25*1024*1024),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		MigrationsDir:         envString("MONEYOS_MIGRATIONS_DIR", "migrations"),
		SingleUserAPIKey:      os.Getenv("MONEYOS_API_KEY"),
		OpenAIAPIKey:          os.Getenv("OPENAI_API_KEY"),
		OpenAIBaseURL:         strings.TrimRight(envString("OPENAI_BASE_URL", "https://api.openai.com/v1"), "/"),
		OpenAIExtractionModel: envString("OPENAI_EXTRACTION_MODEL", "gpt-5.4-mini"),
		OpenAIInsightModel:    envString("OPENAI_INSIGHT_MODEL", "gpt-5.5"),
		OpenAITimeout:         time.Duration(envInt64("OPENAI_TIMEOUT_SECONDS", 60)) * time.Second,
		LogLevel:              envLogLevel("MONEYOS_LOG_LEVEL", slog.LevelInfo),
	}
}

func envString(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envInt64(key string, fallback int64) int64 {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func envLogLevel(key string, fallback slog.Level) slog.Level {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "info":
		return slog.LevelInfo
	default:
		return fallback
	}
}
