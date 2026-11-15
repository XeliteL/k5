package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"potok/catalog/internal/model"
	"potok/pkg/apperr"
)

type fakeRepo struct {
	videos  map[string]model.Video
	likes   map[string]bool
	history map[string]int
	seq     int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{videos: map[string]model.Video{}, likes: map[string]bool{}, history: map[string]int{}}
}

func (f *fakeRepo) CreateVideo(_ context.Context, ownerID, ownerName, title, desc string) (model.Video, error) {
	f.seq++
	v := model.Video{ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", f.seq), OwnerID: ownerID,
		OwnerName: ownerName, Title: title, Description: desc, Status: model.StatusDraft}
	f.videos[v.ID] = v
	return v, nil
}

func (f *fakeRepo) VideoByID(_ context.Context, id string) (model.Video, error) {
	if v, ok := f.videos[id]; ok {
		return v, nil
	}
	return model.Video{}, apperr.NotFound("видео не найдено")
}

func (f *fakeRepo) ListVideos(_ context.Context, flt model.VideoFilter) ([]model.Video, int, error) {
	var out []model.Video
	for _, v := range f.videos {
		if flt.OnlyReady && v.Status != model.StatusReady {
			continue
		}
		if flt.OwnerID != "" && v.OwnerID != flt.OwnerID {
			continue
		}
		if flt.Query != "" && !strings.Contains(strings.ToLower(v.Title), strings.ToLower(flt.Query)) {
			continue
		}
		out = append(out, v)
	}
	return out, len(out), nil
}

func (f *fakeRepo) UpdateVideo(_ context.Context, id string, title, desc *string) (model.Video, error) {
	v := f.videos[id]
	if title != nil {
		v.Title = *title
	}
	if desc != nil {
		v.Description = *desc
	}
	f.videos[id] = v
	return v, nil
}

func (f *fakeRepo) DeleteVideo(_ context.Context, id string) error {
	delete(f.videos, id)
	return nil
}

func (f *fakeRepo) SetStatus(_ context.Context, id string, from []model.Status, to model.Status, dur int) (model.Video, error) {
	v := f.videos[id]
	if !slices.Contains(from, v.Status) {
		return model.Video{}, apperr.Conflict("недопустимая смена статуса")
	}
	v.Status = to
	if dur > 0 {
		v.DurationSec = dur
	}
	f.videos[id] = v
	return v, nil
}

func (f *fakeRepo) IncrementViews(_ context.Context, id string) error {
	v := f.videos[id]
	v.ViewsCount++
	f.videos[id] = v
	return nil
}

func (f *fakeRepo) SetLike(_ context.Context, videoID, userID string, liked bool) (int64, error) {
	key := videoID + "|" + userID
	v := f.videos[videoID]
	if liked && !f.likes[key] {
		f.likes[key] = true
		v.LikesCount++
	} else if !liked && f.likes[key] {
		delete(f.likes, key)
		v.LikesCount--
	}
	f.videos[videoID] = v
	return v.LikesCount, nil
}

func (f *fakeRepo) IsLiked(_ context.Context, videoID, userID string) (bool, error) {
	return f.likes[videoID+"|"+userID], nil
}

func (f *fakeRepo) UpsertHistory(_ context.Context, userID, videoID string, pos int) error {
	f.history[userID+"|"+videoID] = pos
	return nil
}

func (f *fakeRepo) ListHistory(context.Context, string, int, int) ([]model.HistoryItem, int, error) {
	return nil, 0, nil
}

type fakeMedia struct {
	deleted []string
	err     error
}

func (m *fakeMedia) DeleteMedia(_ context.Context, id string) error {
	m.deleted = append(m.deleted, id)
	return m.err
}

const (
	owner    = "11111111-1111-1111-1111-111111111111"
	stranger = "22222222-2222-2222-2222-222222222222"
)

