package database

import (
	"database/sql"
	"fmt"
)

// RequireOneRow turns an update/delete that matched nothing into
// notFound, so a caller can tell "no such row" from "row left
// unchanged".
func RequireOneRow(res sql.Result, notFound error) error {
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("reading affected rows: %w", err)
	}
	if affected == 0 {
		return notFound
	}
	return nil
}
