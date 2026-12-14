package generate

import (
	"go/ast"
	"go/types"
	"slices"
)

// svcParam is one parameter name of a service method, with the field
// list entry declaring it and that entry's index.
type svcParam struct {
	name       *ast.Ident
	field      *ast.Field
	fieldIndex int
}

func flattenParams(fd *ast.FuncDecl) []svcParam {
	var out []svcParam
	for i, f := range fd.Type.Params.List {
		for _, n := range f.Names {
			out = append(out, svcParam{name: n, field: f, fieldIndex: i})
		}
	}
	return out
}

// service keeps Create<Name>/Update<Name>'s positional parameters and
// every call to them in step with the fields.
func (r *anchorRun) service() {
	for _, fn := range []*types.Func{r.res.createSvc, r.res.updateSvc} {
		if fn == nil {
			continue
		}
		lf, fd := funcDeclOf(r.load, fn)
		if fd == nil {
			continue
		}
		params := flattenParams(fd)
		r.signature(lf, fd, params)
		r.calls(fn, params)
	}
}

func (r *anchorRun) signature(lf *loadedFile, fd *ast.FuncDecl, params []svcParam) {
	fields := make([]ast.Node, len(fd.Type.Params.List))
	for i, f := range fd.Type.Params.List {
		fields[i] = f
	}
	find := func(camel string) *svcParam {
		i := slices.IndexFunc(params, func(p svcParam) bool { return p.name.Name == camel })
		switch {
		case i < 0:
			r.fail(lf, fd.Name.Name+" has no parameter "+camel)
		case len(params[i].field.Names) > 1:
			r.fail(lf, camel+" shares a declaration with other parameters of "+fd.Name.Name)
		default:
			return &params[i]
		}
		return nil
	}
	for _, a := range r.ops.adds {
		at := r.load.off(fd.Type.Params.Closing)
		r.add(lf, at, at, ", "+a.field.Camel+" "+a.field.Type.Go)
	}
	var removed []int
	for _, rm := range r.ops.removes {
		if p := find(rm.field.Camel); p != nil {
			removed = append(removed, p.fieldIndex)
		}
	}
	r.deleteItems(lf, fields, removed)
	for _, rt := range r.ops.retypes {
		if p := find(rt.from.Camel); p != nil {
			r.add(lf, r.load.off(p.field.Type.Pos()), r.load.off(p.field.Type.End()), rt.to.Type.Go)
		}
	}
}

// callsOf visits every call of fn in the domain, tests included.
func (r *anchorRun) callsOf(fn *types.Func, visit func(lf *loadedFile, fd *ast.FuncDecl, call *ast.CallExpr)) {
	want := r.load.key(fn)
	for _, rel := range r.load.order {
		lf := r.load.files[rel]
		for _, d := range lf.syntax.Decls {
			fd, _ := d.(*ast.FuncDecl)
			ast.Inspect(d, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				var id *ast.Ident
				switch f := call.Fun.(type) {
				case *ast.SelectorExpr:
					id = f.Sel
				case *ast.Ident:
					id = f
				}
				if id != nil && r.load.key(lf.info.Uses[id]) == want {
					visit(lf, fd, call)
				}
				return true
			})
		}
	}
}

func (r *anchorRun) calls(fn *types.Func, params []svcParam) {
	updated := fn == r.res.updateSvc
	index := func(camel string) int {
		return slices.IndexFunc(params, func(p svcParam) bool { return p.name.Name == camel })
	}
	r.callsOf(fn, func(lf *loadedFile, fd *ast.FuncDecl, call *ast.CallExpr) {
		args := make([]ast.Node, len(call.Args))
		for i, a := range call.Args {
			args[i] = a
		}
		for _, a := range r.ops.adds {
			value, ok := r.argValue(lf, call, a.field, updated)
			if !ok {
				r.fail(lf, "cannot tell what to pass for "+a.field.Camel+" to "+fn.Name()+" in "+funcName(fd))
				continue
			}
			at := r.load.off(call.Rparen)
			if len(call.Args) > 0 {
				at = r.load.off(call.Args[len(call.Args)-1].End())
				value = ", " + value
			}
			r.add(lf, at, at, value)
		}
		var removed []int
		for _, rm := range r.ops.removes {
			if i := index(rm.field.Camel); i >= 0 && i < len(call.Args) {
				removed = append(removed, i)
			}
		}
		r.deleteItems(lf, args, removed)
		for _, rt := range r.ops.retypes {
			if i := index(rt.from.Camel); lf.test && i >= 0 && i < len(call.Args) {
				r.add(lf, r.load.off(call.Args[i].Pos()), r.load.off(call.Args[i].End()), r.sample(rt.to, updated))
			}
		}
	})
}

// argValue is the argument an added field gets at a call: a sample in a
// test, otherwise the same selector the call already passes for another
// field (in.Body.Title -> in.Body.Sku).
func (r *anchorRun) argValue(lf *loadedFile, call *ast.CallExpr, f resourceField, updated bool) (string, bool) {
	if lf.test {
		return r.sample(f, updated), true
	}
	for _, arg := range call.Args {
		sel, ok := arg.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		for _, cur := range r.res.fields {
			if sel.Sel.Name == cur.Pascal {
				return r.load.text(lf, sel.X) + "." + f.Pascal, true
			}
		}
	}
	return "", false
}
