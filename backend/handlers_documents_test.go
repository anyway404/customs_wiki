package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"customswiki/internal/db"
	"customswiki/internal/documents"
)

// Only documents the wiki shows may be opened: a file below the root that
// isn't indexed (the app itself, a script) is refused, so nothing is
// launched here.
func TestOpenDocumentRefusesUnindexedFiles(t *testing.T) {
	database, err := db.OpenAt(filepath.Join(t.TempDir(), "customswiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "customswiki.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	previousRoot := documentsRoot
	documentsRoot = root
	t.Cleanup(func() { documentsRoot = previousRoot })

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/documents/open", strings.NewReader(`{"path":"customswiki.exe"}`))
	handleOpenDocument(database)(recorder, request)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), documents.ErrNotFound.Error()) {
		t.Fatalf("status %d, body %s; want 400 %q", recorder.Code, recorder.Body.String(), documents.ErrNotFound)
	}
}
