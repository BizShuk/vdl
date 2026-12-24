package recognize

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
)

const (
	fpcalcBin            = "fpcalc"
	defaultAcoustIDURL   = "https://api.acoustid.org/v2/lookup"
	defaultMusicBrainz   = "https://musicbrainz.org/ws/2/recording"
	minAcoustIDScore     = 0.5
	recognitionUserAgent = "vdl/1.0 (+https://github.com/bizshuk/vdl)"
)

var ErrMissingAcoustIDKey = errors.New("ACOUSTID_API_KEY not set (pass --acoustid-key, set env ACOUSTID_API_KEY, or add to ~/.config/vdl/.env)")

type fpcalcOutput struct {
	Duration    float64 `json:"duration"`
	Fingerprint string  `json:"fingerprint"`
}

// AcoustIDMatch holds the best candidate returned by AcoustID.
type AcoustIDMatch struct {
	Artist      string
	Title       string
	RecordingID string
	Score       float64
	Found       bool
}

// Fingerprint computes an audio Chromaprint fingerprint via fpcalc.
func Fingerprint(ctx context.Context, file string) (duration float64, fingerprint string, err error) {
	if _, err := exec.LookPath(fpcalcBin); err != nil {
		return 0, "", fmt.Errorf("%s not found in PATH: install it with `brew install chromaprint`", fpcalcBin)
	}

	cmd := exec.CommandContext(ctx, fpcalcBin, "-json", file)
	out, err := cmd.Output()
	if err != nil {
		return 0, "", fmt.Errorf("%s failed for %s: %w", fpcalcBin, file, err)
	}

	var parsed fpcalcOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return 0, "", fmt.Errorf("parse %s output: %w", fpcalcBin, err)
	}
	if parsed.Duration <= 0 || strings.TrimSpace(parsed.Fingerprint) == "" {
		return 0, "", fmt.Errorf("%s returned empty fingerprint for %s", fpcalcBin, file)
	}
	return parsed.Duration, parsed.Fingerprint, nil
}

