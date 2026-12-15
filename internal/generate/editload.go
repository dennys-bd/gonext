package generate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/imports"

	"github.com/dennys-bd/gonext/internal/project"
)

const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
	packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo

// maxLoadErrors caps the type errors an edit failure prints.
const maxLoadErrors = 10

// domainLoad is backend/<domain> type-checked: every Go file once,
// keyed by absolute path, with the syntax and type info of the package
// variant it was read from.
type domainLoad struct {
	root, domain, module string
	fset                 *token.FileSet
	pkgs                 []*packages.Package
	files, byAbs         map[string]*loadedFile // by root-relative slash path / by reported path
	order                []string               // relative paths, sorted, for deterministic walks
}

type loadedFile struct {
	rel, abs string
	src      []byte
	syntax   *ast.File
	info     *types.Info
	test     bool
}

type loadError struct{ errs []string }

func (e loadError) Error() string { return strings.Join(e.errs, "\n") }

// loadDomain type-checks ./backend/<domain>/... from root, reading the
// overlay's bytes in place of the files it names.
func loadDomain(ctx context.Context, root, domain string, overlay map[string][]byte, tests bool) (*domainLoad, error) {
	fset := token.NewFileSet()
	cfg := &packages.Config{Mode: loadMode, Context: ctx, Dir: root, Tests: tests, Fset: fset, Overlay: overlay}
	pkgs, err := packages.Load(cfg, "./backend/"+domain+"/...")
	if err != nil {
		return nil, fmt.Errorf("loading backend/%s: %w", domain, err)
	}
	module, err := project.ModulePath(root)
	if err != nil {
		return nil, err
	}
	load := &domainLoad{root: root, domain: domain, module: module, fset: fset, pkgs: pkgs,
		files: map[string]*loadedFile{}, byAbs: map[string]*loadedFile{}}
	if errs := load.loadErrors(); len(errs) > 0 {
		return nil, loadError{errs: errs}
	}
	if err := load.index(overlay); err != nil {
		return nil, err
	}
	return load, nil
}

func (l *domainLoad) loadErrors() []string {
	var errs []string
	packages.Visit(l.pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			if len(errs) < maxLoadErrors {
				errs = append(errs, e.Error())
			}
		}
	})
	return errs
}

// index records every file under root once; test variants come first
// because their type info also covers the package's plain files.
func (l *domainLoad) index(overlay map[string][]byte) error {
	pkgs := slices.Clone(l.pkgs)
	slices.SortStableFunc(pkgs, func(a, b *packages.Package) int { return cmp.Compare(variantRank(a), variantRank(b)) })
	prefixes := rootPrefixes(l.root)
	for _, p := range pkgs {
		for i, abs := range p.CompiledGoFiles {
			rel, ok := relUnder(prefixes, abs)
			if !ok || l.byAbs[abs] != nil || i >= len(p.Syntax) {
				continue
			}
			src, ok := overlay[abs]
			if !ok {
				var err error
				if src, err = os.ReadFile(abs); err != nil {
					return err
				}
			}
			lf := &loadedFile{rel: rel, abs: abs, src: src, syntax: p.Syntax[i], info: p.TypesInfo, test: strings.HasSuffix(abs, "_test.go")}
			l.files[rel], l.byAbs[abs] = lf, lf
			l.order = append(l.order, rel)
		}
	}
	slices.Sort(l.order)
	return nil
}

func variantRank(p *packages.Package) int {
	if strings.Contains(p.ID, " [") {
		return 0
	}
	return 1
}

// rootPrefixes holds root as given and with symlinks resolved: macOS
// temp dirs live behind /var -> /private/var.
func rootPrefixes(root string) []string {
	abs, _ := filepath.Abs(root)
	out := []string{abs}
	if real, err := filepath.EvalSymlinks(abs); err == nil && real != abs {
		out = append(out, real)
	}
	return out
}

func relUnder(prefixes []string, abs string) (string, bool) {
	for _, p := range prefixes {
		if rel, err := filepath.Rel(p, abs); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel), true
		}
	}
	return "", false
}

// key identifies obj by where it is declared, the same in every package
// variant that has its own copy of the object.
func (l *domainLoad) key(obj types.Object) string {
	if obj == nil || (reflect.ValueOf(obj).Kind() == reflect.Pointer && reflect.ValueOf(obj).IsNil()) || !obj.Pos().IsValid() {
		return ""
	}
	p := l.fset.Position(obj.Pos())
	return p.Filename + ":" + strconv.Itoa(p.Offset)
}

