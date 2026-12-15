package generate

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ResourceEditSpec is the parsed input of `gonext resource edit`.
type ResourceEditSpec struct {
	// Database is the project's gonext.yaml database; "" skips the dialect check.
	Database       string
	Domain, Name   string
	Add            []FieldAdd
	Remove         []FieldRemove
	Rename         []FieldRename
	Retype         []FieldRetype
	Index, Unique  [][]string
	Check          []NamedExpr
	References     []ForeignKey
	DropIndex      []string
	DropConstraint []string
}

// FieldAdd is one --add: the new field and, when HasInitial, the value existing rows get.
type FieldAdd struct {
	Name, Type, Initial string
	HasInitial          bool
}

// FieldRemove is one --remove and, when HasDownInitial, the value a rollback re-adds the column with.
type FieldRemove struct {
	Name, DownInitial string
	HasDownInitial    bool
}

// FieldRename is one --rename.
type FieldRename struct{ Old, New string }

// FieldRetype is one --retype; Using is its --using expression, empty for the default cast.
type FieldRetype struct{ Name, Type, Using string }

// NamedExpr is one --check.
type NamedExpr struct{ Name, Expr string }

// ForeignKey is one --references.
type ForeignKey struct {
	Field, Table string
	Cascade      bool
}

var snakeCaseRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

var errNoEditOps = errors.New("resource edit needs at least one operation")

var errBadInitial = errors.New("bad initial value")

type badValue func(reason string) (ResourceEditSpec, error)

// ParseEditFlag returns spec with the value of one `resource edit` flag
// added; flag is the name without its dashes. A malformed value is an
// `invalid --<flag> "<value>": <reason>` error.
func ParseEditFlag(spec ResourceEditSpec, flag, value string) (ResourceEditSpec, error) {
	bad := func(reason string) (ResourceEditSpec, error) {
		return spec, fmt.Errorf("invalid --%s %q: %s", flag, value, reason)
	}
	switch flag {
	case "add", "remove", "rename", "retype", "using":
		return parseFieldFlag(spec, flag, value, bad)
	case "index", "unique", "check", "references", "drop-index", "drop-constraint":
		return parseSchemaFlag(spec, flag, value, bad)
	}
	return spec, fmt.Errorf("unknown flag %q", "--"+flag)
}

func parseFieldFlag(spec ResourceEditSpec, flag, value string, bad badValue) (ResourceEditSpec, error) {
	switch flag {
	case "add":
		decl, initial, has := strings.Cut(value, "=")
		name, typ, ok := strings.Cut(decl, ":")
		if !ok || name == "" || typ == "" {
			return bad("use name:type[=initial]")
		}
		spec.Add = append(spec.Add, FieldAdd{Name: name, Type: typ, Initial: initial, HasInitial: has})
	case "remove":
		name, down, has := strings.Cut(value, "=")
		if name == "" {
			return bad("use name[=initial]")
		}
		spec.Remove = append(spec.Remove, FieldRemove{Name: name, DownInitial: down, HasDownInitial: has})
	case "rename":
		old, renamed, ok := strings.Cut(value, "=")
		if !ok || old == "" || renamed == "" {
			return bad("use old=new")
		}
		spec.Rename = append(spec.Rename, FieldRename{Old: old, New: renamed})
	case "retype":
		name, typ, ok := strings.Cut(value, ":")
		if !ok || name == "" || typ == "" {
			return bad("use name:type")
		}
		spec.Retype = append(spec.Retype, FieldRetype{Name: name, Type: typ})
	case "using":
		return parseUsing(spec, value, bad)
	}
	return spec, nil
}

func parseUsing(spec ResourceEditSpec, value string, bad badValue) (ResourceEditSpec, error) {
	name, expr, ok := strings.Cut(value, "=")
	if !ok || name == "" || strings.TrimSpace(expr) == "" {
		return bad("use field=<sql expr>")
	}
	i := slices.IndexFunc(spec.Retype, func(r FieldRetype) bool { return r.Name == name })
	if i < 0 {
		return bad("--retype " + name + " must come first")
	}
	retypes := slices.Clone(spec.Retype)
	retypes[i].Using = expr
	spec.Retype = retypes
	return spec, nil
}

func parseSchemaFlag(spec ResourceEditSpec, flag, value string, bad badValue) (ResourceEditSpec, error) {
	switch flag {
	case "index", "unique":
		cols := strings.Split(value, ",")
		if slices.Contains(cols, "") {
			return bad("use field[,field…]")
		}
		if flag == "index" {
			spec.Index = append(spec.Index, cols)
		} else {
			spec.Unique = append(spec.Unique, cols)
		}
	case "check":
		name, expr, ok := strings.Cut(value, "=")
		if !ok || !snakeCaseRE.MatchString(name) || strings.TrimSpace(expr) == "" {
			return bad("use name=<sql expr> with a snake_case name")
		}
		spec.Check = append(spec.Check, NamedExpr{Name: name, Expr: expr})
	case "references":
		field, target, ok := strings.Cut(value, "=")
		table, mode, hasMode := strings.Cut(target, ":")
		if !ok || field == "" || !snakeCaseRE.MatchString(table) || (hasMode && mode != "cascade") {
			return bad("use field=table[:cascade]")
		}
		spec.References = append(spec.References, ForeignKey{Field: field, Table: table, Cascade: hasMode})
	case "drop-index", "drop-constraint":
		if !snakeCaseRE.MatchString(value) {
			return bad("use a snake_case name")
		}
		if flag == "drop-index" {
			spec.DropIndex = append(spec.DropIndex, value)
		} else {
			spec.DropConstraint = append(spec.DropConstraint, value)
		}
	}
	return spec, nil
}

