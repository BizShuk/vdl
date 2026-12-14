package youtube

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/bizshuk/vdl/cmd"
	ytsvc "github.com/bizshuk/vdl/svc/youtube"
	"github.com/spf13/cobra"
)

type modifyFlagValues struct {
	title            string
	description      string
	descriptionFile  string
	tags             []string
	categoryID       string
	language         string
	audioLanguage    string
	privacy          string
	publishAt        string
	madeForKids      bool
	syntheticMedia   bool
	embeddable       bool
	publicStats      bool
	license          string
	thumbnailPath    string
	clientSecretPath string
	tokenPath        string
	authOnly         bool
	dryRun           bool
}

var (
	// ModifyOpts holds explicit metadata overrides for `vdl youtube modify`.
	ModifyOpts ytsvc.ModifyOptions
	// DefaultModifier is the YouTube modifier used by ModifyCmd (overridable in tests).
	DefaultModifier = ytsvc.NewModifier()

	modifyFlags modifyFlagValues
)

// ModifyCmd is the second-layer modify verb for YouTube video metadata.
var ModifyCmd = &cobra.Command{
	Use:   "modify [flags] <video-id-or-url>",
	Short: "Modify metadata, privacy, schedule, or thumbnail of an existing YouTube video",
	Long: `Modify metadata for an existing YouTube video or Short via the YouTube Data API v3.

Only the flags you pass are modified; all other snippet and status fields on
YouTube are fetched first via videos.list and preserved as-is.

Target Video:
  - Accepts a bare video ID (e.g. dQw4w9WgXcQ) or a YouTube URL
    (youtube.com/watch?v=..., youtu.be/..., youtube.com/shorts/...).

Authentication:
  - Client secret defaults to ~/.config/vdl/secrets/youtube_client_secret.json
    (override with --client-secret or VDL_YOUTUBE_CLIENT_SECRET).
  - Token cache defaults to ~/.config/vdl/secrets/youtube_token.json
    (override with --token-file or VDL_YOUTUBE_TOKEN_FILE).
  - Requires full YouTube management scope; if an older upload-only token fails
    with insufficient permissions, run --auth-only to re-authorize.

Clearing & Scheduling:
  - Pass an empty value to clear optional fields: --description "", --tags "",
    --language "", --audio-language "", or --publish-at "".
  - Setting a non-empty --publish-at requires future time (RFC 3339 or local
    'YYYY-MM-DD HH:MM') and effective privacy 'private'.

` + ytsvc.CategoryHelpBlock() + `

Output contract:
  - On success, stdout prints only the canonical YouTube URL (or dry-run JSON).
  - Progress and errors are written to stderr.`,
	Example: `  # Update only the title and tags of a video (preserving description and privacy)
  vdl youtube modify --title "Updated Title" --tags "go,cli,vdl" dQw4w9WgXcQ

  # Switch a YouTube Short to public using its URL
  vdl yt modify --privacy public https://youtube.com/shorts/abc123XYZ

  # Update description from file and replace thumbnail
  vdl youtube modify --description-file desc.txt --thumbnail cover.png dQw4w9WgXcQ

  # Schedule a private video and preview the patch payload without calling API
  vdl youtube modify --dry-run --privacy private --publish-at "2026-12-20 18:00" dQw4w9WgXcQ`,
	RunE: func(c *cobra.Command, args []string) error {
		opts := collectModifyOptions(c)
		if !opts.AuthOnly {
			if len(args) == 0 {
				return c.Help()
			}
			if len(args) > 1 {
				return fmt.Errorf("expected 1 video ID or URL, got %d", len(args))
			}
			opts.VideoID = args[0]
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		_, err := DefaultModifier.Modify(ctx, opts, c.OutOrStdout(), c.ErrOrStderr())
		return err
	},
}

func collectModifyOptions(c *cobra.Command) ytsvc.ModifyOptions {
	opts := ModifyOpts
	f := c.Flags()

	if f.Changed("title") {
		v := modifyFlags.title
		opts.Title = &v
	}
	if f.Changed("description") {
		v := modifyFlags.description
		opts.Description = &v
	}
	if f.Changed("description-file") {
		opts.DescriptionFile = modifyFlags.descriptionFile
	}
	if f.Changed("tags") {
		tags := append([]string(nil), modifyFlags.tags...)
		opts.Tags = &tags
	}
	if f.Changed("category") {
		v := modifyFlags.categoryID
		opts.CategoryID = &v
	}
	if f.Changed("language") {
		v := modifyFlags.language
		opts.Language = &v
	}
	if f.Changed("audio-language") {
		v := modifyFlags.audioLanguage
		opts.AudioLanguage = &v
	}
	if f.Changed("privacy") {
		v := modifyFlags.privacy
		opts.Privacy = &v
	}
	if f.Changed("publish-at") {
		v := modifyFlags.publishAt
		opts.PublishAt = &v
	}
	if f.Changed("made-for-kids") {
		v := modifyFlags.madeForKids
		opts.MadeForKids = &v
	}
	if f.Changed("synthetic-media") {
		v := modifyFlags.syntheticMedia
		opts.SyntheticMedia = &v
	}
	if f.Changed("embeddable") {
		v := modifyFlags.embeddable
		opts.Embeddable = &v
	}
	if f.Changed("public-stats") {
		v := modifyFlags.publicStats
		opts.PublicStats = &v
	}
	if f.Changed("license") {
		v := modifyFlags.license
		opts.License = &v
	}
	if f.Changed("thumbnail") {
		opts.ThumbnailPath = modifyFlags.thumbnailPath
	}
	if f.Changed("client-secret") {
		opts.ClientSecretPath = modifyFlags.clientSecretPath
	}
	if f.Changed("token-file") {
		opts.TokenPath = modifyFlags.tokenPath
	}
	if f.Changed("auth-only") {
		opts.AuthOnly = modifyFlags.authOnly
	}
	if f.Changed("dry-run") {
		opts.DryRun = modifyFlags.dryRun
	}
	return opts
}

func init() {
	f := ModifyCmd.Flags()
	f.StringVar(&modifyFlags.title, "title", "", "new video title, max 100 chars")
	f.StringVarP(&modifyFlags.description, "description", "d", "", "new inline video description, max 5000 chars (pass \"\" to clear; mutually exclusive with --description-file)")
	f.StringVar(&modifyFlags.descriptionFile, "description-file", "", "read new video description from UTF-8 file, max 5000 chars (mutually exclusive with --description)")
	f.StringSliceVar(&modifyFlags.tags, "tags", nil, "replace keyword tags (comma-separated or repeated; pass \"\" to clear)")
	f.StringVar(&modifyFlags.categoryID, "category", "", "new YouTube video category ID: "+ytsvc.CategoryInlineHelp())
	f.StringVar(&modifyFlags.language, "language", "", "new default metadata language in BCP-47 format (e.g. zh-TW, en; pass \"\" to clear)")
	f.StringVar(&modifyFlags.audioLanguage, "audio-language", "", "new default spoken/audio language in BCP-47 format (e.g. zh-TW, en; pass \"\" to clear)")
	f.StringVarP(&modifyFlags.privacy, "privacy", "p", "", "new visibility status: private, unlisted, or public")
	f.StringVar(&modifyFlags.publishAt, "publish-at", "", "new scheduled publish time in future (RFC 3339 or 'YYYY-MM-DD HH:MM' local time; requires private; pass \"\" to clear)")
	f.BoolVar(&modifyFlags.madeForKids, "made-for-kids", false, "update COPPA made-for-kids declaration (use --made-for-kids=false to unset)")
	f.BoolVar(&modifyFlags.syntheticMedia, "synthetic-media", false, "update altered/synthetic media disclosure (use --synthetic-media=false to unset)")
	f.BoolVar(&modifyFlags.embeddable, "embeddable", true, "update external embedding permission (use --embeddable=false to disable)")
	f.BoolVar(&modifyFlags.publicStats, "public-stats", true, "update public visibility of extended statistics (use --public-stats=false to hide)")
	f.StringVar(&modifyFlags.license, "license", "", "new rights license: youtube (Standard YouTube License) or creativeCommon")
	f.StringVar(&modifyFlags.thumbnailPath, "thumbnail", "", "replacement custom thumbnail image path (.jpg, .jpeg, .png, .gif, .bmp)")
	f.StringVar(&modifyFlags.clientSecretPath, "client-secret", "", "OAuth 2.0 client_secret.json path (or VDL_YOUTUBE_CLIENT_SECRET; defaults to ~/.config/vdl/secrets/youtube_client_secret.json)")
	f.StringVar(&modifyFlags.tokenPath, "token-file", "", "OAuth 2.0 token cache path (or VDL_YOUTUBE_TOKEN_FILE; defaults to ~/.config/vdl/secrets/youtube_token.json)")
	f.BoolVar(&modifyFlags.authOnly, "auth-only", false, "complete/refresh OAuth 2.0 login and exit without requiring <video-id-or-url>")
	f.BoolVar(&modifyFlags.dryRun, "dry-run", false, "validate options locally and print update payload JSON to stdout without calling YouTube API")

	cmd.YoutubeCmd.AddCommand(ModifyCmd)
}
