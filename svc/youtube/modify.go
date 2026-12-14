package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	ytapi "google.golang.org/api/youtube/v3"
)

// ModifyOptions configures metadata updates for an existing YouTube video or Short.
// Pointer fields distinguish omitted flags (nil, preserved as-is on YouTube) from
// explicit updates, including clearing a field with an empty value.
type ModifyOptions struct {
	// VideoID is the target YouTube video ID or watch/Shorts/share URL (required unless AuthOnly is true).
	VideoID string
	// Title replaces the video title (max 100 runes; nil leaves unchanged).
	Title *string
	// Description replaces the inline video description (max 5000 runes; nil leaves unchanged; mutually exclusive with DescriptionFile).
	Description *string
	// DescriptionFile is the path to a UTF-8 file whose contents replace the video description (max 5000 runes; mutually exclusive with Description).
	DescriptionFile string
	// Tags replaces keyword tags for video discovery (nil leaves unchanged; non-nil empty slice clears tags).
	Tags *[]string
	// CategoryID replaces the YouTube video category ID (must be non-empty when set; nil leaves unchanged).
	// Assignable creator IDs: 1=Film & Animation, 2=Autos & Vehicles, 10=Music,
	// 15=Pets & Animals, 17=Sports, 19=Travel & Events, 20=Gaming, 22=People & Blogs,
	// 23=Comedy, 24=Entertainment, 25=News & Politics, 26=Howto & Style, 27=Education,
	// 28=Science & Technology, 29=Nonprofits & Activism.
	// Legacy/non-assignable IDs: 18=Short Movies, 21=Videoblogging, 30=Movies,
	// 31=Anime/Animation, 32=Action/Adventure, 33=Classics, 34=Comedy,
	// 35=Documentary, 36=Drama, 37=Family, 38=Foreign, 39=Horror,
	// 40=Sci-Fi/Fantasy, 41=Thriller, 42=Shorts, 43=Shows, 44=Trailers.
	CategoryID *string
	// Language replaces the default metadata language in BCP-47 format (nil leaves unchanged; empty string clears).
	Language *string
	// AudioLanguage replaces the default spoken/audio language in BCP-47 format (nil leaves unchanged; empty string clears).
	AudioLanguage *string
	// Privacy replaces visibility status: "private", "unlisted", or "public" (nil leaves unchanged).
	Privacy *string
	// PublishAt updates the scheduled publish time in RFC 3339 or local "YYYY-MM-DD HH:MM" format (nil leaves unchanged; empty string clears; non-empty requires effective privacy "private" and future time).
	PublishAt *string
	// MadeForKids updates the COPPA declaration (selfDeclaredMadeForKids; nil leaves unchanged).
	MadeForKids *bool
	// SyntheticMedia updates the altered or AI-generated synthetic media disclosure (containsSyntheticMedia; nil leaves unchanged).
	SyntheticMedia *bool
	// Embeddable updates whether the video can be embedded on external websites (nil leaves unchanged).
	Embeddable *bool
	// PublicStats updates whether extended video statistics are publicly visible (nil leaves unchanged).
	PublicStats *bool
	// License updates the rights license: "youtube" or "creativeCommon" (nil leaves unchanged).
	License *string
	// ThumbnailPath is the optional path to a replacement custom thumbnail image (.jpg, .jpeg, .png, .gif, or .bmp).
	ThumbnailPath string
	// ClientSecretPath overrides the OAuth 2.0 client_secret.json path (falls back to VDL_YOUTUBE_CLIENT_SECRET or ~/.config/vdl/secrets/youtube_client_secret.json).
	ClientSecretPath string
	// TokenPath overrides the cached OAuth 2.0 token file path (falls back to VDL_YOUTUBE_TOKEN_FILE or ~/.config/vdl/secrets/youtube_token.json).
	TokenPath string
	// DryRun validates options locally and prints the update payload JSON to stdout without authenticating or calling YouTube API.
	DryRun bool
	// AuthOnly completes or refreshes OAuth 2.0 authorization and updates the token cache without modifying any video.
	AuthOnly bool
}

// ModifyResult describes the outcome of a video metadata modification.
type ModifyResult struct {
	// VideoID is the resolved YouTube video ID.
	VideoID string
	// URL is the canonical YouTube watch URL for the modified video.
	URL string
	// UpdatedParts lists the YouTube video resource parts sent to videos.update ("snippet", "status").
	UpdatedParts []string
	// ThumbnailApplied reports whether thumbnails.set was called.
	ThumbnailApplied bool
	// DryRun reports whether execution stopped after printing the dry-run preview JSON.
	DryRun bool
}

