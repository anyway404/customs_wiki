package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// dataTables lists every table holding app data, parents before children so
// that inserting in this order satisfies the foreign keys.
var dataTables = []string{
	"customers",
	"tags",
	"documents",
	"wiki_articles",
	"document_tags",
	"wiki_article_documents",
	"index_jobs",
	"sync_state",
}

// ReplaceContents replaces all data in database with the data of the SQLite
// file at sourcePath, in one transaction. The running app keeps its open
// connection, so nothing that holds the *sql.DB needs to be swapped out.
// sourcePath must already have the current schema (open it once with OpenAt).
func ReplaceContents(database *sql.DB, sourcePath string) error {
	ctx := context.Background()

	// ATTACH is per connection, so the whole operation must run on one.
	conn, err := database.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS source", sourcePath); err != nil {
		return fmt.Errorf("Datenbankkopie konnte nicht geoeffnet werden: %w", err)
	}
	defer conn.ExecContext(ctx, "DETACH DATABASE source")

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := copyTables(ctx, tx); err != nil {
		return err
	}
	// The FTS triggers already followed every row; a rebuild makes the
	// search index exactly match the new documents table regardless.
	if _, err := tx.ExecContext(ctx, "INSERT INTO documents_fts(documents_fts) VALUES('rebuild')"); err != nil {
		return fmt.Errorf("Suchindex konnte nicht neu aufgebaut werden: %w", err)
	}
	return tx.Commit()
}

// copyTables empties every data table and fills it from the attached source.
// Table names are our own constants, never user input, so building the
// statements with fmt.Sprintf is safe.
func copyTables(ctx context.Context, tx *sql.Tx) error {
	for i := len(dataTables) - 1; i >= 0; i-- {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM main.%s", dataTables[i])); err != nil {
			return fmt.Errorf("Tabelle %s konnte nicht geleert werden: %w", dataTables[i], err)
		}
	}
	for _, table := range dataTables {
		columns, err := columnList(ctx, tx, table)
		if err != nil {
			return err
		}
		stmt := fmt.Sprintf("INSERT INTO main.%s (%s) SELECT %s FROM source.%s", table, columns, columns, table)
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("Tabelle %s konnte nicht uebernommen werden: %w", table, err)
		}
	}
	return nil
}

// columnList returns the table's columns as a comma-separated list. Naming
// them explicitly keeps the copy correct even if columns added by migrations
// sit in a different order in the two files.
func columnList(ctx context.Context, tx *sql.Tx, table string) (string, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT name FROM pragma_table_info('%s', 'main')", table))
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return "", err
		}
		names = append(names, `"`+name+`"`)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return strings.Join(names, ", "), nil
}
