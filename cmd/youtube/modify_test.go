package youtube_test

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"
	"time"

	ytcmd "github.com/bizshuk/vdl/cmd/youtube"
	ytsvc "github.com/bizshuk/vdl/svc/youtube"
)

func TestModifyCmdFlags(t *testing.T) {
	expected := []string{
		"title", "description", "description-file", "tags",
		"category", "language", "audio-language", "privacy", "publish-at",
		"made-for-kids", "synthetic-media", "embeddable", "public-stats",
		"license", "thumbnail",
		"client-secret", "token-file", "auth-only", "dry-run",
	}
	for _, name := range expected {
		fl := ytcmd.ModifyCmd.Flags().Lookup(name)
		if fl == nil {
			t.Errorf("ModifyCmd missing flag %q", name)
			continue
		}
		if fl.Usage == "" {
			t.Errorf("ModifyCmd flag %q has empty usage description", name)
		}
	}
	if ytcmd.ModifyCmd.Long == "" {
		t.Error("ModifyCmd.Long should not be empty")
	}
	if ytcmd.ModifyCmd.Example == "" {
		t.Error("ModifyCmd.Example should not be empty")
	}
}

func TestModifyCmdDryRunExecution(t *testing.T) {
	origModifier := ytcmd.DefaultModifier
	origOpts := ytcmd.ModifyOpts
	defer func() {
		ytcmd.DefaultModifier = origModifier
		ytcmd.ModifyOpts = origOpts
		ytcmd.ModifyCmd.SetOut(nil)
		ytcmd.ModifyCmd.SetErr(nil)
	}()

	ytcmd.DefaultModifier = &ytsvc.Modifier{
		Now: func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) },
	}
	ytcmd.ModifyOpts = ytsvc.ModifyOptions{}

	if err := ytcmd.ModifyCmd.Flags().Parse([]string{
		"--title", "CLI Modified Title",
		"--privacy", "unlisted",
		"--embeddable=false",
		"--dry-run",
	}); err != nil {
		t.Fatalf("Parse flags failed: %v", err)
	}

	var stdout, stderr bytes.Buffer
	ytcmd.ModifyCmd.SetOut(&stdout)
	ytcmd.ModifyCmd.SetErr(&stderr)

	if err := ytcmd.ModifyCmd.RunE(ytcmd.ModifyCmd, []string{"https://youtu.be/vid999"}); err != nil {
		t.Fatalf("ModifyCmd.RunE failed: %v", err)
	}

	var preview ytsvc.ModifyDryRunPreview
	if err := json.Unmarshal(stdout.Bytes(), &preview); err != nil {
		t.Fatalf("decode dry-run JSON: %v", err)
	}
	if preview.VideoID != "vid999" {
		t.Errorf("VideoID = %q, want vid999", preview.VideoID)
	}
	if preview.Video.Snippet == nil || preview.Video.Snippet.Title != "CLI Modified Title" {
		t.Errorf("unexpected snippet: %+v", preview.Video.Snippet)
	}
	if preview.Video.Status == nil || preview.Video.Status.PrivacyStatus != "unlisted" || preview.Video.Status.Embeddable {
		t.Errorf("unexpected status: %+v", preview.Video.Status)
	}
}

func TestModifyCmdAuthOnlySkipsVideoArg(t *testing.T) {
	origModifier := ytcmd.DefaultModifier
	origOpts := ytcmd.ModifyOpts
	defer func() {
		ytcmd.DefaultModifier = origModifier
		ytcmd.ModifyOpts = origOpts
		ytcmd.ModifyCmd.SetOut(nil)
		ytcmd.ModifyCmd.SetErr(nil)
	}()

	ytcmd.DefaultModifier = &ytsvc.Modifier{Now: time.Now}
	ytcmd.ModifyOpts = ytsvc.ModifyOptions{
		AuthOnly:         true,
		ClientSecretPath: filepath.Join(t.TempDir(), "missing_secret.json"),
	}

	ytcmd.ModifyCmd.SetOut(io.Discard)
	ytcmd.ModifyCmd.SetErr(io.Discard)

	if err := ytcmd.ModifyCmd.RunE(ytcmd.ModifyCmd, nil); err == nil {
		t.Fatal("expected AuthOnly with missing secret to attempt Authenticate and return error")
	}
}
