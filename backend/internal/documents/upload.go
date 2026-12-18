package documents

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrUnsupportedExtension  = errors.New("Dateityp wird nicht unterstuetzt")
	ErrAlreadyExists         = errors.New("Eine Datei mit diesem Namen existiert bereits fuer diesen Kunden")
	ErrFileTooLarge          = errors.New("Datei ist zu gross")
	ErrCustomerFolderMissing = errors.New("Kundenordner existiert nicht")
	ErrInvalidFilename       = errors.New("ungueltiger Dateiname")
)

var allowedUploadExtensions = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".eml": true, ".txt": true,
}

// MaxUploadSize caps how large an uploaded document may be.
const MaxUploadSize = 50 * 1024 * 1024

// SaveUpload writes an uploaded file into root/customerFolder/filename.
// Validates: the customer folder already exists (uploads must target a
// known customer, never silently create one), the extension is on an
// explicit allowlist (uploads are documents, not arbitrary files — this is
// also what later gets opened with the OS's default handler, so accepting
// e.g. .exe would be a real risk), the filename has no path components
// (defends against path traversal via a crafted filename), and the
// destination doesn't already exist (no silent overwrite — O_EXCL makes
// this check atomic instead of a stat-then-write race). content is capped
// at MaxUploadSize.
//
// The returned path is relative to root, as stored in the database.
func SaveUpload(root, customerFolder, filename string, content io.Reader) (path string, size int64, modTime time.Time, err error) {
	customerDir, err := AbsPath(root, customerFolder)
	if err != nil {
		return "", 0, time.Time{}, ErrCustomerFolderMissing
	}
	info, statErr := os.Stat(customerDir)
	if statErr != nil || !info.IsDir() {
		return "", 0, time.Time{}, ErrCustomerFolderMissing
	}

	safeName := filepath.Base(filename)
	if safeName == "" || safeName == "." || safeName == string(filepath.Separator) {
		return "", 0, time.Time{}, ErrInvalidFilename
	}
	if !allowedUploadExtensions[strings.ToLower(filepath.Ext(safeName))] {
		return "", 0, time.Time{}, ErrUnsupportedExtension
	}

	destPath := filepath.Join(customerDir, safeName)

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return "", 0, time.Time{}, ErrAlreadyExists
		}
		return "", 0, time.Time{}, err
	}

	limited := io.LimitReader(content, MaxUploadSize+1)
	written, copyErr := io.Copy(out, limited)
	closeErr := out.Close()

	if copyErr != nil {
		os.Remove(destPath)
		return "", 0, time.Time{}, copyErr
	}
	if closeErr != nil {
		os.Remove(destPath)
		return "", 0, time.Time{}, closeErr
	}
	if written > MaxUploadSize {
		os.Remove(destPath)
		return "", 0, time.Time{}, ErrFileTooLarge
	}

	finalInfo, err := os.Stat(destPath)
	if err != nil {
		return "", 0, time.Time{}, err
	}

	relPath, err := RelPath(root, destPath)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	return relPath, finalInfo.Size(), finalInfo.ModTime(), nil
}
