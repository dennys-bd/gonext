package logging

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

const clientIP = "203.0.113.7"

// serveLogged requests path from an Echo mounting RequestLogger, returning
// the response and the single access line.
func serveLogged(t *testing.T, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	e := echo.New()
	e.IPExtractor = func(*http.Request) string { return clientIP }
	e.Use(RequestLogger(slog.New(slog.NewJSONHandler(&buf, nil))))
	e.GET("/ok", func(c echo.Context) error { return c.NoContent(http.StatusOK) })
	e.GET("/returned", func(echo.Context) error { return errors.New("boom") })
	e.GET("/written", func(c echo.Context) error { return c.NoContent(http.StatusInternalServerError) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("expected exactly one JSON log line, got %q: %v", buf.String(), err)
	}
	return rec, entry
}

func TestRequestLogger_Attributes(t *testing.T) {
	_, entry := serveLogged(t, "/ok")

	for key, want := range map[string]any{"msg": "request", "method": "GET", "path": "/ok", "ip": clientIP} {
		if entry[key] != want {
			t.Errorf("%s = %v, want %v", key, entry[key], want)
		}
	}
	if _, ok := entry["duration"]; !ok {
		t.Errorf("expected a duration, got %+v", entry)
	}
}

func TestRequestLogger_LogsTheStatusTheClientGot(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantLevel  string
	}{
		{name: "success", path: "/ok", wantStatus: http.StatusOK, wantLevel: "INFO"},
		{name: "unmatched route", path: "/missing", wantStatus: http.StatusNotFound, wantLevel: "INFO"},
		{name: "returned error", path: "/returned", wantStatus: http.StatusInternalServerError, wantLevel: "ERROR"},
		{name: "written 500", path: "/written", wantStatus: http.StatusInternalServerError, wantLevel: "ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, entry := serveLogged(t, tt.path)

			if rec.Code != tt.wantStatus {
				t.Fatalf("client got %d, want %d", rec.Code, tt.wantStatus)
			}
			if entry["status"] != float64(tt.wantStatus) || entry["level"] != tt.wantLevel {
				t.Errorf("logged status %v at %v, want %d at %s", entry["status"], entry["level"], tt.wantStatus, tt.wantLevel)
			}
		})
	}
}

func TestRequestLogger_WritesAReturnedErrorOnce(t *testing.T) {
	rec, _ := serveLogged(t, "/returned")

	dec := json.NewDecoder(rec.Body)
	var body map[string]any
	if err := dec.Decode(&body); err != nil {
		t.Fatalf("expected a JSON error body: %v", err)
	}
	if dec.More() {
		t.Error("expected a single response body")
	}
}
