// Package svc defines platform services, settings, and the registry.
package svc

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/bizshuk/vdl/pkg/download"
)

// Options holds common download parameters passed to platform services.
type Options struct {
	URL           string
	Type          download.MediaType
	Quality       int
	OutputDir     string
	CookieBrowser string
	CookieFile    string
	// SleepRequests is seconds between yt-dlp extractor requests. Zero omits the flag.
	SleepRequests float64
}

// InstagramSleepDefault is applied when Instagram is detected and --sleep-requests was not set.
const InstagramSleepDefault = 1.0

// EffectiveQuality returns the tier actually sent to yt-dlp.
// Instagram clips are short, so an unset -qtype uses the uncapped tier.
func EffectiveQuality(platform string, tier int, explicit bool) int {
	if !explicit && platform == "instagram" {
		return download.QUALITY_MAX
	}
	return tier
}

// EffectiveSleep returns seconds between extractor requests.
// Instagram gets InstagramSleepDefault when the flag was not set.
func EffectiveSleep(platform string, seconds float64, explicit bool) float64 {
	if !explicit && platform == "instagram" {
		return InstagramSleepDefault
	}
	return seconds
}

// YtdlpExtra appends cookie-file and sleep flags after a platform's browser-cookie args.
func (o Options) YtdlpExtra(browserArgs []string) []string {
	args := append([]string{}, browserArgs...)
	if o.CookieFile != "" {
		args = append(args, "--cookies", o.CookieFile)
	}
	if o.SleepRequests > 0 {
		args = append(args, "--sleep-requests", fmt.Sprintf("%g", o.SleepRequests))
	}
	return args
}

// Platform defines the capabilities and settings of a video source site.
type Platform interface {
	Name() string
	Label() string
	Match(rawURL string) bool
	NeedsCookies() bool
	DefaultCookieBrowser() string
	ExtraArgs(cookieBrowser string) []string
	Download(ctx context.Context, opts Options, stdout, stderr io.Writer) error
}

var (
	registryMu sync.RWMutex
	platforms  = make(map[string]Platform)
	order      []string
)

// Register registers a platform service. It panics on duplicate names.
func Register(p Platform) {
	registryMu.Lock()
	defer registryMu.Unlock()

	name := p.Name()
	if _, exists := platforms[name]; exists {
		panic(fmt.Sprintf("svc: platform %q already registered", name))
	}
	platforms[name] = p
	order = append(order, name)
}

// Get returns the registered platform by name.
func Get(name string) (Platform, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	p, ok := platforms[name]
	return p, ok
}

// All returns all registered platforms in registration order.
func All() []Platform {
	registryMu.RLock()
	defer registryMu.RUnlock()
	list := make([]Platform, 0, len(order))
	for _, name := range order {
		list = append(list, platforms[name])
	}
	return list
}

// Detect matches a URL to a registered platform.
// If no specific platform matches, it returns the generic platform or nil.
func Detect(rawURL string) Platform {
	registryMu.RLock()
	defer registryMu.RUnlock()

	var generic Platform
	for _, name := range order {
		p := platforms[name]
		if name == "generic" {
			generic = p
			continue
		}
		if p.Match(rawURL) {
			return p
		}
	}
	if generic != nil && generic.Match(rawURL) {
		return generic
	}
	return generic
}
