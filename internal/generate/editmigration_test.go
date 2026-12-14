package generate

import (
	"go/parser"
	"go/token"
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

func TestEditStatements_Mixed(t *testing.T) {
	ops := mustOps(t, ResourceEditSpec{
		Add:            []FieldAdd{{Name: "sku", Type: "string", Initial: "it's", HasInitial: true}},
		Remove:         []FieldRemove{{Name: "price", DownInitial: "0", HasDownInitial: true}},
		Rename:         []FieldRename{{Old: "title", New: "name"}},
		Index:          [][]string{{"name", "created_at"}},
		Unique:         [][]string{{"sku"}},
		Check:          []NamedExpr{{Name: "sku_not_blank", Expr: "sku <> ''"}},
		References:     []ForeignKey{{Field: "sku", Table: "skus", Cascade: true}},
		DropIndex:      []string{"products_old_idx"},
		DropConstraint: []string{"products_old_key"},
	})
	got := editStatements("products", ops)
	wantUp := []string{
		"ALTER TABLE products DROP CONSTRAINT products_old_key",
		"DROP INDEX products_old_idx",
		"ALTER TABLE products DROP COLUMN price",
		"ALTER TABLE products RENAME COLUMN title TO name",
		"ALTER TABLE products ADD COLUMN sku text NOT NULL DEFAULT 'it''s'",
		"ALTER TABLE products ALTER COLUMN sku DROP DEFAULT",
		"CREATE INDEX products_name_created_at_idx ON products (name, created_at)",
		"ALTER TABLE products ADD CONSTRAINT products_sku_key UNIQUE (sku)",
		"ALTER TABLE products ADD CONSTRAINT products_sku_not_blank_check CHECK (sku <> '')",
		"ALTER TABLE products ADD CONSTRAINT products_sku_fkey FOREIGN KEY (sku) REFERENCES skus(id) ON DELETE CASCADE",
	}
	wantDown := []string{
		"ALTER TABLE products DROP CONSTRAINT products_sku_fkey",
		"ALTER TABLE products DROP CONSTRAINT products_sku_not_blank_check",
		"ALTER TABLE products DROP CONSTRAINT products_sku_key",
		"DROP INDEX products_name_created_at_idx",
		"ALTER TABLE products DROP COLUMN sku",
		"ALTER TABLE products RENAME COLUMN name TO title",
		"ALTER TABLE products ADD COLUMN price integer NOT NULL DEFAULT 0",
		"ALTER TABLE products ALTER COLUMN price DROP DEFAULT",
	}
	if strings.Join(got.up, "\n") != strings.Join(wantUp, "\n") {
		t.Errorf("up:\n%s\nwant:\n%s", strings.Join(got.up, "\n"), strings.Join(wantUp, "\n"))
	}
	if strings.Join(got.down, "\n") != strings.Join(wantDown, "\n") {
		t.Errorf("down:\n%s\nwant:\n%s", strings.Join(got.down, "\n"), strings.Join(wantDown, "\n"))
	}
	wantComments := []string{
		"dropped products_old_key: recreate by hand when rolling back",
		"dropped products_old_idx: recreate by hand when rolling back",
	}
	if strings.Join(got.downComments, "\n") != strings.Join(wantComments, "\n") || got.irreversible != "" {
		t.Errorf("downComments = %q, irreversible = %q", got.downComments, got.irreversible)
	}
}

func TestEditStatements_Retype(t *testing.T) {
	ops := mustOps(t, ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "int64"}}})
	got := editStatements("products", ops)
	if got.up[0] != "ALTER TABLE products ALTER COLUMN price TYPE bigint USING price::bigint" {
		t.Errorf("up = %q", got.up)
	}
	if got.down[0] != "ALTER TABLE products ALTER COLUMN price TYPE integer USING price::integer" {
		t.Errorf("down = %q", got.down)
	}
	using := mustOps(t, ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "float", Using: "price / 100.0"}}})
	if got := editStatements("products", using); got.up[0] != "ALTER TABLE products ALTER COLUMN price TYPE double precision USING price / 100.0" {
		t.Errorf("up with --using = %q", got.up)
	}
}

func TestEditStatements_Irreversible(t *testing.T) {
	got := editStatements("products", mustOps(t, ResourceEditSpec{Remove: []FieldRemove{{Name: "price"}}}))
	if got.irreversible != "price" {
		t.Errorf("irreversible = %q, want price", got.irreversible)
	}
	if got := editStatements("products", mustOps(t, ResourceEditSpec{References: []ForeignKey{{Field: "id", Table: "users"}}})); !strings.HasSuffix(got.up[0], "ON DELETE RESTRICT") {
		t.Errorf("references up = %q", got.up)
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

func TestRenderEditMigration(t *testing.T) {
	m := migrationSQL{
		up:           []string{"ALTER TABLE products DROP COLUMN price"},
		downComments: []string{"dropped products_old_idx: recreate by hand when rolling back"},
		irreversible: "price",
	}
	body, err := renderEditMigration("remove_price_from_products", m)
	if err != nil {
		t.Fatalf("renderEditMigration: %v", err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "m.go", body, 0); err != nil {
		t.Fatalf("rendered migration does not parse: %v\n%s", err, body)
	}
	for _, want := range []string{
		`"ALTER TABLE products DROP COLUMN price",`,
		`// dropped products_old_idx: recreate by hand when rolling back`,
		`return fmt.Errorf("migration %s is irreversible: column %s was dropped without a rollback value", "remove_price_from_products", "price")`,
		`"fmt"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered migration lacks %q:\n%s", want, body)
		}
	}
	reversible, err := renderEditMigration("add_index_to_products", migrationSQL{up: []string{"CREATE INDEX a ON products (title)"}, down: []string{"DROP INDEX a"}})
	if err != nil || strings.Contains(reversible, `"fmt"`) || !strings.Contains(reversible, `"DROP INDEX a",`) {
		t.Errorf("reversible migration (err %v):\n%s", err, reversible)
	}
}
