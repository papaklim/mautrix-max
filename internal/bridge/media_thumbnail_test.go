package bridge

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExtractVideoThumbnail(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires ffmpeg")
	}
	videoPath := filepath.Join(t.TempDir(), "sample.mp4")
	out, err := exec.Command(
		"ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "color=c=blue:s=320x240:d=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		videoPath,
	).CombinedOutput()
	if err != nil {
		t.Fatalf("failed to generate test video: %v (%s)", err, out)
	}
	videoBytes, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatal(err)
	}

	thumb, err := extractVideoThumbnail(t.Context(), videoBytes)
	if err != nil {
		t.Fatalf("extractVideoThumbnail failed: %v", err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(thumb))
	if err != nil || format != "jpeg" || cfg.Width != 320 || cfg.Height != 240 {
		t.Fatalf("unexpected thumbnail: format=%q size=%dx%d err=%v", format, cfg.Width, cfg.Height, err)
	}
}
