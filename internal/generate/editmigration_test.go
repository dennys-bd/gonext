package generate

import (
	"reflect"
	"strings"
	"testing"
)

func mustOps(t *testing.T, spec ResourceEditSpec) editOps {
	t.Helper()
	spec.Domain, spec.Name = "example", "product"
	ops, err := validateEdit(spec, productFields(t))
	if err != nil {
		t.Fatalf("validateEdit: %v", err)
	}
	return ops
}

func field(name, typ string) resourceField {
	return resourceField{Name: name, Column: name, Type: fieldTypes[typ]}
}

func TestEditOperations_Mixed(t *testing.T) {
	ops := editOps{
		dropConstraint: []string{"products_price_check"},
		dropIndex:      []string{"products_title_idx"},
		removes:        []removeOp{{field: field("legacy", "string"), hasDown: true, downInitial: "''"}},
		renames:        []renameOp{{from: field("title", "string"), to: field("name", "string")}},
		retypes:        []retypeOp{{from: field("price", "int"), to: field("price", "int64")}},
		adds:           []addOp{{field: field("sku", "string"), initial: "'unknown'"}},
		index:          [][]string{{"name"}},
		unique:         [][]string{{"sku"}},
		checks:         []NamedExpr{{Name: "price_positive", Expr: "price > 0"}},
		refs:           []ForeignKey{{Field: "owner_id", Table: "users", Cascade: true}},
	}
	want := []string{
		`dbmigrate.DropConstraint("products", "products_price_check")`,
		`dbmigrate.DropIndex("products", "products_title_idx", false)`,
		`dbmigrate.DropColumn("products", dbmigrate.Col("legacy", dbmigrate.String).DefaultTo("''"))`,
		`dbmigrate.RenameColumn("products", "title", "name")`,
		`dbmigrate.AlterColumnType("products", dbmigrate.Col("price", dbmigrate.Int), dbmigrate.Col("price", dbmigrate.BigInt), "")`,
		`dbmigrate.AddColumn("products", dbmigrate.Col("sku", dbmigrate.String).DefaultTo("'unknown'"))`,
		`dbmigrate.CreateIndex("products", "products_name_idx", false, "name")`,
		`dbmigrate.CreateIndex("products", "products_sku_key", true, "sku")`,
		`dbmigrate.AddCheck("products", "products_price_positive_check", "price > 0")`,
		`dbmigrate.AddForeignKey("products", "owner_id", "users.id", true)`,
	}
	if got := editOperations("products", ops); !reflect.DeepEqual(got, want) {
		t.Errorf("editOperations:\n got %q\nwant %q", got, want)
	}
}

func TestEditOperations_IrreversibleRemove(t *testing.T) {
	ops := editOps{removes: []removeOp{{field: field("legacy", "string")}}}
	want := []string{`dbmigrate.DropColumn("products", dbmigrate.Col("legacy", dbmigrate.String))`}
	if got := editOperations("products", ops); !reflect.DeepEqual(got, want) {
		t.Errorf("editOperations = %q, want %q", got, want)
	}
}

func TestRenderEditMigration(t *testing.T) {
	src, err := renderEditMigration("products", editOps{adds: []addOp{{field: field("sku", "string"), initial: "'x'"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := `package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.AddColumn("products", dbmigrate.Col("sku", dbmigrate.String).DefaultTo("'x'")),
	})
}
`
	if src != want {
		t.Errorf("renderEditMigration:\n%s\nwant:\n%s", src, want)
	}
}

func TestCheckDialect(t *testing.T) {
	retype := editOps{retypes: []retypeOp{{from: field("price", "int"), to: field("price", "int64")}}}
	check := editOps{checks: []NamedExpr{{Name: "c", Expr: "1"}}}
	if err := checkDialect("postgres", "products", retype); err != nil {
		t.Errorf("postgres retype: %v", err)
	}
	if err := checkDialect("", "products", retype); err != nil {
		t.Errorf("unset database retype: %v", err)
	}
	err := checkDialect("sqlite", "products", retype)
	if err == nil || err.Error() != "sqlite cannot change a column's type (products.price); write that migration by hand" {
		t.Errorf("sqlite retype: got %v", err)
	}
	err = checkDialect("sqlite", "products", check)
	if err == nil || !strings.HasPrefix(err.Error(), "sqlite cannot add or drop constraints on an existing table (products)") {
		t.Errorf("sqlite check: got %v", err)
	}
	if err := checkDialect("mysql", "products", editOps{retypes: []retypeOp{{from: field("price", "int"), to: field("price", "int64"), using: "price * 100"}}}); err == nil {
		t.Error("mysql retype with --using: want an error")
	}
}

func TestEditMigrationName(t *testing.T) {
	tests := []struct {
		spec ResourceEditSpec
		want string
	}{
		{ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", HasInitial: true}}}, "add_sku_to_products"},
		{ResourceEditSpec{Remove: []FieldRemove{{Name: "price"}}}, "remove_price_from_products"},
		{ResourceEditSpec{Rename: []FieldRename{{Old: "title", New: "name"}}}, "rename_title_to_name_in_products"},
		{ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "int64"}}}, "retype_price_in_products"},
		{ResourceEditSpec{Index: [][]string{{"title"}}}, "add_index_to_products"},
		{ResourceEditSpec{Unique: [][]string{{"title"}}}, "add_unique_to_products"},
		{ResourceEditSpec{Check: []NamedExpr{{Name: "c", Expr: "true"}}}, "add_check_to_products"},
		{ResourceEditSpec{References: []ForeignKey{{Field: "title", Table: "users"}}}, "add_fkey_to_products"},
		{ResourceEditSpec{DropIndex: []string{"x"}}, "drop_index_from_products"},
		{ResourceEditSpec{DropConstraint: []string{"x"}}, "drop_constraint_from_products"},
		{ResourceEditSpec{Index: [][]string{{"title"}}, Unique: [][]string{{"price"}}}, "edit_products"},
	}
	for _, tt := range tests {
		if got := editMigrationName("products", mustOps(t, tt.spec)); got != tt.want {
			t.Errorf("editMigrationName(%+v) = %q, want %q", tt.spec, got, tt.want)
		}
	}
}

func TestEditOperations_DropUniqueKeyIsAnIndex(t *testing.T) {
	ops := editOps{dropConstraint: []string{"products_sku_key", "products_price_check"}}
	want := []string{
		`dbmigrate.DropIndex("products", "products_sku_key", true)`,
		`dbmigrate.DropConstraint("products", "products_price_check")`,
	}
	if got := editOperations("products", ops); !reflect.DeepEqual(got, want) {
		t.Errorf("editOperations = %q, want %q", got, want)
	}
	if err := checkDialect("sqlite", "products", editOps{dropConstraint: []string{"products_sku_key"}}); err != nil {
		t.Errorf("sqlite dropping a unique key: %v", err)
	}
}
