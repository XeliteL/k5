package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"potok/auth/internal/handler"
	"potok/auth/internal/repository"
	"potok/auth/internal/service"
	"potok/auth/migrations"
	"potok/pkg/config"
	"potok/pkg/db"
	"potok/pkg/httpx"
)

func main() {
	httpx.SetupLogger("auth")
	if err := run(); err != nil {
		slog.Error("сервис остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbURL := config.Must("DATABASE_URL")
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, dbURL, migrations.FS); err != nil {
		return err
	}

	var pemKey []byte
	if path := config.String("JWT_PRIVATE_KEY_FILE", ""); path != "" {
		if pemKey, err = os.ReadFile(path); err != nil {
			return err
		}
	}
	issuer, ephemeral, err := service.NewTokenIssuer(pemKey,
		config.String("JWT_ISSUER", "potok-auth"),
		config.Duration("ACCESS_TOKEN_TTL", 15*time.Minute))
	if err != nil {
		return err
	}
	if ephemeral {
		slog.Warn("JWT_PRIVATE_KEY_FILE не задан: используется временный ключ, токены не переживут перезапуск")
	}

	repo := repository.NewPostgres(pool)
	svc := service.New(repo, issuer, config.Duration("REFRESH_TOKEN_TTL", 7*24*time.Hour))
	h := handler.New(svc, repo.Ping)

	return httpx.Serve(ctx, ":"+config.String("PORT", "8081"), h.Routes(), 30*time.Second)
}
