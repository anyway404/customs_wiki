package search

import (
	"path/filepath"
	"testing"

	"customswiki/internal/db"
)

// Rows of missing files are kept for their tags (see index.removeMissing),
// but must not show up as search results.
func TestQuerySkipsHiddenDocuments(t *testing.T) {
	database, err := db.OpenAt(filepath.Join(t.TempDir(), "customswiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	_, err = database.Exec(`INSERT INTO documents (path, name, type, customer, size, modified_at, available, content, missing_since)
		VALUES ('Kunde/da.txt', 'da.txt', 'other', 'Kunde', 1, '2026-12-01T00:00:00Z', 1, 'Ursprungsnachweis', NULL),
		       ('Kunde/fehlt.txt', 'fehlt.txt', 'other', 'Kunde', 1, '2026-12-01T00:00:00Z', 1, 'Ursprungsnachweis', '2026-12-02T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}

	for _, params := range []Params{{Text: "Ursprung"}, {Customer: "Kunde"}} {
		results, err := Query(database, params)
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Path != "Kunde/da.txt" {
			t.Errorf("Query(%+v) = %+v; want only Kunde/da.txt", params, results)
		}
	}
}
