package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"potok/pkg/httpx"
)

type Media struct {
	baseURL string
	http    *http.Client
}

func NewMedia(baseURL string) *Media {
	return &Media{baseURL: baseURL, http: &http.Client{Timeout: 10 * time.Second}}
}

func (m *Media) DeleteMedia(ctx context.Context, videoID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, m.baseURL+"/internal/media/"+videoID, nil)
	if err != nil {
		return err
	}
	req.Header.Set(httpx.HeaderRequestID, httpx.RequestIDFrom(ctx))
	resp, err := m.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("media: удаление %s: статус %d", videoID, resp.StatusCode)
	}
	return nil
}
