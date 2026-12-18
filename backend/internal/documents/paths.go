package documents

import (
	"errors"
	"path/filepath"
	"strings"
)

// ErrOutsideRoot is returned for a path that would resolve outside the
// document root (absolute paths, "..", another drive).
var ErrOutsideRoot = errors.New("Pfad liegt ausserhalb des konfigurierten Dokumentenordners")

// Document paths are stored and exchanged relative to the document root, in
// slash form ("Mueller AG/Rechnung.pdf"). The root differs on every machine
// (each user syncs the OneDrive library to their own profile), so only the
// relative part is meaningful across machines.

// AbsPath turns a relative slash-form path into an absolute OS path below
// root, rejecting anything that would escape root. Every path coming from the
// API or the database goes through here before touching the filesystem.
func AbsPath(root, rel string) (string, error) {
	native := filepath.FromSlash(rel)
	if rel == "" || filepath.IsAbs(native) || filepath.VolumeName(native) != "" {
		return "", ErrOutsideRoot
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(absRoot, native)

	check, err := filepath.Rel(absRoot, abs)
	if err != nil || check == "." || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) {
		return "", ErrOutsideRoot
	}
	return abs, nil
}

// RelPath turns an absolute OS path below root into the stored slash form.
func RelPath(root, abs string) (string, error) {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}
