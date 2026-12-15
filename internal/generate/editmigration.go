package generate

import (
	"fmt"
	"go/format"
	"strconv"
	"strings"
)

func q(s string) string { return strconv.Quote(s) }

func colSource(f resourceField, literal string) string {
	s := "dbmigrate.Col(" + q(f.Column) + ", dbmigrate." + f.Type.Op + ")"
	if literal != "" {
		s += ".DefaultTo(" + q(literal) + ")"
	}
	return s
}

// editOperations renders ops as dbmigrate calls on table, in the order the
// spec fixes: drops first (they name what exists before the run), creations
// last (they name fields by their post-run names).
func editOperations(table string, ops editOps) []string {
	var out []string
	t := q(table)
	for _, name := range ops.dropConstraint {
		if isUniqueKey(name) {
			out = append(out, "dbmigrate.DropIndex("+t+", "+q(name)+", true)")
			continue
		}
		out = append(out, "dbmigrate.DropConstraint("+t+", "+q(name)+")")
	}
	for _, name := range ops.dropIndex {
		out = append(out, "dbmigrate.DropIndex("+t+", "+q(name)+", false)")
	}
	for _, r := range ops.removes {
		literal := ""
		if r.hasDown {
			literal = r.downInitial
		}
		out = append(out, "dbmigrate.DropColumn("+t+", "+colSource(r.field, literal)+")")
	}
	for _, r := range ops.renames {
		out = append(out, "dbmigrate.RenameColumn("+t+", "+q(r.from.Column)+", "+q(r.to.Column)+")")
	}
	for _, r := range ops.retypes {
		from := r.from
		from.Column = r.to.Column // a retyped column already carries its post-rename name
		out = append(out, "dbmigrate.AlterColumnType("+t+", "+colSource(from, "")+", "+colSource(r.to, "")+", "+q(r.using)+")")
	}
	for _, a := range ops.adds {
		out = append(out, "dbmigrate.AddColumn("+t+", "+colSource(a.field, a.initial)+")")
	}
	for _, cols := range ops.index {
		out = append(out, indexSource(table, cols, false))
	}
	for _, cols := range ops.unique {
		out = append(out, indexSource(table, cols, true))
	}
	for _, c := range ops.checks {
		out = append(out, "dbmigrate.AddCheck("+t+", "+q(table+"_"+c.Name+"_check")+", "+q(c.Expr)+")")
	}
	for _, ref := range ops.refs {
		out = append(out, "dbmigrate.AddForeignKey("+t+", "+q(ref.Field)+", "+q(ref.Table+".id")+", "+strconv.FormatBool(ref.Cascade)+")")
	}
	return out
}

func indexSource(table string, cols []string, unique bool) string {
	suffix := "_idx"
	if unique {
		suffix = "_key"
	}
	args := []string{q(table), q(table + "_" + strings.Join(cols, "_") + suffix), strconv.FormatBool(unique)}
	for _, c := range cols {
		args = append(args, q(c))
	}
	return "dbmigrate.CreateIndex(" + strings.Join(args, ", ") + ")"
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

// renderEditMigration renders ops on table as a migrations-package file
// registering them with dbmigrate.Operations.
func renderEditMigration(table string, ops editOps) (string, error) {
	var b strings.Builder
	b.WriteString("package migrations\n\nimport \"github.com/dennys-bd/gonext/dbmigrate\"\n\nfunc init() {\n\tdbmigrate.Operations([]dbmigrate.Operation{\n")
	for _, op := range editOperations(table, ops) {
		b.WriteString("\t\t" + op + ",\n")
	}
	b.WriteString("\t})\n}\n")
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting migration: %w", err)
	}
	return string(src), nil
}

// checkDialect refuses, before anything is written, an edit the project's
// database cannot run.
func checkDialect(database, table string, ops editOps) error {
	switch database {
	case "sqlite":
		if len(ops.retypes) > 0 {
			return fmt.Errorf("sqlite cannot change a column's type (%s.%s); write that migration by hand", table, ops.retypes[0].to.Column)
		}
		if len(ops.checks)+len(ops.refs)+countConstraints(ops.dropConstraint) > 0 {
			return fmt.Errorf("sqlite cannot add or drop constraints on an existing table (%s); write that migration by hand", table)
		}
	case "mysql":
		for _, r := range ops.retypes {
			if r.using != "" {
				return fmt.Errorf("mysql has no USING clause (%s.%s); drop --using or write that migration by hand", table, r.to.Column)
			}
		}
	}
	return nil
}

// isUniqueKey reports whether name is one of gonext's unique keys, which
// --unique creates as a unique index, not a table constraint.
func isUniqueKey(name string) bool { return strings.HasSuffix(name, "_key") }

func countConstraints(names []string) int {
	n := 0
	for _, name := range names {
		if !isUniqueKey(name) {
			n++
		}
	}
	return n
}
