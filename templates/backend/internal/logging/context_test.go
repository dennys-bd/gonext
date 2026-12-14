package logging

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"[PROJECT-NAME]/backend/internal/config"
)

func TestNewLogger_AddsRequestIDFromContext(t *testing.T) {
	tests := []struct {
		format string
		want   string
	}{
		{format: "json", want: `"request_id":"abc"`},
		{format: "pretty", want: "request_id=abc"},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			var buf bytes.Buffer
			logger := newLogger(config.Config{LogLevel: "info", LogFormat: tt.format}, &buf)

			logger.InfoContext(WithRequestID(context.Background(), "abc"), "hello")

			if !strings.Contains(buf.String(), tt.want) {
				t.Fatalf("expected %s in %q", tt.want, buf.String())
			}
		})
	}
}

func TestNewLogger_OmitsRequestIDWithoutOne(t *testing.T) {
	var buf bytes.Buffer
	logger := newLogger(config.Config{LogLevel: "info", LogFormat: "json"}, &buf)

	logger.InfoContext(context.Background(), "with context")
	logger.Info("without context")

	if strings.Contains(buf.String(), "request_id") {
		t.Fatalf("expected no request_id, got %q", buf.String())
	}
}

func TestContextHandler_KeepsRequestIDThroughWithAttrsAndWithGroup(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(ContextHandler(slog.NewTextHandler(&buf, nil)))
	ctx := WithRequestID(context.Background(), "abc")

	logger.With("component", "x").InfoContext(ctx, "with attrs")
	logger.WithGroup("g").InfoContext(ctx, "with group")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 log lines, got %d: %q", len(lines), buf.String())
	}
	for _, line := range lines {
		if !strings.Contains(line, "request_id=abc") {
			t.Fatalf("expected request_id=abc in %q", line)
		}
	}
}

func TestRequestID_RoundTrip(t *testing.T) {
	if _, ok := RequestID(context.Background()); ok {
		t.Fatal("expected no request id in a bare context")
	}
	id, ok := RequestID(WithRequestID(context.Background(), "abc"))
	if !ok || id != "abc" {
		t.Fatalf("expected (abc, true), got (%q, %v)", id, ok)
	}
}
