// Package config determines where the shared document folder (the OneDrive/
// SharePoint library all users sync) lives on this machine.
//
// Every user syncs the same library to a different local path
// (C:\Users\<name>\<Firma>\...), so the root is never stored in shared data:
// it is resolved per machine at startup, and everything shared refers to
// documents by their path relative to it.
package config

import (
	"os"
	"path/filepath"
)

// AppFolderName is the app's own folder directly below the document root
// (later: the published database). Its presence next to the EXE is what marks
// a folder as a Customs Wiki document root, and the scanner skips it.
const AppFolderName = "_CustomsWiki"

// EnvRoot overrides the document root, e.g. for development or tests.
const EnvRoot = "CUSTOMSWIKI_ROOT"

// DevRoot is the local test folder used when neither EnvRoot is set nor the
// EXE sits in a document root (go run, a dev build in backend\, ...).
const DevRoot = `C:\CustomsWiki\TestDocuments`

// ResolveRoot returns the document root and a human-readable description of
// where it came from (for the log and the UI), in this order:
//
//  1. the CUSTOMSWIKI_ROOT environment variable;
//  2. the folder containing the EXE, if it also contains AppFolderName — the
//     normal deployment: the EXE lives in the OneDrive library itself;
//  3. DevRoot.
//
// Step 2 deliberately requires the marker folder: without it, an EXE that was
// copied to the Desktop or Downloads would treat that folder as the archive,
// index everything in it and create customer folders there.
func ResolveRoot() (root string, source string) {
	if env := os.Getenv(EnvRoot); env != "" {
		return filepath.Clean(env), "Umgebungsvariable " + EnvRoot
	}

	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dir := filepath.Dir(exe)
		if info, err := os.Stat(filepath.Join(dir, AppFolderName)); err == nil && info.IsDir() {
			return dir, "Ordner der Programmdatei"
		}
	}

	return DevRoot, "Entwicklungs-Standardordner (kein " + AppFolderName + "-Ordner neben der EXE)"
}
