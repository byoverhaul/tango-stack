package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"__TANGO_MODULE__/internal/adapter/http/handler"
	"__TANGO_MODULE__/internal/adapter/http/router"
	"__TANGO_MODULE__/internal/adapter/logging"
	"__TANGO_MODULE__/internal/bootstrap"
	"__TANGO_MODULE__/internal/config"
	"__TANGO_MODULE__/internal/queue"
)

func runServer(ctx context.Context, cfg *config.Config, logger *logging.Logger, db *sql.DB, dispatcher queue.Dispatcher) error {
	services, err := bootstrap.WireHTTPServices(cfg, db, logger.Logger, dispatcher)
	if err != nil {
		return err
	}

	httpHandler := router.New(router.Dependencies{
		Users:          services.Users,
		Auth:           services.Auth,
		Tokens:         services.Tokens,
		Logger:         logger.Logger,
		Readiness:      db.PingContext,
		Cookies:        handler.CookieConfig{Secure: cfg.Auth.CookieSecure},
		FrontendURL:    cfg.Auth.FrontendURL,
		TrustedProxies: cfg.App.TrustedProxies,
	})

	server := &http.Server{
		Addr:              ":" + cfg.App.Port,
		Handler:           httpHandler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownDone := make(chan struct{})

	go func() {
		defer close(shutdownDone)

		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if shutdownErr := server.Shutdown(shutdownCtx); shutdownErr != nil {
			logger.Error("graceful server shutdown failed", "error", shutdownErr)
		}
	}()

	logger.Info("server running", "port", cfg.App.Port)

	err = server.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}

	if ctx.Err() != nil {
		<-shutdownDone
	}

	return nil
}
