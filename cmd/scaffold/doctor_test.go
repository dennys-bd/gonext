package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/dennys-bd/gonext/internal/doctor"
)

func TestRunDoctor_RejectsArgs(t *testing.T) {
	if got := runDoctor([]string{"extra"}); got != 1 {
		t.Errorf("runDoctor([extra]) = %d, want 1", got)
	}
}

func TestRunDoctor_OutsideProjectRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	if got := runDoctor(nil); got != 1 {
		t.Errorf("runDoctor(nil) outside a project = %d, want 1", got)
	}
}

func TestPrintReport(t *testing.T) {
	results := []doctor.Result{
		{Check: doctor.Check{Name: "git hooks", Fix: "make hooks-install"}},
		{Check: doctor.Check{Name: "database", Fix: "make db-up"}, Err: errors.New("DATABASE_URL is not set")},
	}
	var buf bytes.Buffer

	failed := printReport(&buf, results)

	want := "ok   git hooks\n" +
		"FAIL database: DATABASE_URL is not set\n" +
		"     fix: make db-up\n" +
		"1 of 2 checks failed\n"
	if got := buf.String(); got != want {
		t.Errorf("printReport output =\n%s\nwant\n%s", got, want)
	}
	if failed != 1 {
		t.Errorf("printReport failed = %d, want 1", failed)
	}
}

func TestPrintReport_AllPassNoSummary(t *testing.T) {
	var buf bytes.Buffer
	failed := printReport(&buf, []doctor.Result{{Check: doctor.Check{Name: "agent files"}}})
	if got, want := buf.String(), "ok   agent files\n"; got != want {
		t.Errorf("printReport output = %q, want %q", got, want)
	}
	if failed != 0 {
		t.Errorf("printReport failed = %d, want 0", failed)
	}
}

func TestPrintReport_IndentsMultiLineErrors(t *testing.T) {
	results := []doctor.Result{
		{Check: doctor.Check{Name: "generated code", Fix: "gonext generate"}, Err: errors.Join(errors.New("wire stale"), errors.New("openapi stale"))},
	}
	var buf bytes.Buffer

	printReport(&buf, results)

	want := "FAIL generated code: wire stale\n" +
		"     openapi stale\n" +
		"     fix: gonext generate\n" +
		"1 of 1 checks failed\n"
	if got := buf.String(); got != want {
		t.Errorf("printReport output =\n%s\nwant\n%s", got, want)
	}
}

func TestPrintReport_Skipped(t *testing.T) {
	results := []doctor.Result{
		{Check: doctor.Check{Name: "git hooks"}},
		{Check: doctor.Check{Name: "database", Fix: "make db-up"}, Err: errors.New("DATABASE_URL is not set")},
		{Check: doctor.Check{Name: "bruno coverage"}, Skipped: true},
	}
	var buf bytes.Buffer

	failed := printReport(&buf, results)

	want := "ok   git hooks\n" +
		"FAIL database: DATABASE_URL is not set\n" +
		"     fix: make db-up\n" +
		"skip bruno coverage\n" +
		"1 of 2 checks failed\n"
	if got := buf.String(); got != want {
		t.Errorf("printReport output =\n%s\nwant\n%s", got, want)
	}
	if failed != 1 {
		t.Errorf("printReport failed = %d, want 1", failed)
	}
}

func TestRunChecks_StopsOnInvalidConfig(t *testing.T) {
	tests := []struct{ name, content, want string }{
		{"unknown key", "database: postgres\nresorce:\n", "field resorce not found"},
		{"unknown check", "database: postgres\ndoctor:\n  skip: [bruno]\n", `gonext.yaml: doctor.skip: unknown check "bruno": use agent files, `},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.WriteFile("gonext.yaml", []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}
			results, err := runChecks(context.Background())
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("runChecks: got error %v, want one holding %q", err, tt.want)
			}
			if results != nil {
				t.Errorf("runChecks ran %d checks, want none", len(results))
			}
			if got := runDoctor(nil); got != 1 {
				t.Errorf("runDoctor = %d, want 1", got)
			}
		})
	}
}
