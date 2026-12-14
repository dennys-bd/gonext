package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.CreateTable("categories",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("name", dbmigrate.String),
			dbmigrate.Col("created_at", dbmigrate.Time),
			dbmigrate.Col("updated_at", dbmigrate.Time),
		),
	})
}
