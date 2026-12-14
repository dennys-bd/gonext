package migrations

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/dennys-bd/gonext/dbmigrate"
)

func init() {
	dbmigrate.Register(
		func(ctx context.Context, db *bun.DB) error {
			return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
				for _, stmt := range []string{
					"ALTER TABLE products RENAME COLUMN title TO name",
					"ALTER TABLE products ALTER COLUMN price TYPE bigint USING price::bigint",
					"ALTER TABLE products ADD COLUMN sku text NOT NULL DEFAULT 'unknown'",
					"ALTER TABLE products ALTER COLUMN sku DROP DEFAULT",
					"CREATE INDEX products_name_idx ON products (name)",
					"ALTER TABLE products ADD CONSTRAINT products_sku_key UNIQUE (sku)",
				} {
					if _, err := tx.ExecContext(ctx, stmt); err != nil {
						return err
					}
				}
				return nil
			})
		},
		func(ctx context.Context, db *bun.DB) error {
			return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
				for _, stmt := range []string{
					"ALTER TABLE products DROP CONSTRAINT products_sku_key",
					"DROP INDEX products_name_idx",
					"ALTER TABLE products DROP COLUMN sku",
					"ALTER TABLE products ALTER COLUMN price TYPE integer USING price::integer",
					"ALTER TABLE products RENAME COLUMN name TO title",
				} {
					if _, err := tx.ExecContext(ctx, stmt); err != nil {
						return err
					}
				}
				return nil
			})
		},
	)
}
