package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"potok/media/internal/client"
	"potok/media/internal/handler"
	"potok/media/internal/repository"
	"potok/media/internal/service"
	"potok/media/internal/storage"
	"potok/media/internal/transcode"
	"potok/media/migrations"
	"potok/pkg/config"
	"potok/pkg/db"
	"potok/pkg/httpx"
)

func main() {
	httpx.SetupLogger("media")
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

	store, err := storage.NewMinIO(storage.Config{
		Endpoint:  config.String("S3_ENDPOINT", "localhost:9000"),
		AccessKey: config.Must("S3_ACCESS_KEY"),
		SecretKey: config.Must("S3_SECRET_KEY"),
		Bucket:    config.String("S3_BUCKET", "potok-media"),
		Secure:    config.Bool("S3_SECURE", false),
	})
	if err != nil {
		return err
	}
	if err := store.EnsureBucket(ctx); err != nil {
		return err
	}

	repo := repository.NewPostgres(pool)
	catalog := client.NewCatalog(config.String("CATALOG_URL", "http://localhost:8082"))
	svc := service.New(repo, store, catalog)

	tc := transcode.NewFFmpeg()
	tc.Preset = config.String("FFMPEG_PRESET", "veryfast")
	var workers sync.WaitGroup
	for i := 0; i < config.Int("WORKER_CONCURRENCY", 1); i++ {
		w := service.NewWorker(repo, store, catalog, tc)
		w.TempDir = config.String("WORK_DIR", "")
		workers.Go(func() { w.Run(ctx) })
	}
	defer workers.Wait()

	h := handler.New(svc, int64(config.Int("MAX_UPLOAD_MB", 1024))<<20, repo.Ping, store.Ping)
	// WriteTimeout отключён: загрузка и раздача больших файлов идут дольше любого разумного лимита.
	return httpx.Serve(ctx, ":"+config.String("PORT", "8083"), h.Routes(), 0)
}
