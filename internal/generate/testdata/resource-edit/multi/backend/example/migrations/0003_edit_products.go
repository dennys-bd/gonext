package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.RenameColumn("products", "title", "name"),
		dbmigrate.AlterColumnType("products", dbmigrate.Col("price", dbmigrate.Int), dbmigrate.Col("price", dbmigrate.BigInt), ""),
		dbmigrate.AddColumn("products", dbmigrate.Col("sku", dbmigrate.String).DefaultTo("'unknown'")),
		dbmigrate.CreateIndex("products", "products_name_idx", false, "name"),
		dbmigrate.CreateIndex("products", "products_sku_key", true, "sku"),
	})
}
