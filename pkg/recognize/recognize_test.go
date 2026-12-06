package recognize

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseFFprobeTags(t *testing.T) {
	cases := []struct {
		name       string
		json       string
		wantArtist string
		wantTitle  string
	}{
		{
			name:       "format tags case insensitive",
			json:       `{"format":{"tags":{"TITLE":"Sunny Day","ARTIST":"Jay Chou"}}}`,
			wantArtist: "Jay Chou",
			wantTitle:  "Sunny Day",
		},
		{
			name:       "stream fallback and album_artist",
			json:       `{"format":{"tags":{"album_artist":"Mayday"}},"streams":[{"tags":{"title":"Stubborn"}}]}`,
			wantArtist: "Mayday",
			wantTitle:  "Stubborn",
		},
		{
			name:       "missing title",
			json:       `{"format":{"tags":{"artist":"Unknown"}}}`,
			wantArtist: "",
			wantTitle:  "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			artist, title, err := parseFFprobeTags([]byte(tc.json))
			if err != nil {
				t.Fatalf("parseFFprobeTags() error: %v", err)
			}
			if artist != tc.wantArtist || title != tc.wantTitle {
				t.Errorf("got (%q, %q), want (%q, %q)", artist, title, tc.wantArtist, tc.wantTitle)
			}
		})
	}
}

func TestLimiterGlobalQPSAndCancel(t *testing.T) {
	limiter := NewLimiter(20) // 50ms interval
	ctx := context.Background()

	const n = 4
	timestamps := make([]time.Time, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if err := limiter.Wait(ctx); err != nil {
				t.Errorf("Wait() unexpected error: %v", err)
				return
			}
			timestamps[idx] = time.Now()
		}(i)
	}
	wg.Wait()

	var earliest, latest time.Time
	for _, ts := range timestamps {
		if earliest.IsZero() || ts.Before(earliest) {
			earliest = ts
		}
		if ts.After(latest) {
			latest = ts
		}
	}
	elapsed := latest.Sub(earliest)
	wantMin := 120 * time.Millisecond // (4-1)*50ms = 150ms, allow minor scheduler jitter
	if elapsed < wantMin {
		t.Errorf("4 concurrent Wait() calls elapsed %v, want >= %v", elapsed, wantMin)
	}

	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := limiter.Wait(cancelCtx); err == nil {
		t.Error("Wait() on canceled context returned nil, want error")
	}
}

func TestExpandInputs(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "album")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(dir, "a.mp3")
	f2 := filepath.Join(sub, "b.m4a")
	ignored := filepath.Join(sub, "notes.txt")
	for _, p := range []string{f1, f2, ignored} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := ExpandInputs([]string{f1, dir})
	if err != nil {
		t.Fatalf("ExpandInputs() error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ExpandInputs() returned %d files (%v), want 2", len(got), got)
	}

	if _, err := ExpandInputs([]string{filepath.Join(dir, "missing.mp3")}); err == nil {
		t.Error("ExpandInputs() on missing path returned nil, want error")
	}
}

