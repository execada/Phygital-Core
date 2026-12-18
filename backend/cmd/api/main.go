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

	"github.com/phygitalcore/backend/internal/api"
	"github.com/phygitalcore/backend/internal/config"
	"github.com/phygitalcore/backend/internal/mail"
	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
	"github.com/phygitalcore/backend/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}

	// Legacy requests without an explicit UTC offset use APP_TIMEZONE.
	time.Local = cfg.Location
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var st *store.Store
	for attempt := 1; attempt <= 15; attempt++ {
		st, err = store.New(ctx, cfg.DatabaseURL)
		if err == nil {
			if err = st.Ping(ctx); err == nil {
				break
			}
			st.Close()
		}
		log.Warn("waiting for database", "attempt", attempt, "err", err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		log.Error("database unavailable", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		log.Error("migrate", "err", err)
		os.Exit(1)
	}

	if err := bootstrapAdmin(ctx, cfg, st, log); err != nil {
		log.Error("bootstrap admin", "err", err)
		os.Exit(1)
	}

	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		log.Warn("upload dir", "err", err, "dir", cfg.UploadDir)
	}

	tokens := security.NewTokens(cfg.JWTSecret, cfg.JWTTTL)
	brevo := mail.NewBrevo(cfg.BrevoAPIKey, cfg.BrevoFromEmail, cfg.BrevoFromName, log)
	srv := api.New(cfg, st, tokens, brevo, log)

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		log.Info("http server started", "addr", cfg.Addr, "env", cfg.Env)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown", "err", err)
	}
	log.Info("stopped")
}

func bootstrapAdmin(ctx context.Context, cfg *config.Config, st *store.Store, log *slog.Logger) error {
	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		return nil
	}
	existing, err := st.GetUserByEmail(ctx, cfg.AdminEmail)
	if err == nil {
		if existing.Role != model.RoleAdmin {
			log.Warn("bootstrap admin exists with another role", "email", cfg.AdminEmail)
		}
		return nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	hash, err := security.HashPassword(cfg.AdminPassword)
	if err != nil {
		return err
	}
	u, err := st.CreateUser(ctx, cfg.AdminEmail, hash, "Администратор", "PHYGITAL", model.RoleAdmin, true)
	if err != nil {
		return err
	}
	log.Info("bootstrap admin created", "email", u.Email, "id", u.ID.String())
	return nil
}
