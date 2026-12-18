package documents

import (
	"os/exec"
)

// Open launches the document at path (relative to root, as stored in the
// database) with the OS-associated default application. AbsPath rejects
// anything outside root, so the API can't be used to open arbitrary files.
func Open(root, path string) error {
	absPath, err := AbsPath(root, path)
	if err != nil {
		return err
	}

	cmd := exec.Command("cmd", "/C", "start", "", absPath)
	return cmd.Start()
}
