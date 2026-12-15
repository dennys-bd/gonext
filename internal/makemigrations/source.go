package makemigrations

import (
	"fmt"
	"go/format"
	"strconv"
	"strings"

	"github.com/dennys-bd/gonext/dbmigrate"
)

func q(s string) string { return strconv.Quote(s) }

// colSource writes c as a dbmigrate.Col chain; withRef adds its foreign key.
func colSource(c dbmigrate.Column, withRef bool) string {
	s := "dbmigrate.Col(" + q(c.Name) + ", dbmigrate." + c.Type.String() + ")"
	if c.PrimaryKey {
		s += ".PK()"
	}
	if c.Null {
		s += ".Nullable()"
	}
	if c.Default != "" {
		s += ".DefaultTo(" + q(c.Default) + ")"
	}
	if withRef && c.Ref != "" {
		s += ".References(" + q(c.Ref) + ")"
		if c.Cascade {
			s += ".OnDeleteCascade()"
		}
	}
	return s
}

func renderMigration(cs []change) (string, error) {
	var b strings.Builder
	b.WriteString("package migrations\n\nimport \"github.com/dennys-bd/gonext/dbmigrate\"\n\nfunc init() {\n\tdbmigrate.Operations([]dbmigrate.Operation{\n")
	for _, c := range cs {
		b.WriteString("\t\t" + c.src + ",\n")
	}
	b.WriteString("\t})\n}\n")
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting migration: %w", err)
	}
	return string(src), nil
}

// migrationName is auto_<first change>, plus _and_more when there are others.
func migrationName(cs []change) string {
	name := "auto_" + cs[0].summary
	if len(cs) > 1 {
		name += "_and_more"
	}
	return name
}
