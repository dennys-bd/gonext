package generate

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// conflict wires the first --unique of a resource to a 409: the sentinel,
// the adapter's unique-violation check, the presentation mapping and a
// duplicate-insert test. A later run finds the sentinel and does nothing.
func (r *anchorRun) conflict() {
	if len(r.ops.unique) == 0 || r.res.conflict != nil {
		return
	}
	r.conflictWired = true
	sentinel := "Err" + r.res.pascal + "Conflict"
	if r.res.notFound == nil {
		r.fail(r.load.fileOf(r.res.entity.Pos()), "no Err"+r.res.pascal+"NotFound to declare "+sentinel+" beside")
		return
	}
	r.declareSentinel(sentinel)
	for _, fn := range []*types.Func{r.res.repoCreate, r.res.repoUpdate} {
		if fn != nil {
			r.uniqueCheck(fn, sentinel)
		}
	}
	r.mapConflict(sentinel)
	r.conflictTest(sentinel)
}

func (r *anchorRun) declareSentinel(sentinel string) {
	lf := r.load.fileOf(r.res.notFound.Pos())
	for _, d := range lf.syntax.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR || !(gd.Pos() <= r.res.notFound.Pos() && r.res.notFound.Pos() < gd.End()) {
			continue
		}
		at := r.load.off(gd.End())
		r.add(lf, at, at, "\n\n// "+sentinel+" is returned when a "+r.res.pascal+" collides with an existing one on a unique constraint.\n"+
			"var "+sentinel+" = errors.New("+strconv.Quote(r.load.domain+": "+r.res.human+" conflicts with an existing one")+")")
		return
	}
}

// uniqueCheck returns the sentinel from fn's first `err != nil` branch
// when the error is a unique violation.
func (r *anchorRun) uniqueCheck(fn *types.Func, sentinel string) {
	lf, fd := funcDeclOf(r.load, fn)
	if fd == nil || fd.Body == nil {
		return
	}
	var branch *ast.IfStmt
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if ifs, ok := n.(*ast.IfStmt); ok && branch == nil && isErrNotNil(ifs.Cond) {
			branch = ifs
		}
		return branch == nil
	})
	owner := r.res.pascal + "Repository." + fn.Name()
	if branch == nil {
		r.fail(lf, "no err != nil check in "+owner)
		return
	}
	zeros, ok := zeroResults(lf, r.load, fd)
	if !ok {
		r.fail(lf, "cannot build the zero results of "+owner)
		return
	}
	qual := r.domainQualifier(lf)
	at := r.load.off(branch.Body.Lbrace) + 1
	r.add(lf, at, at, "\nif database.IsUniqueViolation(err) {\nreturn "+zeros+qual+"."+sentinel+"\n}")
	if e, needed := importEdit(r.load, lf, r.load.module+"/backend/internal/database"); needed {
		r.add(lf, e.start, e.end, e.text)
	}
}

func isErrNotNil(e ast.Expr) bool {
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != token.NEQ {
		return false
	}
	x, ok1 := b.X.(*ast.Ident)
	y, ok2 := b.Y.(*ast.Ident)
	return ok1 && ok2 && x.Name == "err" && y.Name == "nil"
}

// zeroResults renders the zero values of every result but the trailing
// error, followed by ", " when there are any: T{} for a struct, nil else.
func zeroResults(lf *loadedFile, load *domainLoad, fd *ast.FuncDecl) (string, bool) {
	if fd.Type.Results == nil {
		return "", false
	}
	var out []string
	results := fd.Type.Results.List
	for _, f := range results[:len(results)-1] {
		t := lf.info.TypeOf(f.Type)
		if t == nil || len(f.Names) > 1 {
			return "", false
		}
		if _, isStruct := t.Underlying().(*types.Struct); isStruct {
			out = append(out, load.text(lf, f.Type)+"{}")
		} else {
			out = append(out, "nil")
		}
	}
	if len(out) == 0 {
		return "", true
	}
	return strings.Join(out, ", ") + ", ", true
}

// domainQualifier is the name lf imports the domain package under.
func (r *anchorRun) domainQualifier(lf *loadedFile) string {
	path := r.load.module + "/backend/" + r.load.domain + "/domain"
	for _, imp := range lf.syntax.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == path {
			if imp.Name != nil {
				return imp.Name.Name
			}
		}
	}
	return "domain"
}

