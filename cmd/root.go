package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/bizshuk/vdl/pkg/config"
	"github.com/bizshuk/vdl/pkg/download"
	"github.com/bizshuk/vdl/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	// Root and persistent flags
	MediaTypeFlag   string
	QualityFlag     int
	CookieBrowser   string
	CookieFile      string
	SleepRequests   float64
	OutputFlag      string
	qualityExplicit bool
	sleepExplicit   bool
)

// RootCmd is the top-level command.
var RootCmd = &cobra.Command{
	Use:   "vdl [flags] <url>...",
	Short: "vdl: Universal video downloader CLI wrapping yt-dlp",
	Long: `vdl downloads video/audio URLs from YouTube, Instagram, TikTok, Twitter/X,
Facebook, Reddit, Vimeo, Bilibili and more at quality tiers 1~5.
Output contract: stdout carries only the resulting file path, progress goes to stderr.`,
	Args:         cobra.ArbitraryArgs, // bare URLs are not subcommands
	SilenceUsage: true,
	PersistentPreRun: func(c *cobra.Command, _ []string) {
		qualityExplicit = c.Flags().Changed("qtype")
		sleepExplicit = c.Flags().Changed("sleep-requests")
	},
	SilenceErrors: true,
	RunE: func(c *cobra.Command, args []string) error {
		if len(args) == 0 {
			return c.Help()
		}
		return RunDownload(args)
	},
}

// downloadCmd handles direct URL arguments when dispatched.
var downloadCmd = &cobra.Command{
	Use:     "download [flags] <url>...",
	Aliases: []string{"fetch"},
	Short:   "Download specified video URLs",
	Hidden:  true,
	RunE: func(c *cobra.Command, args []string) error {
		if len(args) == 0 {
			return c.Help()
		}
		return RunDownload(args)
	},
}

// Execute normalizes single-dash long flags and runs the root command.
func Execute() {
	if len(os.Args) > 1 {
		// Normalize single-dash flags to double-dash for seamless compatibility with ytdl
		for i := 1; i < len(os.Args); i++ {
			arg := os.Args[i]
			if strings.HasPrefix(arg, "-type") && !strings.HasPrefix(arg, "--type") {
				os.Args[i] = "-" + arg
			} else if strings.HasPrefix(arg, "-qtype") && !strings.HasPrefix(arg, "--qtype") {
				os.Args[i] = "-" + arg
			} else if strings.HasPrefix(arg, "-cookies-from") && !strings.HasPrefix(arg, "--cookies-from") {
				os.Args[i] = "-" + arg
			} else if (arg == "-cookies" || strings.HasPrefix(arg, "-cookies=")) && !strings.HasPrefix(arg, "--cookies") {
				os.Args[i] = "-" + arg
			} else if strings.HasPrefix(arg, "-sleep-requests") && !strings.HasPrefix(arg, "--sleep-requests") {
				os.Args[i] = "-" + arg
			} else if arg == "-output" || strings.HasPrefix(arg, "-output=") {
				os.Args[i] = "-" + arg
			}
		}
	}

	if err := RootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "vdl: %v\n", err)
		os.Exit(1)
	}
}

// RunDownload downloads the given URLs using platform detection and services.
func RunDownload(urls []string) error {
	mediaType, err := download.ParseMediaType(MediaTypeFlag)
	if err != nil {
		return err
	}
	if err := download.ValidateQuality(QualityFlag); err != nil {
		return err
	}
	if SleepRequests < 0 {
		return fmt.Errorf("unknown --sleep-requests %g: want >= 0", SleepRequests)
	}
	if CookieFile != "" && CookieBrowser != "" && CookieBrowser != "none" {
		return fmt.Errorf("--cookies and --cookies-from are mutually exclusive")
	}
	if CookieFile != "" {
		if _, err := os.Stat(CookieFile); err != nil {
			return fmt.Errorf("cookie file: %w", err)
		}
	}

	outputDir, err := config.EnsureOutputDir(OutputFlag)
	if err != nil {
		return fmt.Errorf("ensure output directory: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for _, rawURL := range urls {
		p := svc.Detect(rawURL)
		if p == nil {
			return fmt.Errorf("no suitable platform found for URL: %s", rawURL)
		}

		cb := CookieBrowser
		if cb == "none" {
			cb = ""
		}
		if cb == "" && CookieFile == "" && p.NeedsCookies() {
			fmt.Fprintf(os.Stderr, "    hint: %s may need cookies. If download fails, try: --cookies-from chrome or --cookies <file>\n", p.Label())
		}

		quality := svc.EffectiveQuality(p.Name(), QualityFlag, qualityExplicit)
		sleep := svc.EffectiveSleep(p.Name(), SleepRequests, sleepExplicit)

		opts := svc.Options{
			URL:           rawURL,
			Type:          mediaType,
			Quality:       quality,
			OutputDir:     outputDir,
			CookieBrowser: cb,
			CookieFile:    CookieFile,
			SleepRequests: sleep,
		}

		fmt.Fprintf(os.Stderr, "==> %s [%s] [%s %s]\n", rawURL, p.Label(), mediaType, download.Describe(mediaType, quality))
		if err := p.Download(ctx, opts, os.Stdout, os.Stderr); err != nil {
			return err
		}
	}
	return nil
}

func init() {
	RootCmd.SetGlobalNormalizationFunc(normalizeFlags)

	RootCmd.PersistentFlags().StringVarP(&MediaTypeFlag, "type", "t", string(download.TYPE_DEFAULT), "output format: mp3 or mp4")
	RootCmd.PersistentFlags().IntVarP(&QualityFlag, "qtype", "q", download.QUALITY_DEFAULT, "quality tier 1 (lowest) to 5 (highest)")
	RootCmd.PersistentFlags().StringVar(&CookieBrowser, "cookies-from", "", "browser to read cookies from (chrome, firefox, safari, etc.)")
	RootCmd.PersistentFlags().StringVar(&CookieFile, "cookies", "", "Netscape cookie file passed to yt-dlp (alternative to --cookies-from)")
	RootCmd.PersistentFlags().Float64Var(&SleepRequests, "sleep-requests", 0, "seconds to sleep between yt-dlp extractor requests (Instagram defaults to 1 when unset)")
	RootCmd.PersistentFlags().StringVarP(&OutputFlag, "output", "o", "", "download directory, created if absent (default ~/Downloads)")

	RootCmd.AddCommand(downloadCmd)
}

// normalizeFlags allows single-dash long flags (-type, -qtype) to match POSIX style flags.
func normalizeFlags(f *pflag.FlagSet, name string) pflag.NormalizedName {
	switch name {
	case "type":
		return pflag.NormalizedName("type")
	case "qtype":
		return pflag.NormalizedName("qtype")
	case "cookies-from":
		return pflag.NormalizedName("cookies-from")
	case "cookies":
		return pflag.NormalizedName("cookies")
	case "sleep-requests":
		return pflag.NormalizedName("sleep-requests")
	}
	return pflag.NormalizedName(name)
}
