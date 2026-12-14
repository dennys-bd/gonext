package api

import (
	"regexp"

	"github.com/labstack/echo/v4"

	"[PROJECT-NAME]/backend/internal/logging"
)

// Mirrored by REQUEST_ID_PATTERN in frontend/lib/request-id.ts; change both together.
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// dropInvalidRequestID removes an inbound X-Request-ID that fails
// requestIDPattern, so middleware.RequestID generates a fresh one. Go is
// reachable without the Next relay, so this is a trust boundary.
func dropInvalidRequestID(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		header := c.Request().Header
		if id := header.Get(echo.HeaderXRequestID); id != "" && !requestIDPattern.MatchString(id) {
			header.Del(echo.HeaderXRequestID)
		}
		return next(c)
	}
}

func attachRequestID(c echo.Context, id string) {
	req := c.Request()
	c.SetRequest(req.WithContext(logging.WithRequestID(req.Context(), id)))
}
