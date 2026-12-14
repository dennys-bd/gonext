package generate

import (
	"reflect"
	"strings"
	"testing"
)

func productFields(t *testing.T) []resourceField {
	t.Helper()
	fields, err := parseFields([]string{"title:string", "price:int"})
	if err != nil {
		t.Fatal(err)
	}
	return fields
}

func TestParseEditFlag(t *testing.T) {
	tests := []struct {
		name, flag, value string
		start, want       ResourceEditSpec
		wantErr           string
	}{
		{name: "add with initial", flag: "add", value: "sku:string=x", want: ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}}},
		{name: "add with empty initial", flag: "add", value: "sku:string=", want: ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", HasInitial: true}}}},
		{name: "add without initial", flag: "add", value: "qty:int", want: ResourceEditSpec{Add: []FieldAdd{{Name: "qty", Type: "int"}}}},
		{name: "add without type", flag: "add", value: "sku", wantErr: `invalid --add "sku": use name:type[=initial]`},
		{name: "remove with down initial", flag: "remove", value: "price=0", want: ResourceEditSpec{Remove: []FieldRemove{{Name: "price", DownInitial: "0", HasDownInitial: true}}}},
		{name: "rename", flag: "rename", value: "title=name", want: ResourceEditSpec{Rename: []FieldRename{{Old: "title", New: "name"}}}},
		{name: "rename without new", flag: "rename", value: "title", wantErr: `invalid --rename "title": use old=new`},
		{name: "retype", flag: "retype", value: "price:int64", want: ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "int64"}}}},
		{name: "using after retype", flag: "using", value: "price=round(price)", start: ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "int64"}}}, want: ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "int64", Using: "round(price)"}}}},
		{name: "using before retype", flag: "using", value: "price=round(price)", wantErr: `invalid --using "price=round(price)": --retype price must come first`},
		{name: "index", flag: "index", value: "title,price", want: ResourceEditSpec{Index: [][]string{{"title", "price"}}}},
		{name: "unique with empty column", flag: "unique", value: "sku,", wantErr: `invalid --unique "sku,": use field[,field…]`},
		{name: "check", flag: "check", value: "positive_price=price > 0", want: ResourceEditSpec{Check: []NamedExpr{{Name: "positive_price", Expr: "price > 0"}}}},
		{name: "check with bad name", flag: "check", value: "Bad=price > 0", wantErr: `invalid --check "Bad=price > 0": use name=<sql expr> with a snake_case name`},
		{name: "references", flag: "references", value: "owner_id=users", want: ResourceEditSpec{References: []ForeignKey{{Field: "owner_id", Table: "users"}}}},
		{name: "references cascade", flag: "references", value: "owner_id=users:cascade", want: ResourceEditSpec{References: []ForeignKey{{Field: "owner_id", Table: "users", Cascade: true}}}},
		{name: "references bad mode", flag: "references", value: "owner_id=users:nullify", wantErr: `invalid --references "owner_id=users:nullify": use field=table[:cascade]`},
		{name: "drop index", flag: "drop-index", value: "products_title_idx", want: ResourceEditSpec{DropIndex: []string{"products_title_idx"}}},
		{name: "drop constraint bad name", flag: "drop-constraint", value: "x;drop", wantErr: `invalid --drop-constraint "x;drop": use a snake_case name`},
		{name: "unknown flag", flag: "bogus", value: "x", wantErr: `unknown flag "--bogus"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseEditFlag(tt.start, tt.flag, tt.value)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestValidateInitial(t *testing.T) {
	tests := []struct {
		typ, value, wantErr string
	}{
		{typ: "string", value: "it's"},
		{typ: "string", value: ""},
		{typ: "int", value: "42"},
		{typ: "int", value: "4294967296", wantErr: `invalid initial value "4294967296" for int field "f"`},
		{typ: "int64", value: "4294967296"},
		{typ: "float", value: "9.5"},
		{typ: "float", value: "NaN", wantErr: `invalid initial value "NaN" for float field "f"`},
		{typ: "bool", value: "true"},
		{typ: "bool", value: "yes", wantErr: `invalid initial value "yes" for bool field "f"`},
		{typ: "time", value: "now"},
		{typ: "time", value: "2026-01-02T03:04:05Z"},
		{typ: "time", value: "yesterday", wantErr: `invalid initial value "yesterday" for time field "f"`},
		{typ: "uuid", value: "x", wantErr: `unknown type "uuid" for field "f": use string, int, int64, float, bool or time`},
	}
	for _, tt := range tests {
		err := ValidateInitial(tt.typ, "f", tt.value)
		if tt.wantErr == "" && err != nil {
			t.Errorf("ValidateInitial(%s, %q): unexpected error %v", tt.typ, tt.value, err)
		}
		if tt.wantErr != "" && (err == nil || err.Error() != tt.wantErr) {
			t.Errorf("ValidateInitial(%s, %q): err = %v, want %q", tt.typ, tt.value, err, tt.wantErr)
		}
	}
}

func TestSQLInitialLiterals(t *testing.T) {
	cases := map[string][2]string{
		"string": {"it's", "'it''s'"},
		"float":  {"9.50", "9.5"},
		"time":   {"now", "now()"},
		"bool":   {"false", "false"},
	}
	for typ, c := range cases {
		got, err := sqlInitial(fieldTypes[typ], c[0])
		if err != nil || got != c[1] {
			t.Errorf("sqlInitial(%s, %q) = %q, %v; want %q", typ, c[0], got, err, c[1])
		}
	}
}

func TestValidateEdit(t *testing.T) {
	tests := []struct {
		name    string
		spec    ResourceEditSpec
		wantErr string
	}{
		{name: "nothing to do", spec: ResourceEditSpec{}, wantErr: "resource edit needs at least one operation"},
		{name: "add", spec: ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}}},
		{name: "add existing", spec: ResourceEditSpec{Add: []FieldAdd{{Name: "title", Type: "string", Initial: "x", HasInitial: true}}}, wantErr: `field "title" already exists`},
		{name: "add implicit", spec: ResourceEditSpec{Add: []FieldAdd{{Name: "id", Type: "string", Initial: "x", HasInitial: true}}}, wantErr: `field "id" is implicit`},
		{name: "add named like the resource", spec: ResourceEditSpec{Add: []FieldAdd{{Name: "product", Type: "string", Initial: "x", HasInitial: true}}}, wantErr: `field "product" is reserved`},
		{name: "add without initial", spec: ResourceEditSpec{Add: []FieldAdd{{Name: "qty", Type: "int"}}}, wantErr: "--add qty: an initial value for existing rows is required (use qty:int=<value>)"},
		{name: "add with bad initial", spec: ResourceEditSpec{Add: []FieldAdd{{Name: "qty", Type: "int", Initial: "many", HasInitial: true}}}, wantErr: `invalid initial value "many" for int field "qty"`},
		{name: "remove missing", spec: ResourceEditSpec{Remove: []FieldRemove{{Name: "sku"}}}, wantErr: `field "sku" does not exist`},
		{name: "remove implicit", spec: ResourceEditSpec{Remove: []FieldRemove{{Name: "created_at"}}}, wantErr: `field "created_at" is implicit`},
		{name: "rename onto existing", spec: ResourceEditSpec{Rename: []FieldRename{{Old: "title", New: "price"}}}, wantErr: `field "price" already exists`},
		{name: "rename and remove one field", spec: ResourceEditSpec{Rename: []FieldRename{{Old: "title", New: "name"}}, Remove: []FieldRemove{{Name: "title"}}}, wantErr: `field "title" appears in more than one operation`},
		{name: "retype to same type", spec: ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "int"}}}, wantErr: `field "price" is already int`},
		{name: "retype to unknown type", spec: ResourceEditSpec{Retype: []FieldRetype{{Name: "price", Type: "money"}}}, wantErr: `unknown type "money" for field "price": use string, int, int64, float, bool or time`},
		{name: "index on renamed field", spec: ResourceEditSpec{Rename: []FieldRename{{Old: "title", New: "name"}}, Index: [][]string{{"name"}}}},
		{name: "index on old name", spec: ResourceEditSpec{Rename: []FieldRename{{Old: "title", New: "name"}}, Index: [][]string{{"title"}}}, wantErr: `field "title" does not exist`},
		{name: "unique on implicit", spec: ResourceEditSpec{Unique: [][]string{{"created_at"}}}},
		{name: "references non-string", spec: ResourceEditSpec{References: []ForeignKey{{Field: "price", Table: "users"}}}, wantErr: "--references price: column must be string to reference users(id)"},
		{name: "references added string", spec: ResourceEditSpec{Add: []FieldAdd{{Name: "owner_id", Type: "string", Initial: "u-1", HasInitial: true}}, References: []ForeignKey{{Field: "owner_id", Table: "users"}}}},
		{name: "drop only", spec: ResourceEditSpec{DropIndex: []string{"products_title_idx"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.spec.Domain, tt.spec.Name = "example", "product"
			ops, err := validateEdit(tt.spec, productFields(t))
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ops.count() == 0 {
				t.Fatal("validateEdit returned no operations")
			}
		})
	}
}

func TestValidateEdit_ResolvesFields(t *testing.T) {
	spec := ResourceEditSpec{Domain: "example", Name: "product",
		Add:    []FieldAdd{{Name: "sku", Type: "string", Initial: "it's", HasInitial: true}},
		Rename: []FieldRename{{Old: "title", New: "name"}},
		Retype: []FieldRetype{{Name: "price", Type: "int64", Using: "round(price)"}},
	}
	ops, err := validateEdit(spec, productFields(t))
	if err != nil {
		t.Fatal(err)
	}
	if ops.adds[0].initial != "'it''s'" || ops.adds[0].field.Pascal != "Sku" {
		t.Errorf("add = %+v", ops.adds[0])
	}
	if ops.renames[0].to.Pascal != "Name" || ops.renames[0].to.Type.Token != "string" {
		t.Errorf("rename = %+v", ops.renames[0])
	}
	if ops.retypes[0].to.Type.Go != "int64" || ops.retypes[0].from.Type.Go != "int" || ops.retypes[0].using != "round(price)" {
		t.Errorf("retype = %+v", ops.retypes[0])
	}
	after := fieldsAfter(productFields(t), ops)
	if _, ok := after["title"]; ok || !strings.Contains(after["name"].Pascal, "Name") {
		t.Errorf("fieldsAfter = %v", after)
	}
}
