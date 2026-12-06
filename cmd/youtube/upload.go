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

Supports YouTube Shorts (--short), full snippet/status metadata, custom
thumbnails (--thumbnail), and scheduled publishing (--publish-at).

On success, stdout prints only the resulting YouTube URL.`,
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
	f.BoolVar(&UploadOpts.Short, "short", false, "upload as YouTube Short (appends #Shorts and validates vertical/square <= 180s)")
	f.StringVar(&UploadOpts.Title, "title", "", "video title (defaults to filename without extension)")
	f.StringVarP(&UploadOpts.Description, "description", "d", "", "video description")
	f.StringVar(&UploadOpts.DescriptionFile, "description-file", "", "read video description from file")
	f.StringSliceVar(&UploadOpts.Tags, "tags", nil, "comma-separated or repeated keyword tags")
	f.StringVar(&UploadOpts.CategoryID, "category", "22", "YouTube category ID (22 = People & Blogs)")
	f.StringVar(&UploadOpts.Language, "language", "", "default metadata language (BCP-47, e.g. zh-TW, en)")
	f.StringVar(&UploadOpts.AudioLanguage, "audio-language", "", "default audio language (BCP-47, e.g. zh-TW, en)")
	f.StringVarP(&UploadOpts.Privacy, "privacy", "p", "private", "privacy status: private, unlisted, or public")
	f.StringVar(&UploadOpts.PublishAt, "publish-at", "", "scheduled publish time (RFC 3339 or 'YYYY-MM-DD HH:MM' local time; requires private)")
	f.BoolVar(&UploadOpts.MadeForKids, "made-for-kids", false, "declare whether the video is made for kids (COPPA)")
	f.BoolVar(&UploadOpts.SyntheticMedia, "synthetic-media", false, "declare that the video contains altered or synthetic media")
	f.BoolVar(&UploadOpts.Embeddable, "embeddable", true, "allow embedding on other websites")
	f.BoolVar(&UploadOpts.PublicStats, "public-stats", true, "show extended video statistics publicly")
	f.StringVar(&UploadOpts.License, "license", "youtube", "video license: youtube or creativeCommon")
	f.BoolVar(&UploadOpts.NotifySubscribers, "notify-subscribers", true, "notify channel subscribers upon publish")
	f.StringVar(&UploadOpts.ThumbnailPath, "thumbnail", "", "path to custom thumbnail image (.jpg, .png, .gif, .bmp)")
	f.StringVar(&UploadOpts.ClientSecretPath, "client-secret", "", "path to OAuth 2.0 client_secret.json (or VDL_YOUTUBE_CLIENT_SECRET)")
	f.StringVar(&UploadOpts.TokenPath, "token-file", "", "path to OAuth 2.0 token cache file (or VDL_YOUTUBE_TOKEN_FILE)")
	f.BoolVar(&UploadOpts.AuthOnly, "auth-only", false, "complete/refresh OAuth 2.0 login and exit without uploading")
	f.BoolVar(&UploadOpts.DryRun, "dry-run", false, "validate options and print upload payload JSON without uploading")

	cmd.YoutubeCmd.AddCommand(UploadCmd)
}
