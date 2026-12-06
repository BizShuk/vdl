package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	ytapi "google.golang.org/api/youtube/v3"
)

const (
	defaultCategoryID = "22"
	defaultPrivacy    = "private"
	defaultLicense    = "youtube"
	uploadChunkBytes  = 8 * 1024 * 1024
	maxTitleRunes     = 100
	maxDescRunes      = 5000
)

// UploadOptions configures a YouTube video or Short upload.
type UploadOptions struct {
	FilePath          string
	Short             bool
	Title             string
	Description       string
	DescriptionFile   string
	Tags              []string
	CategoryID        string
	Language          string
	AudioLanguage     string
	Privacy           string
	PublishAt         string
	MadeForKids       bool
	SyntheticMedia    bool
	Embeddable        bool
	PublicStats       bool
	License           string
	NotifySubscribers bool
	ThumbnailPath     string
	ClientSecretPath  string
	TokenPath         string
	DryRun            bool
	AuthOnly          bool
}

// UploadResult describes the outcome of an upload invocation.
type UploadResult struct {
	VideoID string
	URL     string
	DryRun  bool
}

// DryRunPreview is printed as JSON when --dry-run is active.
type DryRunPreview struct {
	Short             bool         `json:"short"`
	NotifySubscribers bool         `json:"notifySubscribers"`
	ThumbnailPath     string       `json:"thumbnailPath,omitempty"`
	Video             *ytapi.Video `json:"video"`
}

// ServiceFactory builds an authenticated YouTube Data API service.
type ServiceFactory func(ctx context.Context, opts UploadOptions, stderr io.Writer) (*ytapi.Service, error)

// Uploader orchestrates validation, Shorts probing, OAuth, and YouTube API uploads.
type Uploader struct {
	Now        func() time.Time
	Probe      func(ctx context.Context, path string) (VideoInfo, error)
	NewService ServiceFactory
}

// NewUploader returns an Uploader wired with production defaults.
func NewUploader() *Uploader {
	return &Uploader{
		Now:        time.Now,
		Probe:      ProbeVideo,
		NewService: defaultServiceFactory,
	}
}

func defaultServiceFactory(ctx context.Context, opts UploadOptions, stderr io.Writer) (*ytapi.Service, error) {
	secretPath, err := ResolveClientSecretPath(opts.ClientSecretPath)
	if err != nil {
		return nil, err
	}
	tokenPath, err := ResolveTokenPath(opts.TokenPath)
	if err != nil {
		return nil, err
	}
	httpClient, err := Authenticate(ctx, secretPath, tokenPath, stderr)
	if err != nil {
		return nil, err
	}
	return ytapi.NewService(ctx, option.WithHTTPClient(httpClient))
}

