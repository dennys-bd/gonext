package makemigrations

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/dennys-bd/gonext/dbmigrate"
)

const dbmigrateImport = "github.com/dennys-bd/gonext/dbmigrate"

var migrationFileRE = regexp.MustCompile(`^\d{4}_[a-z0-9_]+\.go$`)

// Replay rebuilds the schema the migrations in dir declare, in file order.
// A migration it cannot track (Register, RunSQL) is reported through warn.
func Replay(dir string, warn func(string)) (*dbmigrate.State, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	state := dbmigrate.NewState()
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !migrationFileRE.MatchString(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, err
		}
		ops, tracked, err := fileOperations(fset, file)
		if err != nil {
			return nil, err
		}
		if !tracked {
			warn("warning: " + path + ": not tracked by makemigrations")
		}
		if err := state.Apply(ops...); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return state, nil
}

func importName(file *ast.File) string {
	for _, imp := range file.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == dbmigrateImport {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return "dbmigrate"
		}
	}
	return ""
}

// fileOperations returns the operations of file's dbmigrate.Operations call;
// tracked is false when the file registers through Register or uses RunSQL.
func fileOperations(fset *token.FileSet, file *ast.File) (ops []dbmigrate.Operation, tracked bool, err error) {
	pkg := importName(file)
	if pkg == "" {
		return nil, true, nil
	}
	ev := evaluator{fset: fset, pkg: pkg}
	tracked = true
	ast.Inspect(file, func(n ast.Node) bool {
		if err != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch ev.funcName(call) {
		case "Register":
			tracked = false
		case "Operations":
			var lit *ast.CompositeLit
			if len(call.Args) > 0 {
				lit, _ = call.Args[0].(*ast.CompositeLit)
			}
			if lit == nil {
				err = ev.notLiteral(call)
				return false
			}
			for _, elt := range lit.Elts {
				op, runSQL, opErr := ev.operation(elt)
				if opErr != nil {
					err = opErr
					return false
				}
				if runSQL {
					tracked = false
				}
				ops = append(ops, op)
			}
			return false
		}
		return true
	})
	return ops, tracked, err
}

type evaluator struct {
	fset *token.FileSet
	pkg  string
}

func (ev evaluator) notLiteral(n ast.Node) error {
	return fmt.Errorf("%s: dbmigrate operation is not written literally", ev.fset.Position(n.Pos()))
}

// funcName returns X for a call to <pkg>.X, or "".
func (ev evaluator) funcName(call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if id, ok := sel.X.(*ast.Ident); ok && id.Name == ev.pkg {
		return sel.Sel.Name
	}
	return ""
}

func (ev evaluator) operation(e ast.Expr) (op dbmigrate.Operation, runSQL bool, err error) {
	call, ok := e.(*ast.CallExpr)
	if !ok || call.Ellipsis.IsValid() {
		return nil, false, ev.notLiteral(e)
	}
	a := args{ev: ev, list: call.Args, at: call}
	switch ev.funcName(call) {
	case "CreateTable":
		op = dbmigrate.CreateTable(a.str(0), a.cols(1)...)
	case "DropTable":
		op = dbmigrate.DropTable(a.str(0), a.cols(1)...)
	case "AddColumn":
		op = dbmigrate.AddColumn(a.str(0), a.col(1))
	case "DropColumn":
		op = dbmigrate.DropColumn(a.str(0), a.col(1))
	case "RenameColumn":
		op = dbmigrate.RenameColumn(a.str(0), a.str(1), a.str(2))
	case "AlterColumnType":
		op = dbmigrate.AlterColumnType(a.str(0), a.col(1), a.col(2), a.str(3))
	case "CreateIndex":
		op = dbmigrate.CreateIndex(a.str(0), a.str(1), a.boolean(2), a.strs(3)...)
	case "DropIndex":
		op = dbmigrate.DropIndex(a.str(0), a.str(1), a.boolean(2), a.strs(3)...)
	case "AddForeignKey":
		op = dbmigrate.AddForeignKey(a.str(0), a.str(1), a.str(2), a.boolean(3))
	case "AddCheck":
		op = dbmigrate.AddCheck(a.str(0), a.str(1), a.str(2))
	case "DropConstraint":
		op = dbmigrate.DropConstraint(a.str(0), a.str(1))
	case "RunSQL":
		op, runSQL = dbmigrate.RunSQL(a.str(0), a.str(1)), true
	default:
		return nil, false, ev.notLiteral(e)
	}
	return op, runSQL, a.err
}

// args evaluates literal call arguments, keeping the first error.
type args struct {
	ev   evaluator
	list []ast.Expr
	at   ast.Node
	err  error
}

func (a *args) fail(n ast.Node) {
	if a.err == nil {
		a.err = a.ev.notLiteral(n)
	}
}

func (a *args) arg(i int) ast.Expr {
	if i >= len(a.list) {
		a.fail(a.at)
		return nil
	}
	return a.list[i]
}

func (a *args) str(i int) string {
	return a.strExpr(a.arg(i))
}

func (a *args) strExpr(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		if e != nil {
			a.fail(e)
		}
		return ""
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		a.fail(e)
	}
	return s
}

func (a *args) strs(from int) []string {
	var out []string
	for _, e := range a.list[min(from, len(a.list)):] {
		out = append(out, a.strExpr(e))
	}
	return out
}

func (a *args) boolean(i int) bool {
	id, ok := a.arg(i).(*ast.Ident)
	if !ok || (id.Name != "true" && id.Name != "false") {
		a.fail(a.arg(i))
		return false
	}
	return id.Name == "true"
}

func (a *args) cols(from int) []dbmigrate.Column {
	var out []dbmigrate.Column
	for _, e := range a.list[min(from, len(a.list)):] {
		out = append(out, a.colExpr(e))
	}
	return out
}

func (a *args) col(i int) dbmigrate.Column { return a.colExpr(a.arg(i)) }

// colExpr evaluates <pkg>.Col("name", <pkg>.Type) and any chain of its
// helper methods.
func (a *args) colExpr(e ast.Expr) dbmigrate.Column {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		a.fail(e)
		return dbmigrate.Column{}
	}
	if a.ev.funcName(call) == "Col" {
		inner := args{ev: a.ev, list: call.Args, at: call}
		name := inner.str(0)
		ct := inner.columnType(1)
		if inner.err != nil && a.err == nil {
			a.err = inner.err
		}
		return dbmigrate.Col(name, ct)
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		a.fail(e)
		return dbmigrate.Column{}
	}
	c := a.colExpr(sel.X)
	inner := args{ev: a.ev, list: call.Args, at: call}
	switch sel.Sel.Name {
	case "Nullable":
		c = c.Nullable()
	case "PK":
		c = c.PK()
	case "DefaultTo":
		c = c.DefaultTo(inner.str(0))
	case "References":
		c = c.References(inner.str(0))
	case "OnDeleteCascade":
		c = c.OnDeleteCascade()
	default:
		a.fail(e)
	}
	if inner.err != nil && a.err == nil {
		a.err = inner.err
	}
	return c
}

func (a *args) columnType(i int) dbmigrate.ColumnType {
	sel, ok := a.arg(i).(*ast.SelectorExpr)
	if !ok {
		a.fail(a.arg(i))
		return 0
	}
	ct, ok := dbmigrate.ParseColumnType(sel.Sel.Name)
	if !ok {
		a.fail(sel)
	}
	return ct
}