// importEdit inserts path into lf's import block, when lf lacks it.
func importEdit(load *domainLoad, lf *loadedFile, path string) (textEdit, bool) {
	for _, imp := range lf.syntax.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == path {
			return textEdit{}, false
		}
	}
	for _, d := range lf.syntax.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		if gd.Rparen.IsValid() {
			at := load.off(gd.Rparen)
			return textEdit{start: at, end: at, text: "\t" + strconv.Quote(path) + "\n"}, true
		}
		at := load.off(gd.End())
		return textEdit{start: at, end: at, text: "\nimport " + strconv.Quote(path)}, true
	}
	at := load.off(lf.syntax.Name.End())
	return textEdit{start: at, end: at, text: "\n\nimport " + strconv.Quote(path)}, true
}

// mapConflict adds the 409 mapping beside the NotFound one in the
// presentation group's Errors(...) call.
func (r *anchorRun) mapConflict(sentinel string) {
	if r.res.item == nil {
		return
	}
	lf := r.load.fileOf(r.res.item.Pos())
	notFound := r.load.key(r.res.notFound)
	var call *ast.CallExpr
	var mapping *ast.CallExpr
	ast.Inspect(lf.syntax, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || !isMethodCall(c, "Errors") || call != nil {
			return true
		}
		for _, arg := range c.Args {
			m, ok := arg.(*ast.CallExpr)
			if !ok || len(m.Args) != 2 {
				continue
			}
			if sel, ok := m.Args[0].(*ast.SelectorExpr); ok && r.load.key(lf.info.Uses[sel.Sel]) == notFound {
				call, mapping = c, m
			}
		}
		return true
	})
	if call == nil {
		r.fail(lf, "no Errors(...) call mapping Err"+r.res.pascal+"NotFound")
		return
	}
	nf := mapping.Args[0].(*ast.SelectorExpr)
	status := r.load.text(lf, mapping.Args[1])
	conflictStatus := status[:strings.LastIndex(status, ".")+1] + "StatusConflict"
	text := r.load.text(lf, mapping.Fun) + "(" + r.load.text(lf, nf.X) + "." + sentinel + ", " + conflictStatus + ")"
	last := call.Args[len(call.Args)-1]
	at := r.load.off(last.End())
	if r.load.fset.Position(call.Rparen).Line > r.load.fset.Position(last.End()).Line {
		r.add(lf, at, at, ",\n"+text)
	} else {
		r.add(lf, at, at, ", "+text)
	}
}

// conflictTest appends a duplicate-insert case to the SQL adapter test
// when its test<Name> builder exists. The builder is made to vary the
// unique string columns by id, so tests that insert several rows (List)
// still pass; the duplicate copies those columns from the first row.
func (r *anchorRun) conflictTest(sentinel string) {
	builder := "test" + r.res.pascal
	after := fieldsAfter(r.res.fields, r.ops)
	var vary []resourceField
	for _, name := range r.ops.unique[0] {
		if f := after[name]; f.Type.Go == "string" {
			vary = append(vary, f)
		}
	}
	for _, rel := range r.load.order {
		lf := r.load.files[rel]
		if !lf.test || !strings.Contains(rel, "/infrastructure/sqlrepo/") {
			continue
		}
		for _, d := range lf.syntax.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != builder {
				continue
			}
			if fd.Body == nil || len(fd.Body.List) == 0 {
				continue
			}
			if ret, ok := fd.Body.List[len(fd.Body.List)-1].(*ast.ReturnStmt); ok && len(vary) > 0 {
				start := r.load.off(ret.Pos())
				r.add(lf, start, start+len("return "), "row := ")
				tail := ""
				for _, f := range vary {
					tail += "\n\trow." + f.Pascal + " += \"-\" + id"
				}
				r.add(lf, r.load.off(ret.End()), r.load.off(ret.End()), tail+"\n\treturn row")
			}
			dup := ""
			for _, f := range vary {
				dup += "\tdup." + f.Pascal + " = first." + f.Pascal + "\n"
			}
			at := len(lf.src)
			r.add(lf, at, at, "\nfunc Test"+r.res.pascal+"Repository_CreateConflict(t *testing.T) {\n"+
				"\tdb, _ := dbtest.New(t)\n"+
				"\trepo := sqlrepo.New"+r.res.pascal+"Repository(db)\n"+
				"\tctx := context.Background()\n"+
				"\tat := time.Now().UTC().Truncate(time.Microsecond)\n"+
				"\tfirst := "+builder+"(\""+r.res.camel+"-1\", at)\n"+
				"\tdup := "+builder+"(\""+r.res.camel+"-2\", at)\n"+dup+
				"\tif err := repo.Create(ctx, first); err != nil {\n"+
				"\t\tt.Fatalf(\"create: %v\", err)\n\t}\n"+
				"\tif err := repo.Create(ctx, dup); !errors.Is(err, domain."+sentinel+") {\n"+
				"\t\tt.Fatalf(\"expected "+sentinel+", got %v\", err)\n\t}\n}\n")
			return
		}
	}
}
