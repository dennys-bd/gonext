package makemigrations

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dennys-bd/gonext/dbmigrate"
)

func state(t *testing.T, ops ...dbmigrate.Operation) *dbmigrate.State {
	t.Helper()
	s := dbmigrate.NewState()
	if err := s.Apply(ops...); err != nil {
		t.Fatal(err)
	}
	return s
}

func never(table, from, to string) (bool, error)  { return false, nil }
func always(table, from, to string) (bool, error) { return true, nil }

func sources(cs []change) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.src
	}
	return out
}

func TestDiff_NoChange(t *testing.T) {
	s := state(t,
		dbmigrate.CreateTable("users", dbmigrate.Col("id", dbmigrate.String).PK(), dbmigrate.Col("email", dbmigrate.String)),
		dbmigrate.CreateIndex("users", "users_email_key", true, "email"),
		dbmigrate.CreateIndex("users", "users_email_idx", false, "email"),
		dbmigrate.CreateTable("permissions", dbmigrate.Col("id", dbmigrate.String).PK()),
	)
	models := []Model{{Table: "users", Columns: []dbmigrate.Column{
		{Name: "id", Type: dbmigrate.String, PrimaryKey: true},
		{Name: "email", Type: dbmigrate.String},
	}, Uniques: [][]string{{"email"}}}}
	var warnings []string
	cs, err := diff(s, models, never, func(w string) { warnings = append(warnings, w) })
	if err != nil || len(cs) != 0 {
		t.Fatalf("diff = %v, %v; want no change", sources(cs), err)
	}
	if want := []string{"warning: table permissions has no model; makemigrations never drops tables"}; !reflect.DeepEqual(warnings, want) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
}

func TestDiff_Order(t *testing.T) {
	s := state(t, dbmigrate.CreateTable("products",
		dbmigrate.Col("id", dbmigrate.String).PK(),
		dbmigrate.Col("title", dbmigrate.String),
		dbmigrate.Col("legacy", dbmigrate.Int),
		dbmigrate.Col("price", dbmigrate.Int),
		dbmigrate.Col("owner_id", dbmigrate.String),
	))
	models := []Model{
		{Table: "products", Columns: []dbmigrate.Column{
			{Name: "id", Type: dbmigrate.String, PrimaryKey: true},
			{Name: "name", Type: dbmigrate.String},
			{Name: "price", Type: dbmigrate.BigInt},
			{Name: "owner_id", Type: dbmigrate.String, Ref: "users.id"},
			{Name: "sku", Type: dbmigrate.String, Default: "''"},
		}, Uniques: [][]string{{"name"}}},
		{Table: "tags", Columns: []dbmigrate.Column{{Name: "id", Type: dbmigrate.String, PrimaryKey: true}}},
	}
	cs, err := diff(s, models, always, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`dbmigrate.DropColumn("products", dbmigrate.Col("legacy", dbmigrate.Int))`,
		`dbmigrate.RenameColumn("products", "title", "name")`,
		`dbmigrate.AlterColumnType("products", dbmigrate.Col("price", dbmigrate.Int), dbmigrate.Col("price", dbmigrate.BigInt), "")`,
		`dbmigrate.AddColumn("products", dbmigrate.Col("sku", dbmigrate.String).DefaultTo("''"))`,
		`dbmigrate.CreateTable("tags", dbmigrate.Col("id", dbmigrate.String).PK())`,
		`dbmigrate.CreateIndex("products", "products_name_key", true, "name")`,
		`dbmigrate.AddForeignKey("products", "owner_id", "users.id", false)`,
	}
	if got := sources(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("diff:\n got %q\nwant %q", got, want)
	}
}

func TestDiff_Errors(t *testing.T) {
	s := state(t, dbmigrate.CreateTable("products", dbmigrate.Col("id", dbmigrate.String).PK()))
	models := []Model{{Table: "products", Columns: []dbmigrate.Column{
		{Name: "id", Type: dbmigrate.String, PrimaryKey: true},
		{Name: "sku", Type: dbmigrate.String},
	}}}
	_, err := diff(s, models, never, func(string) {})
	if err == nil || err.Error() != "products.sku is NOT NULL with no default; add a default or make it a pointer" {
		t.Errorf("diff: got %v", err)
	}
}

func TestNewRenamer(t *testing.T) {
	r, err := NewRenamer([]string{"products.title:name"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := r("products", "title", "name"); !ok || err != nil {
		t.Errorf("covered rename = %v, %v; want true, nil", ok, err)
	}
	_, err = r("products", "legacy", "sku")
	want := "ambiguous change on products: legacy removed, sku added; pass --rename=products.legacy:sku or split the change"
	if err == nil || err.Error() != want {
		t.Errorf("uncovered rename without a TTY: got %v, want %q", err, want)
	}

	var asked string
	r, _ = NewRenamer(nil, func(q string) (bool, error) { asked = q; return false, nil })
	if ok, _ := r("products", "legacy", "sku"); ok || asked != "Did you rename products.legacy to sku? [y/N] " {
		t.Errorf("TTY rename = %v, asked %q", ok, asked)
	}

	if _, err := NewRenamer([]string{"products-title"}, nil); err == nil || !strings.Contains(err.Error(), "--rename must be <table>.<old>:<new>") {
		t.Errorf("malformed --rename: got %v", err)
	}
}

func TestDiff_RetypeKeepsNullability(t *testing.T) {
	s := state(t, dbmigrate.CreateTable("products",
		dbmigrate.Col("id", dbmigrate.String).PK(),
		dbmigrate.Col("price", dbmigrate.Int).Nullable(),
	))
	models := []Model{{Table: "products", Columns: []dbmigrate.Column{
		{Name: "id", Type: dbmigrate.String, PrimaryKey: true},
		{Name: "price", Type: dbmigrate.BigInt, Null: true},
	}}}
	cs, err := diff(s, models, never, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`dbmigrate.AlterColumnType("products", dbmigrate.Col("price", dbmigrate.Int).Nullable(), dbmigrate.Col("price", dbmigrate.BigInt).Nullable(), "")`}
	if got := sources(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("diff = %q, want %q", got, want)
	}
}
