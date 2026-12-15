package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.CreateTable("tags",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("created_at", dbmigrate.Time),
			dbmigrate.Col("updated_at", dbmigrate.Time),
		),
	})
}
