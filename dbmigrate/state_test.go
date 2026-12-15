package dbmigrate

import (
	"reflect"
	"testing"
)

func TestState_Apply(t *testing.T) {
	s := NewState()
	err := s.Apply(
		CreateTable("products", Col("id", String).PK(), Col("title", String), Col("price", Int), Col("owner_id", String)),
		CreateIndex("products", "products_title_key", true, "title"),
		AddColumn("products", Col("sku", String).DefaultTo("''")),
		RenameColumn("products", "title", "name"),
		AlterColumnType("products", Col("price", Int), Col("price", BigInt), ""),
		AddForeignKey("products", "owner_id", "users.id", true),
		AddCheck("products", "products_price_check", "price > 0"),
		RunSQL("UPDATE products SET sku = id", ""),
	)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	p := s.Tables["products"]
	wantCols := []Column{
		{Name: "id", Type: String, PrimaryKey: true},
		{Name: "name", Type: String},
		{Name: "price", Type: BigInt},
		{Name: "owner_id", Type: String, Ref: "users.id", Cascade: true},
		{Name: "sku", Type: String},
	}
	if !reflect.DeepEqual(p.Columns, wantCols) {
		t.Errorf("columns:\n got %+v\nwant %+v", p.Columns, wantCols)
	}
	if want := []Index{{Name: "products_title_key", Unique: true, Columns: []string{"name"}}}; !reflect.DeepEqual(p.Indexes, want) {
		t.Errorf("indexes = %+v, want %+v", p.Indexes, want)
	}

	if err := s.Apply(DropConstraint("products", "products_owner_id_fkey"), DropColumn("products", Col("name", String))); err != nil {
		t.Fatal(err)
	}
	if c, _ := p.Column("owner_id"); c.Ref != "" {
		t.Errorf("owner_id still references %q after DropConstraint", c.Ref)
	}
	if len(p.Indexes) != 0 {
		t.Errorf("dropping name left indexes %+v", p.Indexes)
	}
	if err := s.Apply(DropTable("products")); err != nil || len(s.Tables) != 0 {
		t.Errorf("DropTable: err %v, tables %v", err, s.Tables)
	}
}

func TestState_ApplyErrors(t *testing.T) {
	tests := []struct {
		name string
		ops  []Operation
		want string
	}{
		{"duplicate table", []Operation{CreateTable("t"), CreateTable("t")}, "dbmigrate: table t already exists"},
		{"missing table", []Operation{AddColumn("t", Col("a", Int))}, "dbmigrate: no table t"},
		{"missing column", []Operation{CreateTable("t"), RenameColumn("t", "a", "b")}, "dbmigrate: no column t.a"},
		{"duplicate column", []Operation{CreateTable("t", Col("a", Int)), AddColumn("t", Col("a", Int))}, "dbmigrate: column t.a already exists"},
		{"missing index", []Operation{CreateTable("t"), DropIndex("t", "t_a_idx", false)}, "dbmigrate: no index t_a_idx on t"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewState().Apply(tt.ops...)
			if err == nil || err.Error() != tt.want {
				t.Errorf("Apply: got %v, want %q", err, tt.want)
			}
		})
	}
}