func TestRecognizeLayeredPipeline(t *testing.T) {
	var auddCalls atomic.Int32
	var acoustidCalls atomic.Int32
	var mbCalls atomic.Int32

	acoustIDServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acoustidCalls.Add(1)
		_ = r.ParseForm()
		fp := r.FormValue("fingerprint")
		w.Header().Set("Content-Type", "application/json")
		switch fp {
		case "fp-acoustid-hit":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "ok",
				"results": []map[string]any{
					{
						"id":    "res-1",
						"score": 0.94,
						"recordings": []map[string]any{
							{
								"id":    "mb-1",
								"title": "Blue and White Porcelain",
								"artists": []map[string]any{
									{"id": "art-1", "name": "Jay Chou"},
								},
							},
						},
					},
				},
			})
		case "fp-mb-lookup":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "ok",
				"results": []map[string]any{
					{
						"id":    "res-2",
						"score": 0.88,
						"recordings": []map[string]any{
							{"id": "mb-only-id"},
						},
					},
				},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  "ok",
				"results": []any{},
			})
		}
	}))
	defer acoustIDServer.Close()

	mbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mbCalls.Add(1)
		if !strings.Contains(r.URL.Path, "mb-only-id") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title": "Rice Field",
			"artist-credit": []map[string]any{
				{"name": "Jay Chou", "joinphrase": ""},
			},
		})
	}))
	defer mbServer.Close()

	auddServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auddCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"result": map[string]any{
				"artist": "Teresa Teng",
				"title":  "The Moon Represents My Heart",
			},
		})
	}))
	defer auddServer.Close()

	tmpDir := t.TempDir()
	snippetFile := filepath.Join(tmpDir, "snippet.mp3")
	if err := os.WriteFile(snippetFile, []byte("fake-audio"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := &Recognizer{
		HTTPClient: NewHTTPClient(),
		ProbeID3: func(ctx context.Context, file string) (string, string, error) {
			if strings.HasSuffix(file, "id3.mp3") {
				return "Eason Chan", "Ten Years", nil
			}
			return "", "", nil
		},
		Fingerprint: func(ctx context.Context, file string) (float64, string, error) {
			switch filepath.Base(file) {
			case "acoustid.mp3":
				return 210, "fp-acoustid-hit", nil
			case "mb.mp3":
				return 200, "fp-mb-lookup", nil
			default:
				return 180, "fp-miss", nil
			}
		},
		ExtractSnippet: func(ctx context.Context, file string, durationHint float64) (string, func(), error) {
			return snippetFile, func() {}, nil
		},
		AcoustIDURL:    acoustIDServer.URL,
		MusicBrainzURL: mbServer.URL,
		AudDURL:        auddServer.URL,
	}

	files := []string{
		filepath.Join(tmpDir, "id3.mp3"),
		filepath.Join(tmpDir, "acoustid.mp3"),
		filepath.Join(tmpDir, "mb.mp3"),
		filepath.Join(tmpDir, "unknown.mp3"),
	}

	// Default mode (UseCommercialAPI = false): unknown.mp3 stays unrecognized, auddCalls == 0
	var stderr bytes.Buffer
	results, err := rec.RecognizeFiles(context.Background(), files, Options{
		AcoustIDKey:      "test-acoustid-key",
		UseCommercialAPI: false,
		QPS:              50,
		Workers:          2,
	}, &stderr)
	if err != nil {
		t.Fatalf("RecognizeFiles(no api) error: %v", err)
	}
	if auddCalls.Load() != 0 {
		t.Errorf("auddCalls = %d, want 0 when --api is false", auddCalls.Load())
	}
	if got := results[0].FormatLine(); !strings.Contains(got, "Eason Chan - Ten Years (by id3)") {
		t.Errorf("result[0] = %q", got)
	}
	if got := results[1].FormatLine(); !strings.Contains(got, "Jay Chou - Blue and White Porcelain (by acoustid)") {
		t.Errorf("result[1] = %q", got)
	}
	if got := results[2].FormatLine(); !strings.Contains(got, "Jay Chou - Rice Field (by musicbrainz)") {
		t.Errorf("result[2] = %q", got)
	}
	if got := results[3].FormatLine(); !strings.Contains(got, "unrecognized (tried: id3, acoustid)") {
		t.Errorf("result[3] = %q", got)
	}

	// With --api enabled: unknown.mp3 falls back to AudD
	resultsAPI, err := rec.RecognizeFiles(context.Background(), files, Options{
		AcoustIDKey:      "test-acoustid-key",
		UseCommercialAPI: true,
		AudDToken:        "test-audd-token",
		QPS:              50,
		Workers:          2,
	}, &stderr)
	if err != nil {
		t.Fatalf("RecognizeFiles(with api) error: %v", err)
	}
	if auddCalls.Load() != 1 {
		t.Errorf("auddCalls = %d, want 1 (only for unknown.mp3)", auddCalls.Load())
	}
	if got := resultsAPI[3].FormatLine(); !strings.Contains(got, "Teresa Teng - The Moon Represents My Heart (by audd)") {
		t.Errorf("result[3] with --api = %q", got)
	}
	if acoustidCalls.Load() == 0 || mbCalls.Load() == 0 {
		t.Errorf("expected acoustid (%d) and musicbrainz (%d) calls > 0", acoustidCalls.Load(), mbCalls.Load())
	}
}

func TestRecognizeACRCloudAndValidation(t *testing.T) {
	acrServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		if r.FormValue("access_key") != "key1" || r.FormValue("signature") == "" {
			t.Errorf("missing ACRCloud auth fields")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": map[string]any{"code": 0, "msg": "Success"},
			"metadata": map[string]any{
				"music": []map[string]any{
					{
						"title":   "Red Bean",
						"artists": []map[string]any{{"name": "Faye Wong"}},
					},
				},
			},
		})
	}))
	defer acrServer.Close()

	tmpDir := t.TempDir()
	snippetFile := filepath.Join(tmpDir, "snippet.mp3")
	if err := os.WriteFile(snippetFile, []byte("fake-audio"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := &Recognizer{
		HTTPClient:  NewHTTPClient(),
		ProbeID3:    func(ctx context.Context, file string) (string, string, error) { return "", "", nil },
		Fingerprint: func(ctx context.Context, file string) (float64, string, error) { return 100, "fp", nil },
		ExtractSnippet: func(ctx context.Context, file string, d float64) (string, func(), error) {
			return snippetFile, func() {}, nil
		},
		AcoustIDURL:      "", // unused because AcoustIDKey empty -> skips to --api
		ACRCloudEndpoint: acrServer.URL,
	}

	results, err := rec.RecognizeFiles(context.Background(), []string{filepath.Join(tmpDir, "old.mp3")}, Options{
		UseCommercialAPI:     true,
		CommercialProvider:   ProviderACRCloud,
		ACRCloudHost:         "identify.acrcloud.com",
		ACRCloudAccessKey:    "key1",
		ACRCloudAccessSecret: "secret1",
		QPS:                  20,
	}, ioDiscard{})
	if err != nil {
		t.Fatalf("RecognizeFiles(acrcloud) error: %v", err)
	}
	if got := results[0].FormatLine(); !strings.Contains(got, "Faye Wong - Red Bean (by acrcloud)") {
		t.Errorf("got %q", got)
	}

	if err := (Options{UseCommercialAPI: true}).Validate(); err == nil {
		t.Error("Validate() with UseCommercialAPI and no credentials returned nil, want error")
	}
	if err := (Options{QPS: -1}).Validate(); err == nil {
		t.Error("Validate() with negative QPS returned nil, want error")
	}
	if err := (Options{CommercialProvider: "unknown"}).Validate(); err == nil {
		t.Error("Validate() with unknown provider returned nil, want error")
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
