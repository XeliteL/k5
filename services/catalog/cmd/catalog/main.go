package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"potok/catalog/internal/client"
	"potok/catalog/internal/handler"
	"potok/catalog/internal/repository"
	"potok/catalog/internal/service"
	"potok/catalog/migrations"
	"potok/pkg/config"
	"potok/pkg/db"
	"potok/pkg/httpx"
)

func main() {
	httpx.SetupLogger("catalog")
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

	repo := repository.NewPostgres(pool)
	svc := service.New(repo, client.NewMedia(config.String("MEDIA_URL", "http://localhost:8083")))
	h := handler.New(svc, repo.Ping)

	return httpx.Serve(ctx, ":"+config.String("PORT", "8082"), h.Routes(), 30*time.Second)
}
