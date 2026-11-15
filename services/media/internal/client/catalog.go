package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"potok/media/internal/model"
	"potok/pkg/apperr"
	"potok/pkg/httpx"
)

type Catalog struct {
	baseURL string
	http    *http.Client
}

func NewCatalog(baseURL string) *Catalog {
	return &Catalog{baseURL: baseURL, http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Catalog) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if id := httpx.RequestIDFrom(ctx); id != "" {
		req.Header.Set(httpx.HeaderRequestID, id)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("catalog: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return apperr.NotFound("видео не найдено")
	case resp.StatusCode == http.StatusConflict:
		return apperr.Conflict("catalog отклонил смену статуса")
	case resp.StatusCode >= 300:
		return fmt.Errorf("catalog: %s %s: статус %d", method, path, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (c *Catalog) Video(ctx context.Context, id string) (model.CatalogVideo, error) {
	var v model.CatalogVideo
	err := c.do(ctx, http.MethodGet, "/internal/videos/"+id, nil, &v)
	return v, err
}

func (c *Catalog) SetStatus(ctx context.Context, id, status string, durationSec int) error {
	return c.do(ctx, http.MethodPatch, "/internal/videos/"+id+"/status",
		map[string]any{"status": status, "duration_sec": durationSec}, nil)
}
