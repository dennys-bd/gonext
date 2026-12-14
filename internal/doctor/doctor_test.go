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

	results := RunAll(context.Background(), t.TempDir(), checks)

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
