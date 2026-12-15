package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dennys-bd/gonext/internal/makemigrations"
	"github.com/dennys-bd/gonext/internal/project"
	"github.com/dennys-bd/gonext/internal/scaffold"
)

const makemigrationsUsage = "usage: gonext makemigrations [domain] [--rename=<table>.<old>:<new>]..."

func parseMakemigrationsArgs(args []string) (domain string, renames []string, err error) {
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--rename="):
			renames = append(renames, strings.TrimPrefix(a, "--rename="))
		case strings.HasPrefix(a, "-"), domain != "":
			return "", nil, errors.New(makemigrationsUsage)
		default:
			domain = a
		}
	}
	return domain, renames, nil
}

// runMakemigrations implements `gonext makemigrations` for the generated
// project in the current directory.
func runMakemigrations(args []string) int {
	if err := makemigrationsMain(args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func makemigrationsMain(args []string) error {
	domain, renames, err := parseMakemigrationsArgs(args)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err := project.Root(cwd)
	if err != nil {
		return err
	}
	cfg, err := project.Load(context.Background(), root)
	if err != nil {
		return err
	}
	var ask func(string) (bool, error)
	if scaffold.IsTTY() {
		in := bufio.NewReader(os.Stdin)
		ask = func(question string) (bool, error) {
			fmt.Fprint(os.Stderr, question)
			line, err := in.ReadString('\n')
			if err != nil {
				return false, err
			}
			return strings.EqualFold(strings.TrimSpace(line), "y"), nil
		}
	}
	rename, err := makemigrations.NewRenamer(renames, ask)
	if err != nil {
		return err
	}
	domains := []string{domain}
	if domain == "" {
		if domains, err = makemigrations.Domains(root); err != nil {
			return err
		}
	}
	opts := makemigrations.Options{Database: cfg.Database, Rename: rename, Warn: func(w string) { fmt.Fprintln(os.Stderr, w) }}
	for _, d := range domains {
		rel, err := makemigrations.Run(root, d, opts)
		if err != nil {
			return fmt.Errorf("%s: %w", d, err)
		}
		if rel == "" {
			fmt.Println("no changes in " + d)
			continue
		}
		fmt.Println("wrote " + rel)
	}
	return nil
}
