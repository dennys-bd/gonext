package scaffold

import (
	"errors"
	"strings"
)

const bunModule = "github.com/uptrace/bun"

var bunDialects = map[string]string{"postgres": "pgdialect", "mysql": "mysqldialect", "sqlite": "sqlitedialect"}

// BunPins returns the `go get` arguments that pin a generated project's Bun
// module and its database's Bun dialect to the Bun version gonext requires,
// read from `go mod graph` output. It fails when the graph shows no gonext
// requirement on Bun.
func BunPins(modGraph, database string) ([]string, error) {
	for _, line := range strings.Split(modGraph, "\n") {
		from, to, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || !strings.HasPrefix(from, ModulePath+"@") {
			continue
		}
		if version, isBun := strings.CutPrefix(to, bunModule+"@"); isBun {
			return []string{
				bunModule + "@" + version,
				bunModule + "/dialect/" + bunDialects[database] + "@" + version,
			}, nil
		}
	}
	return nil, errors.New("the module graph shows no gonext requirement on Bun")
}
