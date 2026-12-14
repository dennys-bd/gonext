package database

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testThreshold   = 3
	testOpenTimeout = 10 * time.Second
)

var errDial = errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestBreaker() (*Breaker, *fakeClock) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	b := NewBreaker(testThreshold, testOpenTimeout, slog.New(slog.NewTextHandler(io.Discard, nil)))
	b.now = clock.now
	return b, clock
}

type step func(t *testing.T, b *Breaker, c *fakeClock)

func failure(_ *testing.T, b *Breaker, _ *fakeClock)  { b.record(errDial) }
func success(_ *testing.T, b *Breaker, _ *fakeClock)  { b.record(nil) }
func canceled(_ *testing.T, b *Breaker, _ *fakeClock) { b.record(context.Canceled) }

func wait(d time.Duration) step {
	return func(_ *testing.T, _ *Breaker, c *fakeClock) { c.t = c.t.Add(d) }
}

// probe takes the half-open slot and fails the test if it is refused.
func probe(t *testing.T, b *Breaker, _ *fakeClock) {
	t.Helper()
	if !b.allow() {
		t.Fatal("probe refused, want admitted")
	}
}

func repeat(n int, s step) []step {
	steps := make([]step, n)
	for i := range steps {
		steps[i] = s
	}
	return steps
}

func concat(groups ...[]step) []step {
	var all []step
	for _, g := range groups {
		all = append(all, g...)
	}
	return all
}

func TestBreaker_States(t *testing.T) {
	tripped := repeat(testThreshold, failure)
	halfOpen := concat(tripped, []step{wait(testOpenTimeout)})

	tests := []struct {
		name      string
		steps     []step
		wantOpen  bool
		wantAllow bool
	}{
		{"below threshold stays closed", repeat(testThreshold-1, failure), false, true},
		{"threshold opens", tripped, true, false},
		{"success resets the count", []step{failure, failure, success, failure, failure}, false, true},
		{"canceled neither counts nor resets", []step{failure, failure, canceled, failure}, true, false},
		{"canceled alone never opens", repeat(5, canceled), false, true},
		{"open until the timeout", concat(tripped, []step{wait(testOpenTimeout - time.Second)}), true, false},
		{"half-open after the timeout", halfOpen, false, true},
		{"second caller refused while the probe runs", concat(halfOpen, []step{probe}), false, false},
		{"probe success closes", concat(halfOpen, []step{probe, success}), false, true},
		{"probe failure reopens", concat(halfOpen, []step{probe, failure, wait(testOpenTimeout - time.Second)}), true, false},
		{"reopened breaker half-opens again", concat(halfOpen, []step{probe, failure, wait(testOpenTimeout)}), false, true},
		{"canceled probe lets the next caller probe", concat(halfOpen, []step{probe, canceled}), false, true},
		{"late success while open is ignored", concat(tripped, []step{success}), true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, clock := newTestBreaker()
			for _, s := range tt.steps {
				s(t, b, clock)
			}
			if got := b.Open(); got != tt.wantOpen {
				t.Errorf("Open() = %v, want %v", got, tt.wantOpen)
			}
			if got := b.allow(); got != tt.wantAllow {
				t.Errorf("allow() = %v, want %v", got, tt.wantAllow)
			}
		})
	}
}

func TestBreaker_HalfOpenAdmitsOneConcurrentProbe(t *testing.T) {
	b, clock := newTestBreaker()
	for range testThreshold {
		b.record(errDial)
	}
	clock.t = clock.t.Add(testOpenTimeout)

	var admitted atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.allow() {
				admitted.Add(1)
			}
		}()
	}
	wg.Wait()

	if got := admitted.Load(); got != 1 {
		t.Fatalf("admitted %d probes, want 1", got)
	}
}

func TestErrUnavailable_Answers503(t *testing.T) {
	var coded interface{ HTTPStatus() int }
	if !errors.As(ErrUnavailable, &coded) {
		t.Fatal("ErrUnavailable has no HTTPStatus method")
	}
	if got := coded.HTTPStatus(); got != http.StatusServiceUnavailable {
		t.Errorf("HTTPStatus() = %d, want 503", got)
	}
	if got := ErrUnavailable.Error(); got != "database unavailable" {
		t.Errorf("Error() = %q, want %q", got, "database unavailable")
	}
}
