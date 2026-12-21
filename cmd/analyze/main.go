package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	analyzehttp "github.com/Ararat25/fizbuild/internal/analyze/adapter/http"
	analyzesqlite "github.com/Ararat25/fizbuild/internal/analyze/adapter/sqlite"
	"github.com/Ararat25/fizbuild/internal/analyze/adapter/zipinspect"
	"github.com/Ararat25/fizbuild/internal/analyze/usecase"
	"github.com/Ararat25/fizbuild/internal/platform/clock"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
	"github.com/Ararat25/fizbuild/internal/platform/sqlitex"
)

func main() {
	if err := run(); err != nil {
		slog.Error("analyze failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	level := slog.LevelInfo
	if err := level.UnmarshalText([]byte(cfg.logLevel)); err != nil {
		return fmt.Errorf("parse LOG_LEVEL: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})).With("service", "analyze")

	if err := os.MkdirAll(filepath.Dir(cfg.dbPath), 0o755); err != nil {
		return fmt.Errorf("create db dir: %w", err)
	}

	db, err := sqlitex.Open(cfg.dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("close db", "err", err)
		}
	}()

	reports, err := analyzesqlite.New(db)
	if err != nil {
		return fmt.Errorf("init reports: %w", err)
	}

	analyze := usecase.NewAnalyzeSubmission(zipinspect.New(), reports, clock.System{}, cfg.maxUploadBytes)
	get := usecase.NewGetReport(reports)
	list := usecase.NewGetReports(reports)
	reportsAPI := analyzehttp.New(analyze, get, list, cfg.maxUploadBytes, logger)

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.Healthz(logger))
	reportsAPI.Register(mux)
	handler := httpx.RequestID(httpx.AccessLog(logger)(httpx.Recover(logger)(mux)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("server starting", "addr", cfg.addr)

	err = httpx.Serve(ctx, cfg.addr, handler, httpx.Timeouts{
		ReadHeader: 5 * time.Second,
		Read:       10 * time.Second,
		Write:      15 * time.Second,
		Idle:       60 * time.Second,
	})
	if  err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	logger.Info("server stopped")
	return nil
}
