package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"potok/gateway/internal/model"
	"potok/pkg/httpx"
)

type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, token string) (model.Identity, error) {
	if token == "good" {
		return model.Identity{UserID: "u-1", Name: "marat"}, nil
	}
	return model.Identity{}, errors.New("bad token")
}

type denyLimiter struct{}

func (denyLimiter) Allow(string) bool { return false }

func upstream(t *testing.T, name string) *url.URL {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, name+"|"+r.URL.Path+"|"+r.Header.Get(httpx.HeaderUserID)+"|"+
			r.Header.Get(httpx.HeaderUserName)+"|"+r.Header.Get("Authorization"))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func newGateway(t *testing.T, limiter Limiter) http.Handler {
	t.Helper()
	return New(Options{
		Routes: []model.Route{
			{Prefix: "/auth", Upstream: upstream(t, "auth"), Name: "auth"},
			{Prefix: "/videos", Upstream: upstream(t, "catalog"), Name: "catalog"},
			{Prefix: "/me", Upstream: upstream(t, "catalog"), Name: "catalog"},
			{Prefix: "/media", Upstream: upstream(t, "media"), Name: "media"},
		},
		Verifier:       fakeVerifier{},
		Limiter:        limiter,
		AllowedOrigins: []string{"http://localhost:5173"},
	}).Handler()
}

func do(h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRouting(t *testing.T) {
	gw := newGateway(t, nil)
	cases := []struct {
		path string
		code int
		body string
	}{
		{"/api/v1/auth/login", 200, "auth|/auth/login|||"},
		{"/api/v1/videos", 200, "catalog|/videos|||"},
		{"/api/v1/videos/42/like", 200, "catalog|/videos/42/like|||"},
		{"/api/v1/me/history", 200, "catalog|/me/history|||"},
		{"/api/v1/media/42/master.m3u8", 200, "media|/media/42/master.m3u8|||"},
		{"/api/v1/internal/videos/42", 404, ""},
		{"/api/v1/videosX", 404, ""},
		{"/internal/videos/42", 404, ""},
	}
	for _, c := range cases {
		rec := do(gw, http.MethodGet, c.path, nil)
		if rec.Code != c.code {
			t.Errorf("%s: код %d, ожидался %d", c.path, rec.Code, c.code)
		}
		if c.body != "" && rec.Body.String() != c.body {
			t.Errorf("%s: тело %q, ожидалось %q", c.path, rec.Body.String(), c.body)
		}
	}
}

func TestAuthenticate(t *testing.T) {
	gw := newGateway(t, nil)

	rec := do(gw, http.MethodGet, "/api/v1/me/history", map[string]string{"Authorization": "Bearer good"})
	if rec.Code != 200 || rec.Body.String() != "catalog|/me/history|u-1|marat|" {
		t.Errorf("валидный токен: %d %q", rec.Code, rec.Body.String())
	}

	rec = do(gw, http.MethodGet, "/api/v1/me/history", map[string]string{"Authorization": "Bearer bad"})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("невалидный токен: код %d", rec.Code)
	}

	rec = do(gw, http.MethodGet, "/api/v1/me/history", map[string]string{httpx.HeaderUserID: "admin", httpx.HeaderUserName: "root"})
	if rec.Code != 200 || rec.Body.String() != "catalog|/me/history|||" {
		t.Errorf("подделка заголовков: %d %q", rec.Code, rec.Body.String())
	}
}

func TestRateLimit(t *testing.T) {
	gw := newGateway(t, denyLimiter{})
	if rec := do(gw, http.MethodGet, "/api/v1/videos", nil); rec.Code != http.StatusTooManyRequests {
		t.Errorf("ожидался 429, получен %d", rec.Code)
	}
	if rec := do(gw, http.MethodGet, "/api/v1/media/42/360p/seg_0001.ts", nil); rec.Code != 200 {
		t.Errorf("раздача сегментов не должна ограничиваться, получен %d", rec.Code)
	}
	if rec := do(gw, http.MethodGet, "/healthz", nil); rec.Code != 200 {
		t.Errorf("healthz: %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	gw := newGateway(t, nil)
	rec := do(gw, http.MethodOptions, "/api/v1/videos", map[string]string{
		"Origin": "http://localhost:5173", "Access-Control-Request-Method": "POST",
	})
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Errorf("preflight: %d %v", rec.Code, rec.Header())
	}
	rec = do(gw, http.MethodGet, "/api/v1/videos", map[string]string{"Origin": "http://evil.example"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("чужой источник получил CORS-заголовок")
	}
}

func TestUpstreamDown(t *testing.T) {
	dead, _ := url.Parse("http://127.0.0.1:1")
	gw := New(Options{Routes: []model.Route{{Prefix: "/videos", Upstream: dead, Name: "catalog"}}, Verifier: fakeVerifier{}}).Handler()
	if rec := do(gw, http.MethodGet, "/api/v1/videos", nil); rec.Code != http.StatusBadGateway {
		t.Errorf("ожидался 502, получен %d", rec.Code)
	}
}
