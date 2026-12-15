package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.CreateTable("products",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("title", dbmigrate.String),
			dbmigrate.Col("price", dbmigrate.Int),
			dbmigrate.Col("created_at", dbmigrate.Time),
			dbmigrate.Col("updated_at", dbmigrate.Time),
		),
	})
}