// ModifyDryRunPreview is printed as JSON when `youtube modify --dry-run` is active.
type ModifyDryRunPreview struct {
	// VideoID is the resolved target YouTube video ID.
	VideoID string `json:"videoId"`
	// Parts lists the YouTube video resource parts that would be fetched and updated.
	Parts []string `json:"parts,omitempty"`
	// ThumbnailPath is the custom thumbnail image path that would be uploaded via thumbnails.set.
	ThumbnailPath string `json:"thumbnailPath,omitempty"`
	// Video holds the requested snippet and status patch fields.
	Video *ytapi.Video `json:"video,omitempty"`
}

// ModifyServiceFactory builds an authenticated YouTube Data API service for modifications.
type ModifyServiceFactory func(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error)

// Modifier orchestrates validation, existing metadata fetching, and YouTube videos.update calls.
type Modifier struct {
	Now        func() time.Time
	NewService ModifyServiceFactory
}

// NewModifier returns a Modifier wired with production defaults.
func NewModifier() *Modifier {
	return &Modifier{
		Now:        time.Now,
		NewService: defaultModifyServiceFactory,
	}
}

func defaultModifyServiceFactory(ctx context.Context, opts ModifyOptions, stderr io.Writer) (*ytapi.Service, error) {
	return newYouTubeService(ctx, opts.ClientSecretPath, opts.TokenPath, stderr)
}

type validatedModify struct {
	videoID        string
	parts          []string
	hasSnippet     bool
	hasStatus      bool
	title          *string
	description    *string
	tags           *[]string
	categoryID     *string
	language       *string
	audioLanguage  *string
	privacy        *string
	publishAt      *string
	madeForKids    *bool
	syntheticMedia *bool
	embeddable     *bool
	publicStats    *bool
	license        *string
}

