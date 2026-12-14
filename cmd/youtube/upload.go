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

var (
	// UploadOpts holds CLI flags for `vdl youtube upload`.
	UploadOpts ytsvc.UploadOptions
	// DefaultUploader is the YouTube uploader used by UploadCmd (overridable in tests).
	DefaultUploader = ytsvc.NewUploader()
)

// UploadCmd is the second-layer upload verb for YouTube.
var UploadCmd = &cobra.Command{
	Use:   "upload [flags] <video-file>",
	Short: "Upload a video or Short to YouTube with metadata and scheduling",
	Long: `Upload a local video file to YouTube via the YouTube Data API v3 (OAuth 2.0).

Authentication:
  - Client secret defaults to ~/.config/vdl/secrets/youtube_client_secret.json
    (override with --client-secret or VDL_YOUTUBE_CLIENT_SECRET).
  - Token cache defaults to ~/.config/vdl/secrets/youtube_token.json
    (override with --token-file or VDL_YOUTUBE_TOKEN_FILE).
  - Run with --auth-only to complete OAuth 2.0 browser login without uploading.

Shorts & Scheduling:
  - --short appends #Shorts when absent and verifies vertical/square framing
    (width <= height) and duration (<= 180s) using ffprobe.
  - --publish-at schedules automatic publishing (RFC 3339 or local
    'YYYY-MM-DD HH:MM'); must be in the future and requires --privacy private.

` + ytsvc.CategoryHelpBlock() + `

Output contract:
  - On success, stdout prints only the resulting YouTube URL (or dry-run JSON).
  - Progress and errors are written to stderr.`,
	Example: `  # Authorize OAuth 2.0 token without uploading
  vdl youtube upload --auth-only

  # Upload a YouTube Short scheduled for a future local time
  vdl youtube upload --short --title "My Short" --publish-at "2026-12-20 18:00" clip.mp4

  # Upload an unlisted video with description file, tags, and custom thumbnail
  vdl yt upload --title "Demo" --description-file desc.txt --tags "go,cli" --thumbnail cover.png --privacy unlisted video.mp4

  # Validate options and inspect API payload JSON without uploading
  vdl youtube upload --dry-run --short clip.mp4`,
	RunE: func(c *cobra.Command, args []string) error {
		opts := UploadOpts
		if !opts.AuthOnly {
			if len(args) == 0 {
				return c.Help()
			}
			if len(args) > 1 {
				return fmt.Errorf("expected 1 video file, got %d", len(args))
			}
			opts.FilePath = args[0]
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		_, err := DefaultUploader.Upload(ctx, opts, c.OutOrStdout(), c.ErrOrStderr())
		return err
	},
}

func init() {
	f := UploadCmd.Flags()
	f.BoolVar(&UploadOpts.Short, "short", false, "upload as YouTube Short (appends #Shorts if absent and validates vertical/square <= 180s via ffprobe)")
	f.StringVar(&UploadOpts.Title, "title", "", "video title, max 100 chars (defaults to filename without extension)")
	f.StringVarP(&UploadOpts.Description, "description", "d", "", "inline video description, max 5000 chars (mutually exclusive with --description-file)")
	f.StringVar(&UploadOpts.DescriptionFile, "description-file", "", "read video description from UTF-8 file, max 5000 chars (mutually exclusive with --description)")
	f.StringSliceVar(&UploadOpts.Tags, "tags", nil, "comma-separated or repeated keyword tags for video discovery")
	f.StringVar(&UploadOpts.CategoryID, "category", "22", "YouTube video category ID: "+ytsvc.CategoryInlineHelp())
	f.StringVar(&UploadOpts.Language, "language", "", "default metadata language in BCP-47 format (e.g. zh-TW, en)")
	f.StringVar(&UploadOpts.AudioLanguage, "audio-language", "", "default spoken/audio language in BCP-47 format (e.g. zh-TW, en)")
	f.StringVarP(&UploadOpts.Privacy, "privacy", "p", "private", "visibility status: private, unlisted, or public")
	f.StringVar(&UploadOpts.PublishAt, "publish-at", "", "scheduled publish time in future (RFC 3339 or 'YYYY-MM-DD HH:MM' local time; requires --privacy private)")
	f.BoolVar(&UploadOpts.MadeForKids, "made-for-kids", false, "COPPA declaration: mark video as made for kids (selfDeclaredMadeForKids)")
	f.BoolVar(&UploadOpts.SyntheticMedia, "synthetic-media", false, "disclose realistic altered or AI-generated synthetic media (containsSyntheticMedia)")
	f.BoolVar(&UploadOpts.Embeddable, "embeddable", true, "allow embedding on external websites (use --embeddable=false to disable)")
	f.BoolVar(&UploadOpts.PublicStats, "public-stats", true, "show extended video statistics publicly (use --public-stats=false to hide)")
	f.StringVar(&UploadOpts.License, "license", "youtube", "rights license: youtube (Standard YouTube License) or creativeCommon")
	f.BoolVar(&UploadOpts.NotifySubscribers, "notify-subscribers", true, "notify channel subscribers upon publish (use --notify-subscribers=false to suppress)")
	f.StringVar(&UploadOpts.ThumbnailPath, "thumbnail", "", "custom thumbnail image path (.jpg, .jpeg, .png, .gif, .bmp)")
	f.StringVar(&UploadOpts.ClientSecretPath, "client-secret", "", "OAuth 2.0 client_secret.json path (or VDL_YOUTUBE_CLIENT_SECRET; defaults to ~/.config/vdl/secrets/youtube_client_secret.json)")
	f.StringVar(&UploadOpts.TokenPath, "token-file", "", "OAuth 2.0 token cache path (or VDL_YOUTUBE_TOKEN_FILE; defaults to ~/.config/vdl/secrets/youtube_token.json)")
	f.BoolVar(&UploadOpts.AuthOnly, "auth-only", false, "complete/refresh OAuth 2.0 login and exit without requiring <video-file>")
	f.BoolVar(&UploadOpts.DryRun, "dry-run", false, "validate options and Shorts rules, then print upload payload JSON to stdout without uploading")

	cmd.YoutubeCmd.AddCommand(UploadCmd)
}
