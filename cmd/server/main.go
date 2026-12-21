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

	"daily-reader/internal/config"
	"daily-reader/internal/fetcher"
	"daily-reader/internal/picker"
	"daily-reader/internal/seed"
	"daily-reader/internal/store"
	"daily-reader/internal/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg := config.Load()

	st, err := store.NewSQLite(cfg.DBPath)
	if err != nil {
		logger.Error("init sqlite", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		logger.Error("migrate db", "err", err)
		os.Exit(1)
	}

	themes, err := seed.Load()
	if err != nil {
		logger.Error("load seed", "err", err)
		os.Exit(1)
	}
	if err := st.SeedIfEmpty(ctx, themes); err != nil {
		logger.Error("seed db", "err", err)
		os.Exit(1)
	}

	inspector := fetcher.NewHTTPInspector(cfg.HTTPTimeout)
	selector := picker.NewSelector(st, inspector, cfg.Location)

	handler, err := web.NewHandler(st, selector, logger)
	if err != nil {
		logger.Error("init web handler", "err", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("server listening", "addr", cfg.Addr, "tz", cfg.Location.String())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server", "err", err)
			os.Exit(1)
		}
	}()

	<-sigCtx.Done()
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown", "err", err)
	}
}
