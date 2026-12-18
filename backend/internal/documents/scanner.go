package documents

import (
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"customswiki/internal/config"
)

type Document struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	Type       string    `json:"type"`
	Customer   string    `json:"customer"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
	Available  bool      `json:"available"`
}

// legacyBackupFolderName is where earlier versions wrote database backups
// (replaced by the OneDrive version history of the published database).
// ScanFolder still skips it, so leftover backup ZIPs never show up as
// documents.
const legacyBackupFolderName = "_Backups"

var extensionTypes = map[string]string{
	".pdf":  "pdf",
	".docx": "word",
	".doc":  "word",
	".xlsx": "excel",
	".xls":  "excel",
	".eml":  "email",
}

// isIgnoredFile reports files in the document folder that are never
// documents: the app itself (customswiki.exe lies in the shared folder),
// temporary and lock files of Office, OneDrive and this app, and Windows
// folder metadata.
func isIgnoredFile(name string) bool {
	lower := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lower, "~$"):
		return true
	case lower == "desktop.ini", lower == "thumbs.db":
		return true
	}
	switch filepath.Ext(lower) {
	case ".exe", ".tmp", ".part":
		return true
	}
	return false
}

func documentType(ext string) string {
	if t, ok := extensionTypes[strings.ToLower(ext)]; ok {
		return t
	}
	return "other"
}

// Windows file attribute flags relevant for OneDrive "Files On-Demand" placeholders.
// A placeholder file exists as an entry on disk but its content has not been
// downloaded locally; such files must not be reported as fully available.
const (
	fileAttributeOffline            = 0x00001000
	fileAttributeRecallOnDataAccess = 0x00400000
)

func isCloudPlaceholder(path string) bool {
	pointer, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := syscall.GetFileAttributes(pointer)
	if err != nil {
		return false
	}
	return attrs&fileAttributeOffline != 0 || attrs&fileAttributeRecallOnDataAccess != 0
}

// ScanFolder walks root recursively and returns metadata for every regular
// file found, with Path relative to root (see AbsPath). The first path
// segment below root is used as the "customer"
// grouping, matching the convention of one subfolder per customer.
// Unreadable entries are skipped rather than aborting the whole scan, so a
// single broken file never blocks the rest of the archive from being shown.
func ScanFolder(root string) ([]Document, error) {
	var docs []Document

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			// The app's own folder (and the legacy backup folder) live inside
			// the document root, so they get synced along with the
			// documents, but their contents are not documents.
			if (d.Name() == config.AppFolderName || d.Name() == legacyBackupFolderName) && filepath.Dir(path) == filepath.Clean(root) {
				return filepath.SkipDir
			}
			return nil
		}
		if isIgnoredFile(d.Name()) {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}

		customer := "Unbekannt"
		if parts := strings.Split(rel, string(filepath.Separator)); len(parts) > 1 {
			customer = parts[0]
		}

		docs = append(docs, Document{
			Name:       d.Name(),
			Path:       filepath.ToSlash(rel),
			Type:       documentType(filepath.Ext(d.Name())),
			Customer:   customer,
			Size:       info.Size(),
			ModifiedAt: info.ModTime(),
			Available:  !isCloudPlaceholder(path),
		})
		return nil
	})

	return docs, err
}
