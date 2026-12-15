// Package logging provides the structured slog.Logger and the Echo
// middleware that give every request one id and one access line.
package logging

import (
	"io"
	"log/slog"
	"os"
)

// Config selects the logger's level (debug, info, warn, error) and format
// (json, or text for anything else). An unknown level means info.
type Config struct {
	Level  string
	Format string
}

// New builds a slog.Logger writing to stdout that adds the context's
// request id to every record.
func New(cfg Config) *slog.Logger {
	return newLogger(cfg, os.Stdout)
}

func newLogger(cfg Config, w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(cfg.Level)}

	var handler slog.Handler
	if cfg.Format == "json" {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}

	return slog.New(ContextHandler(handler))
}

func parseLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
