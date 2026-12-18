package publish

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// readInfo returns the published Info, or nil if nothing was published yet.
func readInfo(path string) (*Info, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Veroeffentlichungsstand konnte nicht gelesen werden: %w", err)
	}

	var info Info
	if err := json.Unmarshal(bytes.TrimPrefix(data, utf8BOM), &info); err != nil || info.Version == "" {
		// Refusing to guess: publishing over an unreadable state could
		// overwrite a colleague's work without the conflict check.
		return nil, fmt.Errorf("Veroeffentlichungsstand %s ist unlesbar, bitte spaeter erneut versuchen", path)
	}
	return &info, nil
}

func writeInfo(path string, info Info) error {
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, bytes.NewReader(data))
}

// copyFileAtomic copies src to dst so that dst is never seen half-written.
func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeFileAtomic(dst, in)
}

// writeFileAtomic writes content under a temporary name next to path and
// then renames it into place. OneDrive uploads complete files only after the
// rename, and readers never copy a half-written file.
func writeFileAtomic(path string, content io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	tmp := path + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, content)
	closeErr := out.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		os.Remove(tmp)
		return err
	}

	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// removeDatabaseFiles removes a SQLite file together with its WAL files.
func removeDatabaseFiles(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		os.Remove(path + suffix)
	}
}
