package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"potok/gateway/internal/handler"
	"potok/gateway/internal/model"
	"potok/gateway/internal/service"
	"potok/pkg/config"
	"potok/pkg/httpx"
)

func main() {
	httpx.SetupLogger("gateway")
	if err := run(); err != nil {
		slog.Error("сервис остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	authURL, err := parseURL("AUTH_URL", "http://localhost:8081")
	if err != nil {
		return err
	}
	catalogURL, err := parseURL("CATALOG_URL", "http://localhost:8082")
	if err != nil {
		return err
	}
	mediaURL, err := parseURL("MEDIA_URL", "http://localhost:8083")
	if err != nil {
		return err
	}

	var limiter handler.Limiter
	if rps := config.Int("RATE_LIMIT_RPS", 20); rps > 0 {
		rl := service.NewRateLimiter(float64(rps), config.Int("RATE_LIMIT_BURST", 40))
		go rl.Cleanup(ctx, 5*time.Minute)
		limiter = rl
	}

	gw := handler.New(handler.Options{
		Routes: []model.Route{
			{Prefix: "/auth", Upstream: authURL, Name: "auth"},
			{Prefix: "/videos", Upstream: catalogURL, Name: "catalog"},
			{Prefix: "/me", Upstream: catalogURL, Name: "catalog"},
			{Prefix: "/media", Upstream: mediaURL, Name: "media"},
		},
		Verifier: service.NewVerifier(
			authURL.JoinPath("/auth/.well-known/jwks.json").String(),
			config.String("JWT_ISSUER", "potok-auth")),
		Limiter:        limiter,
		AllowedOrigins: strings.Split(config.String("CORS_ALLOWED_ORIGINS", "http://localhost:5173"), ","),
		TrustProxy:     config.Bool("TRUST_PROXY_HEADERS", false),
	})

	// WriteTimeout отключён: через шлюз идут загрузки и потоковая раздача видео.
	return httpx.Serve(ctx, ":"+config.String("PORT", "8080"), gw.Handler(), 0)
}

func parseURL(key, def string) (*url.URL, error) {
	u, err := url.Parse(config.String(key, def))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("%s: некорректный адрес", key)
	}
	return u, nil
}
