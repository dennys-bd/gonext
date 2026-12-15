package logging

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
)

// RequestLogger returns Echo middleware that logs one line per request, at
// Error for a 5xx status and Info otherwise. Set e.IPExtractor: without it,
// the logged ip comes from headers the client controls.
func RequestLogger(logger *slog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			err := next(c)
			if err != nil {
				// Write the error response now, so the line carries the status the client gets.
				c.Error(err)
			}

			status := c.Response().Status
			level := slog.LevelInfo
			if status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			// request_id comes from the context, added by ContextHandler.
			logger.Log(c.Request().Context(), level, "request",
				"method", c.Request().Method,
				"path", c.Path(),
				"status", status,
				"duration", time.Since(start).String(),
				"ip", c.RealIP(),
			)

			return err
		}
	}
}
