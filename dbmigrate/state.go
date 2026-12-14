package dbmigrate

import (
	"fmt"
	"slices"
)

// State is the schema a sequence of operations builds.
type State struct {
	Tables map[string]*Table
}

// Table is one table of a State.
type Table struct {
	Name    string
	Columns []Column
	Indexes []Index
}

// Index is one index of a Table.
type Index struct {
	Name    string
	Unique  bool
	Columns []string
}

// NewState returns an empty schema.
func NewState() *State { return &State{Tables: map[string]*Table{}} }

// Apply applies ops to s in order and stops at the first one that names a
// table, column or index s does not hold.
func (s *State) Apply(ops ...Operation) error {
	for _, op := range ops {
		if err := op.apply(s); err != nil {
			return err
		}
	}
	return nil
}

// Column returns the column called name.
func (t *Table) Column(name string) (Column, bool) {
	i := t.columnIndex(name)
	if i < 0 {
		return Column{}, false
	}
	return t.Columns[i], true
}

func (t *Table) columnIndex(name string) int {
	return slices.IndexFunc(t.Columns, func(c Column) bool { return c.Name == name })
}

func (s *State) table(name string) (*Table, error) {
	t, ok := s.Tables[name]
	if !ok {
		return nil, fmt.Errorf("dbmigrate: no table %s", name)
	}
	return t, nil
}

func (s *State) column(table, name string) (*Table, int, error) {
	t, err := s.table(table)
	if err != nil {
		return nil, 0, err
	}
	i := t.columnIndex(name)
	if i < 0 {
		return nil, 0, fmt.Errorf("dbmigrate: no column %s.%s", table, name)
	}
	return t, i, nil
}

func (o createTable) apply(s *State) error {
	if _, ok := s.Tables[o.table]; ok {
		return fmt.Errorf("dbmigrate: table %s already exists", o.table)
	}
	cols := make([]Column, len(o.cols))
	for i, c := range o.cols {
		c.Default = ""
		cols[i] = c
	}
	s.Tables[o.table] = &Table{Name: o.table, Columns: cols}
	return nil
}

func (o dropTable) apply(s *State) error {
	if _, err := s.table(o.table); err != nil {
		return err
	}
	delete(s.Tables, o.table)
	return nil
}

func (o addColumn) apply(s *State) error {
	t, err := s.table(o.table)
	if err != nil {
		return err
	}
	if t.columnIndex(o.col.Name) >= 0 {
		return fmt.Errorf("dbmigrate: column %s.%s already exists", o.table, o.col.Name)
	}
	c := o.col
	c.Default = ""
	t.Columns = append(t.Columns, c)
	return nil
}

func (o dropColumn) apply(s *State) error {
	t, i, err := s.column(o.table, o.col.Name)
	if err != nil {
		return err
	}
	t.Columns = slices.Delete(t.Columns, i, i+1)
	t.Indexes = slices.DeleteFunc(t.Indexes, func(ix Index) bool { return slices.Contains(ix.Columns, o.col.Name) })
	return nil
}

func (o renameColumn) apply(s *State) error {
	t, i, err := s.column(o.table, o.from)
	if err != nil {
		return err
	}
	t.Columns[i].Name = o.to
	for j := range t.Indexes {
		for k, c := range t.Indexes[j].Columns {
			if c == o.from {
				t.Indexes[j].Columns[k] = o.to
			}
		}
	}
	return nil
}

func (o alterColumnType) apply(s *State) error {
	t, i, err := s.column(o.table, o.to.Name)
	if err != nil {
		return err
	}
	t.Columns[i].Type = o.to.Type
	return nil
}

func (o createIndex) apply(s *State) error {
	t, err := s.table(o.table)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(t.Indexes, func(ix Index) bool { return ix.Name == o.name }) {
		return fmt.Errorf("dbmigrate: index %s already exists on %s", o.name, o.table)
	}
	t.Indexes = append(t.Indexes, Index{Name: o.name, Unique: o.unique, Columns: slices.Clone(o.cols)})
	return nil
}

func (o dropIndex) apply(s *State) error {
	t, err := s.table(o.table)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(t.Indexes, func(ix Index) bool { return ix.Name == o.name })
	if i < 0 {
		return fmt.Errorf("dbmigrate: no index %s on %s", o.name, o.table)
	}
	t.Indexes = slices.Delete(t.Indexes, i, i+1)
	return nil
}

func (o addForeignKey) apply(s *State) error {
	t, i, err := s.column(o.table, o.column)
	if err != nil {
		return err
	}
	t.Columns[i].Ref, t.Columns[i].Cascade = o.ref, o.cascade
	return nil
}

func (o addCheck) apply(s *State) error {
	_, err := s.table(o.table)
	return err
}

func (o dropConstraint) apply(s *State) error {
	t, err := s.table(o.table)
	if err != nil {
		return err
	}
	for i, c := range t.Columns {
		if o.name == o.table+"_"+c.Name+"_fkey" {
			t.Columns[i].Ref, t.Columns[i].Cascade = "", false
		}
	}
	return nil
}

func (o runSQL) apply(*State) error { return nil }
