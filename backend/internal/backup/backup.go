// Package backup creates compressed snapshots of the SQLite database
// (customer master data, tags, descriptions, wiki articles, search index).
//
// The documents themselves are not part of a backup: they already live as
// ordinary files in the document folder, which is meant to be synced via
// OneDrive/SharePoint. Backups are written into a subfolder of that same
// document folder, so once it is synced, files and database are protected
// together in one place.
package backup

import (
	"archive/zip"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// FolderName is the subfolder of the document root that holds backups. The
// document scanner skips it, so backups never show up as documents.
const FolderName = "_Backups"

// Keep is how many backups are retained; older ones are deleted after each
// new backup.
const Keep = 10

const (
	filePrefix = "customswiki-backup-"
	fileSuffix = ".zip"
	// dbEntryName is the file name inside the ZIP; restoring means unpacking
	// it to %APPDATA%\CustomsWiki\ while the app is closed.
	dbEntryName = "customswiki.db"
	timeLayout  = "2006-01-02_150405"
)

// Info describes one backup file for the settings page.
type Info struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
}

var mu sync.Mutex

// Dir returns the backup folder below the document root.
func Dir(root string) string {
	return filepath.Join(root, FolderName)
}

// Create writes a new backup into dir and prunes old ones.
//
// VACUUM INTO produces a consistent, compacted copy of the live database
// even while the app keeps running (a plain file copy of a WAL-mode database
// could miss recent writes or be torn). The copy is then zipped, since the
// extracted document text that makes up most of the database compresses
// very well.
func Create(database *sql.DB, dir string) (Info, error) {
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Info{}, fmt.Errorf("Backup-Ordner konnte nicht erstellt werden: %w", err)
	}

	now := time.Now()
	name := filePrefix + now.Format(timeLayout) + fileSuffix
	zipPath := filepath.Join(dir, name)
	if _, err := os.Stat(zipPath); err == nil {
		return Info{}, errors.New("Es wurde gerade eben bereits ein Backup erstellt")
	}

	tmpDB := filepath.Join(dir, ".tmp-"+now.Format(timeLayout)+".db")
	os.Remove(tmpDB)
	defer os.Remove(tmpDB)

	if _, err := database.Exec("VACUUM INTO ?", tmpDB); err != nil {
		return Info{}, fmt.Errorf("Datenbank-Snapshot fehlgeschlagen: %w", err)
	}

	tmpZip := zipPath + ".part"
	if err := writeZip(tmpZip, tmpDB, now); err != nil {
		os.Remove(tmpZip)
		return Info{}, fmt.Errorf("Backup konnte nicht geschrieben werden: %w", err)
	}
	// Renaming only after the ZIP is complete means a half-written file
	// (crash, full disk) never looks like a valid backup.
	if err := os.Rename(tmpZip, zipPath); err != nil {
		os.Remove(tmpZip)
		return Info{}, fmt.Errorf("Backup konnte nicht gespeichert werden: %w", err)
	}

	info, err := os.Stat(zipPath)
	if err != nil {
		return Info{}, err
	}

	if err := prune(dir, Keep); err != nil {
		// The new backup exists; failing to delete old ones is not fatal.
		log.Printf("Alte Backups konnten nicht entfernt werden: %v", err)
	}

	return Info{Name: name, Size: info.Size(), CreatedAt: now}, nil
}

func writeZip(zipPath, dbPath string, modified time.Time) error {
	out, err := os.Create(zipPath)
	if err != nil {
		return err
	}

	zw := zip.NewWriter(out)
	header := &zip.FileHeader{Name: dbEntryName, Method: zip.Deflate, Modified: modified}
	entry, err := zw.CreateHeader(header)
	if err != nil {
		out.Close()
		return err
	}

	in, err := os.Open(dbPath)
	if err != nil {
		out.Close()
		return err
	}
	_, copyErr := io.Copy(entry, in)
	in.Close()
	if copyErr != nil {
		out.Close()
		return copyErr
	}

	if err := zw.Close(); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// List returns all backups in dir, newest first. A missing folder simply
// means no backups yet.
func List(dir string) ([]Info, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Info{}, nil
		}
		return nil, err
	}

	backups := []Info{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, filePrefix) || !strings.HasSuffix(name, fileSuffix) {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(name, filePrefix), fileSuffix)
		created, err := time.ParseInLocation(timeLayout, stamp, time.Local)
		if err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		backups = append(backups, Info{Name: name, Size: info.Size(), CreatedAt: created})
	}

	sort.Slice(backups, func(i, j int) bool {
		return backups[i].CreatedAt.After(backups[j].CreatedAt)
	})
	return backups, nil
}

// EnsureRecent creates a backup if the newest one is older than maxAge (or
// none exists). Returns whether a backup was created.
func EnsureRecent(database *sql.DB, dir string, maxAge time.Duration) (bool, error) {
	backups, err := List(dir)
	if err != nil {
		return false, err
	}
	if len(backups) > 0 && time.Since(backups[0].CreatedAt) < maxAge {
		return false, nil
	}
	if _, err := Create(database, dir); err != nil {
		return false, err
	}
	return true, nil
}

func prune(dir string, keep int) error {
	backups, err := List(dir)
	if err != nil {
		return err
	}
	var errs []error
	for i := keep; i < len(backups); i++ {
		if err := os.Remove(filepath.Join(dir, backups[i].Name)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
