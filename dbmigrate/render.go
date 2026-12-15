package dbmigrate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

type flavor int

const (
	postgres flavor = iota
	mysql
	sqlite
)

func (f flavor) String() string { return [...]string{"postgres", "mysql", "sqlite"}[f] }

// typeSQL is indexed by ColumnType, then flavor.
var typeSQL = [][3]string{
	String: {"text", "varchar(255)", "text"},
	Text:   {"text", "longtext", "text"},
	Int:    {"integer", "int", "integer"},
	BigInt: {"bigint", "bigint", "integer"},
	Float:  {"double precision", "double", "real"},
	Bool:   {"boolean", "boolean", "boolean"},
	Time:   {"timestamptz", "datetime(6)", "timestamp"},
}

func flavorOf(db *bun.DB) (flavor, error) {
	switch db.Dialect().Name() {
	case dialect.PG:
		return postgres, nil
	case dialect.MySQL:
		return mysql, nil
	case dialect.SQLite:
		return sqlite, nil
	}
	return 0, fmt.Errorf("%w: dialect %s", ErrUnsupported, db.Dialect().Name())
}

// render returns ops' statements in order, or for down every op's reversal
// in reverse order; any error comes before a single statement is returned.
func render(ops []Operation, f flavor, down bool) ([]string, error) {
	ordered := slices.Clone(ops)
	if down {
		slices.Reverse(ordered)
	}
	var stmts []string
	for _, op := range ordered {
		s, err := op.sql(f, down)
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, s...)
	}
	return stmts, nil
}

func unsupported(f flavor, what string) error {
	return fmt.Errorf("%w: %s on %s", ErrUnsupported, what, f)
}

// ident quotes a name for f. Only MySQL needs it: its reserved words include
// names a schema plausibly uses, such as key.
// ponytail: Postgres and SQLite names go unquoted, as hand-written migrations did;
// quote there too if a user's column hits one of their reserved words.
func ident(f flavor, name string) string {
	if f == mysql {
		return "`" + name + "`"
	}
	return name
}

func idents(f flavor, names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = ident(f, n)
	}
	return strings.Join(out, ", ")
}

func columnSQL(f flavor, c Column) string {
	s := ident(f, c.Name) + " " + typeSQL[c.Type][f]
	if !c.Null {
		s += " NOT NULL"
	}
	return s
}

func splitRef(ref string) (table, column string) {
	table, column, _ = strings.Cut(ref, ".")
	return table, column
}

func onDelete(cascade bool) string {
	if cascade {
		return "CASCADE"
	}
	return "RESTRICT"
}

// fkSQL is the FOREIGN KEY clause, named like AddForeignKey's so
// DropConstraint finds it on every database.
func fkSQL(f flavor, table, column, ref string, cascade bool) string {
	rt, rc := splitRef(ref)
	return "CONSTRAINT " + ident(f, table+"_"+column+"_fkey") + " FOREIGN KEY (" + ident(f, column) + ") REFERENCES " + ident(f, rt) + " (" + ident(f, rc) + ") ON DELETE " + onDelete(cascade)
}

func alterTable(f flavor, table string) string { return "ALTER TABLE " + ident(f, table) + " " }

func createTableSQL(f flavor, table string, cols []Column) string {
	parts := make([]string, 0, len(cols)+2)
	var pk []string
	for _, c := range cols {
		parts = append(parts, columnSQL(f, c))
		if c.PrimaryKey {
			pk = append(pk, c.Name)
		}
	}
	if len(pk) > 0 {
		parts = append(parts, "PRIMARY KEY ("+idents(f, pk)+")")
	}
	for _, c := range cols {
		if c.Ref != "" {
			parts = append(parts, fkSQL(f, table, c.Name, c.Ref, c.Cascade))
		}
	}
	return "CREATE TABLE " + ident(f, table) + " (" + strings.Join(parts, ", ") + ")"
}

func addColumnSQL(f flavor, table string, c Column) ([]string, error) {
	if c.Ref != "" {
		return nil, fmt.Errorf("dbmigrate: AddColumn %s.%s: use AddForeignKey for the reference", table, c.Name)
	}
	add := alterTable(f, table) + "ADD COLUMN " + columnSQL(f, c)
	if c.Default == "" {
		return []string{add}, nil
	}
	stmts := []string{add + " DEFAULT " + c.Default}
	if f != sqlite { // SQLite cannot drop a column default.
		stmts = append(stmts, alterTable(f, table)+"ALTER COLUMN "+ident(f, c.Name)+" DROP DEFAULT")
	}
	return stmts, nil
}

func dropColumnSQL(f flavor, table, column string) string {
	return alterTable(f, table) + "DROP COLUMN " + ident(f, column)
}

func indexSQL(f flavor, table, name string, unique bool, cols []string) string {
	kind := "INDEX"
	if unique {
		kind = "UNIQUE INDEX"
	}
	return "CREATE " + kind + " " + ident(f, name) + " ON " + ident(f, table) + " (" + idents(f, cols) + ")"
}