func setup(t *testing.T) (*Service, *fakeRepo, *fakeMedia, model.Video) {
	t.Helper()
	repo, media := newFakeRepo(), &fakeMedia{}
	svc := New(repo, media)
	v, err := svc.Create(context.Background(), owner, "marat", CreateInput{Title: "  Первое видео ", Description: "описание"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return svc, repo, media, v
}

func publish(t *testing.T, svc *Service, id string) {
	t.Helper()
	for _, st := range []model.Status{model.StatusProcessing, model.StatusReady} {
		if _, err := svc.SetStatus(context.Background(), id, StatusInput{Status: st, DurationSec: 60}); err != nil {
			t.Fatalf("SetStatus(%s): %v", st, err)
		}
	}
}

func TestCreateValidation(t *testing.T) {
	svc, _, _, v := setup(t)
	if v.Title != "Первое видео" || v.Status != model.StatusDraft {
		t.Fatalf("неожиданное видео: %+v", v)
	}
	for _, in := range []CreateInput{{Title: "   "}, {Title: strings.Repeat("я", 121)}, {Title: "ok", Description: strings.Repeat("я", 5001)}} {
		if _, err := svc.Create(context.Background(), owner, "marat", in); !apperr.Is(err, apperr.KindInvalid) {
			t.Errorf("ожидалась ошибка валидации, получено %v", err)
		}
	}
}

func TestDraftVisibleOnlyToOwner(t *testing.T) {
	svc, _, _, v := setup(t)
	ctx := context.Background()
	if _, err := svc.Get(ctx, v.ID, owner); err != nil {
		t.Errorf("владелец должен видеть черновик: %v", err)
	}
	for _, viewer := range []string{"", stranger} {
		if _, err := svc.Get(ctx, v.ID, viewer); !apperr.Is(err, apperr.KindNotFound) {
			t.Errorf("черновик виден постороннему %q: %v", viewer, err)
		}
	}
	if page, _ := svc.ListPublic(ctx, "", "", 0, 0); page.Total != 0 || page.Limit != defaultLimit {
		t.Errorf("черновик попал в публичную ленту: %+v", page)
	}
	if page, _ := svc.ListMine(ctx, owner, 0, 0); page.Total != 1 {
		t.Errorf("черновик отсутствует в «моих видео»: %+v", page)
	}
	if _, err := svc.Get(ctx, "not-a-uuid", owner); !apperr.Is(err, apperr.KindNotFound) {
		t.Errorf("некорректный id: %v", err)
	}
}

func TestStatusMachine(t *testing.T) {
	svc, _, _, v := setup(t)
	ctx := context.Background()
	if _, err := svc.SetStatus(ctx, v.ID, StatusInput{Status: model.StatusReady}); !apperr.Is(err, apperr.KindConflict) {
		t.Errorf("draft → ready должен отклоняться: %v", err)
	}
	if _, err := svc.SetStatus(ctx, v.ID, StatusInput{Status: model.StatusDraft}); !apperr.Is(err, apperr.KindInvalid) {
		t.Errorf("переход в draft недопустим: %v", err)
	}
	publish(t, svc, v.ID)
	got, err := svc.Get(ctx, v.ID, "")
	if err != nil || got.Status != model.StatusReady || got.DurationSec != 60 {
		t.Fatalf("после публикации: %+v, %v", got, err)
	}
	if got.LikedByMe != nil {
		t.Error("для анонимного зрителя liked_by_me не заполняется")
	}
	if page, _ := svc.ListPublic(ctx, "перв", "", 0, 0); page.Total != 1 {
		t.Errorf("поиск не нашёл опубликованное видео: %+v", page)
	}
}

func TestOwnershipOnUpdateAndDelete(t *testing.T) {
	svc, repo, media, v := setup(t)
	ctx := context.Background()
	publish(t, svc, v.ID)

	title := "Новое название"
	if _, err := svc.Update(ctx, v.ID, stranger, UpdateInput{Title: &title}); !apperr.Is(err, apperr.KindForbidden) {
		t.Errorf("чужое изменение: %v", err)
	}
	if err := svc.Delete(ctx, v.ID, stranger); !apperr.Is(err, apperr.KindForbidden) {
		t.Errorf("чужое удаление: %v", err)
	}
	upd, err := svc.Update(ctx, v.ID, owner, UpdateInput{Title: &title})
	if err != nil || upd.Title != title || upd.Description != "описание" {
		t.Fatalf("Update: %+v, %v", upd, err)
	}

	media.err = errors.New("media недоступен")
	if err := svc.Delete(ctx, v.ID, owner); err != nil {
		t.Fatalf("сбой очистки файлов не должен мешать удалению: %v", err)
	}
	if _, ok := repo.videos[v.ID]; ok || len(media.deleted) != 1 {
		t.Errorf("видео не удалено или media не вызван: %v", media.deleted)
	}
}

func TestLikesViewsHistory(t *testing.T) {
	svc, repo, _, v := setup(t)
	ctx := context.Background()

	if _, err := svc.SetLike(ctx, v.ID, stranger, true); !apperr.Is(err, apperr.KindNotFound) {
		t.Errorf("лайк черновика: %v", err)
	}
	publish(t, svc, v.ID)

	for i := 0; i < 2; i++ {
		res, err := svc.SetLike(ctx, v.ID, stranger, true)
		if err != nil || res.LikesCount != 1 {
			t.Fatalf("лайк #%d: %+v, %v", i, res, err)
		}
	}
	if got, _ := svc.Get(ctx, v.ID, stranger); got.LikedByMe == nil || !*got.LikedByMe {
		t.Error("liked_by_me должен быть true")
	}
	if res, _ := svc.SetLike(ctx, v.ID, stranger, false); res.LikesCount != 0 {
		t.Errorf("после снятия лайка: %+v", res)
	}

	if err := svc.RegisterView(ctx, v.ID); err != nil || repo.videos[v.ID].ViewsCount != 1 {
		t.Errorf("просмотр не учтён: %v", err)
	}
	if err := svc.SaveProgress(ctx, v.ID, stranger, 999); err != nil || repo.history[stranger+"|"+v.ID] != 60 {
		t.Errorf("позиция должна ограничиваться длительностью: %v, %v", repo.history, err)
	}
	if err := svc.SaveProgress(ctx, v.ID, stranger, -1); !apperr.Is(err, apperr.KindInvalid) {
		t.Errorf("отрицательная позиция: %v", err)
	}
}
