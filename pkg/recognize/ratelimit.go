// Package recognize identifies song names from audio and video files in
// cost-ordered layers: local ID3 tags (ffprobe), AcoustID + MusicBrainz
// fingerprints (fpcalc), and optional commercial fingerprint APIs (AudD / ACRCloud).
package recognize

import (
	"context"
	"sync"
	"time"
)

const defaultQPS = 2.0

// Limiter enforces a global QPS ceiling across concurrent callers by spacing
// permits at a fixed minimum interval.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

// NewLimiter returns a Limiter allowing at most qps requests per second globally.
// Non-positive values fall back to the default QPS (2.0).
func NewLimiter(qps float64) *Limiter {
	if qps <= 0 {
		qps = defaultQPS
	}
	interval := time.Duration(float64(time.Second) / qps)
	if interval < time.Millisecond {
		interval = time.Millisecond
	}
	return &Limiter{interval: interval}
}

// Wait blocks until the caller receives a rate-limit permit or ctx is canceled.
func (l *Limiter) Wait(ctx context.Context) error {
	if l == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	l.mu.Lock()
	now := time.Now()
	var wait time.Duration
	if l.next.IsZero() || !now.Before(l.next) {
		l.next = now.Add(l.interval)
	} else {
		wait = l.next.Sub(now)
		l.next = l.next.Add(l.interval)
	}
	l.mu.Unlock()

	if wait <= 0 {
		return nil
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
