package youtube_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bizshuk/vdl/cmd"
	ytcmd "github.com/bizshuk/vdl/cmd/youtube"
	ytsvc "github.com/bizshuk/vdl/svc/youtube"
)

func TestYoutubeCmdHasUploadAndDownload(t *testing.T) {
	found := make(map[string]bool)
	for _, c := range cmd.YoutubeCmd.Commands() {
		found[c.Name()] = true
	}
	for _, want := range []string{"download", "modify", "upload"} {
		if !found[want] {
			t.Errorf("YoutubeCmd missing subcommand %q", want)
		}
	}
}

func TestUploadCmdFlags(t *testing.T) {
	expected := []string{
		"short", "title", "description", "description-file", "tags",
		"category", "language", "audio-language", "privacy", "publish-at",
		"made-for-kids", "synthetic-media", "embeddable", "public-stats",
		"license", "notify-subscribers", "thumbnail",
		"client-secret", "token-file", "auth-only", "dry-run",
	}
	for _, name := range expected {
		fl := ytcmd.UploadCmd.Flags().Lookup(name)
		if fl == nil {
			t.Errorf("UploadCmd missing flag %q", name)
			continue
		}
		if fl.Usage == "" {
			t.Errorf("UploadCmd flag %q has empty usage description", name)
		}
	}
	if ytcmd.UploadCmd.Long == "" {
		t.Error("UploadCmd.Long should not be empty")
	}
	if ytcmd.UploadCmd.Example == "" {
		t.Error("UploadCmd.Example should not be empty")
	}
}

func TestUploadCmdDryRunExecution(t *testing.T) {
	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "reel.mp4")
	if err := os.WriteFile(videoPath, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}

	origUploader := ytcmd.DefaultUploader
	origOpts := ytcmd.UploadOpts
	defer func() {
		ytcmd.DefaultUploader = origUploader
		ytcmd.UploadOpts = origOpts
		ytcmd.UploadCmd.SetOut(nil)
		ytcmd.UploadCmd.SetErr(nil)
	}()

	ytcmd.DefaultUploader = &ytsvc.Uploader{
		Now: func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) },
		Probe: func(ctx context.Context, path string) (ytsvc.VideoInfo, error) {
			return ytsvc.VideoInfo{Width: 1080, Height: 1920, Duration: 45}, nil
		},
	}
	ytcmd.UploadOpts = ytsvc.UploadOptions{
		Short:             true,
		Title:             "CLI Test Short",
		Privacy:           "private",
		PublishAt:         "2026-12-15T09:00:00Z",
		Embeddable:        true,
		PublicStats:       true,
		NotifySubscribers: true,
		DryRun:            true,
	}

	var stdout, stderr bytes.Buffer
	ytcmd.UploadCmd.SetOut(&stdout)
	ytcmd.UploadCmd.SetErr(&stderr)

	if err := ytcmd.UploadCmd.RunE(ytcmd.UploadCmd, []string{videoPath}); err != nil {
		t.Fatalf("UploadCmd.RunE failed: %v", err)
	}

	var preview ytsvc.DryRunPreview
	if err := json.Unmarshal(stdout.Bytes(), &preview); err != nil {
		t.Fatalf("decode dry-run JSON: %v", err)
	}
	if !preview.Short || preview.Video.Snippet.Title != "CLI Test Short" {
		t.Errorf("unexpected preview: %+v", preview)
	}
}

func TestUploadCmdAuthOnlySkipsFileArg(t *testing.T) {
	origUploader := ytcmd.DefaultUploader
	origOpts := ytcmd.UploadOpts
	defer func() {
		ytcmd.DefaultUploader = origUploader
		ytcmd.UploadOpts = origOpts
		ytcmd.UploadCmd.SetOut(nil)
		ytcmd.UploadCmd.SetErr(nil)
	}()

	var called bool
	ytcmd.DefaultUploader = &ytsvc.Uploader{
		Now: time.Now,
	}
	// AuthOnly calls Authenticate directly on filesystem unless intercepted via missing secret;
	// verify AuthOnly path attempts auth rather than returning help.
	ytcmd.UploadOpts = ytsvc.UploadOptions{
		AuthOnly:         true,
		ClientSecretPath: filepath.Join(t.TempDir(), "missing_secret.json"),
	}

	ytcmd.UploadCmd.SetOut(io.Discard)
	ytcmd.UploadCmd.SetErr(io.Discard)

	err := ytcmd.UploadCmd.RunE(ytcmd.UploadCmd, nil)
	called = err != nil
	if !called {
		t.Fatal("expected AuthOnly with missing secret to attempt Authenticate and return error")
	}
}
