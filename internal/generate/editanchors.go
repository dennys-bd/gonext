package generate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// SkippedFile is a test or .bru file EditResource left untouched, and why.
type SkippedFile struct{ Path, Reason string }

// anchorRun collects the field edits of one run on a loaded domain:
// production misses are failures, test misses skip their file.
type anchorRun struct {
	load     *domainLoad
	res      resource
	ops      editOps
	edits    map[string][]textEdit
	failures []string
	skipped  map[string]string
	deleted  map[string][][2]int // per file, the spans removed, for the stale-use check
	// conflictWired is set when this run declares Err<Name>Conflict.
	conflictWired bool
}

func newAnchorRun(load *domainLoad, res resource, ops editOps) *anchorRun {
	return &anchorRun{load: load, res: res, ops: ops, edits: map[string][]textEdit{}, skipped: map[string]string{}, deleted: map[string][][2]int{}}
}

func (r *anchorRun) run() {
	r.structs()
	r.literals()
	r.columns()
	r.service()
	r.testChains()
	r.testBodies()
	r.staleUses()
	r.conflict()
}

func (r *anchorRun) add(lf *loadedFile, start, end int, text string) {
	r.edits[lf.rel] = append(r.edits[lf.rel], textEdit{start: start, end: end, text: text})
	if text == "" && end > start {
		r.deleted[lf.rel] = append(r.deleted[lf.rel], [2]int{start, end})
	}
}

func (r *anchorRun) fail(lf *loadedFile, reason string) {
	if lf.test {
		if _, done := r.skipped[lf.rel]; !done {
			r.skipped[lf.rel] = reason
		}
		return
	}
	msg := "cannot edit " + lf.rel + ": " + reason
	if !slices.Contains(r.failures, msg) {
		r.failures = append(r.failures, msg)
	}
}

// result returns the edits of every file not skipped, or, when any
// production anchor failed, an error listing the failures and the hand edits.
func (r *anchorRun) result() (map[string][]textEdit, []SkippedFile, error) {
	for _, rel := range r.load.order {
		if _, err := applyFileEdits(r.load.files[rel].src, r.edits[rel]); err != nil {
			r.fail(r.load.files[rel], "the edits of this run collide in it ("+err.Error()+")")
		}
	}
	if len(r.failures) > 0 {
		lines := slices.Concat(r.failures, []string{"make these edits by hand:"})
		for _, h := range handEdits(r.res, r.ops) {
			lines = append(lines, "\t"+h)
		}
		return nil, nil, fmt.Errorf("%s", strings.Join(lines, "\n"))
	}
	var skipped []SkippedFile
	for rel, reason := range r.skipped {
		delete(r.edits, rel)
		skipped = append(skipped, SkippedFile{Path: rel, Reason: reason})
	}
	slices.SortFunc(skipped, func(a, b SkippedFile) int { return strings.Compare(a.Path, b.Path) })
	return r.edits, skipped, nil
}

func handEdits(res resource, ops editOps) []string {
	places := fmt.Sprintf("domain.%s, %sRow, %sBody/%sItem, the mappings between them, and Create%s/Update%s with their callers",
		res.pascal, res.camel, res.camel, res.camel, res.pascal, res.pascal)
	var out []string
	for _, a := range ops.adds {
		out = append(out, fmt.Sprintf("add %s %s (column %s, JSON %q) to %s", a.field.Pascal, a.field.Type.Go, a.field.Column, a.field.Camel, places))
	}
	for _, rm := range ops.removes {
		out = append(out, fmt.Sprintf("remove %s from %s", rm.field.Pascal, places))
	}
	for _, rt := range ops.retypes {
		out = append(out, fmt.Sprintf("change %s to %s in %s", rt.to.Pascal, rt.to.Type.Go, places))
	}
	return out
}

func (r *anchorRun) lineStart(lf *loadedFile, p token.Pos) int {
	off := r.load.off(p)
	for off > 0 && lf.src[off-1] != '\n' {
		off--
	}
	return off
}

