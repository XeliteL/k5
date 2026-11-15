package model

import "time"

type JobStatus string

const (
	JobQueued  JobStatus = "queued"
	JobRunning JobStatus = "running"
	JobDone    JobStatus = "done"
	JobFailed  JobStatus = "failed"
)

type Asset struct {
	VideoID     string    `json:"video_id"`
	OwnerID     string    `json:"owner_id"`
	OriginalKey string    `json:"-"`
	SizeBytes   int64     `json:"size_bytes"`
	ContentType string    `json:"content_type"`
	DurationSec int       `json:"duration_sec"`
	Renditions  []string  `json:"renditions"`
	CreatedAt   time.Time `json:"created_at"`
}

type Job struct {
	ID          string
	VideoID     string
	OriginalKey string
	Attempts    int
}

type UploadResult struct {
	VideoID   string `json:"video_id"`
	JobID     string `json:"job_id"`
	SizeBytes int64  `json:"size_bytes"`
	Status    string `json:"status"`
}

type MediaInfo struct {
	Width       int
	Height      int
	DurationSec float64
}

type Rendition struct {
	Name         string
	Height       int
	VideoBitrate int
	AudioBitrate int
}

var Ladder = []Rendition{
	{Name: "360p", Height: 360, VideoBitrate: 800, AudioBitrate: 96},
	{Name: "720p", Height: 720, VideoBitrate: 2500, AudioBitrate: 128},
}

type CatalogVideo struct {
	ID      string `json:"id"`
	OwnerID string `json:"owner_id"`
	Status  string `json:"status"`
}
