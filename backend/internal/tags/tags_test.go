package tags

import (
	"path/filepath"
	"testing"

	"customswiki/internal/db"
)

func TestAssignToDocumentIsAllOrNothing(t *testing.T) {
	database, err := db.OpenAt(filepath.Join(t.TempDir(), "customswiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	res, err := database.Exec(`INSERT INTO documents (path, name, type, customer, size, modified_at, available)
		VALUES ('Kunde/a.pdf', 'a.pdf', 'pdf', 'Kunde', 0, '2026-01-01T00:00:00Z', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	documentID, _ := res.LastInsertId()
	tag, err := Create(database, "zoll")
	if err != nil {
		t.Fatal(err)
	}
	if err := AssignToDocument(database, documentID, []int64{tag.ID}); err != nil {
		t.Fatal(err)
	}

	const unknownTag = 9999
	if err := AssignToDocument(database, documentID, []int64{unknownTag}); err == nil {
		t.Fatal("assigning an unknown tag succeeded")
	}

	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM document_tags WHERE document_id = ? AND tag_id = ?`, documentID, tag.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("failed assignment removed the existing tag")
	}
}
