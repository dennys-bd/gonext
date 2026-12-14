package makemigrations

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dennys-bd/gonext/dbmigrate"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestParseModels(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"user_repository.go": `package sqlrepo

import (
	"time"

	"github.com/uptrace/bun"
)

type userRow struct {
	bun.BaseModel ` + "`bun:\"table:users,alias:u\"`" + `

	ID        string     ` + "`bun:\"id,pk\"`" + `
	Email     string     ` + "`bun:\"email,unique\"`" + `
	Bio       string     ` + "`bun:\"bio,type:text\"`" + `
	Role      string     ` + "`bun:\"role,default:'member'\"`" + `
	OrgID     string     ` + "`bun:\"org_id,unique:org_slug\" gonext:\"references=orgs.id:cascade\"`" + `
	Slug      string     ` + "`bun:\"slug,unique:org_slug\"`" + `
	Seen      *time.Time ` + "`bun:\"seen_at\"`" + `
	Count     int64      ` + "`bun:\"count\"`" + `
	Ignored   string     ` + "`bun:\"-\"`" + `
}

// identityRow has no table: not a model.
type identityRow struct {
	UserID string ` + "`bun:\"user_id\"`" + `
}
`,
		"user_repository_test.go": `package sqlrepo_test`,
	})

	models, err := ParseModels(dir)
	if err != nil {
		t.Fatalf("ParseModels: %v", err)
	}
	want := []Model{{
		Table: "users",
		Columns: []dbmigrate.Column{
			{Name: "id", Type: dbmigrate.String, PrimaryKey: true},
			{Name: "email", Type: dbmigrate.String},
			{Name: "bio", Type: dbmigrate.Text},
			{Name: "role", Type: dbmigrate.String, Default: "'member'"},
			{Name: "org_id", Type: dbmigrate.String, Ref: "orgs.id", Cascade: true},
			{Name: "slug", Type: dbmigrate.String},
			{Name: "seen_at", Type: dbmigrate.Time, Null: true},
			{Name: "count", Type: dbmigrate.BigInt},
		},
		Uniques: [][]string{{"email"}, {"org_id", "slug"}},
	}}
	if !reflect.DeepEqual(models, want) {
		t.Errorf("ParseModels:\n got %+v\nwant %+v", models, want)
	}
}

func TestParseModels_Errors(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"unsupported type", "type r struct {\n\tbun.BaseModel `bun:\"table:t\"`\n\tPrice decimal.Decimal `bun:\"price\"`\n}\n", "r.go:7: r.Price: unsupported type decimal.Decimal"},
		{"no column name", "type r struct {\n\tbun.BaseModel `bun:\"table:t\"`\n\tPrice int `bun:\",pk\"`\n}\n", "r.go:7: r.Price: bun tag needs a column name"},
		{"two models one table", "type a struct {\n\tbun.BaseModel `bun:\"table:t\"`\n}\ntype b struct {\n\tbun.BaseModel `bun:\"table:t\"`\n}\n", "two models for table t: a and b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"r.go": "package sqlrepo\n\nimport \"github.com/uptrace/bun\"\n\n" + tt.src})
			_, err := ParseModels(dir)
			if err == nil || !strings.HasSuffix(err.Error(), tt.want) {
				t.Errorf("ParseModels: got %v, want suffix %q", err, tt.want)
			}
		})
	}
}

func TestParseModels_MissingDir(t *testing.T) {
	models, err := ParseModels(filepath.Join(t.TempDir(), "nope"))
	if err != nil || models != nil {
		t.Errorf("ParseModels(missing) = %v, %v; want nil, nil", models, err)
	}
}
