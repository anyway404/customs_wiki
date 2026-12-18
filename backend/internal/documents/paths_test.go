package documents

import (
	"path/filepath"
	"testing"
)

func TestAbsPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Archiv")

	ok := map[string]string{
		"Mueller AG/Rechnung.pdf":    filepath.Join(root, "Mueller AG", "Rechnung.pdf"),
		"Mueller AG":                 filepath.Join(root, "Mueller AG"),
		"Kunde/../Anderer/Datei.pdf": filepath.Join(root, "Anderer", "Datei.pdf"),
		`Jakob Müller AG\Brief.docx`: filepath.Join(root, "Jakob Müller AG", "Brief.docx"),
	}
	for rel, want := range ok {
		got, err := AbsPath(root, rel)
		if err != nil || got != want {
			t.Errorf("AbsPath(%q) = %q, %v; want %q", rel, got, err, want)
		}
	}

	bad := []string{
		"",
		".",
		"..",
		"../ausserhalb.pdf",
		"Kunde/../../ausserhalb.pdf",
		`C:\Windows\notepad.exe`,
		"C:/Windows/notepad.exe",
		"C:relativ.pdf",
		`\\server\share\datei.pdf`,
	}
	for _, rel := range bad {
		if got, err := AbsPath(root, rel); err == nil {
			t.Errorf("AbsPath(%q) = %q; want error", rel, got)
		}
	}
}

func TestRelPathRoundTrip(t *testing.T) {
	root := t.TempDir()
	abs := filepath.Join(root, "Kunde A", "Unterordner", "Datei.pdf")

	rel, err := RelPath(root, abs)
	if err != nil || rel != "Kunde A/Unterordner/Datei.pdf" {
		t.Fatalf("RelPath = %q, %v", rel, err)
	}
	back, err := AbsPath(root, rel)
	if err != nil || back != abs {
		t.Fatalf("AbsPath(RelPath) = %q, %v; want %q", back, err, abs)
	}
}
