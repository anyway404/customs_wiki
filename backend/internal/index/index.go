package index

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"customswiki/internal/documents"
	"customswiki/internal/extract"
)

// Files larger than this are not read into memory for text extraction; they
// are still indexed by metadata only. Keeps a single huge file from stalling
// or blowing up memory during a scan.
const maxExtractSize = 25 * 1024 * 1024

// mu serializes everything that brings the documents table in line with the
// folder. Two overlapping runs would each delete what the other one just
// added (e.g. a scheduled run that scanned before an upload removing the
// uploaded document again), and a move must not interleave with a scan.
var mu sync.Mutex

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
// that disappeared from root since the last run are removed from the index
// (see removeMissing). A single unreadable, unsupported, or oversized file is
// logged and skipped rather than aborting the whole run. trigger ("startup",
// "manual", or "scheduled") is recorded with the run for the status
// endpoint/UI.
func Run(db *sql.DB, root string, trigger string) (Result, error) {
	mu.Lock()
	defer mu.Unlock()

	start := time.Now()
	var result Result

	// An unreachable root (OneDrive not started yet, library not synced on
	// this machine, wrong folder) would otherwise scan as "empty" and make
	// removeMissing delete every document — and with it, via ON DELETE
	// CASCADE, all tags, descriptions and wiki links.
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		err := fmt.Errorf("Dokumentenordner %s ist nicht erreichbar", root)
		recordJob(db, trigger, start, result, err)
		return result, err
	}

	docs, err := documents.ScanFolder(root)
	if err != nil {
		recordJob(db, trigger, start, result, err)
		return result, err
	}
	result.Scanned = len(docs)

	seen := make(map[string]bool, len(docs))

	for _, doc := range docs {
		seen[doc.Path] = true

		if err := clearMissing(db, doc.Path); err != nil {
			log.Printf("Index: %s konnte nicht wieder eingeblendet werden: %v", doc.Path, err)
		}
		unchanged, err := isUnchanged(db, doc)
		if err != nil {
			log.Printf("Index: Status fuer %s konnte nicht geprueft werden: %v", doc.Path, err)
		} else if unchanged {
			result.Unchanged++
			continue
		}

		content, contentErr := extractContent(root, doc)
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

	// Second safety net besides the root check above: a root that exists but
	// is suddenly empty (sync glitch, folder emptied by mistake) must not wipe
	// the index either. A genuinely emptied archive can still be cleaned up
	// by deleting %APPDATA%\CustomsWiki\customswiki.db.
	if len(docs) == 0 {
		var indexed int
		if err := db.QueryRow(`SELECT COUNT(*) FROM documents`).Scan(&indexed); err == nil && indexed > 0 {
			log.Printf("Index: Dokumentenordner %s ist leer, %d indexierte Dokumente werden vorsichtshalber nicht entfernt", root, indexed)
			result.Duration = time.Since(start)
			recordJob(db, trigger, start, result, nil)
			return result, nil
		}
	}

	deleted, err := removeMissing(db, seen)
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

func extractContent(root string, doc documents.Document) (content string, contentErr string) {
	if !doc.Available {
		return "", "Nicht lokal verfuegbar (Cloud-Platzhalter)"
	}
	if doc.Size > maxExtractSize {
		return "", "Datei zu gross fuer Textextraktion"
	}

	absPath, err := documents.AbsPath(root, doc.Path)
	if err != nil {
		return "", err.Error()
	}
	text, err := extract.Text(absPath)
	if err == extract.ErrUnsupported {
		return "", "Dateiformat wird fuer die Volltextsuche nicht unterstuetzt"
	}
	if err != nil {
		log.Printf("Index: Text aus %s konnte nicht extrahiert werden: %v", doc.Path, err)
		return "", err.Error()
	}
	return text, ""
}

// isUnchanged reports whether doc's size and modification time already match
// the indexed row, so unchanged files skip re-extraction on every run.
//
// Availability only matters in one direction: a placeholder that has been
// downloaded since is re-indexed to extract its text. A file that turned into
// a placeholder (OneDrive freed the space, or the row was adopted from a
// colleague's published database, who had the file locally) keeps its row,
// since re-indexing would replace the extracted text with nothing.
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
	sameFile := size == doc.Size && modifiedAt == formatTime(doc.ModifiedAt)
	newlyDownloaded := doc.Available && available == 0
	return sameFile && !newlyDownloaded, nil
}

// hasUserDataSQL is true for a documents row (alias d) that carries
// something a person entered: a description, tags or wiki links.
const hasUserDataSQL = `(
	(d.description IS NOT NULL AND d.description <> '') OR
	EXISTS (SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id) OR
	EXISTS (SELECT 1 FROM wiki_article_documents ad WHERE ad.document_id = d.id)
)`

