package logging

import (
	"regexp"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// Mirrored by REQUEST_ID_PATTERN in templates/frontend/lib/request-id.ts; change both together.
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// RequestID returns Echo middleware that reuses a valid inbound
// X-Request-ID or generates one, sets it on the response and stores it in
// the request context.
func RequestID() echo.MiddlewareFunc {
	assign := middleware.RequestIDWithConfig(middleware.RequestIDConfig{
		RequestIDHandler: attachRequestID,
	})
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return dropInvalidRequestID(assign(next))
	}
}

// The server is reachable without the Next relay, so the inbound id is untrusted.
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
	c.SetRequest(req.WithContext(WithRequestID(req.Context(), id)))
}
