// Package migrations holds the users domain's database migrations.
package migrations

import "github.com/dennys-bd/gonext/dbmigrate"

func init() {
	dbmigrate.Operations([]dbmigrate.Operation{
		dbmigrate.CreateTable("users",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("email", dbmigrate.String),
			dbmigrate.Col("password_hash", dbmigrate.String),
			dbmigrate.Col("role", dbmigrate.String),
			dbmigrate.Col("email_verified_at", dbmigrate.Time).Nullable(),
			dbmigrate.Col("created_at", dbmigrate.Time),
			dbmigrate.Col("updated_at", dbmigrate.Time),
		),
		dbmigrate.CreateIndex("users", "users_email_key", true, "email"),
		dbmigrate.CreateTable("sessions",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("user_id", dbmigrate.String).References("users.id"),
			dbmigrate.Col("created_at", dbmigrate.Time),
			dbmigrate.Col("expires_at", dbmigrate.Time),
		),
		dbmigrate.CreateTable("tokens",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("user_id", dbmigrate.String).References("users.id"),
			dbmigrate.Col("kind", dbmigrate.String),
			dbmigrate.Col("created_at", dbmigrate.Time),
			dbmigrate.Col("expires_at", dbmigrate.Time),
			dbmigrate.Col("used_at", dbmigrate.Time).Nullable(),
		),
		dbmigrate.CreateTable("permissions",
			dbmigrate.Col("id", dbmigrate.String).PK(),
			dbmigrate.Col("key", dbmigrate.String),
		),
		dbmigrate.CreateIndex("permissions", "permissions_key_key", true, "key"),
		dbmigrate.CreateTable("role_permissions",
			dbmigrate.Col("role", dbmigrate.String).PK(),
			dbmigrate.Col("permission_id", dbmigrate.String).PK().References("permissions.id"),
		),
	})
}