// Upload validates inputs, optionally probes Shorts geometry, authenticates,
// and uploads the video (plus optional thumbnail) to YouTube.
func (u *Uploader) Upload(ctx context.Context, opts UploadOptions, stdout, stderr io.Writer) (UploadResult, error) {
	if opts.AuthOnly {
		secretPath, err := ResolveClientSecretPath(opts.ClientSecretPath)
		if err != nil {
			return UploadResult{}, err
		}
		tokenPath, err := ResolveTokenPath(opts.TokenPath)
		if err != nil {
			return UploadResult{}, err
		}
		if _, err := Authenticate(ctx, secretPath, tokenPath, stderr); err != nil {
			return UploadResult{}, err
		}
		fmt.Fprintf(stderr, "OAuth token ready: %s\n", tokenPath)
		return UploadResult{}, nil
	}

	now := time.Now
	if u.Now != nil {
		now = u.Now
	}

	video, err := BuildVideo(opts, now())
	if err != nil {
		return UploadResult{}, err
	}

	if opts.Short {
		probe := ProbeVideo
		if u.Probe != nil {
			probe = u.Probe
		}
		info, probeErr := probe(ctx, opts.FilePath)
		if errors.Is(probeErr, ErrFFprobeNotFound) {
			fmt.Fprintf(stderr, "warning: %v; skipping --short geometry/duration check\n", probeErr)
		} else if probeErr != nil {
			return UploadResult{}, probeErr
		} else if shortErr := info.IsShortCompatible(); shortErr != nil {
			return UploadResult{}, shortErr
		}
	}

	if opts.DryRun {
		preview := DryRunPreview{
			Short:             opts.Short,
			NotifySubscribers: opts.NotifySubscribers,
			ThumbnailPath:     opts.ThumbnailPath,
			Video:             video,
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(preview); err != nil {
			return UploadResult{}, fmt.Errorf("encode dry-run preview: %w", err)
		}
		return UploadResult{DryRun: true}, nil
	}

	factory := defaultServiceFactory
	if u.NewService != nil {
		factory = u.NewService
	}
	service, err := factory(ctx, opts, stderr)
	if err != nil {
		return UploadResult{}, err
	}

	file, err := os.Open(opts.FilePath)
	if err != nil {
		return UploadResult{}, fmt.Errorf("open video file: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return UploadResult{}, fmt.Errorf("stat video file: %w", err)
	}
	totalSize := info.Size()

	modeLabel := "video"
	if opts.Short {
		modeLabel = "short"
	}
	fmt.Fprintf(stderr, "==> Uploading %s [%s, %s]\n", opts.FilePath, modeLabel, video.Status.PrivacyStatus)

	lastPct := -10
	call := service.Videos.Insert([]string{"snippet", "status"}, video).
		Context(ctx).
		NotifySubscribers(opts.NotifySubscribers).
		Media(file, googleapi.ChunkSize(uploadChunkBytes)).
		ProgressUpdater(func(current, _ int64) {
			if totalSize <= 0 {
				return
			}
			pct := int(current * 100 / totalSize)
			if pct > 100 {
				pct = 100
			}
			if pct >= lastPct+10 || pct == 100 {
				lastPct = pct
				fmt.Fprintf(stderr, "    uploaded %d%%\n", pct)
			}
		})

	res, err := call.Do()
	if err != nil {
		return UploadResult{}, fmt.Errorf("youtube videos.insert failed: %w", err)
	}

	if opts.ThumbnailPath != "" {
		if err := uploadThumbnail(ctx, service, res.Id, opts.ThumbnailPath); err != nil {
			return UploadResult{}, fmt.Errorf("video uploaded (%s) but setting thumbnail failed: %w", res.Id, err)
		}
		fmt.Fprintf(stderr, "    thumbnail applied: %s\n", opts.ThumbnailPath)
	}

	url := VideoURL(res.Id, opts.Short)
	fmt.Fprintln(stdout, url)
	return UploadResult{VideoID: res.Id, URL: url}, nil
}

func uploadThumbnail(ctx context.Context, service *ytapi.Service, videoID, thumbPath string) error {
	f, err := os.Open(thumbPath)
	if err != nil {
		return fmt.Errorf("open thumbnail: %w", err)
	}
	defer f.Close()

	_, err = service.Thumbnails.Set(videoID).Context(ctx).Media(f).Do()
	return err
}

// VideoURL returns the canonical YouTube URL for an uploaded video or Short.
func VideoURL(videoID string, isShort bool) string {
	if isShort {
		return "https://youtube.com/shorts/" + videoID
	}
	return "https://youtu.be/" + videoID
}

// BuildVideo validates UploadOptions and constructs the YouTube Video resource.
func BuildVideo(opts UploadOptions, now time.Time) (*ytapi.Video, error) {
	if strings.TrimSpace(opts.FilePath) == "" {
		return nil, errors.New("missing video file path")
	}
	st, err := os.Stat(opts.FilePath)
	if err != nil {
		return nil, fmt.Errorf("video file %s: %w", opts.FilePath, err)
	}
	if st.IsDir() {
		return nil, fmt.Errorf("video path %s is a directory", opts.FilePath)
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		base := filepath.Base(opts.FilePath)
		title = strings.TrimSpace(strings.TrimSuffix(base, filepath.Ext(base)))
	}
	if title == "" {
		return nil, errors.New("video title cannot be empty")
	}
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return nil, fmt.Errorf("title exceeds %d characters", maxTitleRunes)
	}

	desc, err := resolveDescription(opts.Description, opts.DescriptionFile)
	if err != nil {
		return nil, err
	}
	if opts.Short && !hasShortsHashtag(title) && !hasShortsHashtag(desc) {
		if desc == "" {
			desc = "#Shorts"
		} else {
			desc += "\n\n#Shorts"
		}
	}
	if utf8.RuneCountInString(desc) > maxDescRunes {
		return nil, fmt.Errorf("description exceeds %d characters", maxDescRunes)
	}

	tags := normalizeTags(opts.Tags)

	categoryID := strings.TrimSpace(opts.CategoryID)
	if categoryID == "" {
		categoryID = defaultCategoryID
	}

	privacy := strings.ToLower(strings.TrimSpace(opts.Privacy))
	if privacy == "" {
		privacy = defaultPrivacy
	}
	switch privacy {
	case "private", "unlisted", "public":
	default:
		return nil, fmt.Errorf("invalid privacy %q: must be private, unlisted, or public", opts.Privacy)
	}

	license := strings.TrimSpace(opts.License)
	if license == "" {
		license = defaultLicense
	}
	switch license {
	case "youtube", "creativeCommon":
	default:
		return nil, fmt.Errorf("invalid license %q: must be youtube or creativeCommon", opts.License)
	}

	var publishAt string
	if strings.TrimSpace(opts.PublishAt) != "" {
		if privacy != "private" {
			return nil, errors.New("--publish-at requires --privacy private")
		}
		t, err := ParsePublishAt(opts.PublishAt, time.Local)
		if err != nil {
			return nil, err
		}
		if !t.After(now) {
			return nil, errors.New("--publish-at must be in the future")
		}
		publishAt = t.UTC().Format(time.RFC3339)
	}

	if opts.ThumbnailPath != "" {
		if err := validateThumbnail(opts.ThumbnailPath); err != nil {
			return nil, err
		}
	}

	return &ytapi.Video{
		Snippet: &ytapi.VideoSnippet{
			Title:                title,
			Description:          desc,
			Tags:                 tags,
			CategoryId:           categoryID,
			DefaultLanguage:      strings.TrimSpace(opts.Language),
			DefaultAudioLanguage: strings.TrimSpace(opts.AudioLanguage),
		},
		Status: &ytapi.VideoStatus{
			PrivacyStatus:           privacy,
			PublishAt:               publishAt,
			License:                 license,
			SelfDeclaredMadeForKids: opts.MadeForKids,
			ContainsSyntheticMedia:  opts.SyntheticMedia,
			Embeddable:              opts.Embeddable,
			PublicStatsViewable:     opts.PublicStats,
			ForceSendFields: []string{
				"SelfDeclaredMadeForKids",
				"ContainsSyntheticMedia",
				"Embeddable",
				"PublicStatsViewable",
			},
		},
	}, nil
}

// ParsePublishAt parses an RFC 3339 timestamp or local date-time string.
func ParsePublishAt(raw string, loc *time.Location) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if loc == nil {
		loc = time.Local
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04",
	} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid --publish-at %q: use RFC 3339 (e.g. 2026-12-25T18:00:00+08:00) or 'YYYY-MM-DD HH:MM'", raw)
}

func resolveDescription(inline, filePath string) (string, error) {
	if inline != "" && strings.TrimSpace(filePath) != "" {
		return "", errors.New("cannot combine --description and --description-file")
	}
	if strings.TrimSpace(filePath) != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return "", fmt.Errorf("read description file %s: %w", filePath, err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return strings.TrimSpace(inline), nil
}

func hasShortsHashtag(text string) bool {
	return strings.Contains(strings.ToLower(text), "#shorts")
}

func normalizeTags(raw []string) []string {
	var out []string
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

func validateThumbnail(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("thumbnail %s: %w", path, err)
	}
	if st.IsDir() {
		return fmt.Errorf("thumbnail path %s is a directory", path)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".bmp":
		return nil
	default:
		return fmt.Errorf("unsupported thumbnail format %q: use .jpg, .png, .gif, or .bmp", filepath.Ext(path))
	}
}
