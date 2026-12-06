package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/api/option"
	ytapi "google.golang.org/api/youtube/v3"
)

func TestParseFFprobeVideoAndShortsCheck(t *testing.T) {
	t.Run("vertical stream", func(t *testing.T) {
		raw := `{"format":{"duration":"42.5"},"streams":[{"codec_type":"video","width":1080,"height":1920}]}`
		info, err := parseFFprobeVideo([]byte(raw))
		if err != nil {
			t.Fatalf("parseFFprobeVideo: %v", err)
		}
		if info.Width != 1080 || info.Height != 1920 || info.Duration != 42.5 {
			t.Fatalf("unexpected info: %+v", info)
		}
		if err := info.IsShortCompatible(); err != nil {
			t.Fatalf("expected Short compatible, got: %v", err)
		}
	})

	t.Run("rotated phone stream swaps dimensions", func(t *testing.T) {
		raw := `{"format":{"duration":"15.0"},"streams":[{"codec_type":"video","width":1920,"height":1080,"tags":{"rotate":"90"}}]}`
		info, err := parseFFprobeVideo([]byte(raw))
		if err != nil {
			t.Fatalf("parseFFprobeVideo: %v", err)
		}
		if info.Width != 1080 || info.Height != 1920 {
			t.Fatalf("expected swapped 1080x1920, got %dx%d", info.Width, info.Height)
		}
		if err := info.IsShortCompatible(); err != nil {
			t.Fatalf("expected rotated video Short compatible, got: %v", err)
		}
	})

	t.Run("landscape fails Short check", func(t *testing.T) {
		info := VideoInfo{Width: 1920, Height: 1080, Duration: 30}
		if err := info.IsShortCompatible(); err == nil {
			t.Fatal("expected landscape video to fail IsShortCompatible")
		}
	})

	t.Run("over 180s fails Short check", func(t *testing.T) {
		info := VideoInfo{Width: 1080, Height: 1920, Duration: 181}
		if err := info.IsShortCompatible(); err == nil {
			t.Fatal("expected >180s video to fail IsShortCompatible")
		}
	})
}

