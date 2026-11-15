package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"potok/media/internal/model"
	"potok/pkg/apperr"
)

type fakeRepo struct {
	assets map[string]model.Asset
	queue  []*model.Job
	state  map[string]string
	done   map[string][]string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{assets: map[string]model.Asset{}, state: map[string]string{}, done: map[string][]string{}}
}

func (f *fakeRepo) CreateAssetAndJob(_ context.Context, a model.Asset) (string, error) {
	f.assets[a.VideoID] = a
	j := &model.Job{ID: "job-" + a.VideoID, VideoID: a.VideoID, OriginalKey: a.OriginalKey}
	f.queue = append(f.queue, j)
	f.state[j.ID] = "queued"
	return j.ID, nil
}

func (f *fakeRepo) ClaimJob(context.Context, time.Duration) (*model.Job, error) {
	for _, j := range f.queue {
		if f.state[j.ID] == "queued" {
			f.state[j.ID] = "running"
			j.Attempts++
			cp := *j
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeRepo) CompleteJob(_ context.Context, id string, _ int, r []string) error {
	f.state[id], f.done[id] = "done", r
	return nil
}
func (f *fakeRepo) RetryJob(_ context.Context, id, _ string, _ time.Duration) error {
	f.state[id] = "queued"
	return nil
}
func (f *fakeRepo) ReleaseJob(_ context.Context, id string) error {
	f.state[id] = "queued"
	return nil
}
func (f *fakeRepo) FailJob(_ context.Context, id, _ string) error {
	f.state[id] = "failed"
	return nil
}
func (f *fakeRepo) DeleteAsset(_ context.Context, id string) error {
	delete(f.assets, id)
	return nil
}

type fakeStore struct {
	objects map[string][]byte
	putErr  error
}

func newFakeStore() *fakeStore { return &fakeStore{objects: map[string][]byte{}} }

func (s *fakeStore) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) (int64, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	s.objects[key] = b
	return int64(len(b)), nil
}
func (s *fakeStore) PutFile(_ context.Context, key, path, _ string) error {
	if s.putErr != nil {
		return s.putErr
	}
	b, err := os.ReadFile(path)
	s.objects[key] = b
	return err
}
func (s *fakeStore) GetFile(_ context.Context, key, path string) error {
	b, ok := s.objects[key]
	if !ok {
		return errors.New("нет объекта " + key)
	}
	return os.WriteFile(path, b, 0o644)
}

type readSeekNopCloser struct{ *bytes.Reader }

func (readSeekNopCloser) Close() error { return nil }

func (s *fakeStore) Open(_ context.Context, key string) (io.ReadSeekCloser, time.Time, error) {
	b, ok := s.objects[key]
	if !ok {
		return nil, time.Time{}, apperr.NotFound("файл не найден")
	}
	return readSeekNopCloser{bytes.NewReader(b)}, time.Time{}, nil
}
func (s *fakeStore) RemovePrefix(_ context.Context, prefix string) error {
	for k := range s.objects {
		if strings.HasPrefix(k, prefix) {
			delete(s.objects, k)
		}
	}
	return nil
}
func (s *fakeStore) keys() []string {
	var ks []string
	for k := range s.objects {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

type fakeCatalog struct {
	videos map[string]model.CatalogVideo
	durs   map[string]int
}

func (c *fakeCatalog) Video(_ context.Context, id string) (model.CatalogVideo, error) {
	if v, ok := c.videos[id]; ok {
		return v, nil
	}
	return model.CatalogVideo{}, apperr.NotFound("видео не найдено")
}
func (c *fakeCatalog) SetStatus(_ context.Context, id, status string, dur int) error {
	v := c.videos[id]
	v.Status = status
	c.videos[id] = v
	c.durs[id] = dur
	return nil
}

type fakeTranscoder struct {
	info     model.MediaInfo
	probeErr error
}

func (t *fakeTranscoder) Probe(context.Context, string) (model.MediaInfo, error) {
	return t.info, t.probeErr
}
func (t *fakeTranscoder) Transcode(_ context.Context, _, dir string, _ model.Rendition) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "index.m3u8"), []byte("#EXTM3U\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "seg_0000.ts"), []byte("ts"), 0o644)
}
func (t *fakeTranscoder) Thumbnail(_ context.Context, _, dst string, _ float64) error {
	return os.WriteFile(dst, []byte("jpg"), 0o644)
}

const (
	videoID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	ownerID = "11111111-1111-1111-1111-111111111111"
)

var mp4Head = append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0, 0, 0, 0, 'm', 'p', '4', '2', 'i', 's', 'o', 'm'}, make([]byte, 64)...)

