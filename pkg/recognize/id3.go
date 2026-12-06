package recognize

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

const ffprobeBin = "ffprobe"

type ffprobeOutput struct {
	Format struct {
		Tags map[string]string `json:"tags"`
	} `json:"format"`
	Streams []struct {
		Tags map[string]string `json:"tags"`
	} `json:"streams"`
}

// ProbeID3 reads embedded artist and title metadata from a local media file
// using ffprobe. Missing tags return ("", "", nil).
func ProbeID3(ctx context.Context, file string) (artist, title string, err error) {
	if _, err := exec.LookPath(ffprobeBin); err != nil {
		return "", "", fmt.Errorf("%s not found in PATH: install it with `brew install ffmpeg`", ffprobeBin)
	}

	cmd := exec.CommandContext(ctx, ffprobeBin,
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		file,
	)
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("%s failed for %s: %w", ffprobeBin, file, err)
	}

	return parseFFprobeTags(out)
}

func parseFFprobeTags(data []byte) (artist, title string, err error) {
	var parsed ffprobeOutput
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", "", fmt.Errorf("parse %s output: %w", ffprobeBin, err)
	}

	tags := make(map[string]string)
	for i := len(parsed.Streams) - 1; i >= 0; i-- {
		for k, v := range parsed.Streams[i].Tags {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				tags[strings.ToLower(k)] = trimmed
			}
		}
	}
	for k, v := range parsed.Format.Tags {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			tags[strings.ToLower(k)] = trimmed
		}
	}

	title = tags["title"]
	if title == "" {
		return "", "", nil
	}

	for _, key := range []string{"artist", "album_artist", "albumartist", "composer"} {
		if v := tags[key]; v != "" {
			artist = v
			break
		}
	}
	return artist, title, nil
}
