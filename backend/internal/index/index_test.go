package index

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"customswiki/internal/db"
	"customswiki/internal/documents"
)

// openTestDB opens a fresh database in a temp folder: db.Open places it in
// os.UserConfigDir, which on Windows is %APPDATA%.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tagsOf(t *testing.T, database *sql.DB, path string) []string {
	t.Helper()
	rows, err := database.Query(`
		SELECT t.name FROM documents d
		JOIN document_tags dt ON dt.document_id = d.id
		JOIN tags t ON t.id = dt.tag_id
		WHERE d.path = ? ORDER BY t.name`, path)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		rows.Scan(&name)
		names = append(names, name)
	}
	return names
}

// Simulates an existing installation: documents indexed with absolute paths
// and tagged. After migrating and re-running the index, the same rows must be
// addressed by relative paths and keep their tags and description.
func TestMigrateAbsolutePathsKeepsMetadata(t *testing.T) {
	database := openTestDB(t)
	root := filepath.Join(t.TempDir(), "TestDocuments")
	writeFile(t, filepath.Join(root, "Mueller AG", "Rechnung.txt"), "Zolltarif Einfuhr")

	absPath := filepath.ToSlash(filepath.Join(root, "Mueller AG", "Rechnung.txt"))
	res, err := database.Exec(`INSERT INTO documents (path, name, type, customer, size, modified_at, available, description)
		VALUES (?, 'Rechnung.txt', 'other', 'Mueller AG', 0, '2000-01-01T00:00:00Z', 1, 'Jahresrechnung')`, absPath)
	if err != nil {
		t.Fatal(err)
	}
	docID, _ := res.LastInsertId()
	tagRes, _ := database.Exec(`INSERT INTO tags (name) VALUES ('Einfuhr')`)
	tagID, _ := tagRes.LastInsertId()
	database.Exec(`INSERT INTO document_tags (document_id, tag_id) VALUES (?, ?)`, docID, tagID)

	// A row from some other, old root must be left for Run to clean up.
	database.Exec(`INSERT INTO documents (path, name, type, customer, size, modified_at, available)
		VALUES ('D:/Anderswo/Kunde/alt.pdf', 'alt.pdf', 'pdf', 'Kunde', 0, '2000-01-01T00:00:00Z', 1)`)

	migrated, err := MigrateAbsolutePaths(database, root)
	if err != nil || migrated != 1 {
		t.Fatalf("MigrateAbsolutePaths = %d, %v; want 1", migrated, err)
	}

	if _, err := Run(database, root, "test"); err != nil {
		t.Fatal(err)
	}

	var id int64
	var description string
	if err := database.QueryRow(`SELECT id, description FROM documents WHERE path = 'Mueller AG/Rechnung.txt'`).Scan(&id, &description); err != nil {
		t.Fatalf("relativer Eintrag fehlt: %v", err)
	}
	if id != docID || description != "Jahresrechnung" {
		t.Errorf("id/Beschreibung = %d/%q; want %d/%q", id, description, docID, "Jahresrechnung")
	}
	if got := tagsOf(t, database, "Mueller AG/Rechnung.txt"); len(got) != 1 || got[0] != "Einfuhr" {
		t.Errorf("Tags = %v; want [Einfuhr]", got)
	}

	var count int
	database.QueryRow(`SELECT COUNT(*) FROM documents`).Scan(&count)
	if count != 1 {
		t.Errorf("%d Dokumente im Index; want 1 (alte Wurzel entfernt)", count)
	}
}

func TestIsUnchangedAvailability(t *testing.T) {
	database := openTestDB(t)
	modified := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	_, err := database.Exec(`INSERT INTO documents (path, name, type, customer, size, modified_at, available, content)
		VALUES ('Kunde/a.pdf', 'a.pdf', 'pdf', 'Kunde', 10, ?, 1, 'Volltext'),
		       ('Kunde/b.pdf', 'b.pdf', 'pdf', 'Kunde', 10, ?, 0, NULL)`,
		formatTime(modified), formatTime(modified))
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		doc  documents.Document
		want bool
	}{
		{"indexiert, jetzt Platzhalter: Volltext behalten", documents.Document{Path: "Kunde/a.pdf", Size: 10, ModifiedAt: modified, Available: false}, true},
		{"indexiert, weiterhin lokal", documents.Document{Path: "Kunde/a.pdf", Size: 10, ModifiedAt: modified, Available: true}, true},
		{"Platzhalter, jetzt heruntergeladen: neu indexieren", documents.Document{Path: "Kunde/b.pdf", Size: 10, ModifiedAt: modified, Available: true}, false},
		{"Datei geaendert", documents.Document{Path: "Kunde/a.pdf", Size: 11, ModifiedAt: modified, Available: false}, false},
		{"unbekannte Datei", documents.Document{Path: "Kunde/neu.pdf", Size: 10, ModifiedAt: modified, Available: true}, false},
	}
	for _, c := range cases {
		got, err := isUnchanged(database, c.doc)
		if err != nil || got != c.want {
			t.Errorf("%s: isUnchanged = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}

// An unreachable root (OneDrive not started) must not wipe the index.
func TestRunKeepsIndexWhenRootMissing(t *testing.T) {
	database := openTestDB(t)
	root := filepath.Join(t.TempDir(), "TestDocuments")
	writeFile(t, filepath.Join(root, "Kunde", "a.txt"), "x")

	if _, err := Run(database, root, "test"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(database, root, "test"); err == nil {
		t.Error("Run auf fehlendem Ordner: want error")
	}

	// Same for a root that exists but is suddenly empty.
	os.MkdirAll(root, 0o755)
	if _, err := Run(database, root, "test"); err != nil {
		t.Fatal(err)
	}

	var count int
	database.QueryRow(`SELECT COUNT(*) FROM documents`).Scan(&count)
	if count != 1 {
		t.Errorf("%d Dokumente im Index; want 1", count)
	}
}
