package main

import (
	"bytes"
	"errors"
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
