package makemigrations

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dennys-bd/gonext/dbmigrate"
)

const opsHeader = "package migrations\n\nimport \"github.com/dennys-bd/gonext/dbmigrate\"\n\nfunc init() {\n\tdbmigrate.Operations([]dbmigrate.Operation{\n"
const opsFooter = "\t})\n}\n"

func TestReplay(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"0001_create_products.go": opsHeader + `		dbmigrate.CreateTable("products",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("title", dbmigrate.String),
			dbmigrate.Col("note", dbmigrate.Text).Nullable(),
			dbmigrate.Col("owner_id", dbmigrate.String).References("users.id").OnDeleteCascade(),
		),
		dbmigrate.CreateIndex("products", "products_title_key", true, "title"),
` + opsFooter,
		"0002_raw.go": `package migrations

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/dennys-bd/gonext/dbmigrate"
)

func init() {
	dbmigrate.Register(func(context.Context, *bun.DB) error { return nil }, func(context.Context, *bun.DB) error { return nil })
}
`,
		"0003_rename.go": opsHeader + "\t\tdbmigrate.RenameColumn(\"products\", \"title\", \"name\"),\n\t\tdbmigrate.AddColumn(\"products\", dbmigrate.Col(\"sku\", dbmigrate.String).DefaultTo(\"''\")),\n" + opsFooter,
	})

	var warnings []string
	state, err := Replay(dir, func(s string) { warnings = append(warnings, s) })
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	p := state.Tables["products"]
	wantCols := []dbmigrate.Column{
		{Name: "id", Type: dbmigrate.String, PrimaryKey: true},
		{Name: "name", Type: dbmigrate.String},
		{Name: "note", Type: dbmigrate.Text, Null: true},
		{Name: "owner_id", Type: dbmigrate.String, Ref: "users.id", Cascade: true},
		{Name: "sku", Type: dbmigrate.String},
	}
	if !reflect.DeepEqual(p.Columns, wantCols) {
		t.Errorf("columns:\n got %+v\nwant %+v", p.Columns, wantCols)
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "warning: ") || !strings.HasSuffix(warnings[0], "0002_raw.go: not tracked by makemigrations") {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestReplay_NonLiteralOperationFails(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"0001_x.go": "package migrations\n\nimport \"github.com/dennys-bd/gonext/dbmigrate\"\n\nvar ops = []dbmigrate.Operation{}\n\nfunc init() {\n\tdbmigrate.Operations(ops)\n}\n",
	})
	_, err := Replay(dir, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "0001_x.go:8:") || !strings.Contains(err.Error(), "not written literally") {
		t.Errorf("Replay: got %v, want a positioned not-written-literally error", err)
	}
}