type acoustIDResponse struct {
	Status string `json:"status"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Results []struct {
		ID         string  `json:"id"`
		Score      float64 `json:"score"`
		Recordings []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Artists []struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				JoinPhrase string `json:"joinphrase"`
			} `json:"artists"`
		} `json:"recordings"`
	} `json:"results"`
}

// LookupAcoustID queries the AcoustID lookup endpoint under the shared rate limiter.
func LookupAcoustID(ctx context.Context, client *http.Client, limiter *Limiter, baseURL, apiKey string, duration float64, fingerprint string) (AcoustIDMatch, error) {
	if strings.TrimSpace(apiKey) == "" {
		return AcoustIDMatch{}, ErrMissingAcoustIDKey
	}
	if baseURL == "" {
		baseURL = defaultAcoustIDURL
	}

	if err := limiter.Wait(ctx); err != nil {
		return AcoustIDMatch{}, err
	}

	form := url.Values{
		"client":      {apiKey},
		"duration":    {strconv.Itoa(int(math.Round(duration)))},
		"fingerprint": {fingerprint},
		"meta":        {"recordings"},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL, strings.NewReader(form.Encode()))
	if err != nil {
		return AcoustIDMatch{}, fmt.Errorf("build acoustid request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", recognitionUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return AcoustIDMatch{}, fmt.Errorf("acoustid request failed: %w", err)
	}
	defer drainAndClose(resp.Body)

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return AcoustIDMatch{}, fmt.Errorf("read acoustid response: %w", err)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return AcoustIDMatch{}, fmt.Errorf("acoustid HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed acoustIDResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return AcoustIDMatch{}, fmt.Errorf("parse acoustid response: %w", err)
	}
	if parsed.Status != "ok" {
		if parsed.Error != nil {
			return AcoustIDMatch{}, fmt.Errorf("acoustid error (%d): %s", parsed.Error.Code, parsed.Error.Message)
		}
		return AcoustIDMatch{}, fmt.Errorf("acoustid status %q", parsed.Status)
	}

	var best AcoustIDMatch
	for _, res := range parsed.Results {
		if res.Score < minAcoustIDScore || res.Score < best.Score {
			continue
		}
		for _, rec := range res.Recordings {
			title := strings.TrimSpace(rec.Title)
			var artistParts []string
			var artistBuf strings.Builder
			for i, a := range rec.Artists {
				name := strings.TrimSpace(a.Name)
				if name == "" {
					continue
				}
				if a.JoinPhrase != "" {
					artistBuf.WriteString(name)
					artistBuf.WriteString(a.JoinPhrase)
				} else {
					if i > 0 && artistBuf.Len() > 0 && !strings.HasSuffix(artistBuf.String(), " ") {
						artistBuf.WriteString(", ")
					}
					artistBuf.WriteString(name)
				}
				artistParts = append(artistParts, name)
			}
			artist := strings.TrimSpace(artistBuf.String())
			if artist == "" && len(artistParts) > 0 {
				artist = strings.Join(artistParts, ", ")
			}

			if title != "" {
				best = AcoustIDMatch{
					Artist:      artist,
					Title:       title,
					RecordingID: rec.ID,
					Score:       res.Score,
					Found:       true,
				}
				break
			}
			if rec.ID != "" && best.RecordingID == "" {
				best = AcoustIDMatch{
					RecordingID: rec.ID,
					Score:       res.Score,
				}
			}
		}
	}
	return best, nil
}

type musicBrainzRecording struct {
	Title        string `json:"title"`
	ArtistCredit []struct {
		Name       string `json:"name"`
		JoinPhrase string `json:"joinphrase"`
		Artist     struct {
			Name string `json:"name"`
		} `json:"artist"`
	} `json:"artist-credit"`
}

// LookupMusicBrainz fetches recording title and artists for a MusicBrainz ID,
// obeying both the MusicBrainz 1 req/s limiter and the global QPS limiter.
func LookupMusicBrainz(ctx context.Context, client *http.Client, globalLimiter, mbLimiter *Limiter, baseURL, mbid string) (artist, title string, err error) {
	if strings.TrimSpace(mbid) == "" {
		return "", "", nil
	}
	if baseURL == "" {
		baseURL = defaultMusicBrainz
	}

	if err := mbLimiter.Wait(ctx); err != nil {
		return "", "", err
	}
	if err := globalLimiter.Wait(ctx); err != nil {
		return "", "", err
	}

	endpoint := strings.TrimRight(baseURL, "/") + "/" + url.PathEscape(mbid) + "?inc=artists&fmt=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", fmt.Errorf("build musicbrainz request: %w", err)
	}
	req.Header.Set("User-Agent", recognitionUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("musicbrainz request failed: %w", err)
	}
	defer drainAndClose(resp.Body)

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", "", fmt.Errorf("read musicbrainz response: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", "", nil
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return "", "", fmt.Errorf("musicbrainz HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed musicBrainzRecording
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", "", fmt.Errorf("parse musicbrainz response: %w", err)
	}

	title = strings.TrimSpace(parsed.Title)
	if title == "" {
		return "", "", nil
	}

	var artistBuf strings.Builder
	prevHadJoin := true
	for _, credit := range parsed.ArtistCredit {
		name := strings.TrimSpace(credit.Name)
		if name == "" {
			name = strings.TrimSpace(credit.Artist.Name)
		}
		if name == "" {
			continue
		}
		if !prevHadJoin && artistBuf.Len() > 0 {
			artistBuf.WriteString(", ")
		}
		artistBuf.WriteString(name)
		artistBuf.WriteString(credit.JoinPhrase)
		prevHadJoin = credit.JoinPhrase != ""
	}
	return strings.TrimSpace(artistBuf.String()), title, nil
}
