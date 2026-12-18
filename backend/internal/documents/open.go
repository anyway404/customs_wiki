package documents

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// ErrNotFound is returned when the document to open does not exist (any
// more) as a file below root.
var ErrNotFound = errors.New("Dokument nicht gefunden")

// Open launches the document at path (relative to root, as stored in the
// database) with the OS-associated default application. AbsPath rejects
// anything outside root, so the API can't be used to open arbitrary files.
//
// It calls the Windows shell directly instead of "cmd /C start": cmd would
// interpret characters such as & in a file name as further commands.
func Open(root, path string) error {
	absPath, err := AbsPath(root, path)
	if err != nil {
		return err
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.Mode().IsRegular() {
		return ErrNotFound
	}

	file, err := windows.UTF16PtrFromString(absPath)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}
