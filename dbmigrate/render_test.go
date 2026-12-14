package dbmigrate

import (
	"errors"
	"reflect"
	"testing"
)

func users() Operation {
	return CreateTable("users",
		Col("id", String).PK(),
		Col("email", String),
		Col("bio", Text).Nullable(),
		Col("age", Int),
		Col("score", BigInt),
		Col("ratio", Float),
		Col("active", Bool),
		Col("created_at", Time),
	)
}

func TestRender(t *testing.T) {
	tests := []struct {
		name string
		op   Operation
		f    flavor
		down bool
		want []string
	}{
		{"create pg", users(), postgres, false, []string{"CREATE TABLE users (id text NOT NULL, email text NOT NULL, bio text, age integer NOT NULL, score bigint NOT NULL, ratio double precision NOT NULL, active boolean NOT NULL, created_at timestamptz NOT NULL, PRIMARY KEY (id))"}},
		{"create mysql", users(), mysql, false, []string{"CREATE TABLE `users` (`id` varchar(255) NOT NULL, `email` varchar(255) NOT NULL, `bio` longtext, `age` int NOT NULL, `score` bigint NOT NULL, `ratio` double NOT NULL, `active` boolean NOT NULL, `created_at` datetime(6) NOT NULL, PRIMARY KEY (`id`))"}},
		{"create sqlite", users(), sqlite, false, []string{"CREATE TABLE users (id text NOT NULL, email text NOT NULL, bio text, age integer NOT NULL, score integer NOT NULL, ratio real NOT NULL, active boolean NOT NULL, created_at timestamp NOT NULL, PRIMARY KEY (id))"}},
		{"create down", users(), sqlite, true, []string{"DROP TABLE users"}},
		{"create with fk and composite pk", CreateTable("role_permissions",
			Col("role", String).PK(),
			Col("permission_id", String).PK().References("permissions.id").OnDeleteCascade(),
		), postgres, false, []string{"CREATE TABLE role_permissions (role text NOT NULL, permission_id text NOT NULL, PRIMARY KEY (role, permission_id), CONSTRAINT role_permissions_permission_id_fkey FOREIGN KEY (permission_id) REFERENCES permissions (id) ON DELETE CASCADE)"}},
		{"drop table reversible", DropTable("t", Col("id", String).PK()), postgres, true, []string{"CREATE TABLE t (id text NOT NULL, PRIMARY KEY (id))"}},
		{"add column with default pg", AddColumn("t", Col("sku", String).DefaultTo("'x'")), postgres, false, []string{"ALTER TABLE t ADD COLUMN sku text NOT NULL DEFAULT 'x'", "ALTER TABLE t ALTER COLUMN sku DROP DEFAULT"}},
		{"add column with default mysql", AddColumn("t", Col("sku", String).DefaultTo("'x'")), mysql, false, []string{"ALTER TABLE `t` ADD COLUMN `sku` varchar(255) NOT NULL DEFAULT 'x'", "ALTER TABLE `t` ALTER COLUMN `sku` DROP DEFAULT"}},
		{"add column with default sqlite", AddColumn("t", Col("sku", String).DefaultTo("'x'")), sqlite, false, []string{"ALTER TABLE t ADD COLUMN sku text NOT NULL DEFAULT 'x'"}},
		{"add nullable column", AddColumn("t", Col("note", Text).Nullable()), postgres, false, []string{"ALTER TABLE t ADD COLUMN note text"}},
		{"add column down", AddColumn("t", Col("sku", String)), postgres, true, []string{"ALTER TABLE t DROP COLUMN sku"}},
		{"drop column", DropColumn("t", Col("sku", String)), mysql, false, []string{"ALTER TABLE `t` DROP COLUMN `sku`"}},
		{"drop column down with default", DropColumn("t", Col("sku", String).DefaultTo("''")), postgres, true, []string{"ALTER TABLE t ADD COLUMN sku text NOT NULL DEFAULT ''", "ALTER TABLE t ALTER COLUMN sku DROP DEFAULT"}},
		{"rename", RenameColumn("t", "a", "b"), sqlite, false, []string{"ALTER TABLE t RENAME COLUMN a TO b"}},
		{"rename down", RenameColumn("t", "a", "b"), sqlite, true, []string{"ALTER TABLE t RENAME COLUMN b TO a"}},
		{"retype pg cast", AlterColumnType("t", Col("n", Int), Col("n", BigInt), ""), postgres, false, []string{"ALTER TABLE t ALTER COLUMN n TYPE bigint USING n::bigint"}},
		{"retype pg using", AlterColumnType("t", Col("n", String), Col("n", Int), "length(n)"), postgres, false, []string{"ALTER TABLE t ALTER COLUMN n TYPE integer USING length(n)"}},
		{"retype pg down", AlterColumnType("t", Col("n", Int), Col("n", BigInt), "x"), postgres, true, []string{"ALTER TABLE t ALTER COLUMN n TYPE integer USING n::integer"}},
		{"retype mysql", AlterColumnType("t", Col("n", Int), Col("n", BigInt), ""), mysql, false, []string{"ALTER TABLE `t` MODIFY COLUMN `n` bigint NOT NULL"}},
		{"mysql quotes reserved words", CreateIndex("permissions", "permissions_key_key", true, "key"), mysql, false, []string{"CREATE UNIQUE INDEX `permissions_key_key` ON `permissions` (`key`)"}},
		{"index", CreateIndex("t", "t_a_b_idx", false, "a", "b"), postgres, false, []string{"CREATE INDEX t_a_b_idx ON t (a, b)"}},
		{"unique index", CreateIndex("t", "t_a_key", true, "a"), sqlite, false, []string{"CREATE UNIQUE INDEX t_a_key ON t (a)"}},
		{"index down pg", CreateIndex("t", "t_a_key", true, "a"), postgres, true, []string{"DROP INDEX t_a_key"}},
		{"index down mysql", CreateIndex("t", "t_a_key", true, "a"), mysql, true, []string{"DROP INDEX `t_a_key` ON `t`"}},
		{"drop index without cols down", DropIndex("t", "t_a_idx", false), postgres, true, nil},
		{"drop index with cols down", DropIndex("t", "t_a_idx", false, "a"), postgres, true, []string{"CREATE INDEX t_a_idx ON t (a)"}},
		{"fk pg", AddForeignKey("t", "user_id", "users.id", false), postgres, false, []string{"ALTER TABLE t ADD CONSTRAINT t_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE RESTRICT"}},
		{"fk mysql down", AddForeignKey("t", "user_id", "users.id", true), mysql, true, []string{"ALTER TABLE `t` DROP FOREIGN KEY `t_user_id_fkey`"}},
		{"check pg", AddCheck("t", "t_n_check", "n > 0"), postgres, false, []string{"ALTER TABLE t ADD CONSTRAINT t_n_check CHECK (n > 0)"}},
		{"check mysql down", AddCheck("t", "t_n_check", "n > 0"), mysql, true, []string{"ALTER TABLE `t` DROP CHECK `t_n_check`"}},
		{"drop constraint", DropConstraint("t", "t_n_check"), postgres, false, []string{"ALTER TABLE t DROP CONSTRAINT t_n_check"}},
		{"drop constraint down", DropConstraint("t", "t_n_check"), postgres, true, nil},
		{"run sql", RunSQL("SELECT 1", "SELECT 2"), mysql, true, []string{"SELECT 2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.op.sql(tt.f, tt.down)
			if err != nil {
				t.Fatalf("sql: unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("sql:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestRender_Errors(t *testing.T) {
	tests := []struct {
		name string
		op   Operation
		f    flavor
		down bool
		want error
	}{
		{"sqlite retype", AlterColumnType("t", Col("n", Int), Col("n", BigInt), ""), sqlite, false, ErrUnsupported},
		{"mysql using", AlterColumnType("t", Col("n", Int), Col("n", BigInt), "n + 1"), mysql, false, ErrUnsupported},
		{"sqlite fk", AddForeignKey("t", "u", "users.id", false), sqlite, false, ErrUnsupported},
		{"sqlite check", AddCheck("t", "c", "1"), sqlite, false, ErrUnsupported},
		{"sqlite drop constraint", DropConstraint("t", "c"), sqlite, false, ErrUnsupported},
		{"drop column not null no default", DropColumn("t", Col("sku", String)), postgres, true, ErrIrreversible},
		{"drop table no cols", DropTable("t"), postgres, true, ErrIrreversible},
		{"run sql no down", RunSQL("SELECT 1", ""), postgres, true, ErrIrreversible},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.op.sql(tt.f, tt.down); !errors.Is(err, tt.want) {
				t.Errorf("sql: got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRender_DownReversesOrderAndFailsBeforeAnyStatement(t *testing.T) {
	ops := []Operation{
		CreateTable("t", Col("id", String).PK()),
		CreateIndex("t", "t_id_key", true, "id"),
	}
	got, err := render(ops, postgres, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"DROP INDEX t_id_key", "DROP TABLE t"}; !reflect.DeepEqual(got, want) {
		t.Errorf("render down: got %q, want %q", got, want)
	}
	if _, err := render([]Operation{CreateTable("t", Col("id", String)), RunSQL("x", "")}, postgres, true); !errors.Is(err, ErrIrreversible) {
		t.Errorf("render down: got %v, want ErrIrreversible", err)
	}
}

func TestParseColumnType(t *testing.T) {
	for _, ct := range []ColumnType{String, Text, Int, BigInt, Float, Bool, Time} {
		if got, ok := ParseColumnType(ct.String()); !ok || got != ct {
			t.Errorf("ParseColumnType(%q) = %v, %v", ct.String(), got, ok)
		}
	}
	if _, ok := ParseColumnType("Decimal"); ok {
		t.Error("ParseColumnType(Decimal): want false")
	}
}