// removeMissing handles indexed rows whose file no longer showed up in the
// latest scan (seen) and returns how many disappeared from view. Paths are
// relative to the document root, so every row belongs to the current root.
//
// Rows without user data are deleted. Rows with a description, tags or wiki
// links are only hidden (missing_since): on a colleague's PC a file can be
// missing just because OneDrive hasn't synced it yet, and deleting the row
// would lose that metadata, for everyone once that PC publishes. When the
// file shows up again, clearMissing brings the row back unchanged.
func removeMissing(db *sql.DB, seen map[string]bool) (int, error) {
	rows, err := db.Query(`SELECT d.path, ` + hasUserDataSQL + ` FROM documents d WHERE d.missing_since IS NULL`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var toDelete, toHide []string
	for rows.Next() {
		var path string
		var hasUserData bool
		if err := rows.Scan(&path, &hasUserData); err != nil {
			return 0, err
		}
		switch {
		case seen[path]:
		case hasUserData:
			toHide = append(toHide, path)
		default:
			toDelete = append(toDelete, path)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows.Close()

	now := formatTime(time.Now())
	removed := 0
	for _, path := range toHide {
		if _, err := db.Exec(`UPDATE documents SET missing_since = ? WHERE path = ?`, now, path); err != nil {
			return removed, err
		}
		removed++
	}
	for _, path := range toDelete {
		if _, err := db.Exec(`DELETE FROM documents WHERE path = ?`, path); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// clearMissing shows a hidden row again once its file is back.
func clearMissing(db *sql.DB, path string) error {
	_, err := db.Exec(`UPDATE documents SET missing_since = NULL WHERE path = ? AND missing_since IS NOT NULL`, path)
	return err
}

// MoveToCustomer moves a document's file into another customer's folder and
// updates its row in place, so its id, and with it the tags, description and
// wiki links, stay attached. It returns the new relative path.
//
// A hidden row (file missing) at the destination blocks the move like an
// existing file: its metadata belongs to another document. If the row can't
// be updated, the file is moved back, so file and index stay in step.
func MoveToCustomer(db *sql.DB, root, path, customerFolder string) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	newPath, err := documents.MoveDestination(root, path, customerFolder)
	if err != nil || newPath == path {
		return newPath, err
	}
	var taken bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM documents WHERE path = ?)`, newPath).Scan(&taken); err != nil {
		return "", err
	}
	if taken {
		return "", documents.ErrDestinationExists
	}

	if err := documents.Move(root, path, newPath); err != nil {
		return "", err
	}
	if _, err := db.Exec(`UPDATE documents SET path = ?, customer = ? WHERE path = ?`, newPath, customerFolder, path); err != nil {
		if moveBackErr := documents.Move(root, newPath, path); moveBackErr != nil {
			return "", fmt.Errorf("Index konnte nicht angepasst werden (%v), Datei konnte nicht zurueckverschoben werden: %w", err, moveBackErr)
		}
		return "", fmt.Errorf("Index konnte nicht angepasst werden, Dokument nicht verschoben: %w", err)
	}
	return newPath, nil
}

// MigrateAbsolutePaths rewrites documents.path values that were stored as
// absolute paths below root (by versions before relative paths) into the
// relative form, keeping each row's id — and with it its tags, description
// and wiki links. It must run before the first Run with the new code: Run
// would otherwise index every file again under its relative path and then
// delete the old absolute rows, losing that metadata.
//
// Rows below a different root are left alone; Run removes them as missing,
// just like the old code did when the root changed.
func MigrateAbsolutePaths(db *sql.DB, root string) (int, error) {
	prefix := strings.TrimSuffix(filepath.ToSlash(filepath.Clean(root)), "/") + "/"

	rows, err := db.Query(`SELECT id, path FROM documents`)
	if err != nil {
		return 0, err
	}
	type row struct {
		id   int64
		path string
	}
	var toMigrate []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.path); err != nil {
			rows.Close()
			return 0, err
		}
		// Case-insensitive, like the Windows filesystem: the stored prefix
		// may differ in case from how the root is spelled now.
		if len(r.path) > len(prefix) && strings.EqualFold(r.path[:len(prefix)], prefix) {
			toMigrate = append(toMigrate, r)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	migrated := 0
	for _, r := range toMigrate {
		rel := r.path[len(prefix):]
		if _, err := db.Exec(`UPDATE documents SET path = ? WHERE id = ?`, rel, r.id); err != nil {
			// Only possible if a relative row for the same file already
			// exists; the next Run then removes the old row as missing.
			log.Printf("Index: Pfad %s konnte nicht umgestellt werden: %v", r.path, err)
			continue
		}
		migrated++
	}
	return migrated, nil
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
