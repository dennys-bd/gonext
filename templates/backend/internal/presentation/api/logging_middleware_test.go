package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/dennys-bd/gonext/core/auth"
	"github.com/labstack/echo/v4"

	"[PROJECT-NAME]/backend/internal/logging"
)

// noopResolver stands in for an identity provider; /healthz never reaches it.
type noopResolver struct{}

func (noopResolver) Resolve(context.Context, string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrUnauthenticated
}

// newTestServer builds a server over a fixed test config, failing the test
// on the error NewEcho now returns.
func newTestServer(t *testing.T, logger *slog.Logger) (*echo.Echo, huma.API) {
	t.Helper()
	e, humaAPI, err := NewServer(logger, noopResolver{}, ProvideAuthConfig(), testConfig("test", 40))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return e, humaAPI
}

func TestServer_RequestID_EchoedFromRequest(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	e, humaAPI := newTestServer(t, logger)
	RegisterHealthz(humaAPI, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(echo.HeaderXRequestID, "client-supplied-id")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if got := rec.Header().Get(echo.HeaderXRequestID); got != "client-supplied-id" {
		t.Fatalf("expected client-supplied request id to be echoed back, got %q", got)
	}
}

func TestServer_RequestID_GeneratedWhenAbsent(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	e, humaAPI := newTestServer(t, logger)
	RegisterHealthz(humaAPI, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if got := rec.Header().Get(echo.HeaderXRequestID); got == "" {
		t.Fatal("expected a generated request id, got an empty header")
	}
}

func TestServer_LoggingMiddleware_LogsRequestLine(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(logging.ContextHandler(slog.NewJSONHandler(&buf, nil)))
	e, humaAPI := newTestServer(t, logger)
	RegisterHealthz(humaAPI, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("expected exactly one JSON log line, got %q: %v", buf.String(), err)
	}
	for _, key := range []string{"request_id", "status", "duration"} {
		if _, ok := entry[key]; !ok {
			t.Fatalf("expected log entry to contain %q, got %+v", key, entry)
		}
	}
	if entry["request_id"] != rec.Header().Get(echo.HeaderXRequestID) {
		t.Fatalf("expected logged request_id %v to match response header %q", entry["request_id"], rec.Header().Get(echo.HeaderXRequestID))
	}
}

// newCapturingServer builds a test server whose logger behaves like
// logging.New's, plus a /boom route that logs through the request context.
func newCapturingServer(t *testing.T) (*echo.Echo, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	logger := slog.New(logging.ContextHandler(slog.NewJSONHandler(buf, nil)))
	e, humaAPI := newTestServer(t, logger)
	RegisterHealthz(humaAPI, logger)
	e.GET("/boom", func(c echo.Context) error {
		logger.ErrorContext(c.Request().Context(), "boom")
		return c.NoContent(http.StatusInternalServerError)
	})
	return e, buf
}

func TestServer_RequestID_InboundValidation(t *testing.T) {
	tests := []struct {
		name    string
		inbound string
		reused  bool
	}{
		{name: "uuid", inbound: "3f2b8c1e-6a4d-4b7e-9c2a-1d5e8f0a7b3c", reused: true},
		{name: "allowed punctuation", inbound: "svc.1:req_2-x", reused: true},
		{name: "128 characters", inbound: strings.Repeat("a", 128), reused: true},
		{name: "129 characters", inbound: strings.Repeat("a", 129), reused: false},
		{name: "space", inbound: "bad id", reused: false},
		{name: "quote", inbound: `bad"id`, reused: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := newCapturingServer(t)
			req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			req.Header.Set(echo.HeaderXRequestID, tt.inbound)
			rec := httptest.NewRecorder()

			e.ServeHTTP(rec, req)

			got := rec.Header().Get(echo.HeaderXRequestID)
			if tt.reused && got != tt.inbound {
				t.Fatalf("expected inbound id %q to be reused, got %q", tt.inbound, got)
			}
			if !tt.reused && (got == tt.inbound || !requestIDPattern.MatchString(got)) {
				t.Fatalf("expected a fresh valid id replacing %q, got %q", tt.inbound, got)
			}
		})
	}
}

func TestServer_HandlerLogLineSharesRequestID(t *testing.T) {
	e, buf := newCapturingServer(t)
	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set(echo.HeaderXRequestID, "trace-me")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected a handler line and an access line, got %q", buf.String())
	}
	for _, line := range lines {
		if n := strings.Count(line, `"request_id"`); n != 1 {
			t.Fatalf("expected request_id exactly once, got %d in %q", n, line)
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("expected a JSON line, got %q: %v", line, err)
		}
		if entry["request_id"] != "trace-me" {
			t.Fatalf("expected request_id trace-me, got %v in %q", entry["request_id"], line)
		}
	}
}
