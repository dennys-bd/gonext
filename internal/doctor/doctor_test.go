package doctor

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestRunAll_RunsEveryCheckInOrder(t *testing.T) {
	var ran []string
	mk := func(name string, err error) Check {
		return Check{Name: name, Run: func(context.Context, string) error {
			ran = append(ran, name)
			return err
		}}
	}
	boom := errors.New("boom")
	checks := []Check{mk("a", nil), mk("b", boom), mk("c", nil)}

	results, err := RunAll(context.Background(), t.TempDir(), checks, nil)
	if err != nil {
		t.Fatalf("RunAll: unexpected error: %v", err)
	}

	if want := []string{"a", "b", "c"}; !slices.Equal(ran, want) {
		t.Fatalf("ran = %v, want %v", ran, want)
	}
	if len(results) != 3 || results[0].Err != nil || !errors.Is(results[1].Err, boom) || results[2].Err != nil {
		t.Fatalf("results = %+v, want [nil boom nil]", results)
	}
	if results[1].Check.Name != "b" {
		t.Errorf("results[1].Check.Name = %q, want %q", results[1].Check.Name, "b")
	}
}

func TestRunAll_Skip(t *testing.T) {
	var ran []string
	mk := func(name string) Check {
		return Check{Name: name, Run: func(context.Context, string) error {
			ran = append(ran, name)
			return nil
		}}
	}
	checks := []Check{mk("a"), mk("b"), mk("c")}

	results, err := RunAll(context.Background(), t.TempDir(), checks, []string{"b"})
	if err != nil {
		t.Fatalf("RunAll: unexpected error: %v", err)
	}
	if want := []string{"a", "c"}; !slices.Equal(ran, want) {
		t.Errorf("ran = %v, want %v", ran, want)
	}
	if len(results) != 3 || results[1].Check.Name != "b" || !results[1].Skipped || results[0].Skipped || results[2].Skipped {
		t.Errorf("results = %+v, want only b skipped, in its place", results)
	}

	ran = nil
	_, err = RunAll(context.Background(), t.TempDir(), checks, []string{"bruno"})
	if want := `gonext.yaml: doctor.skip: unknown check "bruno": use a, b, c`; err == nil || err.Error() != want {
		t.Errorf("RunAll with an unknown skip: got error %v, want %q", err, want)
	}
	if len(ran) != 0 {
		t.Errorf("RunAll with an unknown skip ran %v, want nothing", ran)
	}
}

func checkNames() []string {
	var names []string
	for _, c := range Checks() {
		names = append(names, c.Name)
	}
	return names
}

func TestChecks_Order(t *testing.T) {
	want := []string{"agent files", "make targets", "git hooks", "generated code", "database", "toolchain versions", "bruno coverage"}
	if got := checkNames(); !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}