func (l *domainLoad) off(p token.Pos) int { return l.fset.Position(p).Offset }

func (l *domainLoad) fileOf(p token.Pos) *loadedFile { return l.byAbs[l.fset.Position(p).Filename] }

func (l *domainLoad) text(lf *loadedFile, n ast.Node) string {
	return string(lf.src[l.off(n.Pos()):l.off(n.End())])
}

// pkg returns a package variant whose import path is the domain's rel
// sub-package (e.g. "internal/application"), or nil.
func (l *domainLoad) pkg(rel string) *packages.Package {
	path := l.module + "/backend/" + l.domain + "/" + rel
	for _, p := range l.pkgs {
		if p.PkgPath == path && p.Types != nil {
			return p
		}
	}
	return nil
}

// resource is the edited resource as found in the loaded domain; a nil
// field means the declaration does not exist (an operation not generated).
type resource struct {
	pascal, camel, human, table                  string
	entity, row, body, item                      *types.TypeName
	createSvc, updateSvc, repoCreate, repoUpdate *types.Func
	notFound, conflict                           *types.Var
	fields                                       []resourceField
}

func resolveResource(load *domainLoad, name string) (resource, error) {
	res := resource{pascal: pascalCase(name), camel: camelCase(name), human: strings.ReplaceAll(name, "_", " ")}
	missing := fmt.Errorf("no resource %s in backend/%s/domain", name, load.domain)
	domainPkg := load.pkg("domain")
	if domainPkg == nil {
		return resource{}, missing
	}
	if res.entity = lookupType(domainPkg, res.pascal); res.entity == nil {
		return resource{}, missing
	}
	res.notFound, _ = domainPkg.Types.Scope().Lookup("Err" + res.pascal + "NotFound").(*types.Var)
	res.conflict, _ = domainPkg.Types.Scope().Lookup("Err" + res.pascal + "Conflict").(*types.Var)
	missingRow := rowError{rel: "backend/" + load.domain + "/internal/infrastructure/sqlrepo", row: res.camel + "Row"}
	if repo := load.pkg("internal/infrastructure/sqlrepo"); repo != nil {
		res.row = lookupType(repo, res.camel+"Row")
		res.repoCreate = lookupMethod(repo, res.pascal+"Repository", "Create")
		res.repoUpdate = lookupMethod(repo, res.pascal+"Repository", "Update")
		if repoType := lookupType(repo, res.pascal+"Repository"); repoType != nil {
			if lf := load.fileOf(repoType.Pos()); lf != nil {
				missingRow.rel = lf.rel
			}
		}
	}
	if res.row == nil {
		return resource{}, missingRow
	}
	if app := load.pkg("internal/application"); app != nil {
		res.createSvc = lookupMethod(app, res.pascal+"Service", "Create"+res.pascal)
		res.updateSvc = lookupMethod(app, res.pascal+"Service", "Update"+res.pascal)
	}
	if pres := load.pkg("internal/presentation"); pres != nil {
		res.body = lookupType(pres, res.camel+"Body")
		res.item = lookupType(pres, res.camel+"Item")
	}
	var err error
	if res.table, res.fields, err = rowShape(res.row); err != nil {
		return resource{}, fmt.Errorf("cannot edit backend/%s/internal/infrastructure/sqlrepo: %w", load.domain, err)
	}
	return res, nil
}

// rowError is resolveResource's failure when the Bun row is gone (renamed
// by hand); EditResource adds the hand edits to it.
type rowError struct{ rel, row string }

func (e rowError) Error() string { return "cannot edit " + e.rel + ": no " + e.row + " struct" }

func lookupType(p *packages.Package, name string) *types.TypeName {
	tn, _ := p.Types.Scope().Lookup(name).(*types.TypeName)
	return tn
}

func lookupMethod(p *packages.Package, typeName, method string) *types.Func {
	tn := lookupType(p, typeName)
	if tn == nil {
		return nil
	}
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(tn.Type()), true, p.Types, method)
	fn, _ := obj.(*types.Func)
	return fn
}

