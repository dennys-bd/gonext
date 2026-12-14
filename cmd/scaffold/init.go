package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	gonext "github.com/dennys-bd/gonext"
	xexec "github.com/dennys-bd/gonext/internal/exec"
	"github.com/dennys-bd/gonext/internal/scaffold"
)

const (
	localConfig        = "mise.local.toml"
	localConfigExample = localConfig + ".example"
)

// runInit implements `gonext init [name] [path] [--agents=<list>] [--database=<name>]` and returns the process exit code.
func runInit(args []string) int {
	a, err := parseInitArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	var agents []string
	if a.agentsSet {
		agents, err = scaffold.ParseAgents(a.agents)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
	}

	database, err := scaffold.ParseDatabase(a.database)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	slug, err := resolveSlug(a.name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	if !a.agentsSet && scaffold.IsTTY() {
		agents, err = scaffold.PromptAgents()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
	}

	if !a.databaseSet && scaffold.IsTTY() {
		database, err = scaffold.PromptDatabase()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
	}

	dest, err := scaffold.ResolveDest(slug, a.path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if err := scaffold.CheckEmpty(dest); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	if err := scaffold.Copy(gonext.Templates, "templates", dest, slug, scaffold.Options{Agents: agents, Database: database}); err != nil {
		fmt.Fprintln(os.Stderr, "error: copying templates:", err)
		return 1
	}

	ctx := context.Background()

	if err := xexec.Run(ctx, dest, "go", "mod", "init", slug); err != nil {
		fmt.Fprintln(os.Stderr, "error: go mod init failed:", err)
		return 1
	}
	if err := pinGonextModule(dest); err != nil {
		fmt.Fprintln(os.Stderr, "error: pinning the gonext module failed:", err)
		return 1
	}
	if err := xexec.Run(ctx, dest, "go", "get", "-tool", "github.com/google/wire/cmd/wire"); err != nil {
		fmt.Fprintln(os.Stderr, "error: go get -tool wire failed:", err)
		return 1
	}
	if err := xexec.Run(ctx, dest, "go", "mod", "tidy"); err != nil {
		fmt.Fprintln(os.Stderr, "error: go mod tidy failed:", err)
		return 1
	}
	if err := pinBun(ctx, dest, database); err != nil {
		fmt.Fprintln(os.Stderr, "error: pinning Bun to gonext's version failed:", err)
		return 1
	}
	// The committed wire_gen.go files sort their imports for the golden-app
	// slug; regenerating them makes them exact for this project's slug.
	if err := xexec.Run(ctx, dest, "go", "tool", "wire", "gen", "./backend/..."); err != nil {
		fmt.Fprintln(os.Stderr, "error: go tool wire gen failed:", err)
		return 1
	}

	frontendDir := filepath.Join(dest, "frontend")
	if err := xexec.Run(ctx, frontendDir, "pnpm", "install"); err != nil {
		fmt.Fprintln(os.Stderr, "error: pnpm install failed:", err)
		return 1
	}

	if err := copyLocalConfig(dest); err != nil {
		fmt.Fprintln(os.Stderr, "error: copying mise.local.toml:", err)
		return 1
	}

	fmt.Println()
	fmt.Println("Created", dest)
	fmt.Println("Next steps:")
	fmt.Println("  cd", dest)
	fmt.Println("  mise install")
	if database == "sqlite" {
		fmt.Println("  make migrate")
	} else {
		fmt.Println("  make db-up && make migrate")
	}
	fmt.Println("  make hooks-install")

	return 0
}

// initArgs is `gonext init`'s parsed command line.
type initArgs struct {
	name, path             string
	agents, database       string
	agentsSet, databaseSet bool
}

// parseInitArgs splits args into the positional name/path and the
// --agents=<list> and --database=<name> flags, which may appear anywhere.
func parseInitArgs(args []string) (initArgs, error) {
	var a initArgs
	var positionals []string
	for _, arg := range args {
		if rest, ok := strings.CutPrefix(arg, "--agents="); ok {
			a.agents, a.agentsSet = rest, true
			continue
		}
		if rest, ok := strings.CutPrefix(arg, "--database="); ok {
			a.database, a.databaseSet = rest, true
			continue
		}
		if strings.HasPrefix(arg, "--") {
			return initArgs{}, fmt.Errorf("unknown flag %q", arg)
		}
		positionals = append(positionals, arg)
	}
	if len(positionals) > 0 {
		a.name = positionals[0]
	}
	if len(positionals) > 1 {
		a.path = positionals[1]
	}
	return a, nil
}

// resolveSlug obtains and validates the project slug from name,
// prompting interactively when name is empty and stdin is a TTY.
func resolveSlug(name string) (string, error) {
	slug, err := scaffold.ResolveSlugArg(name, scaffold.IsTTY())
	switch {
	case err == nil:
		if valErr := scaffold.ValidateSlug(slug); valErr != nil {
			return "", valErr
		}
		return slug, nil
	case errors.Is(err, scaffold.ErrNameRequired):
		return "", err
	default:
		// errNeedsPrompt: fall through to the interactive prompt,
		// which re-prompts on invalid input via its own validator.
		return scaffold.PromptSlug()
	}
}

// copyLocalConfig copies dest/mise.local.toml.example to dest/mise.local.toml
// verbatim, owner-only since it is where a developer keeps secrets.
func copyLocalConfig(dest string) error {
	data, err := os.ReadFile(filepath.Join(dest, localConfigExample))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, localConfig), data, 0o600)
}

// pinBun pulls Bun back to gonext's version: go mod tidy resolves the
// database's Bun dialect, which gonext does not require, at its latest
// release, bumping Bun with it.
func pinBun(ctx context.Context, dest, database string) error {
	cmd := exec.CommandContext(ctx, "go", "mod", "graph")
	cmd.Dir = dest
	cmd.Stderr = os.Stderr
	graph, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("go mod graph: %w", err)
	}
	pins, err := scaffold.BunPins(string(graph), database)
	if err != nil {
		return err
	}
	return xexec.Run(ctx, dest, "go", append([]string{"get"}, pins...)...)
}

// pinGonextModule ties the project to the gonext this CLI was built from
// before `go mod tidy` gets a chance to resolve something newer.
func pinGonextModule(dest string) error {
	editArgs, err := scaffold.ModuleEdit(dest)
	if err != nil {
		return err
	}
	return xexec.Run(context.Background(), dest, "go", append([]string{"mod", "edit"}, editArgs...)...)
}
