package media

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"wisp/daemon/internal/api"
)

func TestPrepareMP4(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s unavailable: %v", tool, err)
		}
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "recording.mp4")
	// The default muxing layout writes the MP4 metadata at the end.
	if out, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi",
		"-i", "color=c=blue:s=160x90:r=10:d=1.2", "-c:v", "libx264", "-threads", "1", path).CombinedOutput(); err != nil {
		t.Fatalf("make fixture: %v: %s", err, out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cache := newCache(t, "", Config{})
	om, err := cache.Prepare(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if om.Type != api.MsgVideo || om.Mime != "video/mp4" || om.Width != 160 || om.Height != 90 ||
		om.Duration != 2 || !bytes.Equal(om.Data, data) {
		t.Fatalf("prepared video: %s, duration %d", summary(om), om.Duration)
	}
	if w, h := jpegSize(t, om.Thumb); w != 72 || h != 41 {
		t.Fatalf("video thumbnail: %dx%d", w, h)
	}

	// Before video sending was supported, these bytes were cached as a
	// document with no embedded thumbnail.
	ref := &api.MediaRef{Chat: "c", ID: "legacy", Type: api.MsgDocument, Mime: "video/mp4", FileName: "recording.mp4"}
	if _, err := cache.Put(ctx, ref, data); err != nil {
		t.Fatal(err)
	}
	thumb, err := cache.Thumb(ctx, ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := fileJPEGSize(t, thumb); w != 100 || h != 56 {
		t.Fatalf("cached clip thumbnail: %dx%d", w, h)
	}

	if err := os.WriteFile(path, []byte("not a clip"), 0o600); err != nil {
		t.Fatal(err)
	}
	om, err = cache.Prepare(ctx, path)
	if err != nil || om.Type != api.MsgDocument {
		t.Fatalf("invalid MP4: %+v, %v", om, err)
	}
}

func TestToolPathOutsidePATH(t *testing.T) {
	dir := t.TempDir()
	tool := filepath.Join(dir, "wisp-test-tool")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/nonexistent")
	old := toolDirs
	toolDirs = func() []string { return []string{dir} }
	t.Cleanup(func() { toolDirs = old })
	if got := toolPath("wisp-test-tool"); got != tool {
		t.Fatalf("toolPath = %q, want %q", got, tool)
	}
	if got := toolPath("wisp-missing-tool"); got != "wisp-missing-tool" {
		t.Fatalf("missing tool = %q", got)
	}
}

func TestPrepareMP4OutsidePATH(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skipf("ffmpeg unavailable: %v", err)
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skipf("ffprobe unavailable: %v", err)
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-f", "lavfi",
		"-i", "color=c=red:s=160x90:r=10:d=1", "-c:v", "libx264", "-threads", "1", path).CombinedOutput(); err != nil {
		t.Fatalf("make fixture: %v: %s", err, out)
	}
	dir := filepath.Dir(ffmpeg)
	t.Setenv("PATH", "/usr/bin:/bin")
	old := toolDirs
	toolDirs = func() []string { return []string{dir} }
	t.Cleanup(func() { toolDirs = old })
	om, err := newCache(t, "", Config{}).Prepare(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if om.Type != api.MsgVideo || om.Width != 160 || om.Height != 90 || len(om.Thumb) == 0 {
		t.Fatalf("prepared outside PATH: %s", summary(om))
	}
}

func TestPrepareMP4MissingTMPDIR(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s unavailable: %v", tool, err)
		}
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi",
		"-i", "color=c=green:s=160x90:r=10:d=1", "-c:v", "libx264", "-threads", "1", path).CombinedOutput(); err != nil {
		t.Fatalf("make fixture: %v: %s", err, out)
	}
	cache := newCache(t, "", Config{})
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing", "tmp"))
	om, err := cache.Prepare(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if om.Type != api.MsgVideo || om.Width != 160 || om.Height != 90 {
		t.Fatalf("prepared with missing TMPDIR: %s", summary(om))
	}
}
