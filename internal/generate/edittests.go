package generate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strconv"
)

// chainTerm is one operand of a test's && / || chain that compares a
// field: either both sides' field (a.F == b.F) or the field against a
// sample (x.F != lit, the forms mismatch renders).
type chainTerm struct {
	expr          ast.Expr
	field         resourceField
	equality      bool
	x, y, literal string
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func flattenChain(e ast.Expr, op token.Token, inner map[ast.Expr]bool) []ast.Expr {
	b, ok := unparen(e).(*ast.BinaryExpr)
	if !ok || b.Op != op {
		return []ast.Expr{e}
	}
	inner[b] = true
	return append(flattenChain(b.X, op, inner), flattenChain(b.Y, op, inner)...)
}

// fieldSel returns the field sel names, when sel is a field of the
// resource's entity.
func (r *anchorRun) fieldSel(lf *loadedFile, e ast.Expr) (*ast.SelectorExpr, resourceField, bool) {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok || r.load.key(namedObj(lf.info.TypeOf(sel.X))) != r.load.key(r.res.entity) {
		return nil, resourceField{}, false
	}
	for _, f := range r.res.fields {
		if f.Pascal == sel.Sel.Name {
			return sel, f, true
		}
	}
	return nil, resourceField{}, false
}

// equalCall matches X.F.Equal(arg), returning X.F and arg.
func (r *anchorRun) equalCall(e ast.Expr) (ast.Expr, ast.Expr, bool) {
	call, ok := unparen(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return nil, nil, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Equal" {
		return nil, nil, false
	}
	return sel.X, call.Args[0], true
}

func (r *anchorRun) classify(lf *loadedFile, e ast.Expr) (chainTerm, bool) {
	text := func(n ast.Node) string { return r.load.text(lf, n) }
	switch v := unparen(e).(type) {
	case *ast.BinaryExpr:
		xs, f, ok := r.fieldSel(lf, v.X)
		if !ok {
			return chainTerm{}, false
		}
		if v.Op == token.EQL {
			if ys, g, ok := r.fieldSel(lf, v.Y); ok && g.Pascal == f.Pascal {
				return chainTerm{expr: e, field: f, equality: true, x: text(xs.X), y: text(ys.X)}, true
			}
		}
		if v.Op == token.NEQ {
			return chainTerm{expr: e, field: f, x: text(xs.X), literal: text(v.Y)}, true
		}
	case *ast.CallExpr:
		if recv, arg, ok := r.equalCall(v); ok {
			xs, f, ok1 := r.fieldSel(lf, recv)
			ys, g, ok2 := r.fieldSel(lf, arg)
			if ok1 && ok2 && f.Pascal == g.Pascal {
				return chainTerm{expr: e, field: f, equality: true, x: text(xs.X), y: text(ys.X)}, true
			}
		}
	case *ast.UnaryExpr:
		if v.Op != token.NOT {
			return chainTerm{}, false
		}
		if xs, f, ok := r.fieldSel(lf, v.X); ok && f.Type.Token == "bool" {
			return chainTerm{expr: e, field: f, x: text(xs.X), literal: "true"}, true
		}
		if recv, arg, ok := r.equalCall(v.X); ok {
			if xs, f, ok := r.fieldSel(lf, recv); ok {
				return chainTerm{expr: e, field: f, x: text(xs.X), literal: text(arg)}, true
			}
		}
	case *ast.SelectorExpr:
		if xs, f, ok := r.fieldSel(lf, v); ok && f.Type.Token == "bool" {
			return chainTerm{expr: e, field: f, x: text(xs.X), literal: "false"}, true
		}
	}
	return chainTerm{}, false
}

func equalityTerm(f resourceField, x, y string) string {
	if f.Type.ImportsTime {
		return x + "." + f.Pascal + ".Equal(" + y + "." + f.Pascal + ")"
	}
	return x + "." + f.Pascal + " == " + y + "." + f.Pascal
}

// testChains keeps the field comparisons of the resource's tests complete:
// sameX's equality chain and the create/update mismatch checks.
func (r *anchorRun) testChains() {
	for _, rel := range r.load.order {
		lf := r.load.files[rel]
		for _, d := range lf.syntax.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || !inResourceTest(lf, fd, r.res) {
				continue
			}
			inner := map[ast.Expr]bool{}
			ast.Inspect(fd, func(n ast.Node) bool {
				b, ok := n.(*ast.BinaryExpr)
				if !ok || inner[b] || (b.Op != token.LAND && b.Op != token.LOR) {
					return true
				}
				r.editChain(lf, flattenChain(b, b.Op, inner), b.Op)
				return true
			})
		}
	}
}

