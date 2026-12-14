// Command api runs the PaySplit HTTP service.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/config"
	"github.com/jerryjuche/paysplit/backend/internal/httpapi"
	"github.com/jerryjuche/paysplit/backend/internal/providers/dojah"
	"github.com/jerryjuche/paysplit/backend/internal/providers/mailer"
	"github.com/jerryjuche/paysplit/backend/internal/store"
	"github.com/jerryjuche/paysplit/backend/internal/worker"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cfg, err := config.Load()
	if err != nil {
		log.Error("configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var db *store.Store
	if cfg.DatabaseReady() {
		db, err = openDatabase(ctx, cfg, log)
		if err != nil {
			log.Error("database", "error", err)
			os.Exit(1)
		}
		defer db.Close()
	} else {
		log.Warn("DATABASE_URL is empty: starting in setup mode, money endpoints return 503")
	}

	ps := paystack.New(cfg.Paystack.BaseURL, cfg.Paystack.SecretKey, cfg.Paystack.PublicKey)

	var verifier httpapi.Verifier = dojah.New(cfg.Dojah.BaseURL, cfg.Dojah.AppID, cfg.Dojah.SecretKey)
	if cfg.KYCProvider == "fake" {
		verifier = httpapi.FakeVerifier{}
	}

	mail := mailer.New(cfg.Email.APIToken, cfg.Email.From, cfg.Email.FromName)
	api := httpapi.New(cfg, db, ps, verifier, mail, log)

	if db != nil && cfg.AdminSeedEmail != "" {
		password := cfg.AdminSeedPass
		mustChange := false
		if password == "" {
			raw := make([]byte, 12)
			if _, err := rand.Read(raw); err != nil {
				log.Error("generate admin password", "error", err)
			} else {
				password = base64.RawURLEncoding.EncodeToString(raw)
				mustChange = true
				log.Info("generated admin password", "email", cfg.AdminSeedEmail, "password", password, "must_change", true)
			}
		}
		if password != "" {
			hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
			if err != nil {
				log.Error("hash admin password", "error", err)
			} else if _, err := db.SeedAdmin(ctx, cfg.AdminSeedEmail, string(hash), mustChange); err != nil {
				log.Error("seed admin", "error", err)
			} else {
				log.Info("admin seeded", "email", cfg.AdminSeedEmail)
			}
		}
	}

	if db != nil && cfg.AdminSeedEmail != "" {
		password := cfg.AdminSeedPass
		mustChange := false
		if password == "" {
			raw := make([]byte, 12)
			if _, err := rand.Read(raw); err != nil {
				log.Error("generate admin password", "error", err)
			} else {
				password = base64.RawURLEncoding.EncodeToString(raw)
				mustChange = true
				log.Info("generated admin password", "email", cfg.AdminSeedEmail, "password", password, "must_change", true)
			}
		}
		if password != "" {
			hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
			if err != nil {
				log.Error("hash admin password", "error", err)
			} else if _, err := db.SeedAdmin(ctx, cfg.AdminSeedEmail, string(hash), mustChange); err != nil {
				log.Error("seed admin", "error", err)
			} else {
				log.Info("admin seeded", "email", cfg.AdminSeedEmail)
			}
		}
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if db != nil {
		go worker.NewEmail(db, mail, log).Run(ctx)
	}
	if db != nil && cfg.Paystack.SecretKey != "" {
		go worker.New(db, ps, log).Run(ctx)
	}

	go func() {
		log.Info("listening", "port", cfg.Port, "env", cfg.AppEnv, "database", db != nil)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server", "error", err)
			stop()
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown", "error", err)
	}
	log.Info("stopped")
}

func openDatabase(ctx context.Context, cfg config.Config, log *slog.Logger) (*store.Store, error) {
	var db *store.Store
	var err error

	for attempt := 1; attempt <= 5; attempt++ {
		db, err = store.Open(ctx, cfg.DatabaseURL)
		if err == nil {
			migrateCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
			err = db.Migrate(migrateCtx)
			cancel()
			if err == nil {
				return db, nil
			}
			db.Close()
		}

		log.Warn("database not ready", "attempt", attempt, "error", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}

	return nil, err
}
