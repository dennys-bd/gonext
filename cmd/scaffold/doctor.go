package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/dennys-bd/gonext/internal/doctor"
	"github.com/dennys-bd/gonext/internal/project"
)

const doctorUsage = "usage: gonext doctor"

// runDoctor implements `gonext doctor` for the generated project in the
// current directory, returning 1 when any check failed.
func runDoctor(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, doctorUsage)
		return 1
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	root, err := project.Root(cwd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	results := doctor.RunAll(context.Background(), root, doctor.Checks())
	if printReport(os.Stdout, results) > 0 {
		return 1
	}
	return 0
}

// printReport writes one line per result to w, a fix hint under each
// failure and a summary when any failed, and returns the failure count.
func printReport(w io.Writer, results []doctor.Result) int {
	failed := 0
	for _, r := range results {
		if r.Err == nil {
			fmt.Fprintf(w, "ok   %s\n", r.Check.Name)
			continue
		}
		failed++
		fmt.Fprintf(w, "FAIL %s: %v\n", r.Check.Name, r.Err)
		fmt.Fprintf(w, "     fix: %s\n", r.Check.Fix)
	}
	if failed > 0 {
		fmt.Fprintf(w, "%d of %d checks failed\n", failed, len(results))
	}
	return failed
}
