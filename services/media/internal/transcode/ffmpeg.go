package transcode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"potok/media/internal/model"
)

type FFmpeg struct {
	Bin      string
	ProbeBin string
	Preset   string
}

func NewFFmpeg() *FFmpeg { return &FFmpeg{Bin: "ffmpeg", ProbeBin: "ffprobe", Preset: "veryfast"} }

func run(ctx context.Context, bin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 600 {
			msg = msg[len(msg)-600:]
		}
		return nil, fmt.Errorf("%s: %w: %s", filepath.Base(bin), err, msg)
	}
	return stdout.Bytes(), nil
}

func (f *FFmpeg) Probe(ctx context.Context, path string) (model.MediaInfo, error) {
	out, err := run(ctx, f.ProbeBin, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height:format=duration", "-of", "json", path)
	if err != nil {
		return model.MediaInfo{}, err
	}
	var doc struct {
		Streams []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return model.MediaInfo{}, fmt.Errorf("ffprobe: разбор вывода: %w", err)
	}
	if len(doc.Streams) == 0 || doc.Streams[0].Width == 0 || doc.Streams[0].Height == 0 {
		return model.MediaInfo{}, fmt.Errorf("ffprobe: в файле нет видеодорожки")
	}
	dur, _ := strconv.ParseFloat(doc.Format.Duration, 64)
	return model.MediaInfo{Width: doc.Streams[0].Width, Height: doc.Streams[0].Height, DurationSec: dur}, nil
}

func (f *FFmpeg) Transcode(ctx context.Context, src, dir string, r model.Rendition) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	_, err := run(ctx, f.Bin, "-nostdin", "-y", "-i", src,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", fmt.Sprintf("scale=-2:%d", r.Height),
		"-c:v", "libx264", "-preset", f.Preset, "-profile:v", "main", "-pix_fmt", "yuv420p",
		"-b:v", fmt.Sprintf("%dk", r.VideoBitrate),
		"-maxrate", fmt.Sprintf("%dk", r.VideoBitrate*107/100),
		"-bufsize", fmt.Sprintf("%dk", r.VideoBitrate*3/2),
		"-force_key_frames", "expr:gte(t,n_forced*4)", "-sc_threshold", "0",
		"-c:a", "aac", "-b:a", fmt.Sprintf("%dk", r.AudioBitrate), "-ac", "2",
		"-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod",
		"-hls_segment_filename", filepath.Join(dir, "seg_%04d.ts"),
		filepath.Join(dir, "index.m3u8"))
	return err
}

func (f *FFmpeg) Thumbnail(ctx context.Context, src, dst string, atSec float64) error {
	_, err := run(ctx, f.Bin, "-nostdin", "-y", "-ss", strconv.FormatFloat(atSec, 'f', 2, 64), "-i", src,
		"-frames:v", "1", "-vf", "scale=-2:360", "-q:v", "4", dst)
	return err
}
