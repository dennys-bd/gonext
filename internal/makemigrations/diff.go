package makemigrations

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/dennys-bd/gonext/dbmigrate"
)

// Renamer decides whether column from of table became to.
type Renamer func(table, from, to string) (bool, error)

type change struct {
	src     string
	summary string
	// sqlite is the refusal message when sqlite cannot run this change, or "".
	sqlite string
}

// NewRenamer answers from the --rename values first, then asks on a TTY;
// with ask nil, an uncovered candidate is an error.
func NewRenamer(given []string, ask func(question string) (bool, error)) (Renamer, error) {
	covered := map[string]bool{}
	for _, g := range given {
		tc, to, ok := strings.Cut(g, ":")
		table, from, ok2 := strings.Cut(tc, ".")
		if !ok || !ok2 || table == "" || from == "" || to == "" {
			return nil, fmt.Errorf("--rename must be <table>.<old>:<new>, got %q", g)
		}
		covered[table+"."+from+":"+to] = true
	}
	return func(table, from, to string) (bool, error) {
		if covered[table+"."+from+":"+to] {
			return true, nil
		}
		if ask == nil {
			return false, fmt.Errorf("ambiguous change on %s: %s removed, %s added; pass --rename=%s.%s:%s or split the change", table, from, to, table, from, to)
		}
		return ask(fmt.Sprintf("Did you rename %s.%s to %s? [y/N] ", table, from, to))
	}, nil
}

type buckets struct {
	drops, renames, retypes, adds, creates, indexes, refs []change
}

func (b buckets) all() []change {
	return slices.Concat(b.drops, b.renames, b.retypes, b.adds, b.creates, b.indexes, b.refs)
}

func diff(s *dbmigrate.State, models []Model, rename Renamer, warn func(string)) ([]change, error) {
	var b buckets
	modelled := map[string]bool{}
	for _, m := range models {
		modelled[m.Table] = true
		t, ok := s.Tables[m.Table]
		if !ok {
			b.creates = append(b.creates, createTable(m))
			b.indexes = append(b.indexes, uniqueIndexes(m.Table, m.Uniques, nil)...)
			continue
		}
		if err := diffTable(&b, t, m, rename); err != nil {
			return nil, err
		}
	}
	var dropped []string
	for name := range s.Tables {
		if !modelled[name] {
			dropped = append(dropped, name)
		}
	}
	sort.Strings(dropped)
	for _, name := range dropped {
		warn("warning: table " + name + " has no model; makemigrations never drops tables")
	}
	return b.all(), nil
}

func createTable(m Model) change {
	args := []string{q(m.Table)}
	for _, c := range m.Columns {
		args = append(args, colSource(c, true))
	}
	return change{src: "dbmigrate.CreateTable(" + strings.Join(args, ", ") + ")", summary: "create_" + m.Table}
}

func uniqueIndexes(table string, groups [][]string, existing [][]string) []change {
	var out []change
	for _, cols := range groups {
		if slices.ContainsFunc(existing, func(e []string) bool { return slices.Equal(e, cols) }) {
			continue
		}
		name := table + "_" + strings.Join(cols, "_") + "_key"
		args := []string{q(table), q(name), "true"}
		for _, c := range cols {
			args = append(args, q(c))
		}
		out = append(out, change{src: "dbmigrate.CreateIndex(" + strings.Join(args, ", ") + ")", summary: "unique_" + name})
	}
	return out
}

