package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type config struct {
	addr           string
	storeURL       string
	analyzeURL     string
	storeTimeout   time.Duration
	analyzeTimeout time.Duration
	dbPath         string
	maxUploadBytes int64
	logLevel       string
}

func loadConfig() (config, error) {
	cfg := config{
		addr:           env("GATEWAY_ADDR", ":8080"),
		storeURL:       env("STORE_URL", "http://localhost:8081"),
		analyzeURL:     env("ANALYZE_URL", "http://localhost:8082"),
		storeTimeout:   5 * time.Second,
		analyzeTimeout: 10 * time.Second,
		dbPath:         env("GATEWAY_DB_PATH", "data/gateway.db"),
		maxUploadBytes: 10 << 20,
		logLevel:       env("LOG_LEVEL", "info"),
	}

	var err error
	if cfg.storeTimeout, err = envDuration("STORE_TIMEOUT", cfg.storeTimeout); err != nil {
		return config{}, err
	}
	if cfg.analyzeTimeout, err = envDuration("ANALYZE_TIMEOUT", cfg.analyzeTimeout); err != nil {
		return config{}, err
	}
	if cfg.maxUploadBytes, err = envInt64("MAX_UPLOAD_BYTES", cfg.maxUploadBytes); err != nil {
		return config{}, err
	}
	if cfg.maxUploadBytes <= 0 {
		return config{}, fmt.Errorf("MAX_UPLOAD_BYTES must be positive")
	}
	if cfg.storeTimeout <= 0 {
		return config{}, fmt.Errorf("STORE_TIMEOUT must be positive")
	}
	if cfg.analyzeTimeout <= 0 {
		return config{}, fmt.Errorf("ANALYZE_TIMEOUT must be positive")
	}

	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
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
