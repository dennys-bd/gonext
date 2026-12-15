// Package config defines what a generated project's gonext.go may set.
package config

// Config is a project's settings, exported by its gonext.go as Config.
// The JSON names are how the gonext CLI reads them: never rename or reuse one.
type Config struct {
	Database string   `json:"database"`
	Resource Resource `json:"resource"`
	Doctor   Doctor   `json:"doctor"`
}

// Resource holds the defaults gonext resource create uses for flags not given.
type Resource struct {
	Auth string `json:"auth"`
}

// Doctor holds gonext doctor's preferences.
type Doctor struct {
	Skip []string `json:"skip"`
}