// ValidateInitial reports whether value can fill existing rows for a new
// field of the given type, with the error `resource edit` gives.
func ValidateInitial(typ, field, value string) error {
	ft, ok := fieldTypes[typ]
	if !ok {
		return fmt.Errorf("unknown type %q for field %q: use %s", typ, field, fieldTypeList)
	}
	_, err := initialLiteral(resourceField{Name: field, Type: ft}, value)
	return err
}

func initialLiteral(f resourceField, v string) (string, error) {
	lit, err := sqlInitial(f.Type, v)
	if err != nil {
		return "", fmt.Errorf("invalid initial value %q for %s field %q", v, f.Type.Token, f.Name)
	}
	return lit, nil
}

// sqlInitial renders v as a SQL literal of ft's column type; int is
// checked against Postgres' 32-bit integer, not Go's int.
func sqlInitial(ft fieldType, v string) (string, error) {
	switch ft.Token {
	case "string":
		return quoteSQL(v), nil
	case "int", "int64":
		bits := 32
		if ft.Token == "int64" {
			bits = 64
		}
		if _, err := strconv.ParseInt(v, 10, bits); err != nil {
			return "", errBadInitial
		}
		return v, nil
	case "float":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", errBadInitial
		}
		return strconv.FormatFloat(f, 'g', -1, 64), nil
	case "bool":
		if v != "true" && v != "false" {
			return "", errBadInitial
		}
		return v, nil
	case "time":
		if v == "now" {
			return "now()", nil
		}
		if _, err := time.Parse(time.RFC3339, v); err != nil {
			return "", errBadInitial
		}
		return quoteSQL(v), nil
	}
	return "", errBadInitial
}

