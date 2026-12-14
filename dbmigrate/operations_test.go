package dbmigrate

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	_ "modernc.org/sqlite"
)

func openSQLite(t *testing.T) *bun.DB {
	t.Helper()
	sqldb, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	sqldb.SetMaxOpenConns(1) // one in-memory database per connection
	db := bun.NewDB(sqldb, sqlitedialect.New())
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func schemaNames(t *testing.T, db *bun.DB) []string {
	t.Helper()
	var names []string
	err := db.NewRaw("SELECT name FROM sqlite_master WHERE type IN ('table', 'index') AND name NOT LIKE 'sqlite_%' ORDER BY name").
		Scan(context.Background(), &names)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestOperations_RoundTripOnSQLite(t *testing.T) {
	ctx := context.Background()
	db := openSQLite(t)
	ops := []Operation{
		CreateTable("users", Col("id", String).PK(), Col("email", String)),
		CreateTable("sessions", Col("id", String).PK(), Col("user_id", String).References("users.id")),
		CreateIndex("users", "users_email_key", true, "email"),
		AddColumn("users", Col("role", String).DefaultTo("'member'")),
		RenameColumn("users", "role", "kind"),
	}

	if err := opsFunc(ops, false)(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := schemaNames(t, db); len(got) != 3 {
		t.Fatalf("after up: got %v, want sessions, users, users_email_key", got)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO users (id, email, kind) VALUES ('1', 'a@x', 'admin')"); err != nil {
		t.Fatalf("insert into migrated schema: %v", err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM users"); err != nil {
		t.Fatal(err)
	}

	if err := opsFunc(ops, true)(ctx, db); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := schemaNames(t, db); len(got) != 0 {
		t.Errorf("after down: got %v, want an empty schema", got)
	}
}

func TestOperations_UnsupportedFailsBeforeAnyStatement(t *testing.T) {
	db := openSQLite(t)
	ops := []Operation{
		CreateTable("t", Col("n", Int)),
		AlterColumnType("t", Col("n", Int), Col("n", BigInt), ""),
	}
	if err := opsFunc(ops, false)(context.Background(), db); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("up: got %v, want ErrUnsupported", err)
	}
	if got := schemaNames(t, db); len(got) != 0 {
		t.Errorf("a refused migration ran statements: %v", got)
	}
}

func TestOperations_IrreversibleDown(t *testing.T) {
	db := openSQLite(t)
	err := opsFunc([]Operation{RunSQL("CREATE TABLE t (n integer)", "")}, true)(context.Background(), db)
	if !errors.Is(err, ErrIrreversible) {
		t.Errorf("down: got %v, want ErrIrreversible", err)
	}
}

func TestOperations_AppliesThroughRegistry(t *testing.T) {
	db := openSQLite(t)
	r := NewRegistry()
	ops := []Operation{CreateTable("users", Col("id", String).PK())}
	if err := r.Add(Migration{Domain: "users", Version: "0001", Name: "create_users"}, opsFunc(ops, false), opsFunc(ops, true)); err != nil {
		t.Fatal(err)
	}
	applied, err := r.Apply(context.Background(), db)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(applied) != 1 {
		t.Errorf("Apply: applied %v, want users/0001", applied)
	}
}
