package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Ararat25/fizbuild/internal/platform/httpx"
	"github.com/Ararat25/fizbuild/internal/platform/ids"
	storefs "github.com/Ararat25/fizbuild/internal/store/adapter/fs"
	storehttp "github.com/Ararat25/fizbuild/internal/store/adapter/http"
	"github.com/Ararat25/fizbuild/internal/store/usecase"
)

func main() {
	if err := run(); err != nil {
		slog.Error("store failed", "err", err)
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})).With("service", "store")

	storage, err := storefs.New(cfg.dataDir)
	if err != nil {
		return fmt.Errorf("init storage: %w", err)
	}

	save := usecase.NewSaveArtifact(storage, ids.Generator{}, cfg.maxUploadBytes)
	open := usecase.NewOpenArtifact(storage)
	remove := usecase.NewDeleteArtifact(storage)
	artifacts := storehttp.New(save, open, remove, cfg.maxUploadBytes, logger)

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.Healthz(logger))
	artifacts.Register(mux)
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
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	logger.Info("server stopped")
	return nil
}
