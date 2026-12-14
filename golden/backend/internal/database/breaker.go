package database

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

type unavailableError struct{}

func (unavailableError) Error() string   { return "database unavailable" }
func (unavailableError) HTTPStatus() int { return http.StatusServiceUnavailable }

// ErrUnavailable is returned by every database call while the breaker is
// open; httpx answers it with 503 through its HTTPStatus method.
var ErrUnavailable error = unavailableError{}

// Breaker trips after threshold consecutive connection failures and rejects
// calls with ErrUnavailable for openTimeout, then lets one probe through.
type Breaker struct {
	threshold   int
	openTimeout time.Duration
	logger      *slog.Logger
	now         func() time.Time

	mu       sync.Mutex
	failures int
	openedAt time.Time // zero while closed
	probing  bool
}

// NewBreaker returns a closed Breaker that logs its state changes to logger.
func NewBreaker(threshold int, openTimeout time.Duration, logger *slog.Logger) *Breaker {
	return &Breaker{threshold: threshold, openTimeout: openTimeout, logger: logger, now: time.Now}
}

// Open reports whether calls are being rejected; it turns false once the open
// timeout has elapsed, while the breaker waits for a probe.
func (b *Breaker) Open() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rejecting()
}

func (b *Breaker) rejecting() bool {
	return !b.openedAt.IsZero() && b.now().Sub(b.openedAt) < b.openTimeout
}

func (b *Breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.openedAt.IsZero() {
		return true
	}
	if b.rejecting() || b.probing {
		return false
	}
	b.probing = true
	b.logger.Info("database breaker half-open, probing")
	return true
}

func (b *Breaker) record(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.openedAt.IsZero() {
		b.recordProbe(err)
		return
	}
	switch {
	case errors.Is(err, context.Canceled):
	case err != nil:
		b.failures++
		if b.failures >= b.threshold {
			b.openedAt = b.now()
			b.logger.Warn("database breaker opened", "failures", b.failures, "open_timeout", b.openTimeout, "error", err)
		}
	default:
		b.failures = 0
	}
}

// recordProbe ignores results of calls admitted before the breaker opened:
// only the half-open probe decides whether it closes.
func (b *Breaker) recordProbe(err error) {
	if !b.probing {
		return
	}
	b.probing = false
	switch {
	case errors.Is(err, context.Canceled):
	case err != nil:
		b.openedAt = b.now()
		b.logger.Warn("database breaker reopened", "open_timeout", b.openTimeout, "error", err)
	default:
		b.failures, b.openedAt = 0, time.Time{}
		b.logger.Info("database breaker closed")
	}
}