// Modify validates modification flags, fetches existing video parts when needed,
// merges requested updates, and applies them via YouTube Data API v3.
func (m *Modifier) Modify(ctx context.Context, opts ModifyOptions, stdout, stderr io.Writer) (ModifyResult, error) {
	if opts.AuthOnly {
		return ModifyResult{}, runAuthOnly(ctx, opts.ClientSecretPath, opts.TokenPath, stderr)
	}

	now := time.Now
	if m.Now != nil {
		now = m.Now
	}

	vm, err := validateModifyOptions(opts, now())
	if err != nil {
		return ModifyResult{}, err
	}

	if opts.DryRun {
		preview := ModifyDryRunPreview{
			VideoID:       vm.videoID,
			Parts:         vm.parts,
			ThumbnailPath: opts.ThumbnailPath,
			Video:         buildModifyPreviewVideo(vm),
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(preview); err != nil {
			return ModifyResult{}, fmt.Errorf("encode dry-run preview: %w", err)
		}
		return ModifyResult{
			VideoID:      vm.videoID,
			UpdatedParts: vm.parts,
			DryRun:       true,
		}, nil
	}

	factory := defaultModifyServiceFactory
	if m.NewService != nil {
		factory = m.NewService
	}
	service, err := factory(ctx, opts, stderr)
	if err != nil {
		return ModifyResult{}, err
	}

	if len(vm.parts) > 0 {
		fmt.Fprintf(stderr, "==> Fetching %s [%s]\n", vm.videoID, strings.Join(vm.parts, ", "))
		listRes, err := service.Videos.List(vm.parts).Id(vm.videoID).Context(ctx).Do()
		if err != nil {
			return ModifyResult{}, wrapPermissionHint("youtube videos.list failed", err)
		}
		if len(listRes.Items) == 0 {
			return ModifyResult{}, fmt.Errorf("video %q not found", vm.videoID)
		}

		patched, err := applyModifyPatch(listRes.Items[0], vm)
		if err != nil {
			return ModifyResult{}, err
		}

		fmt.Fprintf(stderr, "==> Updating %s [%s]\n", vm.videoID, strings.Join(vm.parts, ", "))
		if _, err := service.Videos.Update(vm.parts, patched).Context(ctx).Do(); err != nil {
			return ModifyResult{}, wrapPermissionHint("youtube videos.update failed", err)
		}
	}

	var thumbApplied bool
	if opts.ThumbnailPath != "" {
		if err := uploadThumbnail(ctx, service, vm.videoID, opts.ThumbnailPath); err != nil {
			return ModifyResult{}, fmt.Errorf("setting thumbnail failed: %w", err)
		}
		thumbApplied = true
		fmt.Fprintf(stderr, "    thumbnail applied: %s\n", opts.ThumbnailPath)
	}

	videoURL := VideoURL(vm.videoID, false)
	fmt.Fprintln(stdout, videoURL)
	return ModifyResult{
		VideoID:          vm.videoID,
		URL:              videoURL,
		UpdatedParts:     vm.parts,
		ThumbnailApplied: thumbApplied,
	}, nil
}

// ParseVideoID extracts a YouTube video ID from a bare ID or a YouTube URL
// (watch, youtu.be, shorts, embed, live).
func ParseVideoID(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("missing video ID or URL")
	}

	looksLikeURL := strings.Contains(s, "://") ||
		strings.Contains(strings.ToLower(s), "youtube.com") ||
		strings.Contains(strings.ToLower(s), "youtu.be")

	if !looksLikeURL {
		if strings.ContainsAny(s, " \t\r\n/?&#") {
			return "", fmt.Errorf("invalid video ID %q", raw)
		}
		return s, nil
	}

	parseTarget := s
	if !strings.Contains(parseTarget, "://") {
		parseTarget = "https://" + parseTarget
	}
	u, err := url.Parse(parseTarget)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid YouTube URL %q", raw)
	}

	host := strings.ToLower(u.Hostname())
	var id string
	switch {
	case host == "youtu.be" || strings.HasSuffix(host, ".youtu.be"):
		id = firstPathSegment(u.Path)
	case host == "youtube.com" || strings.HasSuffix(host, ".youtube.com"):
		trimmed := strings.Trim(u.Path, "/")
		switch {
		case trimmed == "watch" || trimmed == "":
			id = strings.TrimSpace(u.Query().Get("v"))
		case strings.HasPrefix(trimmed, "shorts/"):
			id = firstPathSegment(strings.TrimPrefix(trimmed, "shorts/"))
		case strings.HasPrefix(trimmed, "embed/"):
			id = firstPathSegment(strings.TrimPrefix(trimmed, "embed/"))
		case strings.HasPrefix(trimmed, "live/"):
			id = firstPathSegment(strings.TrimPrefix(trimmed, "live/"))
		case strings.HasPrefix(trimmed, "v/"):
			id = firstPathSegment(strings.TrimPrefix(trimmed, "v/"))
		}
	default:
		return "", fmt.Errorf("unsupported YouTube URL host %q", u.Host)
	}

	if id == "" || strings.ContainsAny(id, " \t\r\n/?&#") {
		return "", fmt.Errorf("could not extract video ID from %q", raw)
	}
	return id, nil
}

func firstPathSegment(p string) string {
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return ""
	}
	if idx := strings.IndexByte(trimmed, '/'); idx >= 0 {
		return strings.TrimSpace(trimmed[:idx])
	}
	return strings.TrimSpace(trimmed)
}

