package main

import (
	"fmt"
	"os"
	"strconv"
)

type config struct {
	addr           string
	dbPath         string
	maxUploadBytes int64
	logLevel       string
}

func loadConfig() (config, error) {
	cfg := config{
		addr:           env("ANALYZE_ADDR", ":8082"),
		dbPath:         env("ANALYZE_DB_PATH", "data/analyze.db"),
		maxUploadBytes: 10 << 20,
		logLevel:       env("LOG_LEVEL", "info"),
	}

	var err error
	if cfg.maxUploadBytes, err = envInt64("MAX_UPLOAD_BYTES", cfg.maxUploadBytes); err != nil {
		return config{}, err
	}
	if cfg.maxUploadBytes <= 0 {
		return config{}, fmt.Errorf("MAX_UPLOAD_BYTES must be positive")
	}

	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt64(key string, fallback int64) (int64, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}
