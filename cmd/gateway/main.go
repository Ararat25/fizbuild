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

	"github.com/Ararat25/fizbuild/internal/gateway/adapter/client"
	gatewayhttp "github.com/Ararat25/fizbuild/internal/gateway/adapter/http"
	gatewaysqlite "github.com/Ararat25/fizbuild/internal/gateway/adapter/sqlite"
	"github.com/Ararat25/fizbuild/internal/gateway/usecase"
	"github.com/Ararat25/fizbuild/internal/platform/clock"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
	"github.com/Ararat25/fizbuild/internal/platform/ids"
	"github.com/Ararat25/fizbuild/internal/platform/sqlitex"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway failed", "err", err)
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})).With("service", "gateway")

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

	submissions, err := gatewaysqlite.New(db)
	if err != nil {
		return fmt.Errorf("init submissions: %w", err)
	}

	files := client.NewStore(cfg.storeURL, cfg.storeTimeout, logger)
	analyzer := client.NewAnalyze(cfg.analyzeURL, cfg.analyzeTimeout, logger)

	submit := usecase.NewSubmitWork(files, submissions, analyzer, ids.Generator{}, clock.System{}, cfg.maxUploadBytes, logger)
	retry := usecase.NewRetryAnalysis(submissions, files, analyzer)
	getSubmission := usecase.NewGetSubmission(submissions)
	getReport := usecase.NewGetReport(submissions, analyzer)
	summary := usecase.NewAssignmentSummary(submissions, analyzer)
	gatewayAPI := gatewayhttp.New(submit, retry, getSubmission, getReport, summary, cfg.maxUploadBytes, logger)

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.Healthz(logger))
	gatewayAPI.Register(mux)
	handler := httpx.RequestID(httpx.AccessLog(logger)(httpx.Recover(logger)(mux)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("server starting", "addr", cfg.addr)

	err = httpx.Serve(ctx, cfg.addr, handler, httpx.Timeouts{
		ReadHeader: 5 * time.Second,
		Read:       10 * time.Second,
		Write:      cfg.storeTimeout + cfg.analyzeTimeout + 15*time.Second,
		Idle:       60 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	logger.Info("server stopped")
	return nil
}
