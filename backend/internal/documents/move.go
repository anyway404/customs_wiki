package documents

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrDestinationExists = errors.New("Eine Datei mit diesem Namen existiert bereits beim Zielkunden")

// MoveDestination returns the relative path the document at path (relative
// to root, as stored in the database) gets when moved into
// root/customerFolder, keeping its filename. The customer folder must exist.
//
// Reassigning a document to a different customer means actually moving the
// file: a document's customer is derived from which folder it physically
// lives in (see ScanFolder), so a database-only edit would just get silently
// reverted by the next reindex scan.
func MoveDestination(root, path, customerFolder string) (string, error) {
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
	return RelPath(root, filepath.Join(customerDir, filepath.Base(oldPath)))
}

// Move renames the file at the relative path from to the relative path to,
// without overwriting an existing file.
func Move(root, from, to string) error {
	src, err := AbsPath(root, from)
	if err != nil {
		return err
	}
	dst, err := AbsPath(root, to)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		return ErrDestinationExists
	}
	return os.Rename(src, dst)
}
