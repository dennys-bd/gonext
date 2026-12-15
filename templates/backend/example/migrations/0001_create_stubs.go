// Package migrations holds the example domain's database migrations.
package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.CreateTable("stubs",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("name", dbmigrate.String),
			dbmigrate.Col("created_at", dbmigrate.Time),
		),
	})
}