func (r *anchorRun) lineEnd(lf *loadedFile, p token.Pos) int {
	off := r.load.off(p)
	for off < len(lf.src) && lf.src[off] != '\n' {
		off++
	}
	return min(off+1, len(lf.src))
}

// ownLine reports whether n is alone on its line(s), but for a trailing comma.
func (r *anchorRun) ownLine(lf *loadedFile, n ast.Node) bool {
	before := strings.TrimSpace(string(lf.src[r.lineStart(lf, n.Pos()):r.load.off(n.Pos())]))
	after := strings.TrimSpace(string(lf.src[r.load.off(n.End()):r.lineEnd(lf, n.End())]))
	return before == "" && (after == "" || after == ",")
}

// deleteItems removes list[i] for every i in idxs from a comma-separated
// list (elements, arguments, parameters) with the separators they own:
// one span per run of adjacent items, so neighbouring removals never overlap.
func (r *anchorRun) deleteItems(lf *loadedFile, list []ast.Node, idxs []int) {
	for _, run := range adjacentRuns(idxs) {
		first, last := run[0], run[1]
		own := true
		for i := first; i <= last; i++ {
			own = own && r.ownLine(lf, list[i])
		}
		switch {
		case own:
			r.add(lf, r.lineStart(lf, list[first].Pos()), r.lineEnd(lf, list[last].End()), "")
		case last < len(list)-1:
			r.add(lf, r.load.off(list[first].Pos()), r.load.off(list[last+1].Pos()), "")
		case first > 0:
			r.add(lf, r.load.off(list[first-1].End()), r.load.off(list[last].End()), "")
		default:
			r.add(lf, r.load.off(list[first].Pos()), r.load.off(list[last].End()), "")
		}
	}
}

// appendAt is where a new item goes at the end of list: after the last
// item this run keeps, since a removed item's end may sit inside the span
// that deletes it; before rparen when none is kept.
func (r *anchorRun) appendAt(list []ast.Node, removed []int, rparen token.Pos) (int, string) {
	for i := len(list) - 1; i >= 0; i-- {
		if !slices.Contains(removed, i) {
			return r.load.off(list[i].End()), ", "
		}
	}
	return r.load.off(rparen), ""
}

// adjacentRuns groups idxs into sorted [first, last] runs of consecutive indices.
func adjacentRuns(idxs []int) [][2]int {
	sorted := slices.Compact(slices.Sorted(slices.Values(idxs)))
	var runs [][2]int
	for _, i := range sorted {
		if n := len(runs); n > 0 && runs[n-1][1] == i-1 {
			runs[n-1][1] = i
			continue
		}
		runs = append(runs, [2]int{i, i})
	}
	return runs
}

func (r *anchorRun) funcIs(lf *loadedFile, fd *ast.FuncDecl, fn *types.Func) bool {
	return fd != nil && fn != nil && r.load.key(lf.info.Defs[fd.Name]) == r.load.key(fn)
}

func (r *anchorRun) sample(f resourceField, updated bool) string {
	if updated {
		return f.Type.GoUpdated
	}
	return f.Type.GoSample
}

type structKind int

const (
	kindEntity structKind = iota
	kindRow
	kindBody
	kindItem
)

func (r *anchorRun) structs() {
	for kind, tn := range []*types.TypeName{kindEntity: r.res.entity, kindRow: r.res.row, kindBody: r.res.body, kindItem: r.res.item} {
		if tn == nil {
			continue
		}
		lf, st := typeSpecOf(r.load, tn)
		if lf == nil {
			continue
		}
		if st == nil {
			r.fail(lf, tn.Name()+" is not a struct declaration")
			continue
		}
		r.editStruct(lf, tn.Name(), st, structKind(kind))
	}
}

