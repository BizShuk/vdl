package cmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizshuk/vdl/cmd"
	"github.com/bizshuk/vdl/pkg/recognize"
)

func TestMusicRecognitionFlags(t *testing.T) {
	for _, name := range []string{"api", "api-provider", "acoustid-key", "qps"} {
		if cmd.MusicRecognitionCmd.Flags().Lookup(name) == nil {
			t.Errorf("MusicRecognitionCmd missing flag %q", name)
		}
	}
}

func TestMusicRecognitionCommandMultiFile(t *testing.T) {
	tmp := t.TempDir()
	f1 := filepath.Join(tmp, "track1.mp3")
	f2 := filepath.Join(tmp, "track2.mp3")
	for _, p := range []string{f1, f2} {
		if err := os.WriteFile(p, []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	acoustIDServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"results": []map[string]any{
				{
					"id":    "r1",
					"score": 0.91,
					"recordings": []map[string]any{
						{
							"title":   "Haru",
							"artists": []map[string]any{{"name": "Yorushika"}},
						},
					},
				},
			},
		})
	}))
	defer acoustIDServer.Close()

	origRec := cmd.DefaultRecognizer
	origKey := cmd.MusicAcoustIDKey
	origAPI := cmd.MusicUseAPI
	origQPS := cmd.MusicGlobalQPS
	defer func() {
		cmd.DefaultRecognizer = origRec
		cmd.MusicAcoustIDKey = origKey
		cmd.MusicUseAPI = origAPI
		cmd.MusicGlobalQPS = origQPS
	}()

	cmd.DefaultRecognizer = &recognize.Recognizer{
		HTTPClient: recognize.NewHTTPClient(),
		ProbeID3: func(ctx context.Context, file string) (string, string, error) {
			if strings.HasSuffix(file, "track1.mp3") {
				return "Artist One", "Song One", nil
			}
			return "", "", nil
		},
		Fingerprint: func(ctx context.Context, file string) (float64, string, error) {
			return 180, "fp-track2", nil
		},
		AcoustIDURL: acoustIDServer.URL,
	}
	cmd.MusicAcoustIDKey = "key-test"
	cmd.MusicUseAPI = false
	cmd.MusicGlobalQPS = 20

	var stdout, stderr bytes.Buffer
	cmd.MusicRecognitionCmd.SetOut(&stdout)
	cmd.MusicRecognitionCmd.SetErr(&stderr)
	defer func() {
		cmd.MusicRecognitionCmd.SetOut(nil)
		cmd.MusicRecognitionCmd.SetErr(nil)
	}()

	if err := cmd.MusicRecognitionCmd.RunE(cmd.MusicRecognitionCmd, []string{f1, f2}); err != nil {
		t.Fatalf("RunE failed: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, f1+" -> Artist One - Song One (by id3)") {
		t.Errorf("stdout missing id3 result, got:\n%s", out)
	}
	if !strings.Contains(out, f2+" -> Yorushika - Haru (by acoustid)") {
		t.Errorf("stdout missing acoustid result, got:\n%s", out)
	}
}
