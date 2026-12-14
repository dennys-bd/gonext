package generate

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"
)

// renameEdits renames each field everywhere the type checker resolves it
// in the domain — selectors, keyed literals, declarations, the service
// parameter carrying it — plus its struct tags, the Column literal and the
// JSON keys of the resource's test request bodies.
func renameEdits(load *domainLoad, res resource, renames []renameOp) map[string][]textEdit {
	targets := map[string]string{}
	var tags []string // old -> new pairs for strings.NewReplacer
	for _, r := range renames {
		for _, tn := range []*types.TypeName{res.entity, res.row, res.body, res.item} {
			if f := structField(tn, r.from.Pascal); f != nil {
				targets[load.key(f)] = r.to.Pascal
			}
		}
		for _, fn := range []*types.Func{res.createSvc, res.updateSvc} {
			if p := paramVar(fn, r.from.Camel); p != nil {
				targets[load.key(p)] = r.to.Camel
			}
		}
		tags = append(tags, `bun:"`+r.from.Column+`"`, `bun:"`+r.to.Column+`"`, `json:"`+r.from.Camel+`"`, `json:"`+r.to.Camel+`"`)
	}
	tagReplacer := strings.NewReplacer(tags...)
	edits := map[string][]textEdit{}
	add := func(lf *loadedFile, n ast.Node, text string) {
		edits[lf.rel] = append(edits[lf.rel], textEdit{start: load.off(n.Pos()), end: load.off(n.End()), text: text})
	}
	for _, rel := range load.order {
		lf := load.files[rel]
		ast.Inspect(lf.syntax, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				obj := lf.info.Defs[n]
				if obj == nil {
					obj = lf.info.Uses[n]
				}
				if to, ok := targets[load.key(obj)]; ok {
					add(lf, n, to)
				}
			case *ast.Field:
				if n.Tag != nil && len(n.Names) == 1 {
					if _, ok := targets[load.key(lf.info.Defs[n.Names[0]])]; ok {
						if tag := tagReplacer.Replace(n.Tag.Value); tag != n.Tag.Value {
							add(lf, n.Tag, tag)
						}
					}
				}
			}
			return true
		})
		if lf.test {
			renameBodyKeys(load, lf, res, renames, add)
		}
	}
	renameColumnLiterals(load, res, renames, add)
	return edits
}

func renameColumnLiterals(load *domainLoad, res resource, renames []renameOp, add func(*loadedFile, ast.Node, string)) {
	if res.repoUpdate == nil {
		return
	}
	lf, fd := funcDeclOf(load, res.repoUpdate)
	if fd == nil {
		return
	}
	ast.Inspect(fd, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !isMethodCall(call, "Column") {
			return true
		}
		for _, arg := range call.Args {
			for _, r := range renames {
				if lit, ok := arg.(*ast.BasicLit); ok && lit.Value == strconv.Quote(r.from.Column) {
					add(lf, lit, strconv.Quote(r.to.Column))
				}
			}
		}
		return true
	})
}

func renameBodyKeys(load *domainLoad, lf *loadedFile, res resource, renames []renameOp, add func(*loadedFile, ast.Node, string)) {
	for _, d := range lf.syntax.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || !inResourceTest(lf, fd, res) {
			continue
		}
		ast.Inspect(fd, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || !isStringMap(lf.info.TypeOf(lit)) {
				return true
			}
			for _, e := range lit.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				for _, r := range renames {
					if key, ok := kv.Key.(*ast.BasicLit); ok && key.Value == strconv.Quote(r.from.Camel) {
						add(lf, key, strconv.Quote(r.to.Camel))
					}
				}
			}
			return true
		})
	}
}

// inResourceTest reports whether fd is one of the resource's own tests
// (or helpers): its name carries the resource's Pascal name, so a JSON key
// another resource of the domain shares is left alone.
func inResourceTest(lf *loadedFile, fd *ast.FuncDecl, res resource) bool {
	return lf.test && strings.Contains(fd.Name.Name, res.pascal)
}

func isStringMap(t types.Type) bool {
	if t == nil {
		return false
	}
	m, ok := t.Underlying().(*types.Map)
	if !ok {
		return false
	}
	b, ok := m.Key().Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}

func isMethodCall(call *ast.CallExpr, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}

func structField(tn *types.TypeName, name string) *types.Var {
	if tn == nil {
		return nil
	}
	st, ok := tn.Type().Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	for i := range st.NumFields() {
		if st.Field(i).Name() == name {
			return st.Field(i)
		}
	}
	return nil
}

func paramVar(fn *types.Func, name string) *types.Var {
	if fn == nil {
		return nil
	}
	params := fn.Type().(*types.Signature).Params()
	for i := range params.Len() {
		if params.At(i).Name() == name {
			return params.At(i)
		}
	}
	return nil
}
