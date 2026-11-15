package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"potok/media/internal/model"
)

type Worker struct {
	repo    Repository
	store   Storage
	catalog Catalog
	tc      Transcoder

	PollInterval time.Duration
	StaleAfter   time.Duration
	MaxAttempts  int
	TempDir      string
}

func NewWorker(repo Repository, store Storage, catalog Catalog, tc Transcoder) *Worker {
	return &Worker{
		repo: repo, store: store, catalog: catalog, tc: tc,
		PollInterval: 2 * time.Second, StaleAfter: 30 * time.Minute, MaxAttempts: 3,
	}
}

type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

func (w *Worker) Run(ctx context.Context) {
	for {
		worked, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("воркер: ошибка обращения к очереди", "err", err)
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.PollInterval):
		}
	}
}

func (w *Worker) RunOnce(ctx context.Context) (worked bool, err error) {
	job, err := w.repo.ClaimJob(ctx, w.StaleAfter)
	if err != nil || job == nil {
		return false, err
	}
	log := slog.With("job_id", job.ID, "video_id", job.VideoID, "attempt", job.Attempts)
	log.Info("воркер: задание взято в работу")
	start := time.Now()

	durationSec, renditions, err := w.process(ctx, job)

	// Завершающие операции выполняются даже при остановке сервиса.
	fin, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()

	var permanent permanentError
	switch {
	case err == nil:
		if err := w.repo.CompleteJob(fin, job.ID, durationSec, renditions); err != nil {
			return true, err
		}
		log.Info("воркер: задание выполнено", "renditions", renditions, "elapsed_ms", time.Since(start).Milliseconds())
		return true, nil

	case ctx.Err() != nil:
		log.Info("воркер: остановка, задание возвращено в очередь")
		return true, w.repo.ReleaseJob(fin, job.ID)

	case errors.As(err, &permanent) || job.Attempts >= w.MaxAttempts:
		log.Error("воркер: задание провалено", "err", err)
		if cerr := w.catalog.SetStatus(fin, job.VideoID, "failed", 0); cerr != nil {
			log.Error("воркер: не удалось сообщить каталогу о сбое", "err", cerr)
		}
		return true, w.repo.FailJob(fin, job.ID, err.Error())

	default:
		delay := time.Duration(job.Attempts) * 30 * time.Second
		log.Warn("воркер: временная ошибка, задание будет повторено", "err", err, "delay", delay.String())
		return true, w.repo.RetryJob(fin, job.ID, err.Error(), delay)
	}
}

func selectRenditions(srcHeight int) []model.Rendition {
	var out []model.Rendition
	for _, r := range model.Ladder {
		if r.Height <= srcHeight {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		out = model.Ladder[:1]
	}
	return out
}

func scaledWidth(info model.MediaInfo, h int) int {
	w := int(math.Round(float64(info.Width) * float64(h) / float64(info.Height)))
	return w - w%2
}

func masterPlaylist(info model.MediaInfo, renditions []model.Rendition) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n")
	for _, r := range renditions {
		fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d,RESOLUTION=%dx%d,CODECS=\"avc1.4d401f,mp4a.40.2\"\n%s/index.m3u8\n",
			(r.VideoBitrate+r.AudioBitrate)*1100, scaledWidth(info, r.Height), r.Height, r.Name)
	}
	return b.String()
}

func (w *Worker) process(ctx context.Context, job *model.Job) (durationSec int, names []string, err error) {
	work, err := os.MkdirTemp(w.TempDir, "transcode-*")
	if err != nil {
		return 0, nil, err
	}
	defer os.RemoveAll(work)

	src := filepath.Join(work, "source")
	if err := w.store.GetFile(ctx, job.OriginalKey, src); err != nil {
		return 0, nil, fmt.Errorf("скачивание исходника: %w", err)
	}
	info, err := w.tc.Probe(ctx, src)
	if err != nil {
		return 0, nil, w.classify(ctx, fmt.Errorf("анализ файла: %w", err))
	}

	out := filepath.Join(work, "out")
	renditions := selectRenditions(info.Height)
	for _, r := range renditions {
		if err := w.tc.Transcode(ctx, src, filepath.Join(out, r.Name), r); err != nil {
			return 0, nil, w.classify(ctx, fmt.Errorf("транскодирование %s: %w", r.Name, err))
		}
		names = append(names, r.Name)
	}
	if err := w.tc.Thumbnail(ctx, src, filepath.Join(out, "thumb.jpg"), math.Min(1, info.DurationSec/2)); err != nil {
		return 0, nil, w.classify(ctx, fmt.Errorf("обложка: %w", err))
	}
	if err := os.WriteFile(filepath.Join(out, "master.m3u8"), []byte(masterPlaylist(info, renditions)), 0o644); err != nil {
		return 0, nil, err
	}

	// Мастер-плейлист выгружается последним: его наличие означает, что набор полон.
	prefix := hlsPrefix(job.VideoID)
	var master string
	err = filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(out, p)
		if rel == "master.m3u8" {
			master = p
			return nil
		}
		return w.store.PutFile(ctx, prefix+filepath.ToSlash(rel), p, contentTypes[path.Ext(rel)])
	})
	if err == nil {
		err = w.store.PutFile(ctx, prefix+"master.m3u8", master, contentTypes[".m3u8"])
	}
	if err != nil {
		return 0, nil, fmt.Errorf("выгрузка HLS: %w", err)
	}

	durationSec = int(math.Round(info.DurationSec))
	if err := w.catalog.SetStatus(ctx, job.VideoID, "ready", durationSec); err != nil {
		return 0, nil, fmt.Errorf("публикация в каталоге: %w", err)
	}
	return durationSec, names, nil
}

func (w *Worker) classify(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	return permanentError{err}
}
