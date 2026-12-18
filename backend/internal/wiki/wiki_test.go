package wiki

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"customswiki/internal/db"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := db.OpenAt(filepath.Join(t.TempDir(), "customswiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func insertDocument(t *testing.T, database *sql.DB, path string, hidden bool) int64 {
	t.Helper()
	var missingSince any
	if hidden {
		missingSince = "2026-01-01T00:00:00Z"
	}
	res, err := database.Exec(`INSERT INTO documents (path, name, type, customer, size, modified_at, available, missing_since)
		VALUES (?, ?, 'pdf', 'Kunde', 0, '2026-01-01T00:00:00Z', 1, ?)`, path, filepath.Base(path), missingSince)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func linkedIDs(t *testing.T, database *sql.DB, articleID int64) []int64 {
	t.Helper()
	rows, err := database.Query(`SELECT document_id FROM wiki_article_documents WHERE article_id = ? ORDER BY document_id`, articleID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestAssignDocumentsKeepsHiddenLinks(t *testing.T) {
	database := openTestDB(t)
	article, err := Create(database, "Ablauf", "Allgemein", "")
	if err != nil {
		t.Fatal(err)
	}
	visible := insertDocument(t, database, "Kunde/sichtbar.pdf", false)
	hidden := insertDocument(t, database, "Kunde/fehlt.pdf", true)
	other := insertDocument(t, database, "Kunde/neu.pdf", false)
	if err := AssignDocuments(database, article.ID, []int64{visible, hidden}); err != nil {
		t.Fatal(err)
	}

	// The user only sees the visible document and replaces it.
	if err := AssignDocuments(database, article.ID, []int64{other}); err != nil {
		t.Fatal(err)
	}

	if got, want := linkedIDs(t, database, article.ID), []int64{hidden, other}; !slices.Equal(got, want) {
		t.Fatalf("links %v; want %v", got, want)
	}
}

func TestAssignDocumentsIsAllOrNothing(t *testing.T) {
	database := openTestDB(t)
	article, err := Create(database, "Ablauf", "Allgemein", "")
	if err != nil {
		t.Fatal(err)
	}
	linked := insertDocument(t, database, "Kunde/a.pdf", false)
	if err := AssignDocuments(database, article.ID, []int64{linked}); err != nil {
		t.Fatal(err)
	}

	const unknownDocument = 9999
	if err := AssignDocuments(database, article.ID, []int64{unknownDocument}); err == nil {
		t.Fatal("assigning an unknown document succeeded")
	}

	if got, want := linkedIDs(t, database, article.ID), []int64{linked}; !slices.Equal(got, want) {
		t.Fatalf("links %v after failed assignment; want %v", got, want)
	}
}