func validateModifyOptions(opts ModifyOptions, now time.Time) (validatedModify, error) {
	videoID, err := ParseVideoID(opts.VideoID)
	if err != nil {
		return validatedModify{}, err
	}

	vm := validatedModify{videoID: videoID}

	if opts.Title != nil {
		t := strings.TrimSpace(*opts.Title)
		if err := validateTitle(t); err != nil {
			return validatedModify{}, err
		}
		vm.title = &t
		vm.hasSnippet = true
	}

	if opts.Description != nil && strings.TrimSpace(opts.DescriptionFile) != "" {
		return validatedModify{}, errors.New("cannot combine --description and --description-file")
	}
	if opts.Description != nil {
		d := strings.TrimSpace(*opts.Description)
		if err := validateDescriptionLength(d); err != nil {
			return validatedModify{}, err
		}
		vm.description = &d
		vm.hasSnippet = true
	} else if strings.TrimSpace(opts.DescriptionFile) != "" {
		d, err := resolveDescription("", opts.DescriptionFile)
		if err != nil {
			return validatedModify{}, err
		}
		if err := validateDescriptionLength(d); err != nil {
			return validatedModify{}, err
		}
		vm.description = &d
		vm.hasSnippet = true
	}

	if opts.Tags != nil {
		tags := normalizeTags(*opts.Tags)
		vm.tags = &tags
		vm.hasSnippet = true
	}

	if opts.CategoryID != nil {
		cat := strings.TrimSpace(*opts.CategoryID)
		if cat == "" {
			return validatedModify{}, errors.New("category ID cannot be empty")
		}
		vm.categoryID = &cat
		vm.hasSnippet = true
	}

	if opts.Language != nil {
		lang := strings.TrimSpace(*opts.Language)
		vm.language = &lang
		vm.hasSnippet = true
	}

	if opts.AudioLanguage != nil {
		alang := strings.TrimSpace(*opts.AudioLanguage)
		vm.audioLanguage = &alang
		vm.hasSnippet = true
	}

	if opts.Privacy != nil {
		p, err := validatePrivacy(*opts.Privacy, "")
		if err != nil {
			return validatedModify{}, err
		}
		vm.privacy = &p
		vm.hasStatus = true
	}

	if opts.License != nil {
		lic, err := validateLicense(*opts.License, "")
		if err != nil {
			return validatedModify{}, err
		}
		vm.license = &lic
		vm.hasStatus = true
	}

	if opts.PublishAt != nil {
		rawPub := strings.TrimSpace(*opts.PublishAt)
		if rawPub == "" {
			empty := ""
			vm.publishAt = &empty
		} else {
			effectivePrivacy := "private"
			if vm.privacy != nil {
				effectivePrivacy = *vm.privacy
			}
			formatted, err := validatePublishAt(rawPub, effectivePrivacy, now)
			if err != nil {
				return validatedModify{}, err
			}
			vm.publishAt = &formatted
		}
		vm.hasStatus = true
	}

	if opts.MadeForKids != nil {
		v := *opts.MadeForKids
		vm.madeForKids = &v
		vm.hasStatus = true
	}
	if opts.SyntheticMedia != nil {
		v := *opts.SyntheticMedia
		vm.syntheticMedia = &v
		vm.hasStatus = true
	}
	if opts.Embeddable != nil {
		v := *opts.Embeddable
		vm.embeddable = &v
		vm.hasStatus = true
	}
	if opts.PublicStats != nil {
		v := *opts.PublicStats
		vm.publicStats = &v
		vm.hasStatus = true
	}

	if opts.ThumbnailPath != "" {
		if err := validateThumbnail(opts.ThumbnailPath); err != nil {
			return validatedModify{}, err
		}
	}

	if !vm.hasSnippet && !vm.hasStatus && opts.ThumbnailPath == "" {
		return validatedModify{}, errors.New("no metadata fields specified to modify")
	}

	if vm.hasSnippet {
		vm.parts = append(vm.parts, "snippet")
	}
	if vm.hasStatus {
		vm.parts = append(vm.parts, "status")
	}
	return vm, nil
}

func buildModifyPreviewVideo(vm validatedModify) *ytapi.Video {
	if !vm.hasSnippet && !vm.hasStatus {
		return nil
	}
	video := &ytapi.Video{Id: vm.videoID}
	if vm.hasSnippet {
		sn := &ytapi.VideoSnippet{}
		applySnippetOverrides(sn, vm)
		video.Snippet = sn
	}
	if vm.hasStatus {
		st := &ytapi.VideoStatus{}
		applyStatusOverrides(st, vm)
		video.Status = st
	}
	return video
}

