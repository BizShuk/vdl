package recognize

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	ProviderAuto     = "auto"
	ProviderAudD     = "audd"
	ProviderACRCloud = "acrcloud"

	defaultWorkers = 4
)

var supportedMediaExts = map[string]bool{
	".mp3":  true,
	".m4a":  true,
	".flac": true,
	".wav":  true,
	".ogg":  true,
	".opus": true,
	".aac":  true,
	".wma":  true,
	".alac": true,
	".aiff": true,
	".mp4":  true,
	".m4v":  true,
	".mkv":  true,
	".webm": true,
	".mov":  true,
}

// Options configures a batch music-recognition run.
type Options struct {
	AcoustIDKey          string
	UseCommercialAPI     bool
	CommercialProvider   string
	AudDToken            string
	ACRCloudHost         string
	ACRCloudAccessKey    string
	ACRCloudAccessSecret string
	QPS                  float64
	Workers              int
}

// Validate checks Options and returns an actionable error on invalid values or missing commercial credentials.
func (o Options) Validate() error {
	if o.QPS < 0 {
		return fmt.Errorf("qps must be positive, got %v", o.QPS)
	}
	provider := strings.ToLower(strings.TrimSpace(o.CommercialProvider))
	switch provider {
	case "", ProviderAuto, ProviderAudD, ProviderACRCloud:
	default:
		return fmt.Errorf("unsupported api-provider %q (want auto, audd, or acrcloud)", o.CommercialProvider)
	}
	if o.UseCommercialAPI {
		if _, err := o.resolveCommercialProvider(); err != nil {
			return err
		}
	}
	return nil
}

func (o Options) effectiveQPS() float64 {
	if o.QPS <= 0 {
		return defaultQPS
	}
	return o.QPS
}

func (o Options) hasACRCloudCreds() bool {
	return strings.TrimSpace(o.ACRCloudHost) != "" &&
		strings.TrimSpace(o.ACRCloudAccessKey) != "" &&
		strings.TrimSpace(o.ACRCloudAccessSecret) != ""
}

func (o Options) resolveCommercialProvider() (string, error) {
	provider := strings.ToLower(strings.TrimSpace(o.CommercialProvider))
	if provider == "" {
		provider = ProviderAuto
	}
	switch provider {
	case ProviderAudD:
		if strings.TrimSpace(o.AudDToken) == "" {
			return "", fmt.Errorf("--api-provider audd requires AUDD_API_TOKEN (set env or ~/.config/vdl/.env)")
		}
		return ProviderAudD, nil
	case ProviderACRCloud:
		if !o.hasACRCloudCreds() {
			return "", fmt.Errorf("--api-provider acrcloud requires ACRCLOUD_HOST, ACRCLOUD_ACCESS_KEY, and ACRCLOUD_ACCESS_SECRET")
		}
		return ProviderACRCloud, nil
	default:
		if strings.TrimSpace(o.AudDToken) != "" {
			return ProviderAudD, nil
		}
		if o.hasACRCloudCreds() {
			return ProviderACRCloud, nil
		}
		return "", fmt.Errorf("--api requires AUDD_API_TOKEN or ACRCLOUD_HOST/ACRCLOUD_ACCESS_KEY/ACRCLOUD_ACCESS_SECRET (set env or ~/.config/vdl/.env)")
	}
}

// Result captures the recognition outcome for one input file.
type Result struct {
	Original string
	Artist   string
	Title    string
	New      string
	Method   string
	Tried    []string
	Error    error
}

// FormatLine formats Result as `original -> new (by method)`.
func (r Result) FormatLine() string {
	if r.Error != nil {
		return fmt.Sprintf("%s -> error: %v", r.Original, r.Error)
	}
	if r.New != "" {
		return fmt.Sprintf("%s -> %s (by %s)", r.Original, r.New, r.Method)
	}
	if len(r.Tried) > 0 {
		return fmt.Sprintf("%s -> unrecognized (tried: %s)", r.Original, strings.Join(r.Tried, ", "))
	}
	return fmt.Sprintf("%s -> unrecognized", r.Original)
}