func (r *anchorRun) editStruct(lf *loadedFile, name string, st *ast.StructType, kind structKind) {
	byName := map[string]*ast.Field{}
	for _, f := range st.Fields.List {
		for _, n := range f.Names {
			byName[n.Name] = f
		}
	}
	single := func(pascal string) *ast.Field {
		f := byName[pascal]
		switch {
		case f == nil:
			r.fail(lf, name+" has no field "+pascal)
		case len(f.Names) > 1:
			r.fail(lf, pascal+" shares a declaration with other fields of "+name)
		default:
			return f
		}
		return nil
	}
	for _, a := range r.ops.adds {
		at := r.load.off(st.Fields.Closing)
		if f := byName["CreatedAt"]; f != nil {
			start := f.Pos()
			if f.Doc != nil {
				start = f.Doc.Pos()
			}
			at = r.lineStart(lf, start)
		}
		r.add(lf, at, at, fieldDecl(a.field, kind)+"\n")
	}
	for _, rm := range r.ops.removes {
		if f := single(rm.field.Pascal); f != nil {
			start := f.Pos()
			if f.Doc != nil {
				start = f.Doc.Pos()
			}
			r.add(lf, r.lineStart(lf, start), r.lineEnd(lf, f.End()), "")
		}
	}
	for _, rt := range r.ops.retypes {
		f := single(rt.from.Pascal)
		if f == nil {
			continue
		}
		r.add(lf, r.load.off(f.Type.Pos()), r.load.off(f.Type.End()), rt.to.Type.Go)
		if kind == kindBody && f.Tag != nil && f.Tag.Value == "`"+bodyTag(rt.from)+"`" {
			r.add(lf, r.load.off(f.Tag.Pos()), r.load.off(f.Tag.End()), "`"+bodyTag(rt.to)+"`")
		}
	}
}

func fieldDecl(f resourceField, kind structKind) string {
	switch kind {
	case kindRow:
		return f.Pascal + " " + f.Type.Go + " `bun:\"" + f.Column + "\"`"
	case kindBody:
		return f.Pascal + " " + f.Type.Go + " `" + bodyTag(f) + "`"
	case kindItem:
		return f.Pascal + " " + f.Type.Go + " `json:\"" + f.Camel + "\"`"
	}
	return f.Pascal + " " + f.Type.Go
}

// bodyTag is the request-body tag resource create writes for f.
func bodyTag(f resourceField) string {
	tag := `json:"` + f.Camel + `"`
	if f.Type.HumaTags != "" {
		tag += " " + f.Type.HumaTags
	}
	if f.Type.JSONFormat != "" {
		tag += ` format:"` + f.Type.JSONFormat + `"`
	}
	return tag
}

// literals edits every keyed literal of the entity, row and item that
// names a field or a timestamp; one per type per production function.
func (r *anchorRun) literals() {
	kinds := map[string]*types.TypeName{}
	for _, tn := range []*types.TypeName{r.res.entity, r.res.row, r.res.item} {
		if tn != nil {
			kinds[r.load.key(tn)] = tn
		}
	}
	mappings := map[string]int{}
	for _, rel := range r.load.order {
		lf := r.load.files[rel]
		for _, d := range lf.syntax.Decls {
			fd, _ := d.(*ast.FuncDecl)
			perType := map[string]int{}
			ast.Inspect(d, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				tn := kinds[r.load.key(namedObj(lf.info.TypeOf(lit)))]
				if tn == nil || !r.qualifies(lf, fd, lit, tn) {
					return true
				}
				if !lf.test {
					perType[tn.Name()]++
					if perType[tn.Name()] > 1 {
						r.fail(lf, "two "+tn.Name()+" literals in "+funcName(fd))
						return true
					}
					mappings[mappingKey(lf, tn)]++
				}
				r.editLiteral(lf, fd, lit, tn)
				return true
			})
		}
	}
	r.requireMappings(mappings)
}

