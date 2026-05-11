package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"moneyos/internal/api"
	"moneyos/internal/config"
	"moneyos/internal/llm"
	"moneyos/internal/store"
)

func main() {
	cfg := config.FromEnv()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		logger.Error("create upload directory", "error", err)
		os.Exit(1)
	}

	appStore, err := storeFromConfig(context.Background(), cfg, logger)
	if err != nil {
		logger.Error("initialize store", "error", err)
		os.Exit(1)
	}
	openAI := llm.NewOpenAIClient(llm.OpenAIConfig{
		APIKey:          cfg.OpenAIAPIKey,
		BaseURL:         cfg.OpenAIBaseURL,
		ExtractionModel: cfg.OpenAIExtractionModel,
		InsightModel:    cfg.OpenAIInsightModel,
		Timeout:         cfg.OpenAITimeout,
	})

	server := api.NewServer(api.Dependencies{
		Config: cfg,
		Logger: logger,
		Store:  appStore,
		LLM:    openAI,
	})

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		logger.Info("moneyos api listening", "addr", cfg.HTTPAddr)
		errs <- httpServer.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api server stopped", "error", err)
			os.Exit(1)
		}
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
	}
}

func storeFromConfig(ctx context.Context, cfg config.Config, logger *slog.Logger) (store.Store, error) {
	if cfg.DatabaseURL == "" {
		logger.Info("using in-memory store; set DATABASE_URL to enable Postgres")
		return store.NewMemoryStore(), nil
	}
	postgresStore, err := store.NewPostgresStore(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := postgresStore.RunMigrations(ctx, cfg.MigrationsDir); err != nil {
		postgresStore.Close()
		return nil, err
	}
	logger.Info("using postgres store")
	return postgresStore, nil
}
