package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/dennys-bd/gonext/core/config"
	"github.com/dennys-bd/gonext/internal/generate"
	"github.com/dennys-bd/gonext/internal/openapi"
	"github.com/dennys-bd/gonext/internal/project"
	"github.com/dennys-bd/gonext/internal/scaffold"
)

const resourceCreateUsage = "usage: gonext resource create <domain> <name> [<field>:<type>…] [--ops create,get,list,update,delete] [--auth all|mutations|public] [--plural <word>]"

const resourceEditUsage = "usage: gonext resource edit <domain> <name> [--add <field>:<type>[=<initial>]]… [--remove <field>[=<initial>]]… [--rename <old>=<new>]… [--retype <field>:<type>]… [--using <field>=<sql>]… [--index <f>[,<f>…]]… [--unique <f>[,<f>…]]… [--check <name>=<sql>]… [--references <field>=<table>[:cascade]]… [--drop-index <name>]… [--drop-constraint <name>]…"

const resourceUsage = resourceCreateUsage + "\n" + resourceEditUsage

// runResource implements `gonext resource <verb> …`, returning the
// process exit code.
func runResource(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "create":
			return runResourceCreate(args[1:])
		case "edit":
			return runResourceEdit(args[1:])
		}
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
		// An unset "$AUTH" must not pass for "no flag" and take gonext.go's policy.
		if value == "" && name != "--ops" {
			return resourceArgs{}, fmt.Errorf("flag %s needs a value", name)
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

// withDefaultAuth returns spec with gonext.go's auth policy when no flag
// set one; a flag leaves the file's content unread.
func withDefaultAuth(ctx context.Context, root string, spec generate.ResourceSpec) (generate.ResourceSpec, error) {
	if spec.Auth != "" {
		return spec, nil
	}
	cfg, err := project.Load(ctx, root)
	if err != nil {
		return generate.ResourceSpec{}, err
	}
	spec.Auth = cfg.Resource.Auth
	return spec, nil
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

	ctx := context.Background()
	root, err := currentRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	spec, err := withDefaultAuth(ctx, root, ra.spec)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	result, err := generate.Resource(root, spec)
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
	if err := openapi.Write(ctx, root); err != nil {
		fmt.Fprintln(os.Stderr, "error: refreshing the contract:", err)
		return 1
	}

	fmt.Printf("next: gonext migrate %s   # applies %s\n", ra.spec.Domain, result.Migration)
	return 0
}

func currentRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return project.Root(cwd)
}

// projectRoot returns the generated project's root and its settings.
func projectRoot(ctx context.Context) (string, config.Config, error) {
	root, err := currentRoot()
	if err != nil {
		return "", config.Config{}, err
	}
	cfg, err := project.Load(ctx, root)
	return root, cfg, err
}

// parseResourceEditArgs parses `gonext resource edit`'s arguments:
// <domain> <name> and repeatable operation flags, each accepted as
// `--flag value` or `--flag=value`.
func parseResourceEditArgs(args []string) (generate.ResourceEditSpec, error) {
	var spec generate.ResourceEditSpec
	var positional []string
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "--") {
			positional = append(positional, args[i])
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(args[i], "--"), "=")
		if !hasValue {
			i++
			if i >= len(args) {
				return generate.ResourceEditSpec{}, fmt.Errorf("flag --%s needs a value", name)
			}
			value = args[i]
		}
		var err error
		if spec, err = generate.ParseEditFlag(spec, name, value); err != nil {
			return generate.ResourceEditSpec{}, err
		}
	}
	if len(positional) != 2 {
		return generate.ResourceEditSpec{}, errors.New(resourceEditUsage)
	}
	spec.Domain, spec.Name = positional[0], positional[1]
	if spec.Empty() {
		return generate.ResourceEditSpec{}, errors.New("resource edit needs at least one operation\n" + resourceEditUsage)
	}
	return spec, nil
}

// resolveInitials asks, on a TTY, for the initial value of every --add
// given without one; without a TTY it leaves them for EditResource to refuse.
func resolveInitials(spec generate.ResourceEditSpec, isTTY bool, prompt func(field, typ string) (string, error)) (generate.ResourceEditSpec, error) {
	if !isTTY {
		return spec, nil
	}
	adds := slices.Clone(spec.Add)
	for i, a := range adds {
		if a.HasInitial {
			continue
		}
		value, err := prompt(a.Name, a.Type)
		if err != nil {
			return spec, err
		}
		adds[i].Initial, adds[i].HasInitial = value, true
	}
	spec.Add = adds
	return spec, nil
}

func promptInitial(field, typ string) (string, error) {
	return scaffold.PromptInitial(field, typ, func(v string) error { return generate.ValidateInitial(typ, field, v) })
}

// runResourceEdit implements `gonext resource edit <domain> <name> …` for
// the generated project in the current directory.
func runResourceEdit(args []string) int {
	spec, err := parseResourceEditArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if spec, err = resolveInitials(spec, scaffold.IsTTY(), promptInitial); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	ctx := context.Background()
	root, cfg, err := projectRoot(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	spec.Database = cfg.Database
	result, err := generate.EditResource(ctx, root, spec)
	printEditResult(result)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	// As for create: the files are on disk, but a stale contract is a broken project.
	if err := openapi.Write(ctx, root); err != nil {
		fmt.Fprintln(os.Stderr, "error: refreshing the contract:", err)
		return 1
	}
	fmt.Println("next: gonext migrate", spec.Domain)
	for _, note := range result.Notes {
		fmt.Println("next:", note)
	}
	return 0
}

func printEditResult(r generate.ResourceEditResult) {
	for _, p := range r.Created {
		fmt.Println("created", p)
	}
	for _, p := range r.Updated {
		fmt.Println("updated", p)
	}
	for _, s := range r.Skipped {
		fmt.Printf("skipped %s: %s\n", s.Path, s.Reason)
	}
}
