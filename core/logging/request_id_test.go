package logging

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// serveWithID sends inbound as X-Request-ID, when not empty, and returns the
// response header's id and the one the handler saw in its context.
func serveWithID(t *testing.T, inbound string) (header, inContext string) {
	t.Helper()
	e := echo.New()
	e.Use(RequestID())
	e.GET("/x", func(c echo.Context) error {
		inContext, _ = RequestIDFrom(c.Request().Context())
		return c.NoContent(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	if inbound != "" {
		req.Header.Set(echo.HeaderXRequestID, inbound)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Header().Get(echo.HeaderXRequestID), inContext
}

func TestRequestID(t *testing.T) {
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
		{name: "absent", inbound: "", reused: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header, inContext := serveWithID(t, tt.inbound)

			if tt.reused && header != tt.inbound {
				t.Fatalf("expected inbound id %q to be reused, got %q", tt.inbound, header)
			}
			if !tt.reused && (header == tt.inbound || !requestIDPattern.MatchString(header)) {
				t.Fatalf("expected a fresh valid id replacing %q, got %q", tt.inbound, header)
			}
			if inContext != header {
				t.Errorf("context id %q differs from response header %q", inContext, header)
			}
		})
	}
}

func TestRequestIDPattern_MatchesFrontend(t *testing.T) {
	src, err := os.ReadFile("../../templates/frontend/lib/request-id.ts")
	if err != nil {
		t.Fatalf("reading the frontend mirror: %v", err)
	}
	want := "const REQUEST_ID_PATTERN = /" + requestIDPattern.String() + "/;"
	if !strings.Contains(string(src), want) {
		t.Errorf("templates/frontend/lib/request-id.ts does not contain %q", want)
	}
}
