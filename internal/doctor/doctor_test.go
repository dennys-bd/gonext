package doctor

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/dennys-bd/gonext/core/config"
	"github.com/dennys-bd/gonext/internal/project"
)

// fakeChecks returns one check per name, in order, each recording its run in ran.
func fakeChecks(ran *[]string, failing string, err error, names ...string) []Check {
	var checks []Check
	for _, name := range names {
		checks = append(checks, Check{Name: name, Run: func(context.Context, string) error {
			*ran = append(*ran, name)
			if name == failing {
				return err
			}
			return nil
		}})
	}
	return checks
}

func TestRunAll_RunsEveryCheckInOrder(t *testing.T) {
	var ran []string
	boom := errors.New("boom")

	results := runAll(context.Background(), t.TempDir(), fakeChecks(&ran, "b", boom, "a", "b", "c"), nil, nil)

	if want := []string{"a", "b", "c"}; !slices.Equal(ran, want) {
		t.Fatalf("ran = %v, want %v", ran, want)
	}
	if len(results) != 4 || results[0].Check.Name != "project settings" || results[0].Err != nil {
		t.Fatalf("results = %+v, want a passing project settings check first", results)
	}
	if results[1].Err != nil || results[2].Check.Name != "b" || !errors.Is(results[2].Err, boom) || results[3].Err != nil {
		t.Errorf("results = %+v, want only b failed", results)
	}
}

func TestRunAll_Skip(t *testing.T) {
	var ran []string

	results := runAll(context.Background(), t.TempDir(), fakeChecks(&ran, "", nil, "a", "b", "c"), []string{"b"}, nil)

	if want := []string{"a", "c"}; !slices.Equal(ran, want) {
		t.Errorf("ran = %v, want %v", ran, want)
	}
	if len(results) != 4 || results[2].Check.Name != "b" || !results[2].Skipped || results[1].Skipped || results[3].Skipped {
		t.Errorf("results = %+v, want only b skipped, in its place", results)
	}
}

func TestRunAll_BadSettingsSkipNothing(t *testing.T) {
	const use = `: use a, b`
	tests := []struct {
		name    string
		skip    []string
		loadErr error
		want    string
	}{
		{"unreadable", nil, errors.New("cannot read"), "cannot read"},
		{"unknown check", []string{"b", "bruno"}, nil, project.ConfigFile + `: Doctor.Skip: unknown check "bruno"` + use},
		{"project settings itself", []string{"project settings"}, nil, project.ConfigFile + `: Doctor.Skip: unknown check "project settings"` + use},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran []string

			results := runAll(context.Background(), t.TempDir(), fakeChecks(&ran, "", nil, "a", "b"), tt.skip, tt.loadErr)

			if results[0].Err == nil || results[0].Err.Error() != tt.want {
				t.Errorf("project settings: got error %v, want %q", results[0].Err, tt.want)
			}
			if want := []string{"a", "b"}; !slices.Equal(ran, want) {
				t.Errorf("ran = %v, want %v", ran, want)
			}
		})
	}
}

func TestChecks_Order(t *testing.T) {
	var got []string
	for _, c := range Checks(config.Config{}, nil) {
		got = append(got, c.Name)
	}
	want := []string{"agent files", "make targets", "git hooks", "generated code", "database", "toolchain versions", "bruno coverage"}
	if !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}

func TestChecks_DatabaseNeedsReadableSettings(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost/db")
	checks := Checks(config.Config{}, errors.New("cannot read"))
	i := slices.IndexFunc(checks, func(c Check) bool { return c.Name == "database" })

	err := checks[i].Run(context.Background(), t.TempDir())

	if want := "needs a readable " + project.ConfigFile; err == nil || err.Error() != want {
		t.Errorf("database check: got error %v, want %q", err, want)
	}
}
