package documents

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanFolderSkipsNonDocuments(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"customswiki.exe",
		"desktop.ini",
		"Kunde/~$Vertrag.docx",
		"Kunde/Vertrag.docx",
		"Kunde/upload.part",
		"_CustomsWiki/customswiki.db",
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	docs, err := ScanFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].Path != "Kunde/Vertrag.docx" {
		t.Fatalf("ScanFolder = %+v; want only Kunde/Vertrag.docx", docs)
	}
}

func TestOpenRejectsMissingFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "Kunde"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A missing file, and a folder instead of a file.
	for _, path := range []string{"Kunde/fehlt & calc.pdf", "Kunde"} {
		if err := Open(root, path); err != ErrNotFound {
			t.Errorf("Open(%q) = %v; want ErrNotFound", path, err)
		}
	}
}