func diffTable(b *buckets, t *dbmigrate.Table, m Model, rename Renamer) error {
	model := map[string]dbmigrate.Column{}
	for _, c := range m.Columns {
		model[c.Name] = c
	}
	var removed, added []dbmigrate.Column
	for _, c := range t.Columns {
		if _, ok := model[c.Name]; !ok {
			removed = append(removed, c)
		}
	}
	for _, c := range m.Columns {
		if _, ok := t.Column(c.Name); !ok {
			added = append(added, c)
		}
	}

	renamedTo := map[string]string{} // old → new
	for _, r := range removed {
		i := slices.IndexFunc(added, func(a dbmigrate.Column) bool { return a.Type == r.Type && a.Null == r.Null })
		if i < 0 {
			continue
		}
		ok, err := rename(t.Name, r.Name, added[i].Name)
		if err != nil {
			return err
		}
		if ok {
			renamedTo[r.Name] = added[i].Name
			b.renames = append(b.renames, change{
				src:     "dbmigrate.RenameColumn(" + q(t.Name) + ", " + q(r.Name) + ", " + q(added[i].Name) + ")",
				summary: "rename_" + r.Name + "_to_" + added[i].Name + "_in_" + t.Name,
			})
			added = slices.Delete(added, i, i+1)
		}
	}
	for _, r := range removed {
		if _, ok := renamedTo[r.Name]; ok {
			continue
		}
		b.drops = append(b.drops, change{
			src:     "dbmigrate.DropColumn(" + q(t.Name) + ", " + colSource(r, false) + ")",
			summary: "drop_" + r.Name + "_from_" + t.Name,
		})
	}

	for _, sc := range t.Columns {
		name := sc.Name
		if to, ok := renamedTo[name]; ok {
			name = to
		}
		mc, ok := model[name]
		if !ok {
			continue
		}
		if mc.Type != sc.Type {
			// Both sides keep the column's current nullability: MySQL's MODIFY
			// COLUMN restates it, and makemigrations does not change it.
			from, to := dbmigrate.Col(name, sc.Type), dbmigrate.Col(name, mc.Type)
			from.Null, to.Null = sc.Null, sc.Null
			b.retypes = append(b.retypes, change{
				src:     "dbmigrate.AlterColumnType(" + q(t.Name) + ", " + colSource(from, false) + ", " + colSource(to, false) + ", \"\")",
				summary: "alter_" + name + "_in_" + t.Name,
				sqlite:  fmt.Sprintf("sqlite cannot change a column's type (%s.%s); write that migration by hand", t.Name, name),
			})
		}
		if mc.Ref != "" && (mc.Ref != sc.Ref || mc.Cascade != sc.Cascade) {
			b.refs = append(b.refs, refChanges(t.Name, sc.Ref != "", mc)...)
		}
	}

	for _, a := range added {
		if !a.Null && !a.PrimaryKey && a.Default == "" {
			return fmt.Errorf("%s.%s is NOT NULL with no default; add a default or make it a pointer", t.Name, a.Name)
		}
		b.adds = append(b.adds, change{
			src:     "dbmigrate.AddColumn(" + q(t.Name) + ", " + colSource(a, false) + ")",
			summary: "add_" + a.Name + "_to_" + t.Name,
		})
		if a.Ref != "" {
			b.refs = append(b.refs, refChanges(t.Name, false, a)...)
		}
	}

	var existing [][]string
	for _, ix := range t.Indexes {
		if !ix.Unique {
			continue
		}
		cols := make([]string, len(ix.Columns))
		for i, c := range ix.Columns {
			cols[i] = c
			if to, ok := renamedTo[c]; ok {
				cols[i] = to
			}
		}
		existing = append(existing, cols)
	}
	b.indexes = append(b.indexes, uniqueIndexes(t.Name, m.Uniques, existing)...)
	return nil
}

func refChanges(table string, hadRef bool, c dbmigrate.Column) []change {
	refusal := fmt.Sprintf("sqlite cannot add or drop constraints on an existing table (%s); write that migration by hand", table)
	var out []change
	if hadRef {
		out = append(out, change{
			src:     "dbmigrate.DropConstraint(" + q(table) + ", " + q(table+"_"+c.Name+"_fkey") + ")",
			summary: "drop_" + table + "_" + c.Name + "_fkey",
			sqlite:  refusal,
		})
	}
	return append(out, change{
		src:     fmt.Sprintf("dbmigrate.AddForeignKey(%s, %s, %s, %t)", q(table), q(c.Name), q(c.Ref), c.Cascade),
		summary: "fk_" + table + "_" + c.Name,
		sqlite:  refusal,
	})
}