func (r *anchorRun) editChain(lf *loadedFile, operands []ast.Expr, op token.Token) {
	var terms []chainTerm
	updated := false
	for _, e := range operands {
		if t, ok := r.classify(lf, e); ok {
			terms = append(terms, t)
			updated = updated || (!t.equality && t.literal == t.field.Type.GoUpdated)
		}
	}
	if len(terms) == 0 {
		return
	}
	isRemoved := func(t chainTerm) bool {
		return slices.ContainsFunc(r.ops.removes, func(rm removeOp) bool { return rm.field.Pascal == t.field.Pascal })
	}
	// New terms go after the last term this run keeps: inserting at a
	// removed term's end would land inside the span that deletes it.
	survivors := slices.DeleteFunc(slices.Clone(terms), isRemoved)
	if len(survivors) == 0 {
		if len(r.ops.adds) > 0 {
			r.fail(lf, "every field comparison of a condition is removed; nowhere to add the new ones")
		}
		survivors = terms
	}
	last := survivors[len(survivors)-1]
	sep := " " + op.String() + " "
	if i := indexOf(operands, last.expr); i+1 < len(operands) &&
		r.load.fset.Position(operands[i+1].Pos()).Line > r.load.fset.Position(last.expr.End()).Line {
		sep = " " + op.String() + "\n"
	}
	at := r.load.off(last.expr.End())
	for _, a := range r.ops.adds {
		term := fmt.Sprintf(mismatch(a.field, r.sample(a.field, updated)), last.x)
		if last.equality {
			term = equalityTerm(a.field, last.x, last.y)
		}
		r.add(lf, at, at, sep+term)
	}
	nodes := make([]ast.Node, len(operands))
	for i, e := range operands {
		nodes[i] = e
	}
	var removed []int
	for _, t := range terms {
		if isRemoved(t) {
			removed = append(removed, indexOf(operands, t.expr))
		}
	}
	r.deleteChainTerms(lf, nodes, removed)
	for _, t := range terms {
		for _, rt := range r.ops.retypes {
			if t.field.Pascal != rt.from.Pascal {
				continue
			}
			term := equalityTerm(rt.to, t.x, t.y)
			if !t.equality {
				term = fmt.Sprintf(mismatch(rt.to, r.sample(rt.to, t.literal == rt.from.Type.GoUpdated)), t.x)
			}
			r.add(lf, r.load.off(t.expr.Pos()), r.load.off(t.expr.End()), term)
		}
	}
}

// deleteChainTerms removes the operands at idxs with the operators joining
// them to their neighbours, one span per run of adjacent operands; never
// the line, since operators trail their operand. A chain losing every
// operand is left for the stale-use check to skip.
func (r *anchorRun) deleteChainTerms(lf *loadedFile, nodes []ast.Node, idxs []int) {
	for _, run := range adjacentRuns(idxs) {
		first, last := run[0], run[1]
		switch {
		case last < len(nodes)-1:
			r.add(lf, r.load.off(nodes[first].Pos()), r.load.off(nodes[last+1].Pos()), "")
		case first > 0:
			r.add(lf, r.load.off(nodes[first-1].End()), r.load.off(nodes[last].End()), "")
		}
	}
}

func indexOf(list []ast.Expr, e ast.Expr) int {
	for i, x := range list {
		if x == e {
			return i
		}
	}
	return -1
}

// testBodies keeps the JSON request bodies (map[string]any literals) of
// the resource's tests in step; an empty body (the missing-field case)
// names no field and is left alone.
func (r *anchorRun) testBodies() {
	for _, rel := range r.load.order {
		lf := r.load.files[rel]
		for _, d := range lf.syntax.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || !inResourceTest(lf, fd, r.res) {
				continue
			}
			ast.Inspect(fd, func(n ast.Node) bool {
				if lit, ok := n.(*ast.CompositeLit); ok && isStringMap(lf.info.TypeOf(lit)) {
					r.editBody(lf, lit)
				}
				return true
			})
		}
	}
}

func (r *anchorRun) editBody(lf *loadedFile, lit *ast.CompositeLit) {
	byKey := map[string]int{}
	nodes := make([]ast.Node, len(lit.Elts))
	updated := false
	for i, e := range lit.Elts {
		nodes[i] = e
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return
		}
		key, ok := kv.Key.(*ast.BasicLit)
		if !ok {
			return
		}
		name, _ := strconv.Unquote(key.Value)
		byKey[name] = i
		for _, f := range r.res.fields {
			updated = updated || (f.Camel == name && r.load.text(lf, kv.Value) == f.Type.GoUpdated)
		}
	}
	known := false
	for _, f := range r.res.fields {
		_, has := byKey[f.Camel]
		known = known || has
	}
	if !known {
		return
	}
	for _, a := range r.ops.adds {
		r.insertElement(lf, lit, strconv.Quote(a.field.Camel)+": "+r.sample(a.field, updated))
	}
	var removed []int
	for _, rm := range r.ops.removes {
		if i, ok := byKey[rm.field.Camel]; ok {
			removed = append(removed, i)
		}
	}
	r.deleteItems(lf, nodes, removed)
	for _, rt := range r.ops.retypes {
		if i, ok := byKey[rt.from.Camel]; ok {
			v := lit.Elts[i].(*ast.KeyValueExpr).Value
			r.add(lf, r.load.off(v.Pos()), r.load.off(v.End()), r.sample(rt.to, updated))
		}
	}
}

// staleUses skips a test file that still names a removed field or
// parameter somewhere the edits did not delete.
func (r *anchorRun) staleUses() {
	removed := map[string]string{}
	for _, rm := range r.ops.removes {
		for _, tn := range []*types.TypeName{r.res.entity, r.res.row, r.res.body, r.res.item} {
			if f := structField(tn, rm.field.Pascal); f != nil {
				removed[r.load.key(f)] = rm.field.Pascal
			}
		}
		for _, fn := range []*types.Func{r.res.createSvc, r.res.updateSvc} {
			if p := paramVar(fn, rm.field.Camel); p != nil {
				removed[r.load.key(p)] = rm.field.Camel
			}
		}
	}
	if len(removed) == 0 {
		return
	}
	for _, rel := range r.load.order {
		lf := r.load.files[rel]
		if !lf.test {
			continue
		}
		ast.Inspect(lf.syntax, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			name, hit := removed[r.load.key(lf.info.Uses[id])]
			if hit && !r.inDeleted(lf, r.load.off(id.Pos())) {
				r.fail(lf, "uses "+name+" outside the generated shape")
			}
			return true
		})
	}
}

func (r *anchorRun) inDeleted(lf *loadedFile, off int) bool {
	for _, span := range r.deleted[lf.rel] {
		if off >= span[0] && off < span[1] {
			return true
		}
	}
	return false
}