// FormatSongName formats artist and title into a single clean display string.
func FormatSongName(artist, title string) string {
	cleanTitle := sanitizeSingleLine(title)
	cleanArtist := sanitizeSingleLine(artist)
	if cleanTitle == "" {
		return ""
	}
	if cleanArtist != "" {
		return cleanArtist + " - " + cleanTitle
	}
	return cleanTitle
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// NewHTTPClient returns a dedicated HTTP client with timeouts and connection pooling.
func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, body)
	_ = body.Close()
}

// ExpandInputs resolves file and directory paths into a deduplicated list of files.
func ExpandInputs(inputs []string) ([]string, error) {
	if len(inputs) == 0 {
		return nil, fmt.Errorf("no input files or directories provided")
	}

	seen := make(map[string]bool)
	var files []string

	addFile := func(p string) {
		cleaned := filepath.Clean(p)
		if !seen[cleaned] {
			seen[cleaned] = true
			files = append(files, p)
		}
	}

	for _, input := range inputs {
		info, err := os.Stat(input)
		if err != nil {
			return nil, fmt.Errorf("input %q: %w", input, err)
		}
		if !info.IsDir() {
			addFile(input)
			continue
		}

		var dirCount int
		err = filepath.WalkDir(input, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			if supportedMediaExts[strings.ToLower(filepath.Ext(d.Name()))] {
				addFile(path)
				dirCount++
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("scan directory %q: %w", input, err)
		}
		if dirCount == 0 {
			return nil, fmt.Errorf("no supported audio/video files found in %q", input)
		}
	}

	return files, nil
}

// Recognizer orchestrates layered music recognition with injectable providers for testing.
type Recognizer struct {
	HTTPClient       *http.Client
	ProbeID3         func(ctx context.Context, file string) (artist, title string, err error)
	Fingerprint      func(ctx context.Context, file string) (duration float64, fingerprint string, err error)
	ExtractSnippet   func(ctx context.Context, file string, durationHint float64) (string, func(), error)
	AcoustIDURL      string
	MusicBrainzURL   string
	AudDURL          string
	ACRCloudEndpoint string
}

// NewRecognizer returns a Recognizer wired with production tools and endpoints.
func NewRecognizer() *Recognizer {
	return &Recognizer{
		HTTPClient:     NewHTTPClient(),
		ProbeID3:       ProbeID3,
		Fingerprint:    Fingerprint,
		ExtractSnippet: ExtractSnippet,
		AcoustIDURL:    defaultAcoustIDURL,
		MusicBrainzURL: defaultMusicBrainz,
		AudDURL:        defaultAudDURL,
	}
}

// RecognizeFiles runs layered music recognition across all files under a single
// global QPS limiter shared by all workers and external API calls.
func (r *Recognizer) RecognizeFiles(ctx context.Context, files []string, opts Options, stderr io.Writer) ([]Result, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, nil
	}

	qps := opts.effectiveQPS()
	globalLimiter := NewLimiter(qps)
	mbLimiter := NewLimiter(math.Min(qps, 1.0))

	workers := opts.Workers
	if workers <= 0 {
		workers = defaultWorkers
	}
	if workers > len(files) {
		workers = len(files)
	}

	results := make([]Result, len(files))
	jobs := make(chan int, len(files))
	for i := range files {
		jobs <- i
	}
	close(jobs)

	var (
		wg            sync.WaitGroup
		logMu         sync.Mutex
		warnMissingID sync.Once
	)

	logf := func(format string, args ...any) {
		if stderr == nil {
			return
		}
		logMu.Lock()
		defer logMu.Unlock()
		fmt.Fprintf(stderr, format, args...)
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					results[idx] = Result{Original: files[idx], Error: ctx.Err()}
					continue
				}
				res := r.recognizeOne(ctx, files[idx], opts, globalLimiter, mbLimiter, &warnMissingID, logf)
				results[idx] = res
				if res.New != "" {
					logf("==> %s: %s (%s)\n", res.Original, res.New, res.Method)
				} else if res.Error != nil {
					logf("==> %s: error: %v\n", res.Original, res.Error)
				} else {
					logf("==> %s: unrecognized\n", res.Original)
				}
			}
		}()
	}
	wg.Wait()

	return results, nil
}