func dropIndexSQL(f flavor, table, name string) string {
	if f == mysql {
		return "DROP INDEX " + ident(f, name) + " ON " + ident(f, table)
	}
	return "DROP INDEX " + name
}

func (o createTable) sql(f flavor, down bool) ([]string, error) {
	if down {
		return []string{"DROP TABLE " + ident(f, o.table)}, nil
	}
	return []string{createTableSQL(f, o.table, o.cols)}, nil
}

func (o dropTable) sql(f flavor, down bool) ([]string, error) {
	if !down {
		return []string{"DROP TABLE " + ident(f, o.table)}, nil
	}
	if len(o.cols) == 0 {
		return nil, fmt.Errorf("%w: DropTable %s has no columns to recreate", ErrIrreversible, o.table)
	}
	return []string{createTableSQL(f, o.table, o.cols)}, nil
}

func (o addColumn) sql(f flavor, down bool) ([]string, error) {
	if down {
		return []string{dropColumnSQL(f, o.table, o.col.Name)}, nil
	}
	return addColumnSQL(f, o.table, o.col)
}

func (o dropColumn) sql(f flavor, down bool) ([]string, error) {
	if !down {
		return []string{dropColumnSQL(f, o.table, o.col.Name)}, nil
	}
	if !o.col.Null && o.col.Default == "" {
		return nil, fmt.Errorf("%w: column %s.%s was dropped without a rollback value", ErrIrreversible, o.table, o.col.Name)
	}
	return addColumnSQL(f, o.table, o.col)
}

func (o renameColumn) sql(f flavor, down bool) ([]string, error) {
	from, to := o.from, o.to
	if down {
		from, to = to, from
	}
	return []string{alterTable(f, o.table) + "RENAME COLUMN " + ident(f, from) + " TO " + ident(f, to)}, nil
}

func (o alterColumnType) sql(f flavor, down bool) ([]string, error) {
	to, using := o.to, o.using
	if down {
		to, using = o.from, ""
	}
	switch f {
	case sqlite:
		return nil, unsupported(f, "changing the type of "+o.table+"."+to.Name)
	case mysql:
		if using != "" {
			return nil, unsupported(f, "a USING expression on "+o.table+"."+to.Name)
		}
		return []string{alterTable(f, o.table) + "MODIFY COLUMN " + columnSQL(f, to)}, nil
	}
	typ := typeSQL[to.Type][f]
	if using == "" {
		using = to.Name + "::" + typ
	}
	return []string{alterTable(f, o.table) + "ALTER COLUMN " + to.Name + " TYPE " + typ + " USING " + using}, nil
}

func (o createIndex) sql(f flavor, down bool) ([]string, error) {
	if down {
		return []string{dropIndexSQL(f, o.table, o.name)}, nil
	}
	return []string{indexSQL(f, o.table, o.name, o.unique, o.cols)}, nil
}

func (o dropIndex) sql(f flavor, down bool) ([]string, error) {
	if !down {
		return []string{dropIndexSQL(f, o.table, o.name)}, nil
	}
	if len(o.cols) == 0 {
		return nil, nil // resource edit's contract: recreate by hand when rolling back
	}
	return []string{indexSQL(f, o.table, o.name, o.unique, o.cols)}, nil
}

func (o addForeignKey) sql(f flavor, down bool) ([]string, error) {
	name := o.table + "_" + o.column + "_fkey"
	switch {
	case f == sqlite:
		return nil, unsupported(f, "adding a foreign key to "+o.table)
	case down && f == mysql:
		return []string{alterTable(f, o.table) + "DROP FOREIGN KEY " + ident(f, name)}, nil
	case down:
		return []string{alterTable(f, o.table) + "DROP CONSTRAINT " + name}, nil
	}
	return []string{alterTable(f, o.table) + "ADD " + fkSQL(f, o.table, o.column, o.ref, o.cascade)}, nil
}

func (o addCheck) sql(f flavor, down bool) ([]string, error) {
	switch {
	case f == sqlite:
		return nil, unsupported(f, "adding a check constraint to "+o.table)
	case down && f == mysql:
		return []string{alterTable(f, o.table) + "DROP CHECK " + ident(f, o.name)}, nil
	case down:
		return []string{alterTable(f, o.table) + "DROP CONSTRAINT " + o.name}, nil
	}
	return []string{alterTable(f, o.table) + "ADD CONSTRAINT " + ident(f, o.name) + " CHECK (" + o.expr + ")"}, nil
}

func (o dropConstraint) sql(f flavor, down bool) ([]string, error) {
	if f == sqlite {
		return nil, unsupported(f, "dropping a constraint from "+o.table)
	}
	if down {
		return nil, nil // resource edit's contract: recreate by hand when rolling back
	}
	return []string{alterTable(f, o.table) + "DROP CONSTRAINT " + ident(f, o.name)}, nil
}

func (o runSQL) sql(_ flavor, down bool) ([]string, error) {
	if !down {
		return []string{o.up}, nil
	}
	if o.down == "" {
		return nil, fmt.Errorf("%w: RunSQL has no down statement", ErrIrreversible)
	}
	return []string{o.down}, nil
}
