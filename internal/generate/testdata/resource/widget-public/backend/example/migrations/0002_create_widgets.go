package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.CreateTable("widgets",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("name", dbmigrate.String),
			dbmigrate.Col("count", dbmigrate.Int),
			dbmigrate.Col("total", dbmigrate.BigInt),
			dbmigrate.Col("ratio", dbmigrate.Float),
			dbmigrate.Col("active", dbmigrate.Bool),
			dbmigrate.Col("due", dbmigrate.Time),
			dbmigrate.Col("created_at", dbmigrate.Time),
			dbmigrate.Col("updated_at", dbmigrate.Time),
		),
	})
}
