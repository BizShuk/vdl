package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/bizshuk/vdl/pkg/config"
	"github.com/bizshuk/vdl/pkg/recognize"
	"github.com/spf13/cobra"
)

var (
	MusicUseAPI       bool
	MusicAPIProvider  string
	MusicAcoustIDKey  string
	MusicGlobalQPS    float64
	DefaultRecognizer = recognize.NewRecognizer()
)

// MusicRecognitionCmd identifies song names from audio/video files in layers:
// local ID3 tags (ffprobe), AcoustID + MusicBrainz (fpcalc), and optional
// commercial fingerprint APIs (--api).
var MusicRecognitionCmd = &cobra.Command{
	Use:     "music-recognition [flags] <file-or-dir>...",
	Aliases: []string{"mr"},
	Short:   "Identify song names from audio/video files (ID3 -> AcoustID -> optional API)",
	Long: `Identify song names from one or more audio/video files or directories in cost order:
  1. Local ID3 / container tags via ffprobe ($0)
  2. AcoustID + MusicBrainz audio fingerprint via fpcalc ($0, global QPS limited)
  3. Commercial fingerprint API (AudD / ACRCloud) when --api is passed

Results are printed as: original -> new (by method)`,
	RunE: func(c *cobra.Command, args []string) error {
		if len(args) == 0 {
			return c.Help()
		}

		files, err := recognize.ExpandInputs(args)
		if err != nil {
			return err
		}

		acoustIDKey := MusicAcoustIDKey
		if acoustIDKey == "" {
			acoustIDKey = config.GetSetting("ACOUSTID_API_KEY")
		}

		opts := recognize.Options{
			AcoustIDKey:          acoustIDKey,
			UseCommercialAPI:     MusicUseAPI,
			CommercialProvider:   MusicAPIProvider,
			AudDToken:            config.GetSetting("AUDD_API_TOKEN"),
			ACRCloudHost:         config.GetSetting("ACRCLOUD_HOST"),
			ACRCloudAccessKey:    config.GetSetting("ACRCLOUD_ACCESS_KEY"),
			ACRCloudAccessSecret: config.GetSetting("ACRCLOUD_ACCESS_SECRET"),
			QPS:                  MusicGlobalQPS,
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		results, err := DefaultRecognizer.RecognizeFiles(ctx, files, opts, c.ErrOrStderr())
		if err != nil {
			return err
		}

		var failed int
		for _, res := range results {
			fmt.Fprintln(c.OutOrStdout(), res.FormatLine())
			if res.Error != nil {
				failed++
			}
		}
		if failed > 0 {
			return fmt.Errorf("%d file(s) failed recognition", failed)
		}
		return nil
	},
}

func init() {
	MusicRecognitionCmd.Flags().BoolVar(&MusicUseAPI, "api", false, "enable commercial fingerprint API fallback (AudD / ACRCloud)")
	MusicRecognitionCmd.Flags().StringVar(&MusicAPIProvider, "api-provider", recognize.ProviderAuto, "commercial API provider when --api is set: auto, audd, or acrcloud")
	MusicRecognitionCmd.Flags().StringVar(&MusicAcoustIDKey, "acoustid-key", "", "AcoustID API key (defaults to ACOUSTID_API_KEY)")
	MusicRecognitionCmd.Flags().Float64Var(&MusicGlobalQPS, "qps", 2.0, "global max requests per second across external recognition APIs")

	RootCmd.AddCommand(MusicRecognitionCmd)
}
