package dbmigrate

import "errors"

// ErrIrreversible is returned by a down migration whose operations lack
// what they need to be undone.
var ErrIrreversible = errors.New("dbmigrate: migration is irreversible")

// ErrUnsupported is returned when the connected database cannot run an operation.
var ErrUnsupported = errors.New("dbmigrate: operation not supported by this database")

// ColumnType is a database-neutral column type, rendered per dialect.
type ColumnType int

// The column types an operation can declare.
const (
	String ColumnType = iota
	Text
	Int
	BigInt
	Float
	Bool
	Time
)

var columnTypeNames = []string{"String", "Text", "Int", "BigInt", "Float", "Bool", "Time"}

// String returns the constant's Go name, e.g. "BigInt".
func (t ColumnType) String() string { return columnTypeNames[t] }

// ParseColumnType returns the ColumnType whose Go name is name.
func ParseColumnType(name string) (ColumnType, bool) {
	for i, n := range columnTypeNames {
		if n == name {
			return ColumnType(i), true
		}
	}
	return 0, false
}

// Column describes one column. Default is a SQL literal that only backfills
// existing rows when the column is added; Ref is "<table>.<column>".
type Column struct {
	Name       string
	Type       ColumnType
	Null       bool
	PrimaryKey bool
	Default    string
	Ref        string
	Cascade    bool
}

// Col returns a NOT NULL column of type t.
func Col(name string, t ColumnType) Column { return Column{Name: name, Type: t} }

// Nullable returns a copy of c that allows NULL.
func (c Column) Nullable() Column { c.Null = true; return c }

// PK returns a copy of c that is part of the primary key.
func (c Column) PK() Column { c.PrimaryKey = true; return c }

// DefaultTo returns a copy of c whose existing rows are backfilled with lit.
func (c Column) DefaultTo(lit string) Column { c.Default = lit; return c }

// References returns a copy of c with a foreign key to ref, "<table>.<column>".
func (c Column) References(ref string) Column { c.Ref = ref; return c }

// OnDeleteCascade returns a copy of c whose foreign key cascades deletes.
func (c Column) OnDeleteCascade() Column { c.Cascade = true; return c }

// Operation is one schema change, rendered into SQL for the connected
// database and replayable onto a State.
type Operation interface {
	sql(f flavor, down bool) ([]string, error)
	apply(s *State) error
}

type createTable struct {
	table string
	cols  []Column
}

type dropTable struct {
	table string
	cols  []Column
}

type addColumn struct {
	table string
	col   Column
}

type dropColumn struct {
	table string
	col   Column
}

type renameColumn struct{ table, from, to string }

type alterColumnType struct {
	table    string
	from, to Column
	using    string
}

type createIndex struct {
	table, name string
	unique      bool
	cols        []string
}

type dropIndex struct {
	table, name string
	unique      bool
	cols        []string
}

type addForeignKey struct {
	table, column, ref string
	cascade            bool
}

type addCheck struct{ table, name, expr string }

type dropConstraint struct{ table, name string }

type runSQL struct{ up, down string }

// CreateTable creates table with cols; columns marked PK form its primary key.
func CreateTable(table string, cols ...Column) Operation { return createTable{table, cols} }

// DropTable drops table; cols, when given, let a rollback recreate it.
func DropTable(table string, cols ...Column) Operation { return dropTable{table, cols} }

// AddColumn adds col to table, backfilling existing rows with col.Default.
func AddColumn(table string, col Column) Operation { return addColumn{table, col} }

// DropColumn drops col from table; a rollback re-adds it only when col is
// nullable or has a Default.
func DropColumn(table string, col Column) Operation { return dropColumn{table, col} }

// RenameColumn renames table's column from to to.
func RenameColumn(table, from, to string) Operation { return renameColumn{table, from, to} }

// AlterColumnType changes a column's type from from.Type to to.Type; using is
// a Postgres USING expression, "" for a plain cast. SQLite cannot run it.
func AlterColumnType(table string, from, to Column, using string) Operation {
	return alterColumnType{table, from, to, using}
}

// CreateIndex creates the index name on table's cols.
func CreateIndex(table, name string, unique bool, cols ...string) Operation {
	return createIndex{table, name, unique, cols}
}

// DropIndex drops the index name; cols, when given, let a rollback recreate it.
func DropIndex(table, name string, unique bool, cols ...string) Operation {
	return dropIndex{table, name, unique, cols}
}

// AddForeignKey adds <table>_<column>_fkey referencing ref, "<table>.<column>".
// SQLite cannot run it on an existing table.
func AddForeignKey(table, column, ref string, cascade bool) Operation {
	return addForeignKey{table, column, ref, cascade}
}

// AddCheck adds the CHECK constraint name with expr. SQLite cannot run it.
func AddCheck(table, name, expr string) Operation { return addCheck{table, name, expr} }

// DropConstraint drops the constraint name; a rollback leaves it dropped.
// SQLite cannot run it.
func DropConstraint(table, name string) Operation { return dropConstraint{table, name} }

// RunSQL runs up as written on every database; down "" makes it irreversible.
func RunSQL(up, down string) Operation { return runSQL{up, down} }
