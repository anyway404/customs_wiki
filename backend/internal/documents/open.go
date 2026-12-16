package documents

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

// Open launches path with the OS-associated default application. path must
// resolve to a location inside root; this prevents the API from being used
// to open arbitrary files outside the configured document folder.
func Open(root, path string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}

	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("Pfad liegt ausserhalb des konfigurierten Dokumentenordners")
	}

	cmd := exec.Command("cmd", "/C", "start", "", absPath)
	return cmd.Start()
}
