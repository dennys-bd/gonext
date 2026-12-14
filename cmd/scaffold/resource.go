package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dennys-bd/gonext/internal/generate"
	"github.com/dennys-bd/gonext/internal/openapi"
	"github.com/dennys-bd/gonext/internal/project"
	"github.com/dennys-bd/gonext/internal/scaffold"
)

const resourceCreateUsage = "usage: gonext resource create <domain> <name> [<field>:<type>…] [--ops create,get,list,update,delete] [--auth all|mutations|public] [--plural <word>]"

const resourceUsage = "usage: gonext resource create <domain> <name> [<field>:<type>…] [--ops <list>] [--auth all|mutations|public] [--plural <word>]"

// runResource implements `gonext resource <verb> …`, returning the
// process exit code.
func runResource(args []string) int {
	if len(args) > 0 && args[0] == "create" {
		return runResourceCreate(args[1:])
	}
	fmt.Fprintln(os.Stderr, resourceUsage)
	return 1
}

// resourceArgs is parseResourceCreateArgs' verdict: the spec built from
// the positionals and --auth/--plural, plus the raw --ops flag (opsSet
// distinguishes "not given" from "given empty").
type resourceArgs struct {
	spec    generate.ResourceSpec
	opsFlag string
	opsSet  bool
}

// parseResourceCreateArgs parses `gonext resource create`'s arguments:
// <domain> <name> [<field>:<type>…] in any order relative to
// --ops/--auth/--plural, each accepted as `--flag value` or `--flag=value`.
func parseResourceCreateArgs(args []string) (resourceArgs, error) {
	var ra resourceArgs
	var positional []string
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		if !strings.HasPrefix(name, "--") {
			positional = append(positional, args[i])
			continue
		}
		if name != "--ops" && name != "--auth" && name != "--plural" {
			return resourceArgs{}, fmt.Errorf("unknown flag %q", name)
		}
		if !hasValue {
			i++
			if i >= len(args) {
				return resourceArgs{}, fmt.Errorf("flag %s needs a value", name)
			}
			value = args[i]
		}
		switch name {
		case "--ops":
			ra.opsFlag, ra.opsSet = value, true
		case "--auth":
			ra.spec.Auth = value
		case "--plural":
			ra.spec.Plural = value
		}
	}
	if len(positional) < 2 {
		return resourceArgs{}, errors.New(resourceCreateUsage)
	}
	ra.spec.Domain = positional[0]
	ra.spec.Name = positional[1]
	if len(positional) > 2 {
		ra.spec.Fields = positional[2:]
	}
	return ra, nil
}

// resolveOps returns the operations `gonext resource create` asks for:
// the parsed --ops flag verbatim when given (generate.Resource validates
// its contents), the interactive prompt's answer on a TTY, or nil
// (every operation) otherwise.
func resolveOps(opsFlag string, opsSet, isTTY bool, prompt func([]string) ([]string, error)) ([]string, error) {
	if opsSet {
		return strings.Split(opsFlag, ","), nil
	}
	if isTTY {
		return prompt(generate.AllOps)
	}
	return nil, nil
}

// runResourceCreate implements `gonext resource create <domain> <name>
// [<field>:<type>…]` for the generated project in the current directory.
func runResourceCreate(args []string) int {
	ra, err := parseResourceCreateArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	ra.spec.Ops, err = resolveOps(ra.opsFlag, ra.opsSet, scaffold.IsTTY(), scaffold.PromptOps)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	root, err := projectRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	result, err := generate.Resource(root, ra.spec)
	for _, p := range result.Created {
		fmt.Println("created", p)
	}
	if result.Facade != "" {
		fmt.Println("updated", result.Facade)
	}
	for _, p := range result.Renumbered {
		fmt.Println("updated", p)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	// The refresh is an error, not a warning: the slice is on disk, but
	// a stale contract is a broken project.
	if err := openapi.Write(context.Background(), root); err != nil {
		fmt.Fprintln(os.Stderr, "error: refreshing the contract:", err)
		return 1
	}

	fmt.Printf("next: gonext migrate %s   # applies %s\n", ra.spec.Domain, result.Migration)
	return 0
}

// projectRoot resolves the generated project's root from the current directory.
func projectRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return project.Root(cwd)
}
