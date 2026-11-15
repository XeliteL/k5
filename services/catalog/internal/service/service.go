package service

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"

	"potok/catalog/internal/model"
	"potok/pkg/apperr"
)

type Repository interface {
	CreateVideo(ctx context.Context, ownerID, ownerName, title, description string) (model.Video, error)
	VideoByID(ctx context.Context, id string) (model.Video, error)
	ListVideos(ctx context.Context, f model.VideoFilter) ([]model.Video, int, error)
	UpdateVideo(ctx context.Context, id string, title, description *string) (model.Video, error)
	DeleteVideo(ctx context.Context, id string) error
	SetStatus(ctx context.Context, id string, from []model.Status, to model.Status, durationSec int) (model.Video, error)
	IncrementViews(ctx context.Context, id string) error
	SetLike(ctx context.Context, videoID, userID string, liked bool) (int64, error)
	IsLiked(ctx context.Context, videoID, userID string) (bool, error)
	UpsertHistory(ctx context.Context, userID, videoID string, positionSec int) error
	ListHistory(ctx context.Context, userID string, limit, offset int) ([]model.HistoryItem, int, error)
}

type MediaClient interface {
	DeleteMedia(ctx context.Context, videoID string) error
}

type Service struct {
	repo  Repository
	media MediaClient
}

func New(repo Repository, media MediaClient) *Service { return &Service{repo: repo, media: media} }

const (
	maxTitleLen       = 120
	maxDescriptionLen = 5000
	defaultLimit      = 20
	maxLimit          = 50
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func checkID(id string) error {
	if !uuidRe.MatchString(id) {
		return apperr.NotFound("видео не найдено")
	}
	return nil
}

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleLen {
		return "", apperr.Invalid("название: от 1 до %d символов", maxTitleLen)
	}
	return title, nil
}

func validateDescription(d string) (string, error) {
	d = strings.TrimSpace(d)
	if utf8.RuneCountInString(d) > maxDescriptionLen {
		return "", apperr.Invalid("описание: не более %d символов", maxDescriptionLen)
	}
	return d, nil
}

func normalizePaging(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

type CreateInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (s *Service) Create(ctx context.Context, userID, userName string, in CreateInput) (model.Video, error) {
	title, err := validateTitle(in.Title)
	if err != nil {
		return model.Video{}, err
	}
	desc, err := validateDescription(in.Description)
	if err != nil {
		return model.Video{}, err
	}
	if userName == "" {
		userName = "Автор"
	}
	return s.repo.CreateVideo(ctx, userID, userName, title, desc)
}

func (s *Service) Get(ctx context.Context, id, viewerID string) (model.Video, error) {
	v, err := s.visible(ctx, id, viewerID)
	if err != nil {
		return v, err
	}
	if viewerID != "" {
		liked, err := s.repo.IsLiked(ctx, id, viewerID)
		if err != nil {
			return v, err
		}
		v.LikedByMe = &liked
	}
	return v, nil
}

func (s *Service) visible(ctx context.Context, id, viewerID string) (model.Video, error) {
	if err := checkID(id); err != nil {
		return model.Video{}, err
	}
	v, err := s.repo.VideoByID(ctx, id)
	if err != nil {
		return v, err
	}
	if v.Status != model.StatusReady && v.OwnerID != viewerID {
		return model.Video{}, apperr.NotFound("видео не найдено")
	}
	return v, nil
}

func (s *Service) owned(ctx context.Context, id, userID string) (model.Video, error) {
	if err := checkID(id); err != nil {
		return model.Video{}, err
	}
	v, err := s.repo.VideoByID(ctx, id)
	if err != nil {
		return v, err
	}
	if v.OwnerID != userID {
		if v.Status != model.StatusReady {
			return model.Video{}, apperr.NotFound("видео не найдено")
		}
		return model.Video{}, apperr.Forbidden("изменять видео может только его автор")
	}
	return v, nil
}

func (s *Service) ListPublic(ctx context.Context, query, ownerID string, limit, offset int) (model.Page[model.Video], error) {
	if ownerID != "" && !uuidRe.MatchString(ownerID) {
		return model.Page[model.Video]{}, apperr.Invalid("owner_id: ожидается UUID")
	}
	limit, offset = normalizePaging(limit, offset)
	items, total, err := s.repo.ListVideos(ctx, model.VideoFilter{
		Query: strings.TrimSpace(query), OwnerID: ownerID, OnlyReady: true, Limit: limit, Offset: offset,
	})
	return model.Page[model.Video]{Items: items, Total: total, Limit: limit, Offset: offset}, err
}

func (s *Service) ListMine(ctx context.Context, userID string, limit, offset int) (model.Page[model.Video], error) {
	limit, offset = normalizePaging(limit, offset)
	items, total, err := s.repo.ListVideos(ctx, model.VideoFilter{OwnerID: userID, Limit: limit, Offset: offset})
	return model.Page[model.Video]{Items: items, Total: total, Limit: limit, Offset: offset}, err
}

type UpdateInput struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
}

