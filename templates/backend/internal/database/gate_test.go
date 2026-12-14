package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
)

type fakeConnector struct {
	err   error
	calls int
}

func (f *fakeConnector) Connect(context.Context) (driver.Conn, error) {
	f.calls++
	return nil, f.err
}

func (f *fakeConnector) Driver() driver.Driver { return nil }

func TestGatedConnector_OpenRejectsWithoutDialing(t *testing.T) {
	b, _ := newTestBreaker()
	for range testThreshold {
		b.record(errDial)
	}
	inner := &fakeConnector{}

	_, err := gatedConnector{inner: inner, breaker: b}.Connect(context.Background())

	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if inner.calls != 0 {
		t.Errorf("inner connector called %d times, want 0", inner.calls)
	}
}

func TestGatedConnector_ClosedPassesErrorThroughAndCountsIt(t *testing.T) {
	b, _ := newTestBreaker()
	inner := &fakeConnector{err: errDial}
	gate := gatedConnector{inner: inner, breaker: b}

	for i := range testThreshold {
		if _, err := gate.Connect(context.Background()); !errors.Is(err, errDial) {
			t.Fatalf("call %d: err = %v, want the inner error unchanged", i, err)
		}
	}

	if inner.calls != testThreshold {
		t.Errorf("inner connector called %d times, want %d", inner.calls, testThreshold)
	}
	if !b.Open() {
		t.Error("breaker still closed after threshold inner failures")
	}
}

func TestGatedConnector_SuccessKeepsBreakerClosed(t *testing.T) {
	b, _ := newTestBreaker()
	gate := gatedConnector{inner: &fakeConnector{}, breaker: b}

	if _, err := gate.Connect(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.Open() {
		t.Error("breaker open after a successful connect")
	}
}