// rowShape reads the table name and the current fields from the Bun row:
// its tags are the only record of columns that survives generation.
func rowShape(row *types.TypeName) (string, []resourceField, error) {
	st, ok := row.Type().Underlying().(*types.Struct)
	if !ok {
		return "", nil, fmt.Errorf("%s is not a struct", row.Name())
	}
	var table string
	var fields []resourceField
	for i := range st.NumFields() {
		f := st.Field(i)
		bun, _, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("bun"), ",")
		if f.Embedded() {
			table = strings.TrimPrefix(bun, "table:")
			continue
		}
		if bun == "" || bun == "id" || bun == "created_at" || bun == "updated_at" {
			continue
		}
		if !snakeCaseRE.MatchString(bun) {
			return "", nil, fmt.Errorf("%s.%s has column %q, not a plain SQL name", row.Name(), f.Name(), bun)
		}
		fields = append(fields, fieldFromColumn(bun, f.Name(), types.TypeString(f.Type(), func(p *types.Package) string { return p.Name() })))
	}
	if table == "" {
		return "", nil, fmt.Errorf("%s has no bun:\"table:…\" tag", row.Name())
	}
	if !snakeCaseRE.MatchString(table) {
		return "", nil, fmt.Errorf("%s has table %q, not a plain SQL name", row.Name(), table)
	}
	return table, fields, nil
}

// fieldFromColumn rebuilds a field from its column and Go type; a Go type
// outside the six keeps an empty Token, which retype and remove-with-value refuse.
func fieldFromColumn(column, pascal, goType string) resourceField {
	for _, ft := range fieldTypes {
		if ft.Go == goType {
			if fields, err := parseFields([]string{column + ":" + ft.Token}); err == nil {
				return fields[0]
			}
		}
	}
	return resourceField{Name: column, Pascal: pascal, Camel: camelCase(column), Column: column}
}

func namedObj(t types.Type) *types.TypeName {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj()
	}
	return nil
}

func typeSpecOf(load *domainLoad, tn *types.TypeName) (*loadedFile, *ast.StructType) {
	lf := load.fileOf(tn.Pos())
	if lf == nil {
		return nil, nil
	}
	var found *ast.StructType
	ast.Inspect(lf.syntax, func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok && load.key(lf.info.Defs[ts.Name]) == load.key(tn) {
			found, _ = ts.Type.(*ast.StructType)
		}
		return found == nil
	})
	return lf, found
}

func funcDeclOf(load *domainLoad, fn *types.Func) (*loadedFile, *ast.FuncDecl) {
	lf := load.fileOf(fn.Pos())
	if lf == nil {
		return nil, nil
	}
	for _, d := range lf.syntax.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && load.key(lf.info.Defs[fd.Name]) == load.key(fn) {
			return lf, fd
		}
	}
	return lf, nil
}

// textEdit replaces src[start:end] with text; start == end inserts.
type textEdit struct {
	start, end int
	text       string
}

// applyFileEdits applies edits from the highest offset down; inserts at
// one offset keep the order they were added in.
func applyFileEdits(src []byte, edits []textEdit) ([]byte, error) {
	idx := make([]int, len(edits))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		if c := cmp.Compare(edits[b].start, edits[a].start); c != 0 {
			return c
		}
		return cmp.Compare(b, a)
	})
	out := slices.Clone(src)
	limit := len(src)
	for _, i := range idx {
		e := edits[i]
		if e.end > limit || e.start > e.end {
			return nil, errors.New("overlapping edits")
		}
		out = slices.Concat(out[:e.start], []byte(e.text), out[e.end:])
		limit = e.start
	}
	return out, nil
}

// formatGo gofmts src and fixes its imports (adds a missing "time",
// drops one a removed field left unused).
func formatGo(abs string, src []byte) ([]byte, error) {
	return imports.Process(abs, src, &imports.Options{Comments: true, TabIndent: true, TabWidth: 8})
}

// applyEdits returns base plus every file of edits applied to its current
// bytes (base's when present, else the loaded ones) and formatted.
func applyEdits(load *domainLoad, edits map[string][]textEdit, base map[string][]byte) (map[string][]byte, error) {
	out := map[string][]byte{}
	for abs, src := range base {
		out[abs] = src
	}
	for rel, fileEdits := range edits {
		if len(fileEdits) == 0 {
			continue
		}
		lf := load.files[rel]
		if lf == nil {
			return nil, fmt.Errorf("editing %s: not part of backend/%s", rel, load.domain)
		}
		edited, err := applyFileEdits(lf.src, fileEdits)
		if err != nil {
			return nil, fmt.Errorf("editing %s: %w", rel, err)
		}
		if edited, err = formatGo(lf.abs, edited); err != nil {
			return nil, fmt.Errorf("formatting %s: %w", rel, err)
		}
		out[lf.abs] = edited
	}
	return out, nil
}
