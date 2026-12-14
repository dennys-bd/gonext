package scaffold

import (
	"fmt"
	"strings"
)

const bunModule = "github.com/uptrace/bun"

// BunPins returns the `go get` arguments that pin a generated project's Bun
// modules to the Bun version gonext requires, read from `go mod graph`
// output. It fails when the graph shows no gonext requirement on Bun.
func BunPins(modGraph string) ([]string, error) {
	for _, line := range strings.Split(modGraph, "\n") {
		from, to, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || !strings.HasPrefix(from, ModulePath+"@") {
			continue
		}
		if version, isBun := strings.CutPrefix(to, bunModule+"@"); isBun {
			return []string{
				bunModule + "@" + version,
				bunModule + "/dialect/pgdialect@" + version,
			}, nil
		}
	}
	return nil, fmt.Errorf("finding gonext's Bun requirement in the module graph: not found")
}
