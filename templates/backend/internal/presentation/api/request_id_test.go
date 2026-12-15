package api

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dennys-bd/gonext/core/logging"
	"github.com/labstack/echo/v4"
)

func TestNewEcho_EveryLogLineSharesTheResponseRequestID(t *testing.T) {
	for _, tt := range []struct{ name, inbound string }{
		{name: "inbound id", inbound: "trace-me"},
		{name: "generated id", inbound: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(logging.ContextHandler(slog.NewJSONHandler(&buf, nil)))
			e, err := NewEcho(logger, testConfig("test", 40))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			e.GET("/boom", func(c echo.Context) error {
				logger.ErrorContext(c.Request().Context(), "boom")
				return c.NoContent(http.StatusInternalServerError)
			})
			req := httptest.NewRequest(http.MethodGet, "/boom", nil)
			if tt.inbound != "" {
				req.Header.Set(echo.HeaderXRequestID, tt.inbound)
			}
			rec := httptest.NewRecorder()

			e.ServeHTTP(rec, req)

			id := rec.Header().Get(echo.HeaderXRequestID)
			if id == "" || (tt.inbound != "" && id != tt.inbound) {
				t.Fatalf("unexpected response request id %q for inbound %q", id, tt.inbound)
			}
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
				if entry["request_id"] != id {
					t.Fatalf("expected request_id %q, got %v", id, entry["request_id"])
				}
			}
		})
	}
}
