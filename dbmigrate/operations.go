package dbmigrate

import (
	"context"
	"fmt"
	"runtime"

	"github.com/uptrace/bun"
)

// Operations records the calling file as a migration whose up applies ops in
// order and whose down reverses them in reverse order. Like Register, it must
// be called from init() in backend/<domain>/migrations/<NNNN>_<name>.go.
func Operations(ops []Operation, opts ...Option) {
	_, file, _, ok := runtime.Caller(1)
	if !ok {
		panic("dbmigrate: could not determine caller file")
	}
	register(file, opsFunc(ops, false), opsFunc(ops, true), opts)
}

func opsFunc(ops []Operation, down bool) MigrationFunc {
	return func(ctx context.Context, db *bun.DB) error {
		f, err := flavorOf(db)
		if err != nil {
			return err
		}
		stmts, err := render(ops, f, down)
		if err != nil {
			return err
		}
		// One transaction: Postgres and SQLite roll a failed migration back
		// whole; MySQL commits DDL implicitly, so there it is best effort.
		return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			for _, stmt := range stmts {
				if _, err := tx.ExecContext(ctx, stmt); err != nil {
					return fmt.Errorf("%s: %w", stmt, err)
				}
			}
			return nil
		})
	}
}
