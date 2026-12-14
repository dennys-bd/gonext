package api

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"[PROJECT-NAME]/backend/internal/presentation/httpx"
)

const readyzTimeout = 2 * time.Second

// pinger is satisfied by *sql.DB and *bun.DB (which embeds *sql.DB),
// so /readyz can depend on the narrow capability it needs instead of
// a concrete database type.
type pinger interface {
	PingContext(ctx context.Context) error
}

// breakerState is satisfied by *database.Breaker.
type breakerState interface {
	Open() bool
}

// cachedPing reuses the last ping result for ttl. The lock is held across
// the ping, so concurrent probes share one.
type cachedPing struct {
	db  pinger
	ttl time.Duration

	mu        sync.Mutex
	checkedAt time.Time
	lastErr   error
}

func (c *cachedPing) check() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.checkedAt.IsZero() && time.Since(c.checkedAt) < c.ttl {
		return c.lastErr
	}
	// Not the request's context: a disconnecting client must not poison the cache.
	ctx, cancel := context.WithTimeout(context.Background(), readyzTimeout)
	defer cancel()
	c.lastErr = c.db.PingContext(ctx)
	c.checkedAt = time.Now()
	return c.lastErr
}

type readyzOutput struct {
	Status int
	Body   struct {
		Status string `json:"status" example:"ok"`
	}
}

// RegisterReadyz registers the cross-cutting GET /readyz readiness check:
// 503 while breaker is open, otherwise a ping of db at most once per ttl.
// Unreadiness is reported via the output's own Status field, not the error.
func RegisterReadyz(api huma.API, db pinger, breaker breakerState, ttl time.Duration, logger *slog.Logger) {
	g := httpx.NewGroup(api, "", "System", logger)
	ping := &cachedPing{db: db, ttl: ttl}

	httpx.Get(g, "/readyz", "readyz", func(_ *httpx.Ctx, _ *struct{}) (*readyzOutput, error) {
		out := &readyzOutput{}
		if breaker.Open() || ping.check() != nil {
			out.Status = http.StatusServiceUnavailable
			out.Body.Status = "unavailable"
			return out, nil
		}
		out.Status = http.StatusOK
		out.Body.Status = "ok"
		return out, nil
	}, httpx.Summary("Readiness check"))
}
