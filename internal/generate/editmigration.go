package generate

import (
	"fmt"
	"go/format"
	"slices"
	"strconv"
	"strings"
)

// migrationSQL is one edit run's DDL: up and down statements in
// execution order, the comments the down function carries, and the
// column whose removal makes the down migration irreversible, if any.
type migrationSQL struct {
	up, down, downComments []string
	irreversible           string
}

func sqlType(f resourceField) string { return strings.TrimSuffix(f.Type.Column, " NOT NULL") }

// editStatements renders ops as DDL on table, in the order the spec fixes:
// drops first (they name what exists before the run), creations last
// (they name fields by their post-run names).
func editStatements(table string, ops editOps) migrationSQL {
	var m migrationSQL
	alter := func(rest string) string { return "ALTER TABLE " + table + " " + rest }
	addColumn := func(f resourceField, literal string) []string {
		return []string{
			alter("ADD COLUMN " + f.Column + " " + sqlType(f) + " NOT NULL DEFAULT " + literal),
			alter("ALTER COLUMN " + f.Column + " DROP DEFAULT"),
		}
	}
	retype := func(col string, to resourceField, using string) string {
		if using == "" {
			using = col + "::" + sqlType(to)
		}
		return alter("ALTER COLUMN " + col + " TYPE " + sqlType(to) + " USING " + using)
	}

	var down [][]string // one entry per up step 3..10, reversed at the end
	for _, name := range ops.dropConstraint {
		m.up = append(m.up, alter("DROP CONSTRAINT "+name))
		m.downComments = append(m.downComments, "dropped "+name+": recreate by hand when rolling back")
	}
	for _, name := range ops.dropIndex {
		m.up = append(m.up, "DROP INDEX "+name)
		m.downComments = append(m.downComments, "dropped "+name+": recreate by hand when rolling back")
	}
	for _, r := range ops.removes {
		m.up = append(m.up, alter("DROP COLUMN "+r.field.Column))
		if !r.hasDown {
			if m.irreversible == "" {
				m.irreversible = r.field.Column
			}
			continue
		}
		down = append(down, addColumn(r.field, r.downInitial))
	}
	for _, r := range ops.renames {
		m.up = append(m.up, alter("RENAME COLUMN "+r.from.Column+" TO "+r.to.Column))
		down = append(down, []string{alter("RENAME COLUMN " + r.to.Column + " TO " + r.from.Column)})
	}
	for _, r := range ops.retypes {
		m.up = append(m.up, retype(r.to.Column, r.to, r.using))
		down = append(down, []string{retype(r.from.Column, r.from, "")})
	}
	for _, a := range ops.adds {
		m.up = append(m.up, addColumn(a.field, a.initial)...)
		down = append(down, []string{alter("DROP COLUMN " + a.field.Column)})
	}
	for _, cols := range ops.index {
		name := table + "_" + strings.Join(cols, "_") + "_idx"
		m.up = append(m.up, "CREATE INDEX "+name+" ON "+table+" ("+strings.Join(cols, ", ")+")")
		down = append(down, []string{"DROP INDEX " + name})
	}
	for _, cols := range ops.unique {
		name := table + "_" + strings.Join(cols, "_") + "_key"
		m.up = append(m.up, alter("ADD CONSTRAINT "+name+" UNIQUE ("+strings.Join(cols, ", ")+")"))
		down = append(down, []string{alter("DROP CONSTRAINT " + name)})
	}
	for _, c := range ops.checks {
		name := table + "_" + c.Name + "_check"
		m.up = append(m.up, alter("ADD CONSTRAINT "+name+" CHECK ("+c.Expr+")"))
		down = append(down, []string{alter("DROP CONSTRAINT " + name)})
	}
	for _, ref := range ops.refs {
		name := table + "_" + ref.Field + "_fkey"
		action := "RESTRICT"
		if ref.Cascade {
			action = "CASCADE"
		}
		m.up = append(m.up, alter("ADD CONSTRAINT "+name+" FOREIGN KEY ("+ref.Field+") REFERENCES "+ref.Table+"(id) ON DELETE "+action))
		down = append(down, []string{alter("DROP CONSTRAINT " + name)})
	}
	slices.Reverse(down)
	for _, stmts := range down {
		m.down = append(m.down, stmts...)
	}
	return m
}

// editMigrationName names the migration after its only operation, or
// edit_<table> when the run has several.
func editMigrationName(table string, ops editOps) string {
	if ops.count() != 1 {
		return "edit_" + table
	}
	switch {
	case len(ops.adds) == 1:
		return "add_" + ops.adds[0].field.Name + "_to_" + table
	case len(ops.removes) == 1:
		return "remove_" + ops.removes[0].field.Name + "_from_" + table
	case len(ops.renames) == 1:
		return "rename_" + ops.renames[0].from.Name + "_to_" + ops.renames[0].to.Name + "_in_" + table
	case len(ops.retypes) == 1:
		return "retype_" + ops.retypes[0].from.Name + "_in_" + table
	case len(ops.index) == 1:
		return "add_index_to_" + table
	case len(ops.unique) == 1:
		return "add_unique_to_" + table
	case len(ops.checks) == 1:
		return "add_check_to_" + table
	case len(ops.refs) == 1:
		return "add_fkey_to_" + table
	case len(ops.dropIndex) == 1:
		return "drop_index_from_" + table
	}
	return "drop_constraint_from_" + table
}

// renderEditMigration renders m as a migrations-package file registering
// one up and one down function.
func renderEditMigration(name string, m migrationSQL) (string, error) {
	var b strings.Builder
	b.WriteString("package migrations\n\nimport (\n\t\"context\"\n")
	if m.irreversible != "" {
		b.WriteString("\t\"fmt\"\n")
	}
	b.WriteString("\n\t\"github.com/uptrace/bun\"\n\n\t\"github.com/dennys-bd/gonext/dbmigrate\"\n)\n\n")
	b.WriteString("func init() {\n\tdbmigrate.Register(\n")
	b.WriteString("\t\tfunc(ctx context.Context, db *bun.DB) error {\n")
	writeExecLoop(&b, m.up)
	b.WriteString("\t\t},\n\t\tfunc(ctx context.Context, db *bun.DB) error {\n")
	for _, c := range m.downComments {
		b.WriteString("\t\t\t// " + c + "\n")
	}
	if m.irreversible != "" {
		fmt.Fprintf(&b, "\t\t\treturn fmt.Errorf(\"migration %%s is irreversible: column %%s was dropped without a rollback value\", %s, %s)\n",
			strconv.Quote(name), strconv.Quote(m.irreversible))
	} else {
		writeExecLoop(&b, m.down)
	}
	b.WriteString("\t\t},\n\t)\n}\n")
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting migration: %w", err)
	}
	return string(src), nil
}

func writeExecLoop(b *strings.Builder, stmts []string) {
	if len(stmts) == 0 {
		b.WriteString("\t\t\treturn nil\n")
		return
	}
	// One transaction, so a failing statement leaves no half-applied schema
	// behind an unrecorded migration.
	b.WriteString("\t\t\treturn db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {\n")
	b.WriteString("\t\t\t\tfor _, stmt := range []string{\n")
	for _, s := range stmts {
		b.WriteString("\t\t\t\t\t" + strconv.Quote(s) + ",\n")
	}
	b.WriteString("\t\t\t\t} {\n\t\t\t\t\tif _, err := tx.ExecContext(ctx, stmt); err != nil {\n\t\t\t\t\t\treturn err\n\t\t\t\t\t}\n\t\t\t\t}\n\t\t\t\treturn nil\n\t\t\t})\n")
}
