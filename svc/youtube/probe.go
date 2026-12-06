package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

const (
	ffprobeBin           = "ffprobe"
	maxShortDurationSecs = 180.0
)

// ErrFFprobeNotFound indicates ffprobe is absent from PATH.
var ErrFFprobeNotFound = errors.New("ffprobe not found in PATH")

// VideoInfo holds probed display dimensions and duration of a local video file.
type VideoInfo struct {
	Width    int
	Height   int
	Duration float64
}

// IsShortCompatible reports whether the video meets YouTube Shorts geometry
// (vertical or square, width <= height) and duration (<= 180s) rules.
func (v VideoInfo) IsShortCompatible() error {
	if v.Width <= 0 || v.Height <= 0 {
		return errors.New("cannot determine video dimensions")
	}
	if v.Width > v.Height {
		return fmt.Errorf("--short requires vertical or square video (width <= height), got %dx%d", v.Width, v.Height)
	}
	if v.Duration > maxShortDurationSecs {
		return fmt.Errorf("--short requires duration <= %.0fs, got %.1fs", maxShortDurationSecs, v.Duration)
	}
	return nil
}

type ffprobeResult struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []ffprobeStream `json:"streams"`
}

type ffprobeStream struct {
	CodecType    string            `json:"codec_type"`
	Width        int               `json:"width"`
	Height       int               `json:"height"`
	Duration     string            `json:"duration"`
	Tags         map[string]string `json:"tags"`
	SideDataList []struct {
		Rotation float64 `json:"rotation"`
	} `json:"side_data_list"`
}

// ProbeVideo inspects a local video file's display dimensions and duration via ffprobe.
func ProbeVideo(ctx context.Context, path string) (VideoInfo, error) {
	if _, err := exec.LookPath(ffprobeBin); err != nil {
		return VideoInfo{}, fmt.Errorf("%w: install it with `brew install ffmpeg`", ErrFFprobeNotFound)
	}

	cmd := exec.CommandContext(ctx, ffprobeBin,
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		return VideoInfo{}, fmt.Errorf("%s failed for %s: %w", ffprobeBin, path, err)
	}
	return parseFFprobeVideo(out)
}

func parseFFprobeVideo(data []byte) (VideoInfo, error) {
	var parsed ffprobeResult
	if err := json.Unmarshal(data, &parsed); err != nil {
		return VideoInfo{}, fmt.Errorf("parse %s output: %w", ffprobeBin, err)
	}

	for _, s := range parsed.Streams {
		if strings.ToLower(s.CodecType) != "video" {
			continue
		}
		w, h := s.Width, s.Height
		if hasQuarterTurn(s) {
			w, h = h, w
		}
		dur := parseDuration(parsed.Format.Duration)
		if dur == 0 {
			dur = parseDuration(s.Duration)
		}
		return VideoInfo{Width: w, Height: h, Duration: dur}, nil
	}
	return VideoInfo{}, errors.New("no video stream found in file")
}

func hasQuarterTurn(s ffprobeStream) bool {
	if rotStr := strings.TrimSpace(s.Tags["rotate"]); rotStr != "" {
		if deg, err := strconv.ParseFloat(rotStr, 64); err == nil && isQuarterTurn(deg) {
			return true
		}
	}
	for _, sd := range s.SideDataList {
		if isQuarterTurn(sd.Rotation) {
			return true
		}
	}
	return false
}

func isQuarterTurn(deg float64) bool {
	rem := math.Abs(math.Mod(deg, 180))
	return math.Abs(rem-90) < 0.5
}

func parseDuration(raw string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}
