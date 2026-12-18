package db

import "database/sql"

// InTx runs fn in a transaction: committed if fn succeeds, rolled back
// otherwise, so a multi-statement change is applied completely or not at all.
func InTx(database *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := database.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
