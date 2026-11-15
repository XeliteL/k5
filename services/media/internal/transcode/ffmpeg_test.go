package transcode

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"potok/media/internal/model"
)

func TestFFmpegPipeline(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg не установлен")
	}
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mp4")
	gen := exec.Command("ffmpeg", "-nostdin", "-y", "-f", "lavfi", "-i", "testsrc=duration=6:size=640x480:rate=25",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=6", "-c:v", "libx264", "-preset", "ultrafast",
		"-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", src)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("генерация тестового видео: %v\n%s", err, out)
	}

	f := NewFFmpeg()
	f.Preset = "ultrafast"

	info, err := f.Probe(ctx, src)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if info.Width != 640 || info.Height != 480 || info.DurationSec < 5 || info.DurationSec > 7 {
		t.Fatalf("неожиданные характеристики: %+v", info)
	}

	out := filepath.Join(dir, "360p")
	if err := f.Transcode(ctx, src, out, model.Ladder[0]); err != nil {
		t.Fatalf("Transcode: %v", err)
	}
	playlist, err := os.ReadFile(filepath.Join(out, "index.m3u8"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(playlist), "#EXT-X-ENDLIST") || !strings.Contains(string(playlist), "seg_0000.ts") {
		t.Fatalf("некорректный плейлист:\n%s", playlist)
	}
	segs, _ := filepath.Glob(filepath.Join(out, "seg_*.ts"))
	if len(segs) < 2 {
		t.Fatalf("ожидалось минимум 2 сегмента, получено %d", len(segs))
	}

	thumb := filepath.Join(dir, "thumb.jpg")
	if err := f.Thumbnail(ctx, src, thumb, 1); err != nil {
		t.Fatalf("Thumbnail: %v", err)
	}
	if st, err := os.Stat(thumb); err != nil || st.Size() == 0 {
		t.Fatalf("обложка не создана: %v", err)
	}

	if _, err := f.Probe(ctx, filepath.Join(dir, "missing.mp4")); err == nil {
		t.Fatal("Probe несуществующего файла должен вернуть ошибку")
	}
}
