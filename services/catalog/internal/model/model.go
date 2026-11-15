package model

import "time"

type Status string

const (
	StatusDraft      Status = "draft"
	StatusProcessing Status = "processing"
	StatusReady      Status = "ready"
	StatusFailed     Status = "failed"
)

type Video struct {
	ID          string     `json:"id"`
	OwnerID     string     `json:"owner_id"`
	OwnerName   string     `json:"owner_name"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      Status     `json:"status"`
	DurationSec int        `json:"duration_sec"`
	ViewsCount  int64      `json:"views_count"`
	LikesCount  int64      `json:"likes_count"`
	CreatedAt   time.Time  `json:"created_at"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
	LikedByMe   *bool      `json:"liked_by_me,omitempty"`
}

type VideoFilter struct {
	Query     string
	OwnerID   string
	OnlyReady bool
	Limit     int
	Offset    int
}

type HistoryItem struct {
	Video       Video     `json:"video"`
	PositionSec int       `json:"position_sec"`
	WatchedAt   time.Time `json:"watched_at"`
}

type Page[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}