// qualifies reports whether lit is a literal the edit must keep complete:
// keyed, and naming a current field or a timestamp.
func (r *anchorRun) qualifies(lf *loadedFile, fd *ast.FuncDecl, lit *ast.CompositeLit, tn *types.TypeName) bool {
	if len(lit.Elts) == 0 {
		return false
	}
	if _, keyed := lit.Elts[0].(*ast.KeyValueExpr); !keyed {
		r.fail(lf, "unkeyed "+tn.Name()+" literal in "+funcName(fd))
		return false
	}
	names := []string{"CreatedAt", "UpdatedAt"}
	for _, f := range r.res.fields {
		names = append(names, f.Pascal)
	}
	for _, e := range lit.Elts {
		if slices.Contains(names, keyName(e)) {
			return true
		}
	}
	return false
}

func keyName(e ast.Expr) string {
	if kv, ok := e.(*ast.KeyValueExpr); ok {
		if id, ok := kv.Key.(*ast.Ident); ok {
			return id.Name
		}
	}
	return ""
}

func funcName(fd *ast.FuncDecl) string {
	if fd == nil {
		return "a package-level declaration"
	}
	return fd.Name.Name
}

func mappingKey(lf *loadedFile, tn *types.TypeName) string {
	pkg := lf.rel[:strings.LastIndex(lf.rel, "/")]
	return pkg + "|" + tn.Name()
}

// requireMappings fails the run when a mapping the generated shape always
// has is gone: a silently missed mapping would compile and drop the field.
func (r *anchorRun) requireMappings(found map[string]int) {
	if len(r.ops.adds)+len(r.ops.removes)+len(r.ops.retypes) == 0 {
		return
	}
	need := []*types.TypeName{r.res.entity}
	if r.res.repoCreate != nil || r.res.repoUpdate != nil {
		need = append(need, r.res.row) // a get/list-only adapter never builds a row
	}
	if r.res.item != nil {
		need = append(need, r.res.item)
	}
	for _, tn := range need {
		decl := r.load.fileOf(tn.Pos())
		pkgDir := "backend/" + r.load.domain + "/internal/infrastructure/postgres"
		if tn == r.res.item {
			pkgDir = decl.rel[:strings.LastIndex(decl.rel, "/")]
		}
		if found[pkgDir+"|"+tn.Name()] == 0 {
			r.fail(r.repoFile(), "no "+tn.Name()+" mapping found in "+pkgDir)
		}
	}
}

func (r *anchorRun) repoFile() *loadedFile { return r.load.fileOf(r.res.row.Pos()) }

func (r *anchorRun) editLiteral(lf *loadedFile, fd *ast.FuncDecl, lit *ast.CompositeLit, tn *types.TypeName) {
	elems := make([]ast.Node, len(lit.Elts))
	byKey := map[string]int{}
	for i, e := range lit.Elts {
		elems[i] = e
		byKey[keyName(e)] = i
	}
	updated := r.looksUpdated(lf, lit)
	for _, a := range r.ops.adds {
		value, ok := r.literalValue(lf, fd, tn, a.field, updated)
		if !ok {
			r.fail(lf, "cannot tell what to assign to "+a.field.Pascal+" in "+funcName(fd))
			continue
		}
		r.insertElement(lf, lit, a.field.Pascal+": "+value)
	}
	var removed []int
	for _, rm := range r.ops.removes {
		if i, ok := byKey[rm.field.Pascal]; ok {
			removed = append(removed, i)
		}
	}
	r.deleteItems(lf, elems, removed)
	for _, rt := range r.ops.retypes {
		if i, ok := byKey[rt.from.Pascal]; ok && lf.test {
			v := lit.Elts[i].(*ast.KeyValueExpr).Value
			r.add(lf, r.load.off(v.Pos()), r.load.off(v.End()), r.sample(rt.to, updated))
		}
	}
}