func (s *Service) Update(ctx context.Context, id, userID string, in UpdateInput) (model.Video, error) {
	if _, err := s.owned(ctx, id, userID); err != nil {
		return model.Video{}, err
	}
	if in.Title != nil {
		t, err := validateTitle(*in.Title)
		if err != nil {
			return model.Video{}, err
		}
		in.Title = &t
	}
	if in.Description != nil {
		d, err := validateDescription(*in.Description)
		if err != nil {
			return model.Video{}, err
		}
		in.Description = &d
	}
	return s.repo.UpdateVideo(ctx, id, in.Title, in.Description)
}

func (s *Service) Delete(ctx context.Context, id, userID string) error {
	if _, err := s.owned(ctx, id, userID); err != nil {
		return err
	}
	if err := s.repo.DeleteVideo(ctx, id); err != nil {
		return err
	}
	if err := s.media.DeleteMedia(ctx, id); err != nil {
		slog.WarnContext(ctx, "файлы видео не удалены", "video_id", id, "err", err)
	}
	return nil
}

func (s *Service) RegisterView(ctx context.Context, id string) error {
	v, err := s.visible(ctx, id, "")
	if err != nil {
		return err
	}
	return s.repo.IncrementViews(ctx, v.ID)
}

type LikeResult struct {
	Liked      bool  `json:"liked"`
	LikesCount int64 `json:"likes_count"`
}

func (s *Service) SetLike(ctx context.Context, id, userID string, liked bool) (LikeResult, error) {
	if _, err := s.visible(ctx, id, ""); err != nil {
		return LikeResult{}, err
	}
	count, err := s.repo.SetLike(ctx, id, userID, liked)
	return LikeResult{Liked: liked, LikesCount: count}, err
}

func (s *Service) SaveProgress(ctx context.Context, id, userID string, positionSec int) error {
	if positionSec < 0 {
		return apperr.Invalid("position_sec не может быть отрицательным")
	}
	v, err := s.visible(ctx, id, "")
	if err != nil {
		return err
	}
	if v.DurationSec > 0 && positionSec > v.DurationSec {
		positionSec = v.DurationSec
	}
	return s.repo.UpsertHistory(ctx, userID, id, positionSec)
}

func (s *Service) History(ctx context.Context, userID string, limit, offset int) (model.Page[model.HistoryItem], error) {
	limit, offset = normalizePaging(limit, offset)
	items, total, err := s.repo.ListHistory(ctx, userID, limit, offset)
	return model.Page[model.HistoryItem]{Items: items, Total: total, Limit: limit, Offset: offset}, err
}

func (s *Service) InternalGet(ctx context.Context, id string) (model.Video, error) {
	if err := checkID(id); err != nil {
		return model.Video{}, err
	}
	return s.repo.VideoByID(ctx, id)
}

var allowedFrom = map[model.Status][]model.Status{
	model.StatusProcessing: {model.StatusDraft, model.StatusFailed},
	model.StatusReady:      {model.StatusProcessing},
	model.StatusFailed:     {model.StatusProcessing},
}

type StatusInput struct {
	Status      model.Status `json:"status"`
	DurationSec int          `json:"duration_sec"`
}

func (s *Service) SetStatus(ctx context.Context, id string, in StatusInput) (model.Video, error) {
	if err := checkID(id); err != nil {
		return model.Video{}, err
	}
	from, ok := allowedFrom[in.Status]
	if !ok {
		return model.Video{}, apperr.Invalid("недопустимый статус %q", in.Status)
	}
	if in.DurationSec < 0 {
		return model.Video{}, apperr.Invalid("duration_sec не может быть отрицательным")
	}
	if _, err := s.repo.VideoByID(ctx, id); err != nil {
		return model.Video{}, err
	}
	return s.repo.SetStatus(ctx, id, from, in.Status, in.DurationSec)
}
