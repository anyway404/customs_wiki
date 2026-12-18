package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Path returns the on-disk location of the SQLite database file, inside a
// CustomsWiki subfolder of the current user's config directory. Keeping the
// database outside the application binary means it (and its search index)
// survives application updates, matching the later portable-EXE requirement.
func Path() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(configDir, "CustomsWiki")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "customswiki.db"), nil
}

// Open opens (and if necessary creates) the local SQLite database and
// applies the schema migrations.
func Open() (*sql.DB, error) {
	path, err := Path()
	if err != nil {
		return nil, fmt.Errorf("db path: %w", err)
	}
	return OpenAt(path)
}

// OpenAt opens (and if necessary creates) the SQLite database at path and
// applies the schema migrations. Besides the local database it is used for
// copies of the published database, which may come from an older version.
func OpenAt(path string) (*sql.DB, error) {
	database, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("db open: %w", err)
	}

	// database/sql pools connections, but "PRAGMA foreign_keys = ON" only
	// applies to the single connection it's run on — other pooled
	// connections would silently enforce no foreign keys at all, breaking
	// the ON DELETE CASCADE between documents and document_tags. Forcing a
	// single connection makes the pragma apply everywhere; for a local
	// single-user desktop app the lack of connection concurrency costs
	// nothing noticeable.
	database.SetMaxOpenConns(1)

	for _, pragma := range []string{"PRAGMA foreign_keys = ON", "PRAGMA journal_mode = WAL"} {
		if _, err := database.Exec(pragma); err != nil {
			database.Close()
			return nil, fmt.Errorf("db pragma %q: %w", pragma, err)
		}
	}

	if err := migrate(database); err != nil {
		database.Close()
		return nil, fmt.Errorf("db migrate: %w", err)
	}

	if err := ensureColumn(database, "documents", "description", "TEXT"); err != nil {
		database.Close()
		return nil, fmt.Errorf("db ensure column: %w", err)
	}
	if err := ensureColumn(database, "customers", "city", "TEXT"); err != nil {
		database.Close()
		return nil, fmt.Errorf("db ensure column: %w", err)
	}
	// Set while a document with tags, description or wiki links is missing
	// from the folder (see index.removeMissing); NULL for present files.
	if err := ensureColumn(database, "documents", "missing_since", "DATETIME"); err != nil {
		database.Close()
		return nil, fmt.Errorf("db ensure column: %w", err)
	}

	return database, nil
}

// ensureColumn adds column to table if it isn't already there. Needed
// because "CREATE TABLE IF NOT EXISTS" in migrate only applies to brand-new
// databases — a column added to the documents table after some users
// already have one on disk needs an explicit ALTER TABLE instead. table and
// column are always our own constants, never user input, so building the
// statement with fmt.Sprintf here is safe.
func ensureColumn(database *sql.DB, table, column, definition string) error {
	rows, err := database.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = database.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition))
	return err
}

// migrate applies the schema needed for full-text search (Phase 4). The FTS5
// virtual table uses the "external content" pattern: it stores no text of
// its own and instead indexes the documents table directly via rowid, which
// keeps potentially large extracted document text from being duplicated on
// disk. The three triggers are the standard SQLite recipe for keeping that
// external-content index in sync with inserts/updates/deletes.
func migrate(database *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS documents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			path TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			customer TEXT NOT NULL,
			size INTEGER NOT NULL,
			modified_at DATETIME NOT NULL,
			available INTEGER NOT NULL,
			content TEXT,
			content_error TEXT,
			indexed_at DATETIME
		)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS documents_fts USING fts5(
			name, customer, type, content,
			content='documents',
			content_rowid='id'
		)`,
		`CREATE TRIGGER IF NOT EXISTS documents_ai AFTER INSERT ON documents BEGIN
			INSERT INTO documents_fts(rowid, name, customer, type, content)
			VALUES (new.id, new.name, new.customer, new.type, new.content);
		END`,
		`CREATE TRIGGER IF NOT EXISTS documents_ad AFTER DELETE ON documents BEGIN
			INSERT INTO documents_fts(documents_fts, rowid, name, customer, type, content)
			VALUES ('delete', old.id, old.name, old.customer, old.type, old.content);
		END`,
		`CREATE TRIGGER IF NOT EXISTS documents_au AFTER UPDATE ON documents BEGIN
			INSERT INTO documents_fts(documents_fts, rowid, name, customer, type, content)
			VALUES ('delete', old.id, old.name, old.customer, old.type, old.content);
			INSERT INTO documents_fts(rowid, name, customer, type, content)
			VALUES (new.id, new.name, new.customer, new.type, new.content);
		END`,
		`CREATE TABLE IF NOT EXISTS customers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			folder_name TEXT NOT NULL UNIQUE,
			number TEXT,
			address TEXT,
			city TEXT,
			contact TEXT,
			email TEXT,
			phone TEXT,
			notes TEXT,
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE
		)`,
		`CREATE TABLE IF NOT EXISTS document_tags (
			document_id INTEGER NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
			tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
			PRIMARY KEY (document_id, tag_id)
		)`,
		`CREATE TABLE IF NOT EXISTS wiki_articles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			category TEXT NOT NULL,
			content TEXT NOT NULL,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS wiki_article_documents (
			article_id INTEGER NOT NULL REFERENCES wiki_articles(id) ON DELETE CASCADE,
			document_id INTEGER NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
			PRIMARY KEY (article_id, document_id)
		)`,
		`CREATE TABLE IF NOT EXISTS index_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			trigger_source TEXT NOT NULL,
			started_at DATETIME NOT NULL,
			finished_at DATETIME NOT NULL,
			duration_ms INTEGER NOT NULL,
			scanned INTEGER NOT NULL,
			indexed INTEGER NOT NULL,
			unchanged INTEGER NOT NULL,
			skipped INTEGER NOT NULL,
			errors INTEGER NOT NULL,
			deleted INTEGER NOT NULL,
			error TEXT
		)`,
		// Key/value state of this database copy, e.g. which published
		// version it is based on (see internal/publish).
		`CREATE TABLE IF NOT EXISTS sync_state (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
	}

	for _, stmt := range statements {
		if _, err := database.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt, err)
		}
	}
	return nil
}
