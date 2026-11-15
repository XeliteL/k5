package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"potok/media/internal/model"
	"potok/pkg/apperr"
)

type Repository interface {
	CreateAssetAndJob(ctx context.Context, a model.Asset) (string, error)
	ClaimJob(ctx context.Context, stale time.Duration) (*model.Job, error)
	CompleteJob(ctx context.Context, jobID string, durationSec int, renditions []string) error
	RetryJob(ctx context.Context, jobID, reason string, delay time.Duration) error
	ReleaseJob(ctx context.Context, jobID string) error
	FailJob(ctx context.Context, jobID, reason string) error
	DeleteAsset(ctx context.Context, videoID string) error
}

type Storage interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (int64, error)
	PutFile(ctx context.Context, key, path, contentType string) error
	GetFile(ctx context.Context, key, path string) error
	Open(ctx context.Context, key string) (io.ReadSeekCloser, time.Time, error)
	RemovePrefix(ctx context.Context, prefix string) error
}

type Catalog interface {
	Video(ctx context.Context, id string) (model.CatalogVideo, error)
	SetStatus(ctx context.Context, id, status string, durationSec int) error
}

type Transcoder interface {
	Probe(ctx context.Context, path string) (model.MediaInfo, error)
	Transcode(ctx context.Context, src, dir string, r model.Rendition) error
	Thumbnail(ctx context.Context, src, dst string, atSec float64) error
}

type Service struct {
	repo    Repository
	store   Storage
	catalog Catalog
}

func New(repo Repository, store Storage, catalog Catalog) *Service {
	return &Service{repo: repo, store: store, catalog: catalog}
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func originalKey(videoID string) string { return "originals/" + videoID + "/source" }
func hlsPrefix(videoID string) string   { return "hls/" + videoID + "/" }

func (s *Service) Upload(ctx context.Context, videoID, userID, declaredType string, body io.Reader) (model.UploadResult, error) {
	if !uuidRe.MatchString(videoID) {
		return model.UploadResult{}, apperr.NotFound("видео не найдено")
	}
	video, err := s.catalog.Video(ctx, videoID)
	if err != nil {
		return model.UploadResult{}, err
	}
	if video.OwnerID != userID {
		return model.UploadResult{}, apperr.Forbidden("загружать файл может только автор видео")
	}
	if video.Status != "draft" && video.Status != "failed" {
		return model.UploadResult{}, apperr.Conflict("файл для этого видео уже загружен")
	}

	// Тип определяется по сигнатуре файла, а не только по заявлению клиента.
	head := make([]byte, 512)
	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return model.UploadResult{}, uploadErr(err)
	}
	head = head[:n]
	contentType := http.DetectContentType(head)
	if !strings.HasPrefix(contentType, "video/") {
		if !strings.HasPrefix(declaredType, "video/") {
			return model.UploadResult{}, apperr.Invalid("ожидается видеофайл")
		}
		contentType = declaredType
	}

	key := originalKey(videoID)
	size, err := s.store.Put(ctx, key, io.MultiReader(bytes.NewReader(head), body), -1, contentType)
	if err != nil {
		s.cleanup(key)
		return model.UploadResult{}, uploadErr(err)
	}

	if err := s.catalog.SetStatus(ctx, videoID, "processing", 0); err != nil {
		s.cleanup(key)
		return model.UploadResult{}, err
	}
	jobID, err := s.repo.CreateAssetAndJob(ctx, model.Asset{
		VideoID: videoID, OwnerID: userID, OriginalKey: key, SizeBytes: size, ContentType: contentType,
	})
	if err != nil {
		// Компенсация: без задания видео навсегда осталось бы в статусе processing.
		if cerr := s.catalog.SetStatus(context.WithoutCancel(ctx), videoID, "failed", 0); cerr != nil {
			slog.ErrorContext(ctx, "не удалось откатить статус видео", "video_id", videoID, "err", cerr)
		}
		s.cleanup(key)
		return model.UploadResult{}, err
	}
	return model.UploadResult{VideoID: videoID, JobID: jobID, SizeBytes: size, Status: "processing"}, nil
}

func (s *Service) cleanup(prefix string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.store.RemovePrefix(ctx, prefix); err != nil {
		slog.Warn("не удалось удалить объекты", "prefix", prefix, "err", err)
	}
}

func uploadErr(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.TooLarge("файл превышает допустимый размер")
	}
	return err
}

var contentTypes = map[string]string{
	".m3u8": "application/vnd.apple.mpegurl",
	".ts":   "video/mp2t",
	".jpg":  "image/jpeg",
}

var filePathRe = regexp.MustCompile(`^[A-Za-z0-9_]+(/[A-Za-z0-9_]+)?\.(m3u8|ts|jpg)$`)

type StreamFile struct {
	Content     io.ReadSeekCloser
	ContentType string
	ModTime     time.Time
	Immutable   bool
}

func (s *Service) Open(ctx context.Context, videoID, file string) (StreamFile, error) {
	if !uuidRe.MatchString(videoID) || !filePathRe.MatchString(file) {
		return StreamFile{}, apperr.NotFound("файл не найден")
	}
	content, modTime, err := s.store.Open(ctx, hlsPrefix(videoID)+file)
	if err != nil {
		return StreamFile{}, err
	}
	ext := path.Ext(file)
	return StreamFile{Content: content, ContentType: contentTypes[ext], ModTime: modTime, Immutable: ext != ".m3u8"}, nil
}

func (s *Service) Delete(ctx context.Context, videoID string) error {
	if !uuidRe.MatchString(videoID) {
		return apperr.NotFound("видео не найдено")
	}
	if err := s.repo.DeleteAsset(ctx, videoID); err != nil {
		return err
	}
	if err := s.store.RemovePrefix(ctx, hlsPrefix(videoID)); err != nil {
		return err
	}
	return s.store.RemovePrefix(ctx, "originals/"+videoID+"/")
}
