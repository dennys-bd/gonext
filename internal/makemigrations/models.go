// Package makemigrations writes a domain's next migration from the difference
// between its Bun models and the schema its migrations already build.
package makemigrations

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/dennys-bd/gonext/dbmigrate"
)

// Model is one Bun model: a struct embedding bun.BaseModel with a table tag.
type Model struct {
	Table   string
	Columns []dbmigrate.Column
	Uniques [][]string
}

// ParseModels reads every model in dir's non-test Go files, in file and
// declaration order; a missing dir has none.
func ParseModels(dir string) ([]Model, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var models []Model
	owner := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts := spec.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				m, isModel, err := parseModel(fset, ts.Name.Name, st)
				if err != nil {
					return nil, err
				}
				if !isModel {
					continue
				}
				if prev, dup := owner[m.Table]; dup {
					return nil, fmt.Errorf("two models for table %s: %s and %s", m.Table, prev, ts.Name.Name)
				}
				owner[m.Table] = ts.Name.Name
				models = append(models, m)
			}
		}
	}
	return models, nil
}

func tagOf(f *ast.Field) reflect.StructTag {
	if f.Tag == nil {
		return ""
	}
	s, _ := strconv.Unquote(f.Tag.Value)
	return reflect.StructTag(s)
}

func isBaseModel(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "bun" && sel.Sel.Name == "BaseModel"
}

func tableName(bunTag string) (string, bool) {
	for _, part := range strings.Split(bunTag, ",") {
		if t, ok := strings.CutPrefix(part, "table:"); ok && t != "" {
			return t, true
		}
	}
	return "", false
}

func parseModel(fset *token.FileSet, structName string, st *ast.StructType) (Model, bool, error) {
	var m Model
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 && isBaseModel(f.Type) {
			if t, ok := tableName(tagOf(f).Get("bun")); ok {
				m.Table = t
			}
		}
	}
	if m.Table == "" {
		return Model{}, false, nil
	}
	groups := map[string]int{} // unique group name → index in m.Uniques
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			continue
		}
		tag := tagOf(f)
		bunTag := tag.Get("bun")
		if bunTag == "-" {
			continue
		}
		for _, ident := range f.Names {
			pos := fset.Position(f.Pos())
			where := fmt.Sprintf("%s:%d: %s.%s", filepath.Base(pos.Filename), pos.Line, structName, ident.Name)
			col, err := parseColumn(f.Type, bunTag, tag.Get("gonext"))
			if err != nil {
				return Model{}, false, fmt.Errorf("%s: %w", where, err)
			}
			m.Columns = append(m.Columns, col)
			for _, opt := range strings.Split(bunTag, ",")[1:] {
				key, group, _ := strings.Cut(opt, ":")
				if key != "unique" {
					continue
				}
				if group == "" {
					m.Uniques = append(m.Uniques, []string{col.Name})
					continue
				}
				if i, ok := groups[group]; ok {
					m.Uniques[i] = append(m.Uniques[i], col.Name)
					continue
				}
				groups[group] = len(m.Uniques)
				m.Uniques = append(m.Uniques, []string{col.Name})
			}
		}
	}
	return m, true, nil
}

func parseColumn(typ ast.Expr, bunTag, gonextTag string) (dbmigrate.Column, error) {
	parts := strings.Split(bunTag, ",")
	if parts[0] == "" {
		return dbmigrate.Column{}, errors.New("bun tag needs a column name")
	}
	ct, null, err := goColumnType(typ)
	if err != nil {
		return dbmigrate.Column{}, err
	}
	c := dbmigrate.Col(parts[0], ct)
	c.Null = null
	for _, opt := range parts[1:] {
		key, val, _ := strings.Cut(opt, ":")
		switch key {
		case "pk":
			c.PrimaryKey = true
		case "default":
			c.Default = val
		case "type":
			if val == "text" && c.Type == dbmigrate.String {
				c.Type = dbmigrate.Text
			}
		}
	}
	if ref, ok := strings.CutPrefix(gonextTag, "references="); ok {
		ref, cascade := strings.CutSuffix(ref, ":cascade")
		c.Ref, c.Cascade = ref, cascade
	}
	return c, nil
}

func goColumnType(e ast.Expr) (dbmigrate.ColumnType, bool, error) {
	switch t := e.(type) {
	case *ast.StarExpr:
		ct, _, err := goColumnType(t.X)
		return ct, true, err
	case *ast.Ident:
		switch t.Name {
		case "string":
			return dbmigrate.String, false, nil
		case "int":
			return dbmigrate.Int, false, nil
		case "int64":
			return dbmigrate.BigInt, false, nil
		case "float64":
			return dbmigrate.Float, false, nil
		case "bool":
			return dbmigrate.Bool, false, nil
		}
	case *ast.SelectorExpr:
		if pkg, ok := t.X.(*ast.Ident); ok && pkg.Name == "time" && t.Sel.Name == "Time" {
			return dbmigrate.Time, false, nil
		}
	}
	return 0, false, fmt.Errorf("unsupported type %s", types.ExprString(e))
}
