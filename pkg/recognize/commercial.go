package recognize

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	ffmpegBin      = "ffmpeg"
	defaultAudDURL = "https://api.audd.io/"
)

// ExtractSnippet extracts up to 15 seconds of mono/stereo MP3 audio via ffmpeg
// so commercial recognition uploads remain fast and compact even for large videos.
func ExtractSnippet(ctx context.Context, file string, durationHint float64) (string, func(), error) {
	if _, err := exec.LookPath(ffmpegBin); err != nil {
		return "", nil, fmt.Errorf("%s not found in PATH: install it with `brew install ffmpeg`", ffmpegBin)
	}

	tmp, err := os.CreateTemp("", "vdl-snippet-*.mp3")
	if err != nil {
		return "", nil, fmt.Errorf("create snippet file: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	cleanup := func() { _ = os.Remove(tmpPath) }

	startOffset := "0"
	if durationHint > 45 {
		startOffset = "20"
	}

	cmd := exec.CommandContext(ctx, ffmpegBin,
		"-hide_banner",
		"-loglevel", "error",
		"-ss", startOffset,
		"-t", "15",
		"-i", file,
		"-vn",
		"-acodec", "libmp3lame",
		"-b:a", "128k",
		"-y",
		tmpPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("%s snippet failed for %s: %w (%s)", ffmpegBin, file, err, strings.TrimSpace(string(out)))
	}
	return tmpPath, cleanup, nil
}

type audDResponse struct {
	Status string `json:"status"`
	Result *struct {
		Artist string `json:"artist"`
		Title  string `json:"title"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"error_code"`
		Message string `json:"error_message"`
	} `json:"error"`
}

// LookupAudD identifies an audio snippet via the AudD API under the global QPS limiter.
func LookupAudD(ctx context.Context, client *http.Client, limiter *Limiter, baseURL, token, audioPath string) (artist, title string, err error) {
	if strings.TrimSpace(token) == "" {
		return "", "", fmt.Errorf("AUDD_API_TOKEN is empty")
	}
	if baseURL == "" {
		baseURL = defaultAudDURL
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("api_token", token); err != nil {
		return "", "", err
	}
	if err := attachMultipartFile(writer, "file", audioPath); err != nil {
		return "", "", err
	}
	if err := writer.Close(); err != nil {
		return "", "", err
	}

	if err := limiter.Wait(ctx); err != nil {
		return "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL, &body)
	if err != nil {
		return "", "", fmt.Errorf("build audd request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", recognitionUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("audd request failed: %w", err)
	}
	defer drainAndClose(resp.Body)

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", "", fmt.Errorf("read audd response: %w", err)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return "", "", fmt.Errorf("audd HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed audDResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", "", fmt.Errorf("parse audd response: %w", err)
	}
	if parsed.Status == "error" {
		if parsed.Error != nil {
			return "", "", fmt.Errorf("audd error (%d): %s", parsed.Error.Code, parsed.Error.Message)
		}
		return "", "", fmt.Errorf("audd returned error status")
	}
	if parsed.Result == nil || strings.TrimSpace(parsed.Result.Title) == "" {
		return "", "", nil
	}
	return strings.TrimSpace(parsed.Result.Artist), strings.TrimSpace(parsed.Result.Title), nil
}

type acrCloudResponse struct {
	Status struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	} `json:"status"`
	Metadata struct {
		Music []struct {
			Title   string `json:"title"`
			Artists []struct {
				Name string `json:"name"`
			} `json:"artists"`
		} `json:"music"`
	} `json:"metadata"`
}

// LookupACRCloud identifies an audio snippet via the ACRCloud v1 identify API
// under the global QPS limiter.
func LookupACRCloud(ctx context.Context, client *http.Client, limiter *Limiter, hostOrURL, accessKey, accessSecret, audioPath string) (artist, title string, err error) {
	if strings.TrimSpace(hostOrURL) == "" || strings.TrimSpace(accessKey) == "" || strings.TrimSpace(accessSecret) == "" {
		return "", "", fmt.Errorf("ACRCloud credentials incomplete (need ACRCLOUD_HOST, ACRCLOUD_ACCESS_KEY, ACRCLOUD_ACCESS_SECRET)")
	}

	info, err := os.Stat(audioPath)
	if err != nil {
		return "", "", fmt.Errorf("stat audio snippet: %w", err)
	}

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	const uri = "/v1/identify"
	const dataType = "audio"
	const sigVersion = "1"
	stringToSign := strings.Join([]string{"POST", uri, accessKey, dataType, sigVersion, timestamp}, "\n")
	mac := hmac.New(sha1.New, []byte(accessSecret))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for k, v := range map[string]string{
		"access_key":        accessKey,
		"data_type":         dataType,
		"signature_version": sigVersion,
		"signature":         signature,
		"timestamp":         timestamp,
		"sample_bytes":      strconv.FormatInt(info.Size(), 10),
	} {
		if err := writer.WriteField(k, v); err != nil {
			return "", "", err
		}
	}
	if err := attachMultipartFile(writer, "sample", audioPath); err != nil {
		return "", "", err
	}
	if err := writer.Close(); err != nil {
		return "", "", err
	}

	endpoint := hostOrURL
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = "https://" + strings.TrimRight(endpoint, "/") + uri
	}

	if err := limiter.Wait(ctx); err != nil {
		return "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", "", fmt.Errorf("build acrcloud request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", recognitionUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("acrcloud request failed: %w", err)
	}
	defer drainAndClose(resp.Body)

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", "", fmt.Errorf("read acrcloud response: %w", err)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return "", "", fmt.Errorf("acrcloud HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed acrCloudResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", "", fmt.Errorf("parse acrcloud response: %w", err)
	}
	switch parsed.Status.Code {
	case 0:
		if len(parsed.Metadata.Music) == 0 || strings.TrimSpace(parsed.Metadata.Music[0].Title) == "" {
			return "", "", nil
		}
		track := parsed.Metadata.Music[0]
		var artists []string
		for _, a := range track.Artists {
			if name := strings.TrimSpace(a.Name); name != "" {
				artists = append(artists, name)
			}
		}
		return strings.Join(artists, ", "), strings.TrimSpace(track.Title), nil
	case 1001: // No result
		return "", "", nil
	default:
		return "", "", fmt.Errorf("acrcloud error (%d): %s", parsed.Status.Code, parsed.Status.Msg)
	}
}

func attachMultipartFile(writer *multipart.Writer, field, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	part, err := writer.CreateFormFile(field, filepath.Base(path))
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f)
	return err
}