func quoteSQL(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

type addOp struct {
	field   resourceField
	initial string
}

type removeOp struct {
	field       resourceField
	downInitial string
	hasDown     bool
}

type renameOp struct{ from, to resourceField }

type retypeOp struct {
	from, to resourceField
	using    string
}

// editOps is a ResourceEditSpec checked against the resource's current
// fields: every name resolved, every initial value a SQL literal.
type editOps struct {
	adds                      []addOp
	removes                   []removeOp
	renames                   []renameOp
	retypes                   []retypeOp
	index, unique             [][]string
	checks                    []NamedExpr
	refs                      []ForeignKey
	dropIndex, dropConstraint []string
}

func (o editOps) count() int {
	return len(o.adds) + len(o.removes) + len(o.renames) + len(o.retypes) + len(o.index) +
		len(o.unique) + len(o.checks) + len(o.refs) + len(o.dropIndex) + len(o.dropConstraint)
}

// Empty reports whether spec asks for no operation at all.
func (s ResourceEditSpec) Empty() bool {
	return len(s.Add)+len(s.Remove)+len(s.Rename)+len(s.Retype)+len(s.Index)+len(s.Unique)+
		len(s.Check)+len(s.References)+len(s.DropIndex)+len(s.DropConstraint) == 0
}

func validateEdit(spec ResourceEditSpec, current []resourceField) (editOps, error) {
	if spec.Empty() {
		return editOps{}, errNoEditOps
	}
	c := &fieldChecker{resource: spec.Name, byName: map[string]resourceField{}, touched: map[string]bool{}}
	for _, f := range current {
		c.byName[f.Name] = f
	}
	var ops editOps
	var err error
	if ops.adds, err = c.adds(spec.Add); err != nil {
		return editOps{}, err
	}
	if ops.removes, err = c.removes(spec.Remove); err != nil {
		return editOps{}, err
	}
	if ops.renames, err = c.renames(spec.Rename); err != nil {
		return editOps{}, err
	}
	if ops.retypes, err = c.retypes(spec.Retype); err != nil {
		return editOps{}, err
	}
	if err := validateSchemaOps(spec, fieldsAfter(current, ops)); err != nil {
		return editOps{}, err
	}
	ops.index, ops.unique, ops.checks, ops.refs = spec.Index, spec.Unique, spec.Check, spec.References
	ops.dropIndex, ops.dropConstraint = spec.DropIndex, spec.DropConstraint
	return ops, nil
}

// fieldChecker resolves the field names of one run, refusing a field
// that two of its field operations touch.
type fieldChecker struct {
	resource string
	byName   map[string]resourceField
	touched  map[string]bool
}

func (c *fieldChecker) touch(name string) error {
	if c.touched[name] {
		return fmt.Errorf("field %q appears in more than one operation", name)
	}
	c.touched[name] = true
	return nil
}

func (c *fieldChecker) existing(name string, needsType bool) (resourceField, error) {
	if slices.Contains(implicitFields, name) {
		return resourceField{}, fmt.Errorf("field %q is implicit", name)
	}
	f, ok := c.byName[name]
	if !ok {
		return resourceField{}, fmt.Errorf("field %q does not exist", name)
	}
	if needsType && f.Type.Token == "" {
		return resourceField{}, fmt.Errorf("field %q has a type resource edit does not handle; change it by hand", name)
	}
	return f, c.touch(name)
}

func (c *fieldChecker) fresh(name, typ string) (resourceField, error) {
	if _, ok := c.byName[name]; ok {
		return resourceField{}, fmt.Errorf("field %q already exists", name)
	}
	if name == c.resource {
		return resourceField{}, fmt.Errorf("field %q is reserved", name)
	}
	fields, err := parseFields([]string{name + ":" + typ})
	if err != nil {
		return resourceField{}, err
	}
	return fields[0], c.touch(name)
}

func (c *fieldChecker) adds(in []FieldAdd) ([]addOp, error) {
	var out []addOp
	for _, a := range in {
		f, err := c.fresh(a.Name, a.Type)
		if err != nil {
			return nil, err
		}
		if !a.HasInitial {
			return nil, fmt.Errorf("--add %s: an initial value for existing rows is required (use %s:%s=<value>)", a.Name, a.Name, a.Type)
		}
		lit, err := initialLiteral(f, a.Initial)
		if err != nil {
			return nil, err
		}
		out = append(out, addOp{field: f, initial: lit})
	}
	return out, nil
}

func (c *fieldChecker) removes(in []FieldRemove) ([]removeOp, error) {
	var out []removeOp
	for _, r := range in {
		f, err := c.existing(r.Name, r.HasDownInitial)
		if err != nil {
			return nil, err
		}
		op := removeOp{field: f, hasDown: r.HasDownInitial}
		if r.HasDownInitial {
			if op.downInitial, err = initialLiteral(f, r.DownInitial); err != nil {
				return nil, err
			}
		}
		out = append(out, op)
	}
	return out, nil
}

func (c *fieldChecker) renames(in []FieldRename) ([]renameOp, error) {
	var out []renameOp
	for _, r := range in {
		from, err := c.existing(r.Old, false)
		if err != nil {
			return nil, err
		}
		to, err := c.fresh(r.New, "string")
		if err != nil {
			return nil, err
		}
		to.Type = from.Type
		out = append(out, renameOp{from: from, to: to})
	}
	return out, nil
}

func (c *fieldChecker) retypes(in []FieldRetype) ([]retypeOp, error) {
	var out []retypeOp
	for _, r := range in {
		from, err := c.existing(r.Name, true)
		if err != nil {
			return nil, err
		}
		ft, ok := fieldTypes[r.Type]
		if !ok {
			return nil, fmt.Errorf("unknown type %q for field %q: use %s", r.Type, r.Name, fieldTypeList)
		}
		if ft.Token == from.Type.Token {
			return nil, fmt.Errorf("field %q is already %s", r.Name, r.Type)
		}
		to := from
		to.Type = ft
		out = append(out, retypeOp{from: from, to: to, using: r.Using})
	}
	return out, nil
}

// fieldsAfter is the resource's field set once ops' field operations apply.
func fieldsAfter(current []resourceField, ops editOps) map[string]resourceField {
	after := map[string]resourceField{}
	for _, f := range current {
		after[f.Name] = f
	}
	for _, r := range ops.removes {
		delete(after, r.field.Name)
	}
	for _, r := range ops.renames {
		delete(after, r.from.Name)
		after[r.to.Name] = r.to
	}
	for _, r := range ops.retypes {
		after[r.to.Name] = r.to
	}
	for _, a := range ops.adds {
		after[a.field.Name] = a.field
	}
	return after
}

func validateSchemaOps(spec ResourceEditSpec, after map[string]resourceField) error {
	known := func(name string) error {
		if _, ok := after[name]; ok || slices.Contains(implicitFields, name) {
			return nil
		}
		return fmt.Errorf("field %q does not exist", name)
	}
	for _, cols := range slices.Concat(spec.Index, spec.Unique) {
		for _, col := range cols {
			if err := known(col); err != nil {
				return err
			}
		}
	}
	for _, ref := range spec.References {
		if err := known(ref.Field); err != nil {
			return err
		}
		f, isField := after[ref.Field]
		if (isField && f.Type.Token != "string") || (!isField && ref.Field != "id") {
			return fmt.Errorf("--references %s: column must be string to reference %s(id)", ref.Field, ref.Table)
		}
	}
	return nil
}
