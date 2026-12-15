// Package settings holds this project's gonext settings.
package settings

import "github.com/dennys-bd/gonext/core/config"

// Config is what gonext's commands read. They compile this file on its own, so
// it must not import this project's other packages, or it breaks when they do.
// It is committed and holds no secrets: those are environment variables.
var Config = config.Config{
	// The database this project was built for. gonext init fixes it: the code
	// and the migrations depend on it, so do not change it.
	Database: "[DATABASE]",

	// The default of `gonext resource create --auth`: "all" when not set,
	// "mutations" or "public". It is written into each new endpoint; after
	// that, the endpoint's own httpx.Secured decides.
	// Resource: config.Resource{Auth: "mutations"},

	// Checks `gonext doctor` skips, by the name it prints.
	// Doctor: config.Doctor{Skip: []string{"bruno coverage"}},
}