func (r *Recognizer) recognizeOne(
	ctx context.Context,
	file string,
	opts Options,
	globalLimiter, mbLimiter *Limiter,
	warnMissingID *sync.Once,
	logf func(string, ...any),
) Result {
	res := Result{Original: file}

	// Layer 1: Local ID3 / container metadata via ffprobe ($0)
	res.Tried = append(res.Tried, "id3")
	artist, title, err := r.ProbeID3(ctx, file)
	if err != nil {
		res.Error = err
		return res
	}
	if title != "" {
		res.Artist = artist
		res.Title = title
		res.New = FormatSongName(artist, title)
		res.Method = "id3"
		return res
	}

	// Layer 2: AcoustID + MusicBrainz via fpcalc ($0, global QPS limited)
	var durationHint float64
	if strings.TrimSpace(opts.AcoustIDKey) == "" {
		warnMissingID.Do(func() {
			logf("    warning: %v\n", ErrMissingAcoustIDKey)
		})
		if !opts.UseCommercialAPI {
			res.Error = ErrMissingAcoustIDKey
			return res
		}
	} else {
		res.Tried = append(res.Tried, "acoustid")
		dur, fp, fpErr := r.Fingerprint(ctx, file)
		if fpErr != nil {
			res.Error = fpErr
			return res
		}
		durationHint = dur

		match, acErr := LookupAcoustID(ctx, r.HTTPClient, globalLimiter, r.AcoustIDURL, opts.AcoustIDKey, dur, fp)
		if acErr != nil {
			res.Error = acErr
			return res
		}
		if match.Found {
			res.Artist = match.Artist
			res.Title = match.Title
			res.New = FormatSongName(match.Artist, match.Title)
			res.Method = "acoustid"
			return res
		}
		if match.RecordingID != "" {
			res.Tried = append(res.Tried, "musicbrainz")
			mbArtist, mbTitle, mbErr := LookupMusicBrainz(ctx, r.HTTPClient, globalLimiter, mbLimiter, r.MusicBrainzURL, match.RecordingID)
			if mbErr != nil {
				res.Error = mbErr
				return res
			}
			if mbTitle != "" {
				res.Artist = mbArtist
				res.Title = mbTitle
				res.New = FormatSongName(mbArtist, mbTitle)
				res.Method = "musicbrainz"
				return res
			}
		}
	}

	// Layer 3: Commercial fingerprint API (only when --api is enabled)
	if !opts.UseCommercialAPI {
		return res
	}

	provider, err := opts.resolveCommercialProvider()
	if err != nil {
		res.Error = err
		return res
	}

	snippetPath, cleanup, err := r.ExtractSnippet(ctx, file, durationHint)
	if err != nil {
		res.Error = err
		return res
	}
	defer cleanup()

	res.Tried = append(res.Tried, provider)
	switch provider {
	case ProviderAudD:
		artist, title, err = LookupAudD(ctx, r.HTTPClient, globalLimiter, r.AudDURL, opts.AudDToken, snippetPath)
	case ProviderACRCloud:
		endpoint := r.ACRCloudEndpoint
		if endpoint == "" {
			endpoint = opts.ACRCloudHost
		}
		artist, title, err = LookupACRCloud(ctx, r.HTTPClient, globalLimiter, endpoint, opts.ACRCloudAccessKey, opts.ACRCloudAccessSecret, snippetPath)
	}
	if err != nil {
		res.Error = err
		return res
	}
	if title != "" {
		res.Artist = artist
		res.Title = title
		res.New = FormatSongName(artist, title)
		res.Method = provider
	}
	return res
}