func applyModifyPatch(existing *ytapi.Video, vm validatedModify) (*ytapi.Video, error) {
	video := &ytapi.Video{Id: existing.Id}

	if vm.hasSnippet {
		if existing.Snippet == nil {
			return nil, fmt.Errorf("video %q returned no snippet metadata", existing.Id)
		}
		sn := &ytapi.VideoSnippet{
			Title:                existing.Snippet.Title,
			Description:          existing.Snippet.Description,
			Tags:                 append([]string(nil), existing.Snippet.Tags...),
			CategoryId:           existing.Snippet.CategoryId,
			DefaultLanguage:      existing.Snippet.DefaultLanguage,
			DefaultAudioLanguage: existing.Snippet.DefaultAudioLanguage,
		}
		applySnippetOverrides(sn, vm)
		if err := validateTitle(sn.Title); err != nil {
			return nil, err
		}
		if strings.TrimSpace(sn.CategoryId) == "" {
			sn.CategoryId = defaultCategoryID
		}
		video.Snippet = sn
	}

	if vm.hasStatus {
		if existing.Status == nil {
			return nil, fmt.Errorf("video %q returned no status metadata", existing.Id)
		}
		st := &ytapi.VideoStatus{
			PrivacyStatus:           existing.Status.PrivacyStatus,
			PublishAt:               existing.Status.PublishAt,
			License:                 existing.Status.License,
			SelfDeclaredMadeForKids: existing.Status.SelfDeclaredMadeForKids,
			ContainsSyntheticMedia:  existing.Status.ContainsSyntheticMedia,
			Embeddable:              existing.Status.Embeddable,
			PublicStatsViewable:     existing.Status.PublicStatsViewable,
			ForceSendFields: []string{
				"SelfDeclaredMadeForKids",
				"ContainsSyntheticMedia",
				"Embeddable",
				"PublicStatsViewable",
			},
		}
		if vm.publishAt != nil && *vm.publishAt != "" {
			effectivePrivacy := st.PrivacyStatus
			if vm.privacy != nil {
				effectivePrivacy = *vm.privacy
			}
			if effectivePrivacy != "private" {
				return nil, errors.New("--publish-at requires --privacy private")
			}
		}
		// Clear stale scheduled publishAt when switching away from private.
		if vm.privacy != nil && *vm.privacy != "private" && vm.publishAt == nil && st.PublishAt != "" {
			st.PublishAt = ""
			st.ForceSendFields = append(st.ForceSendFields, "PublishAt")
		}
		applyStatusOverrides(st, vm)
		video.Status = st
	}

	return video, nil
}

func applySnippetOverrides(sn *ytapi.VideoSnippet, vm validatedModify) {
	if vm.title != nil {
		sn.Title = *vm.title
	}
	if vm.description != nil {
		sn.Description = *vm.description
		if sn.Description == "" {
			sn.ForceSendFields = append(sn.ForceSendFields, "Description")
		}
	}
	if vm.tags != nil {
		sn.Tags = append([]string(nil), (*vm.tags)...)
		if len(sn.Tags) == 0 {
			sn.ForceSendFields = append(sn.ForceSendFields, "Tags")
		}
	}
	if vm.categoryID != nil {
		sn.CategoryId = *vm.categoryID
	}
	if vm.language != nil {
		sn.DefaultLanguage = *vm.language
		if sn.DefaultLanguage == "" {
			sn.ForceSendFields = append(sn.ForceSendFields, "DefaultLanguage")
		}
	}
	if vm.audioLanguage != nil {
		sn.DefaultAudioLanguage = *vm.audioLanguage
		if sn.DefaultAudioLanguage == "" {
			sn.ForceSendFields = append(sn.ForceSendFields, "DefaultAudioLanguage")
		}
	}
}

func applyStatusOverrides(st *ytapi.VideoStatus, vm validatedModify) {
	if vm.privacy != nil {
		st.PrivacyStatus = *vm.privacy
	}
	if vm.publishAt != nil {
		st.PublishAt = *vm.publishAt
		if st.PublishAt == "" {
			st.ForceSendFields = append(st.ForceSendFields, "PublishAt")
		}
	}
	if vm.license != nil {
		st.License = *vm.license
	}
	if vm.madeForKids != nil {
		st.SelfDeclaredMadeForKids = *vm.madeForKids
		st.ForceSendFields = appendUniqueField(st.ForceSendFields, "SelfDeclaredMadeForKids")
	}
	if vm.syntheticMedia != nil {
		st.ContainsSyntheticMedia = *vm.syntheticMedia
		st.ForceSendFields = appendUniqueField(st.ForceSendFields, "ContainsSyntheticMedia")
	}
	if vm.embeddable != nil {
		st.Embeddable = *vm.embeddable
		st.ForceSendFields = appendUniqueField(st.ForceSendFields, "Embeddable")
	}
	if vm.publicStats != nil {
		st.PublicStatsViewable = *vm.publicStats
		st.ForceSendFields = appendUniqueField(st.ForceSendFields, "PublicStatsViewable")
	}
}

func appendUniqueField(fields []string, name string) []string {
	for _, f := range fields {
		if f == name {
			return fields
		}
	}
	return append(fields, name)
}

func wrapPermissionHint(prefix string, err error) error {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "insufficientpermissions") || strings.Contains(msg, "insufficient authentication scopes") {
		return fmt.Errorf("%s: %w (hint: re-run with --auth-only to refresh token with full YouTube management scope)", prefix, err)
	}
	return fmt.Errorf("%s: %w", prefix, err)
}