// looksUpdated reports whether a test literal holds the update samples,
// so an added field gets GoUpdated there and GoSample elsewhere.
func (r *anchorRun) looksUpdated(lf *loadedFile, lit *ast.CompositeLit) bool {
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		for _, f := range r.res.fields {
			if keyName(e) == f.Pascal && f.Type.Token != "" && r.load.text(lf, kv.Value) == f.Type.GoUpdated {
				return true
			}
		}
	}
	return false
}

// literalValue is what an added field is assigned in lit: a test sample,
// the service method's new parameter, or the same field of the mapping's
// source parameter.
func (r *anchorRun) literalValue(lf *loadedFile, fd *ast.FuncDecl, tn *types.TypeName, f resourceField, updated bool) (string, bool) {
	if lf.test {
		return r.sample(f, updated), true
	}
	if r.funcIs(lf, fd, r.res.createSvc) || r.funcIs(lf, fd, r.res.updateSvc) {
		return f.Camel, true
	}
	if fd == nil || fd.Type.Params == nil {
		return "", false
	}
	sources := map[string]bool{}
	for _, s := range []*types.TypeName{r.res.entity, r.res.row, r.res.body, r.res.item} {
		if s != nil && s != tn {
			sources[r.load.key(s)] = true
		}
	}
	for _, field := range fd.Type.Params.List {
		if len(field.Names) == 1 && sources[r.load.key(namedObj(lf.info.TypeOf(field.Type)))] {
			return field.Names[0].Name + "." + f.Pascal, true
		}
	}
	return "", false
}

// insertElement adds text as an element of lit: before the timestamps of
// a multi-line literal, at its end otherwise.
func (r *anchorRun) insertElement(lf *loadedFile, lit *ast.CompositeLit, text string) {
	last := lit.Elts[len(lit.Elts)-1]
	pos := func(p token.Pos) int { return r.load.fset.Position(p).Line }
	if pos(lit.Rbrace) > pos(last.End()) {
		at := r.lineStart(lf, lit.Rbrace)
		for _, e := range lit.Elts {
			if k := keyName(e); k == "CreatedAt" || k == "UpdatedAt" {
				at = r.lineStart(lf, e.Pos())
				break
			}
		}
		r.add(lf, at, at, text+",\n")
		return
	}
	at := r.load.off(last.End())
	r.add(lf, at, at, ", "+text)
}

// columns keeps the Update's Column(...) list in step with the row.
func (r *anchorRun) columns() {
	if r.res.repoUpdate == nil || len(r.ops.adds)+len(r.ops.removes) == 0 {
		return
	}
	lf, fd := funcDeclOf(r.load, r.res.repoUpdate)
	if fd == nil {
		return
	}
	var calls []*ast.CallExpr
	ast.Inspect(fd, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isMethodCall(call, "Column") {
			calls = append(calls, call)
		}
		return true
	})
	owner := r.res.pascal + "Repository.Update"
	switch {
	case len(calls) == 0:
		r.fail(lf, "no Column call in "+owner)
		return
	case len(calls) > 1:
		r.fail(lf, "more than one Column call in "+owner)
		return
	}
	call := calls[0]
	args := make([]ast.Node, len(call.Args))
	byValue := map[string]int{}
	for i, a := range call.Args {
		args[i] = a
		if lit, ok := a.(*ast.BasicLit); ok {
			byValue[lit.Value] = i
		}
	}
	var removed []int
	for _, rm := range r.ops.removes {
		if i, ok := byValue[strconv.Quote(rm.field.Column)]; ok {
			removed = append(removed, i)
		}
	}
	for _, a := range r.ops.adds {
		col := strconv.Quote(a.field.Column)
		if i, ok := byValue[`"updated_at"`]; ok {
			at := r.load.off(call.Args[i].Pos())
			r.add(lf, at, at, col+", ")
		} else {
			at, sep := r.appendAt(args, removed, call.Rparen)
			r.add(lf, at, at, sep+col)
		}
	}
	r.deleteItems(lf, args, removed)
}