func TestBuildVideo(t *testing.T) {
	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "daily_clip.mp4")
	if err := os.WriteFile(videoPath, []byte("mp4bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	thumbPath := filepath.Join(tmp, "cover.png")
	if err := os.WriteFile(thumbPath, []byte("pngbytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	descPath := filepath.Join(tmp, "desc.txt")
	if err := os.WriteFile(descPath, []byte("Line 1\nLine 2"), 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	t.Run("defaults and short hashtag", func(t *testing.T) {
		v, err := BuildVideo(UploadOptions{
			FilePath:    videoPath,
			Short:       true,
			Tags:        []string{"go, cli", "youtube"},
			Embeddable:  true,
			PublicStats: true,
		}, now)
		if err != nil {
			t.Fatalf("BuildVideo: %v", err)
		}
		if v.Snippet.Title != "daily_clip" {
			t.Errorf("Title = %q, want daily_clip", v.Snippet.Title)
		}
		if v.Snippet.Description != "#Shorts" {
			t.Errorf("Description = %q, want #Shorts", v.Snippet.Description)
		}
		if v.Snippet.CategoryId != "22" {
			t.Errorf("CategoryId = %q, want 22", v.Snippet.CategoryId)
		}
		if len(v.Snippet.Tags) != 3 || v.Snippet.Tags[0] != "go" || v.Snippet.Tags[1] != "cli" {
			t.Errorf("unexpected Tags: %v", v.Snippet.Tags)
		}
		if v.Status.PrivacyStatus != "private" {
			t.Errorf("PrivacyStatus = %q, want private", v.Status.PrivacyStatus)
		}
	})

	t.Run("schedule and metadata options", func(t *testing.T) {
		v, err := BuildVideo(UploadOptions{
			FilePath:        videoPath,
			Title:           "Launch Video",
			DescriptionFile: descPath,
			CategoryID:      "28",
			Language:        "zh-TW",
			AudioLanguage:   "zh-TW",
			Privacy:         "private",
			PublishAt:       "2026-12-20T10:00:00Z",
			MadeForKids:     false,
			SyntheticMedia:  true,
			Embeddable:      false,
			PublicStats:     false,
			License:         "creativeCommon",
			ThumbnailPath:   thumbPath,
		}, now)
		if err != nil {
			t.Fatalf("BuildVideo: %v", err)
		}
		if v.Snippet.Description != "Line 1\nLine 2" {
			t.Errorf("Description = %q", v.Snippet.Description)
		}
		if v.Status.PublishAt != "2026-12-20T10:00:00Z" {
			t.Errorf("PublishAt = %q", v.Status.PublishAt)
		}
		if !v.Status.ContainsSyntheticMedia || v.Status.SelfDeclaredMadeForKids {
			t.Errorf("unexpected status booleans: %+v", v.Status)
		}
		raw, err := v.Status.MarshalJSON()
		if err != nil {
			t.Fatalf("MarshalJSON: %v", err)
		}
		if !strings.Contains(string(raw), `"selfDeclaredMadeForKids":false`) {
			t.Errorf("ForceSendFields missing selfDeclaredMadeForKids: %s", raw)
		}
		if !strings.Contains(string(raw), `"embeddable":false`) {
			t.Errorf("ForceSendFields missing embeddable: %s", raw)
		}
	})

	t.Run("publish-at rejects non-private", func(t *testing.T) {
		_, err := BuildVideo(UploadOptions{
			FilePath:  videoPath,
			Privacy:   "public",
			PublishAt: "2026-12-20T10:00:00Z",
		}, now)
		if err == nil || !strings.Contains(err.Error(), "requires --privacy private") {
			t.Fatalf("expected privacy error, got: %v", err)
		}
	})

	t.Run("publish-at rejects past time", func(t *testing.T) {
		_, err := BuildVideo(UploadOptions{
			FilePath:  videoPath,
			Privacy:   "private",
			PublishAt: "2026-12-01T10:00:00Z",
		}, now)
		if err == nil || !strings.Contains(err.Error(), "in the future") {
			t.Fatalf("expected future time error, got: %v", err)
		}
	})
}

func TestUploaderUploadAndDryRun(t *testing.T) {
	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "sample.mp4")
	if err := os.WriteFile(videoPath, []byte("fake-mp4-stream"), 0o644); err != nil {
		t.Fatal(err)
	}
	thumbPath := filepath.Join(tmp, "thumb.jpg")
	if err := os.WriteFile(thumbPath, []byte("fake-jpg"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("dry-run validates and prints JSON", func(t *testing.T) {
		uploader := &Uploader{
			Now: func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) },
			Probe: func(ctx context.Context, path string) (VideoInfo, error) {
				return VideoInfo{Width: 1080, Height: 1920, Duration: 25}, nil
			},
		}
		var stdout, stderr bytes.Buffer
		res, err := uploader.Upload(context.Background(), UploadOptions{
			FilePath:          videoPath,
			Short:             true,
			Title:             "Preview Short",
			Privacy:           "private",
			PublishAt:         "2026-12-10T12:00:00Z",
			NotifySubscribers: true,
			Embeddable:        true,
			PublicStats:       true,
			DryRun:            true,
		}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("Upload dry-run failed: %v", err)
		}
		if !res.DryRun {
			t.Fatal("expected DryRun=true")
		}
		var preview DryRunPreview
		if err := json.Unmarshal(stdout.Bytes(), &preview); err != nil {
			t.Fatalf("unmarshal dry-run output: %v", err)
		}
		if !preview.Short || preview.Video.Snippet.Title != "Preview Short" {
			t.Errorf("unexpected preview: %+v", preview)
		}
	})

	t.Run("short rejects landscape before API call", func(t *testing.T) {
		calledAPI := false
		uploader := &Uploader{
			Now: time.Now,
			Probe: func(ctx context.Context, path string) (VideoInfo, error) {
				return VideoInfo{Width: 1920, Height: 1080, Duration: 20}, nil
			},
			NewService: func(ctx context.Context, opts UploadOptions, stderr io.Writer) (*ytapi.Service, error) {
				calledAPI = true
				return nil, nil
			},
		}
		var stdout, stderr bytes.Buffer
		_, err := uploader.Upload(context.Background(), UploadOptions{
			FilePath: videoPath,
			Short:    true,
			DryRun:   true,
		}, &stdout, &stderr)
		if err == nil {
			t.Fatal("expected landscape error")
		}
		if calledAPI {
			t.Fatal("API should not be called when Short check fails")
		}
	})

	t.Run("uploads video and thumbnail via YouTube API", func(t *testing.T) {
		var sawInsert, sawThumb bool
		var gotNotify string

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.Contains(r.URL.Path, "/videos"):
				sawInsert = true
				gotNotify = r.URL.Query().Get("notifySubscribers")
				_, _ = io.Copy(io.Discard, r.Body)
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "vid123"})
			case strings.Contains(r.URL.Path, "/thumbnails/set"):
				sawThumb = true
				_, _ = io.Copy(io.Discard, r.Body)
				_ = json.NewEncoder(w).Encode(map[string]any{"kind": "youtube#thumbnailSetResponse"})
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		uploader := &Uploader{
			Now: func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) },
			Probe: func(ctx context.Context, path string) (VideoInfo, error) {
				return VideoInfo{Width: 1080, Height: 1920, Duration: 30}, nil
			},
			NewService: func(ctx context.Context, opts UploadOptions, stderr io.Writer) (*ytapi.Service, error) {
				return ytapi.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			},
		}

		var stdout, stderr bytes.Buffer
		res, err := uploader.Upload(context.Background(), UploadOptions{
			FilePath:          videoPath,
			Short:             true,
			Title:             "My Short",
			Privacy:           "private",
			NotifySubscribers: false,
			Embeddable:        true,
			PublicStats:       true,
			ThumbnailPath:     thumbPath,
		}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("Upload failed: %v", err)
		}
		if !sawInsert || !sawThumb {
			t.Fatalf("sawInsert=%v sawThumb=%v", sawInsert, sawThumb)
		}
		if gotNotify != "false" {
			t.Errorf("notifySubscribers query = %q, want false", gotNotify)
		}
		if res.VideoID != "vid123" || res.URL != "https://youtube.com/shorts/vid123" {
			t.Errorf("unexpected result: %+v", res)
		}
		if strings.TrimSpace(stdout.String()) != "https://youtube.com/shorts/vid123" {
			t.Errorf("stdout = %q", stdout.String())
		}
	})
}
