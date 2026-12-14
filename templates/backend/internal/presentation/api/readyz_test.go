package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"
)

const testReadyzTTL = time.Hour

// fakePinger counts pings and returns the current err, after an optional delay.
type fakePinger struct {
	mu    sync.Mutex
	err   error
	delay time.Duration
	calls atomic.Int32
}

func (f *fakePinger) PingContext(context.Context) error {
	f.calls.Add(1)
	time.Sleep(f.delay)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

func (f *fakePinger) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

// fakeBreaker reports a fixed state.
type fakeBreaker struct{ open bool }

func (f fakeBreaker) Open() bool { return f.open }

func newReadyzAPI(t *testing.T, p pinger, ttl time.Duration) humatest.TestAPI {
	t.Helper()
	return newReadyzAPIWithBreaker(t, p, fakeBreaker{}, ttl)
}

func newReadyzAPIWithBreaker(t *testing.T, p pinger, b breakerState, ttl time.Duration) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t)
	RegisterReadyz(api, p, b, ttl, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return api
}

func TestReadyz_OK(t *testing.T) {
	api := newReadyzAPI(t, &fakePinger{}, testReadyzTTL)

	resp := api.Get("/readyz")
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.Code)
	}
	if !strings.Contains(resp.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected body: %s", resp.Body.String())
	}
}

func TestReadyz_Unavailable(t *testing.T) {
	api := newReadyzAPI(t, &fakePinger{err: errors.New("connection refused")}, testReadyzTTL)

	resp := api.Get("/readyz")
	if resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", resp.Code)
	}
	if !strings.Contains(resp.Body.String(), `"status":"unavailable"`) {
		t.Fatalf("unexpected body: %s", resp.Body.String())
	}
}

func TestReadyz_PingsOnceWithinTTL(t *testing.T) {
	p := &fakePinger{}
	api := newReadyzAPI(t, p, testReadyzTTL)

	for i := 0; i < 5; i++ {
		if resp := api.Get("/readyz"); resp.Code != http.StatusOK {
			t.Fatalf("probe %d: expected 200, got %d", i, resp.Code)
		}
	}
	if got := p.calls.Load(); got != 1 {
		t.Fatalf("expected 1 ping, got %d", got)
	}
}

func TestReadyz_PingsAgainAfterTTL(t *testing.T) {
	p := &fakePinger{}
	api := newReadyzAPI(t, p, 20*time.Millisecond)

	api.Get("/readyz")
	time.Sleep(40 * time.Millisecond)
	api.Get("/readyz")

	if got := p.calls.Load(); got != 2 {
		t.Fatalf("expected 2 pings, got %d", got)
	}
}

func TestReadyz_ConcurrentProbesShareOnePing(t *testing.T) {
	p := &fakePinger{delay: 50 * time.Millisecond}
	api := newReadyzAPI(t, p, testReadyzTTL)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if resp := api.Get("/readyz"); resp.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", resp.Code)
			}
		}()
	}
	wg.Wait()

	if got := p.calls.Load(); got != 1 {
		t.Fatalf("expected 1 ping, got %d", got)
	}
}

func TestReadyz_CachedFailureHoldsUntilTTL(t *testing.T) {
	p := &fakePinger{err: errors.New("connection refused")}
	api := newReadyzAPI(t, p, 500*time.Millisecond)

	if resp := api.Get("/readyz"); resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", resp.Code)
	}
	p.setErr(nil)
	if resp := api.Get("/readyz"); resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected the cached 503 within the TTL, got %d", resp.Code)
	}

	time.Sleep(600 * time.Millisecond)
	if resp := api.Get("/readyz"); resp.Code != http.StatusOK {
		t.Fatalf("expected 200 after the TTL, got %d", resp.Code)
	}
	if got := p.calls.Load(); got != 2 {
		t.Fatalf("expected 2 pings, got %d", got)
	}
}

func TestReadyz_OpenBreakerSkipsPing(t *testing.T) {
	p := &fakePinger{}
	api := newReadyzAPIWithBreaker(t, p, fakeBreaker{open: true}, testReadyzTTL)

	resp := api.Get("/readyz")
	if resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", resp.Code)
	}
	if !strings.Contains(resp.Body.String(), `"status":"unavailable"`) {
		t.Fatalf("unexpected body: %s", resp.Body.String())
	}
	if got := p.calls.Load(); got != 0 {
		t.Fatalf("expected no ping while the breaker is open, got %d", got)
	}
}