type env struct {
	svc     *Service
	worker  *Worker
	repo    *fakeRepo
	store   *fakeStore
	catalog *fakeCatalog
	tc      *fakeTranscoder
}

func setup(t *testing.T) env {
	t.Helper()
	repo, store := newFakeRepo(), newFakeStore()
	catalog := &fakeCatalog{videos: map[string]model.CatalogVideo{
		videoID: {ID: videoID, OwnerID: ownerID, Status: "draft"},
	}, durs: map[string]int{}}
	tc := &fakeTranscoder{info: model.MediaInfo{Width: 1920, Height: 1080, DurationSec: 61.4}}
	worker := NewWorker(repo, store, catalog, tc)
	worker.TempDir = t.TempDir()
	return env{New(repo, store, catalog), worker, repo, store, catalog, tc}
}

func TestUploadChecks(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	body := func() io.Reader { return bytes.NewReader(mp4Head) }

	if _, err := e.svc.Upload(ctx, videoID, "22222222-2222-2222-2222-222222222222", "video/mp4", body()); !apperr.Is(err, apperr.KindForbidden) {
		t.Errorf("чужая загрузка: %v", err)
	}
	if _, err := e.svc.Upload(ctx, "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", ownerID, "video/mp4", body()); !apperr.Is(err, apperr.KindNotFound) {
		t.Errorf("несуществующее видео: %v", err)
	}
	if _, err := e.svc.Upload(ctx, videoID, ownerID, "text/plain", strings.NewReader("это не видео")); !apperr.Is(err, apperr.KindInvalid) {
		t.Errorf("не видеофайл: %v", err)
	}
	if len(e.store.objects) != 0 || len(e.repo.queue) != 0 {
		t.Fatalf("отклонённые загрузки оставили следы: %v", e.store.keys())
	}

	res, err := e.svc.Upload(ctx, videoID, ownerID, "", body())
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if res.SizeBytes != int64(len(mp4Head)) || e.catalog.videos[videoID].Status != "processing" || len(e.repo.queue) != 1 {
		t.Fatalf("после загрузки: %+v, статус %s", res, e.catalog.videos[videoID].Status)
	}
	if !bytes.Equal(e.store.objects[originalKey(videoID)], mp4Head) {
		t.Fatal("исходный файл сохранён с искажениями")
	}
	if _, err := e.svc.Upload(ctx, videoID, ownerID, "video/mp4", body()); !apperr.Is(err, apperr.KindConflict) {
		t.Errorf("повторная загрузка: %v", err)
	}
}

