// Comando acsst: punto de entrada único del backend (monolito modular) de AC-SST.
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

	"acsst/internal/modules/ai"
	"acsst/internal/modules/idempiere"
	"acsst/internal/platform/config"
	"acsst/internal/platform/database"
	"acsst/internal/platform/storage"
	"acsst/internal/seed"
	"acsst/internal/server"
	"acsst/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(); err != nil {
		slog.Error("AC-SST se detuvo por un error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx, migrations.FS); err != nil {
		return err
	}
	store, err := storage.NewLocal(cfg.StorageDir)
	if err != nil {
		return err
	}
	if err := seed.EnsureUsers(ctx, db, cfg); err != nil {
		return err
	}
	if cfg.SeedDemo {
		if err := seed.EnsureDemo(ctx, db, store); err != nil {
			return err
		}
	}

	var provider ai.Provider = ai.DemoProvider{}
	if cfg.AI.Provider == "anthropic" {
		provider = ai.NewAnthropic(cfg.AI.APIKey, cfg.AI.Model, cfg.AI.Effort, cfg.AI.Timeout)
	}
	var erp idempiere.Adapter
	switch cfg.IDempiere.Mode {
	case "rest":
		erp = idempiere.NewRest(cfg.IDempiere)
	case "mock":
		erp = &idempiere.MockAdapter{}
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.New(server.Deps{Cfg: cfg, DB: db, Store: store, AI: provider, ERP: erp}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute, // cargas de evidencias de gran tamaño
		WriteTimeout:      5 * time.Minute, // ejecuciones del asistente de IA
		IdleTimeout:       2 * time.Minute,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("AC-SST en ejecución", "puerto", cfg.Port, "entorno", cfg.Env, "ia", provider.Mode(), "idempiere", cfg.IDempiere.Mode,
			"web", "http://localhost:"+cfg.Port+"/admin/", "pwa", "http://localhost:"+cfg.Port+"/app/", "api_docs", "http://localhost:"+cfg.Port+"/api/docs")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	slog.Info("deteniendo AC-SST…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
