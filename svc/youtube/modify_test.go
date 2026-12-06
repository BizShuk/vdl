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

func TestParseVideoID(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "bare id", input: "dQw4w9WgXcQ", want: "dQw4w9WgXcQ"},
		{name: "youtu.be", input: "https://youtu.be/dQw4w9WgXcQ?t=10", want: "dQw4w9WgXcQ"},
		{name: "watch url", input: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PL1", want: "dQw4w9WgXcQ"},
		{name: "shorts url", input: "https://youtube.com/shorts/abc123XYZ", want: "abc123XYZ"},
		{name: "embed url", input: "https://www.youtube.com/embed/abc123XYZ", want: "abc123XYZ"},
		{name: "live url", input: "https://www.youtube.com/live/abc123XYZ", want: "abc123XYZ"},
		{name: "schemeless watch url", input: "youtube.com/watch?v=abc123XYZ", want: "abc123XYZ"},
		{name: "empty", input: "   ", wantErr: true},
		{name: "other host", input: "https://vimeo.com/12345", wantErr: true},
		{name: "missing v param", input: "https://www.youtube.com/watch", wantErr: true},
		{name: "spaces in id", input: "bad id", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseVideoID(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseVideoID(%q): %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("ParseVideoID(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestModifierModify(t *testing.T) {
	tmp := t.TempDir()
	thumbPath := filepath.Join(tmp, "cover.png")
	if err := os.WriteFile(thumbPath, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	descPath := filepath.Join(tmp, "desc.txt")
	if err := os.WriteFile(descPath, []byte("Updated file description"), 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	t.Run("rejects when no modifications specified", func(t *testing.T) {
		mod := &Modifier{Now: func() time.Time { return now }}
		var stdout, stderr bytes.Buffer
		_, err := mod.Modify(context.Background(), ModifyOptions{
			VideoID: "vid123",
		}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "no metadata fields") {
			t.Fatalf("expected no-fields error, got: %v", err)
		}
	})

	t.Run("dry-run prints patch preview without calling service", func(t *testing.T) {
		calledAPI := false
		title := "New Title"
		privacy := "unlisted"
		embed := false
		mod := &Modifier{
			Now: func() time.Time { return now },
			NewService: func(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error) {
				calledAPI = true
				return nil, nil
			},
		}

		var stdout, stderr bytes.Buffer
		res, err := mod.Modify(context.Background(), ModifyOptions{
			VideoID:         "https://youtu.be/vid123",
			Title:           &title,
			DescriptionFile: descPath,
			Privacy:         &privacy,
			Embeddable:      &embed,
			ThumbnailPath:   thumbPath,
			DryRun:          true,
		}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("dry-run failed: %v", err)
		}
		if calledAPI {
			t.Fatal("NewService must not be called in dry-run mode")
		}
		if !res.DryRun || res.VideoID != "vid123" {
			t.Fatalf("unexpected result: %+v", res)
		}

		var preview ModifyDryRunPreview
		if err := json.Unmarshal(stdout.Bytes(), &preview); err != nil {
			t.Fatalf("unmarshal dry-run preview: %v", err)
		}
		if preview.VideoID != "vid123" || len(preview.Parts) != 2 {
			t.Fatalf("unexpected preview metadata: %+v", preview)
		}
		if preview.Video.Snippet.Title != "New Title" || preview.Video.Snippet.Description != "Updated file description" {
			t.Errorf("unexpected preview snippet: %+v", preview.Video.Snippet)
		}
		if preview.Video.Status.PrivacyStatus != "unlisted" || preview.Video.Status.Embeddable {
			t.Errorf("unexpected preview status: %+v", preview.Video.Status)
		}
	})

	t.Run("partial snippet update preserves existing fields", func(t *testing.T) {
		var listParts, updateParts string
		var updatedBody map[string]any

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/videos"):
				listParts = r.URL.Query().Get("part")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"items": []map[string]any{
						{
							"id": "vid123",
							"snippet": map[string]any{
								"title":                "Old Title",
								"description":          "Keep me",
								"tags":                 []string{"existing", "tag"},
								"categoryId":           "28",
								"defaultLanguage":      "en",
								"defaultAudioLanguage": "zh-TW",
							},
						},
					},
				})
			case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/videos"):
				updateParts = r.URL.Query().Get("part")
				_ = json.NewDecoder(r.Body).Decode(&updatedBody)
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "vid123"})
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		mod := &Modifier{
			Now: func() time.Time { return now },
			NewService: func(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error) {
				return ytapi.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			},
		}

		newTitle := "Refined Title"
		var stdout, stderr bytes.Buffer
		res, err := mod.Modify(context.Background(), ModifyOptions{
			VideoID: "https://youtube.com/shorts/vid123",
			Title:   &newTitle,
		}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("Modify failed: %v", err)
		}
		if listParts != "snippet" || updateParts != "snippet" {
			t.Fatalf("parts mismatch: list=%q update=%q", listParts, updateParts)
		}
		sn, _ := updatedBody["snippet"].(map[string]any)
		if sn["title"] != "Refined Title" {
			t.Errorf("title = %v, want Refined Title", sn["title"])
		}
		if sn["description"] != "Keep me" || sn["categoryId"] != "28" || sn["defaultLanguage"] != "en" {
			t.Errorf("existing snippet fields not preserved: %+v", sn)
		}
		if res.URL != "https://youtu.be/vid123" || strings.TrimSpace(stdout.String()) != "https://youtu.be/vid123" {
			t.Errorf("unexpected output URL: res=%+v stdout=%q", res, stdout.String())
		}
	})

	t.Run("clearing description and tags sends explicit empty fields", func(t *testing.T) {
		var rawUpdate []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.Method {
			case http.MethodGet:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"items": []map[string]any{
						{
							"id": "vid123",
							"snippet": map[string]any{
								"title":       "Existing",
								"description": "Old desc",
								"tags":        []string{"a", "b"},
								"categoryId":  "22",
							},
						},
					},
				})
			case http.MethodPut:
				rawUpdate, _ = io.ReadAll(r.Body)
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "vid123"})
			}
		}))
		defer srv.Close()

		mod := &Modifier{
			Now: func() time.Time { return now },
			NewService: func(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error) {
				return ytapi.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			},
		}

		emptyDesc := ""
		emptyTags := []string{}
		var stdout, stderr bytes.Buffer
		if _, err := mod.Modify(context.Background(), ModifyOptions{
			VideoID:     "vid123",
			Description: &emptyDesc,
			Tags:        &emptyTags,
		}, &stdout, &stderr); err != nil {
			t.Fatalf("Modify failed: %v", err)
		}

		bodyStr := string(rawUpdate)
		if !strings.Contains(bodyStr, `"description":""`) {
			t.Errorf("expected explicit empty description in %s", bodyStr)
		}
		if !strings.Contains(bodyStr, `"tags":[]`) {
			t.Errorf("expected explicit empty tags in %s", bodyStr)
		}
	})

	t.Run("switching away from private clears stale publishAt", func(t *testing.T) {
		var rawUpdate []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.Method {
			case http.MethodGet:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"items": []map[string]any{
						{
							"id": "vid123",
							"status": map[string]any{
								"privacyStatus":           "private",
								"publishAt":               "2026-12-20T10:00:00Z",
								"license":                 "youtube",
								"embeddable":              true,
								"publicStatsViewable":     true,
								"selfDeclaredMadeForKids": false,
							},
						},
					},
				})
			case http.MethodPut:
				rawUpdate, _ = io.ReadAll(r.Body)
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "vid123"})
			}
		}))
		defer srv.Close()

		mod := &Modifier{
			Now: func() time.Time { return now },
			NewService: func(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error) {
				return ytapi.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			},
		}

		pub := "public"
		var stdout, stderr bytes.Buffer
		if _, err := mod.Modify(context.Background(), ModifyOptions{
			VideoID: "vid123",
			Privacy: &pub,
		}, &stdout, &stderr); err != nil {
			t.Fatalf("Modify failed: %v", err)
		}
		if !strings.Contains(string(rawUpdate), `"publishAt":""`) {
			t.Errorf("expected cleared publishAt in %s", rawUpdate)
		}
	})

	t.Run("publish-at rejects existing non-private video", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id": "vid123",
						"status": map[string]any{
							"privacyStatus": "public",
						},
					},
				},
			})
		}))
		defer srv.Close()

		mod := &Modifier{
			Now: func() time.Time { return now },
			NewService: func(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error) {
				return ytapi.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			},
		}

		future := "2026-12-20T10:00:00Z"
		var stdout, stderr bytes.Buffer
		_, err := mod.Modify(context.Background(), ModifyOptions{
			VideoID:   "vid123",
			PublishAt: &future,
		}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "requires --privacy private") {
			t.Fatalf("expected privacy error, got: %v", err)
		}
	})

	t.Run("thumbnail-only skips videos.list and videos.update", func(t *testing.T) {
		var sawVideos, sawThumb bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.Contains(r.URL.Path, "/thumbnails/set"):
				sawThumb = true
				_, _ = io.Copy(io.Discard, r.Body)
				_ = json.NewEncoder(w).Encode(map[string]any{"kind": "youtube#thumbnailSetResponse"})
			case strings.Contains(r.URL.Path, "/videos"):
				sawVideos = true
				http.Error(w, "unexpected videos call", http.StatusInternalServerError)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		mod := &Modifier{
			Now: func() time.Time { return now },
			NewService: func(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error) {
				return ytapi.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			},
		}

		var stdout, stderr bytes.Buffer
		res, err := mod.Modify(context.Background(), ModifyOptions{
			VideoID:       "vid123",
			ThumbnailPath: thumbPath,
		}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("Modify thumbnail failed: %v", err)
		}
		if sawVideos || !sawThumb || !res.ThumbnailApplied {
			t.Fatalf("sawVideos=%v sawThumb=%v res=%+v", sawVideos, sawThumb, res)
		}
	})
}
