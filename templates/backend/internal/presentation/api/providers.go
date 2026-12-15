package api

import (
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	"github.com/dennys-bd/gonext/core/logging"
	"github.com/uptrace/bun"

	"[PROJECT-NAME]/backend/internal/config"
	"[PROJECT-NAME]/backend/internal/database"
)

// ProvideLogger builds the application logger from cfg's LogLevel and
// LogFormat.
func ProvideLogger(cfg config.Config) *slog.Logger {
	return logging.New(logging.Config{Level: cfg.LogLevel, Format: cfg.LogFormat})
}

// HealthzRegistered is a marker wire depends on to sequence RegisterHealthz's
// side-effecting call into the generated injector.
type HealthzRegistered struct{}

// ProvideHealthzRegistration registers /healthz and returns a marker
// wire can depend on to guarantee the registration ran.
func ProvideHealthzRegistration(api huma.API, logger *slog.Logger) HealthzRegistered {
	RegisterHealthz(api, logger)
	return HealthzRegistered{}
}

// ReadyzRegistered is a marker wire depends on to sequence RegisterReadyz's
// side-effecting call into the generated injector.
type ReadyzRegistered struct{}

// ProvideReadyzRegistration registers /readyz and returns a marker wire can
// depend on. It takes the concrete *bun.DB and *database.Breaker, not the
// unexported interfaces, so wire.go in package main can wire it up.
func ProvideReadyzRegistration(api huma.API, db *bun.DB, b *database.Breaker, cfg config.Config, logger *slog.Logger) ReadyzRegistered {
	RegisterReadyz(api, db, b, cfg.ReadyzCacheTTL, logger)
	return ReadyzRegistered{}
}
