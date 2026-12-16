package index

import (
	"database/sql"
	"log"
	"path/filepath"
	"strings"
	"time"

	"customswiki/internal/documents"
	"customswiki/internal/extract"
)

// Files larger than this are not read into memory for text extraction; they
// are still indexed by metadata only. Keeps a single huge file from stalling
// or blowing up memory during a scan.
const maxExtractSize = 25 * 1024 * 1024

// Result summarizes one indexing run for logging/manual-reindex feedback.
type Result struct {
	Scanned   int           `json:"scanned"`
	Indexed   int           `json:"indexed"`
	Unchanged int           `json:"unchanged"`
	Skipped   int           `json:"skipped"`
	Errors    int           `json:"errors"`
	Deleted   int           `json:"deleted"`
	Duration  time.Duration `json:"-"`
}

const upsertSQL = `
INSERT INTO documents (path, name, type, customer, size, modified_at, available, content, content_error, indexed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(path) DO UPDATE SET
	name = excluded.name,
	type = excluded.type,
	customer = excluded.customer,
	size = excluded.size,
	modified_at = excluded.modified_at,
	available = excluded.available,
	content = excluded.content,
	content_error = excluded.content_error,
	indexed_at = excluded.indexed_at
`

// Run scans root for documents, extracts text from new or changed files, and
// upserts their metadata and extracted content into the documents table (the
// documents_fts search index updates automatically via SQL triggers). Files
// that disappeared from root since the last run are removed from the index.
// A single unreadable, unsupported, or oversized file is logged and skipped
// rather than aborting the whole run. trigger ("startup", "manual", or
// "scheduled") is recorded with the run for the status endpoint/UI.
func Run(db *sql.DB, root string, trigger string) (Result, error) {
	start := time.Now()
	var result Result

	docs, err := documents.ScanFolder(root)
	if err != nil {
		recordJob(db, trigger, start, result, err)
		return result, err
	}
	result.Scanned = len(docs)

	seen := make(map[string]bool, len(docs))

	for _, doc := range docs {
		seen[doc.Path] = true

		unchanged, err := isUnchanged(db, doc)
		if err != nil {
			log.Printf("Index: Status fuer %s konnte nicht geprueft werden: %v", doc.Path, err)
		} else if unchanged {
			result.Unchanged++
			continue
		}

		content, contentErr := extractContent(doc)
		if contentErr != "" {
			result.Skipped++
		} else {
			result.Indexed++
		}

		_, err = db.Exec(upsertSQL,
			doc.Path, doc.Name, doc.Type, doc.Customer, doc.Size, formatTime(doc.ModifiedAt), boolToInt(doc.Available),
			nullable(content), nullable(contentErr), formatTime(time.Now()),
		)
		if err != nil {
			result.Errors++
			log.Printf("Index: %s konnte nicht gespeichert werden: %v", doc.Path, err)
		}
	}

	deleted, err := removeMissing(db, root, seen)
	if err != nil {
		log.Printf("Index: Entfernen geloeschter Dateien fehlgeschlagen: %v", err)
	}
	result.Deleted = deleted

	result.Duration = time.Since(start)
	recordJob(db, trigger, start, result, nil)
	return result, nil
}

// Status is the most recent indexing run, for the UI status bar.
type Status struct {
	Trigger    string `json:"trigger"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	DurationMs int64  `json:"durationMs"`
	Scanned    int    `json:"scanned"`
	Indexed    int    `json:"indexed"`
	Unchanged  int    `json:"unchanged"`
	Skipped    int    `json:"skipped"`
	Errors     int    `json:"errors"`
	Deleted    int    `json:"deleted"`
	Error      string `json:"error,omitempty"`
}

// LatestStatus returns the most recently recorded indexing run, or nil if
// none has run yet.
func LatestStatus(db *sql.DB) (*Status, error) {
	var s Status
	var errMsg sql.NullString
	err := db.QueryRow(`
		SELECT trigger_source, started_at, finished_at, duration_ms, scanned, indexed, unchanged, skipped, errors, deleted, error
		FROM index_jobs ORDER BY id DESC LIMIT 1
	`).Scan(&s.Trigger, &s.StartedAt, &s.FinishedAt, &s.DurationMs, &s.Scanned, &s.Indexed, &s.Unchanged, &s.Skipped, &s.Errors, &s.Deleted, &errMsg)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if errMsg.Valid {
		s.Error = errMsg.String
	}
	return &s, nil
}

// recordJob logs one indexing run to index_jobs so the UI can show
// indexing status/history without having to trigger a new run.
func recordJob(db *sql.DB, trigger string, start time.Time, result Result, runErr error) {
	finished := time.Now()
	errMsg := ""
	if runErr != nil {
		errMsg = runErr.Error()
	}
	_, err := db.Exec(
		`INSERT INTO index_jobs (trigger_source, started_at, finished_at, duration_ms, scanned, indexed, unchanged, skipped, errors, deleted, error)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		trigger, formatTime(start), formatTime(finished), finished.Sub(start).Milliseconds(),
		result.Scanned, result.Indexed, result.Unchanged, result.Skipped, result.Errors, result.Deleted, nullable(errMsg),
	)
	if err != nil {
		log.Printf("Index: Job-Protokoll konnte nicht gespeichert werden: %v", err)
	}
}

func extractContent(doc documents.Document) (content string, contentErr string) {
	if !doc.Available {
		return "", "Nicht lokal verfuegbar (Cloud-Platzhalter)"
	}
	if doc.Size > maxExtractSize {
		return "", "Datei zu gross fuer Textextraktion"
	}

	text, err := extract.Text(doc.Path)
	if err == extract.ErrUnsupported {
		return "", "Dateiformat wird fuer die Volltextsuche nicht unterstuetzt"
	}
	if err != nil {
		log.Printf("Index: Text aus %s konnte nicht extrahiert werden: %v", doc.Path, err)
		return "", err.Error()
	}
	return text, ""
}

// isUnchanged reports whether doc's size, modification time, and
// availability already match the indexed row, so unchanged files skip
// re-extraction on every run.
func isUnchanged(db *sql.DB, doc documents.Document) (bool, error) {
	var size int64
	var modifiedAt string
	var available int
	err := db.QueryRow(`SELECT size, modified_at, available FROM documents WHERE path = ?`, doc.Path).
		Scan(&size, &modifiedAt, &available)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return size == doc.Size && modifiedAt == formatTime(doc.ModifiedAt) && available == boolToInt(doc.Available), nil
}

// removeMissing deletes indexed rows under root whose file no longer showed
// up in the latest scan (seen).
func removeMissing(db *sql.DB, root string, seen map[string]bool) (int, error) {
	rootPrefix := filepath.ToSlash(root)

	rows, err := db.Query(`SELECT path FROM documents`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var toDelete []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return 0, err
		}
		if !strings.HasPrefix(path, rootPrefix) {
			continue
		}
		if !seen[path] {
			toDelete = append(toDelete, path)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, path := range toDelete {
		if _, err := db.Exec(`DELETE FROM documents WHERE path = ?`, path); err != nil {
			return len(toDelete), err
		}
	}
	return len(toDelete), nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
