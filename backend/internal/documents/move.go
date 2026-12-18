package documents

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrDestinationExists = errors.New("Eine Datei mit diesem Namen existiert bereits beim Zielkunden")

// MoveToCustomer moves the file at path (relative to root, as stored in the
// database) into root/customerFolder, keeping its filename, and returns the
// new relative path. Used to reassign a document to a different
// customer: since a document's customer is derived from which folder it
// physically lives in (see ScanFolder), reassignment means actually moving
// the file — a database-only edit would just get silently reverted by the
// next reindex scan.
func MoveToCustomer(root, path, customerFolder string) (newPath string, err error) {
	customerDir, err := AbsPath(root, customerFolder)
	if err != nil {
		return "", ErrCustomerFolderMissing
	}
	info, statErr := os.Stat(customerDir)
	if statErr != nil || !info.IsDir() {
		return "", ErrCustomerFolderMissing
	}

	oldPath, err := AbsPath(root, path)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(customerDir, filepath.Base(oldPath))

	if filepath.Clean(oldPath) == filepath.Clean(dest) {
		return RelPath(root, dest)
	}
	if _, err := os.Stat(dest); err == nil {
		return "", ErrDestinationExists
	}

	if err := os.Rename(oldPath, dest); err != nil {
		return "", err
	}
	return RelPath(root, dest)
}