func TestWorkerPipeline(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Upload(ctx, videoID, ownerID, "video/mp4", bytes.NewReader(mp4Head)); err != nil {
		t.Fatal(err)
	}
	worked, err := e.worker.RunOnce(ctx)
	if !worked || err != nil {
		t.Fatalf("RunOnce: %v, %v", worked, err)
	}
	if st := e.repo.state["job-"+videoID]; st != "done" {
		t.Fatalf("статус задания %q", st)
	}
	if v := e.catalog.videos[videoID]; v.Status != "ready" || e.catalog.durs[videoID] != 61 {
		t.Fatalf("каталог: %+v, длительность %d", v, e.catalog.durs[videoID])
	}
	for _, f := range []string{"master.m3u8", "thumb.jpg", "360p/index.m3u8", "360p/seg_0000.ts", "720p/index.m3u8"} {
		if _, ok := e.store.objects[hlsPrefix(videoID)+f]; !ok {
			t.Errorf("в хранилище нет %s; есть: %v", f, e.store.keys())
		}
	}
	master := string(e.store.objects[hlsPrefix(videoID)+"master.m3u8"])
	if !strings.Contains(master, "RESOLUTION=640x360") || !strings.Contains(master, "RESOLUTION=1280x720") {
		t.Errorf("мастер-плейлист:\n%s", master)
	}

	f, err := e.svc.Open(ctx, videoID, "360p/seg_0000.ts")
	if err != nil || f.ContentType != "video/mp2t" || !f.Immutable {
		t.Fatalf("Open сегмента: %+v, %v", f, err)
	}
	for _, bad := range []string{"../../originals/" + videoID + "/source", "360p/../master.m3u8", "source", "a/b/c.ts", "none.ts"} {
		if _, err := e.svc.Open(ctx, videoID, bad); !apperr.Is(err, apperr.KindNotFound) {
			t.Errorf("Open(%q) должен вернуть 404: %v", bad, err)
		}
	}

	if worked, _ := e.worker.RunOnce(ctx); worked {
		t.Error("очередь должна быть пуста")
	}
	if err := e.svc.Delete(ctx, videoID); err != nil || len(e.store.objects) != 0 || len(e.repo.assets) != 0 {
		t.Errorf("Delete: %v, осталось %v", err, e.store.keys())
	}
}

func TestWorkerFailures(t *testing.T) {
	t.Run("битый файл проваливается без повторов", func(t *testing.T) {
		e := setup(t)
		ctx := context.Background()
		_, _ = e.svc.Upload(ctx, videoID, ownerID, "video/mp4", bytes.NewReader(mp4Head))
		e.tc.probeErr = errors.New("invalid data")
		if _, err := e.worker.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		if e.repo.state["job-"+videoID] != "failed" || e.catalog.videos[videoID].Status != "failed" {
			t.Fatalf("задание %s, видео %s", e.repo.state["job-"+videoID], e.catalog.videos[videoID].Status)
		}
	})

	t.Run("временная ошибка повторяется до MaxAttempts", func(t *testing.T) {
		e := setup(t)
		ctx := context.Background()
		_, _ = e.svc.Upload(ctx, videoID, ownerID, "video/mp4", bytes.NewReader(mp4Head))
		e.store.putErr = errors.New("хранилище недоступно")
		for attempt := 1; attempt <= e.worker.MaxAttempts; attempt++ {
			if _, err := e.worker.RunOnce(ctx); err != nil {
				t.Fatal(err)
			}
			want := "queued"
			if attempt == e.worker.MaxAttempts {
				want = "failed"
			}
			if got := e.repo.state["job-"+videoID]; got != want {
				t.Fatalf("попытка %d: статус %q, ожидался %q", attempt, got, want)
			}
		}
		if e.catalog.videos[videoID].Status != "failed" {
			t.Errorf("видео должно стать failed: %s", e.catalog.videos[videoID].Status)
		}
	})

	t.Run("после сбоя разрешена повторная загрузка", func(t *testing.T) {
		e := setup(t)
		ctx := context.Background()
		_, _ = e.svc.Upload(ctx, videoID, ownerID, "video/mp4", bytes.NewReader(mp4Head))
		e.tc.probeErr = errors.New("invalid data")
		_, _ = e.worker.RunOnce(ctx)
		if _, err := e.svc.Upload(ctx, videoID, ownerID, "video/mp4", bytes.NewReader(mp4Head)); err != nil {
			t.Fatalf("повторная загрузка после сбоя: %v", err)
		}
	})
}

func TestSelectRenditions(t *testing.T) {
	cases := map[int][]string{240: {"360p"}, 480: {"360p"}, 720: {"360p", "720p"}, 2160: {"360p", "720p"}}
	for h, want := range cases {
		var got []string
		for _, r := range selectRenditions(h) {
			got = append(got, r.Name)
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("высота %d: %v, ожидалось %v", h, got, want)
		}
	}
	if w := scaledWidth(model.MediaInfo{Width: 1920, Height: 1080}, 360); w != 640 {
		t.Errorf("scaledWidth = %d", w)
	}
	if w := scaledWidth(model.MediaInfo{Width: 853, Height: 480}, 360); w%2 != 0 {
		t.Errorf("ширина должна быть чётной: %d", w)
	}
}
