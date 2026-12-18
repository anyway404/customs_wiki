// Package publish shares the editor's database with everyone else via the
// OneDrive folder.
//
// SQLite must not be opened directly from a synced folder, so each machine
// works on a local copy. The editing machine publishes a consistent snapshot
// (customswiki.db) plus a small description of it (veroeffentlichung.json)
// into the shared app folder; other machines adopt that snapshot.
//
// Every snapshot gets a new random version, which is also stored inside the
// snapshot. A local copy remembers the version it is based on, which allows
// two checks:
//   - before publishing: if someone else published in the meantime, the
//     local changes are based on an outdated state, and publishing would
//     silently overwrite the other person's work (a conflict);
//   - before adopting: OneDrive syncs both files independently, so the
//     snapshot must carry the version the description announces.
package publish

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"sync"
	"time"

	"customswiki/internal/db"
)

const (
	// DatabaseFileName is the published snapshot in the shared app folder.
	DatabaseFileName = "customswiki.db"
	// InfoFileName describes the published snapshot.
	InfoFileName = "veroeffentlichung.json"

	// DefaultDelay collects changes made in quick succession (several tags,
	// an upload with description) into one publication.
	DefaultDelay = 30 * time.Second
)

// ErrNotSynced means the published description already announces a version
// whose snapshot has not fully arrived via OneDrive yet.
var ErrNotSynced = errors.New("Der veroeffentlichte Stand ist noch nicht vollstaendig synchronisiert. Bitte in einer Minute erneut versuchen.")

// ErrNothingPublished is returned when adopting while nothing was published.
var ErrNothingPublished = errors.New("Es wurde noch kein Stand veroeffentlicht")

// ErrNoConflict is returned when discarding local changes without a
// conflict: outside a conflict there is nothing to choose between, and
// discarding would only throw away unpublished work.
var ErrNoConflict = errors.New("Es besteht kein Konflikt, lokale Aenderungen werden nicht verworfen")

// ErrNotASnapshot is returned when a file to restore is not a database
// published by this app.
var ErrNotASnapshot = errors.New("Die Datei ist keine veroeffentlichte Customs-Wiki-Datenbank (customswiki.db aus dem Ordner _CustomsWiki)")

// Info describes a published snapshot.
type Info struct {
	Version     string    `json:"version"`
	PublishedAt time.Time `json:"publishedAt"`
	User        string    `json:"user"`
	Machine     string    `json:"machine"`
}

// ConflictError means someone else published while this machine had
// unpublished changes. Only a person can decide which state wins.
type ConflictError struct {
	Published Info
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf(
		"%s (PC %s) hat am %s einen neueren Stand veroeffentlicht, waehrend hier noch unveroeffentlichte Aenderungen liegen. Bitte im Hinweisbalken entscheiden, welcher Stand gilt.",
		e.Published.User, e.Published.Machine, e.Published.PublishedAt.Local().Format("02.01.2006 15:04"),
	)
}

// Status is the publishing state as seen from this machine.
type Status struct {
	Published    *Info  `json:"published"`
	LocalVersion string `json:"localVersion"`
	Pending      bool   `json:"pending"`
	// Outdated means a newer state was published that this machine will
	// adopt (it has no unpublished changes of its own).
	Outdated bool `json:"outdated"`
	// Conflict means a newer state was published while this machine has
	// unpublished changes; a person has to decide which one wins.
	Conflict  bool   `json:"conflict"`
	LastError string `json:"lastError,omitempty"`
}

// Publisher publishes the local database and adopts published ones.
type Publisher struct {
	database  *sql.DB
	infoPath  string
	dbPath    string
	workDir   string
	user      string
	machine   string
	delay     time.Duration
	now       func() time.Time
	mu        sync.Mutex
	timer     *time.Timer
	lastError error
}

// New returns a Publisher for the local database, publishing into sharedDir
// (the app folder in the document root) and keeping temporary copies in
// workDir (a local folder, outside OneDrive).
func New(database *sql.DB, sharedDir, workDir, user, machine string) *Publisher {
	return &Publisher{
		database: database,
		infoPath: filepath.Join(sharedDir, InfoFileName),
		dbPath:   filepath.Join(sharedDir, DatabaseFileName),
		workDir:  workDir,
		user:     user,
		machine:  machine,
		delay:    DefaultDelay,
		now:      time.Now,
	}
}

// Status returns the current publishing state.
func (p *Publisher) Status() (Status, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	published, local, err := p.compareLocked()
	if err != nil {
		return Status{}, err
	}

	status := Status{
		Published:    published,
		LocalVersion: local.version,
		Pending:      local.pending,
		Outdated:     isOutdated(published, local) && !local.pending,
		Conflict:     isConflict(published, local),
	}
	if p.lastError != nil {
		status.LastError = p.lastError.Error()
	}
	return status, nil
}

// PrepareForEditing makes sure edits start from the newest published state:
// it adopts a newer snapshot, or fails with *ConflictError if this machine
// also has unpublished changes.
func (p *Publisher) PrepareForEditing() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	published, local, err := p.compareLocked()
	if err != nil || !isOutdated(published, local) {
		return err
	}
	if local.pending {
		return &ConflictError{Published: *published}
	}
	return p.adopt(*published)
}

// Refresh adopts a newer published state, so colleagues who only search see
// the editor's changes. With unpublished local changes it adopts nothing:
// that is a conflict only a person can resolve (see Status.Conflict).
func (p *Publisher) Refresh() (adopted bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	published, local, err := p.compareLocked()
	if err != nil || !isOutdated(published, local) || local.pending {
		return false, err
	}
	return true, p.adopt(*published)
}

// MarkChanged records that the local database has unpublished changes and
// schedules a publication after the delay, restarting it on every change.
func (p *Publisher) MarkChanged() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if err := markPending(p.database); err != nil {
		return err
	}
	p.scheduleLocked()
	return nil
}

// ScheduleIfPending schedules a publication if the local database has
// unpublished changes, e.g. left over from an app that was closed before it
// could publish.
func (p *Publisher) ScheduleIfPending() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	local, err := loadState(p.database)
	if err != nil {
		return err
	}
	if local.pending {
		p.scheduleLocked()
	}
	return nil
}

// PublishPending publishes right away if there are unpublished changes.
func (p *Publisher) PublishPending() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.publishLocked(false)
}

// Publish publishes unpublished local changes; without any, it does nothing.
// Unless force is set, it fails with *ConflictError if someone else
// published since this copy's version. force publishes the local state in
// any case.
func (p *Publisher) Publish(force bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.publishLocked(force)
}

// DiscardLocalChanges replaces the local database with the published one,
// dropping unpublished local changes (the other way to resolve a conflict).
// Without a conflict it fails with ErrNoConflict.
func (p *Publisher) DiscardLocalChanges() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	published, local, err := p.compareLocked()
	if err != nil {
		return err
	}
	if published == nil {
		return ErrNothingPublished
	}
	if !isConflict(published, local) {
		return ErrNoConflict
	}
	p.stopTimerLocked()
	return p.adopt(*published)
}

// Restore makes an earlier published snapshot the current state for
// everyone: it replaces the local database with snapshot (an older version
// of the published customswiki.db, downloaded from the OneDrive version
// history) and publishes it. Restoring the file in OneDrive directly would
// not work: its version no longer matches the published description, and
// the next publication would overwrite it anyway. The caller must hold the
// edit lock.
func (p *Publisher) Restore(snapshot io.Reader) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	copyPath := filepath.Join(p.workDir, "wiederherstellung.tmp.db")
	removeDatabaseFiles(copyPath)
	defer removeDatabaseFiles(copyPath)

	if err := writeFileAtomic(copyPath, snapshot); err != nil {
		return fmt.Errorf("Datei fuer die Wiederherstellung speichern: %w", err)
	}
	if err := verifyPublishedSnapshot(copyPath); err != nil {
		return err
	}

	published, _, err := p.compareLocked()
	if err != nil {
		return err
	}
	if err := db.ReplaceContents(p.database, copyPath); err != nil {
		return fmt.Errorf("Wiederherstellen: %w", err)
	}

	// Based on the current publication and marked as changed, the restored
	// state is published like an ordinary edit, without a conflict.
	restored := localState{pending: true}
	if published != nil {
		restored.version = published.Version
	}
	if err := saveState(p.database, restored); err != nil {
		return err
	}
	log.Printf("Aelteren Stand wiederhergestellt, wird veroeffentlicht")
	return p.publishLocked(false)
}

// Stop cancels a scheduled publication.
func (p *Publisher) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopTimerLocked()
}

// compareLocked reads the published state (nil if none) and the local one.
func (p *Publisher) compareLocked() (*Info, localState, error) {
	published, err := readInfo(p.infoPath)
	if err != nil {
		return nil, localState{}, err
	}
	local, err := loadState(p.database)
	if err != nil {
		return nil, localState{}, err
	}
	return published, local, nil
}

func (p *Publisher) scheduleLocked() {
	p.stopTimerLocked()
	p.timer = time.AfterFunc(p.delay, func() {
		if err := p.PublishPending(); err != nil {
			log.Printf("Automatische Veroeffentlichung fehlgeschlagen: %v", err)
		}
	})
}

func (p *Publisher) stopTimerLocked() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}

func (p *Publisher) publishLocked(force bool) (err error) {
	defer func() { p.lastError = err }()

	published, previous, err := p.compareLocked()
	if err != nil {
		return err
	}
	if !force {
		if !previous.pending {
			return nil
		}
		if isOutdated(published, previous) {
			return &ConflictError{Published: *published}
		}
	}

	info := Info{Version: newVersion(), PublishedAt: p.now(), User: p.user, Machine: p.machine}

	// The local state only changes once the snapshot is announced. If the
	// app fails or is killed before that (e.g. the console window is
	// closed during publishing), the changes stay pending and are published
	// on the next start instead of being replaced by the older state.
	if err := p.writeSnapshot(info); err != nil {
		return fmt.Errorf("Veroeffentlichen fehlgeschlagen: %w", err)
	}
	if err := saveState(p.database, localState{version: info.Version}); err != nil {
		return err
	}

	p.stopTimerLocked()
	log.Printf("Datenbank veroeffentlicht (Version %s)", info.Version)
	return nil
}

// writeSnapshot creates a consistent copy of the local database (VACUUM INTO
// also works while the app keeps running) in the local work folder, copies
// it into the shared folder and finally announces it. The description is
// written last, so it never announces a snapshot that isn't there yet.
func (p *Publisher) writeSnapshot(info Info) error {
	snapshot := filepath.Join(p.workDir, "veroeffentlichung.tmp.db")
	removeDatabaseFiles(snapshot)
	defer removeDatabaseFiles(snapshot)

	if _, err := p.database.Exec("VACUUM INTO ?", snapshot); err != nil {
		return fmt.Errorf("Datenbank-Snapshot: %w", err)
	}
	if err := stampVersion(snapshot, info.Version); err != nil {
		return fmt.Errorf("Datenbank-Snapshot: %w", err)
	}
	if err := copyFileAtomic(snapshot, p.dbPath); err != nil {
		return fmt.Errorf("Datenbank auf OneDrive ablegen: %w", err)
	}
	return writeInfo(p.infoPath, info)
}

// stampVersion records in the snapshot the version it is published as, so
// adopters can verify it (see verifySnapshotVersion). It deliberately skips
// db.OpenAt: the snapshot keeps its plain rollback journal, so closing it
// leaves everything in the single file that is copied to OneDrive.
func stampVersion(path, version string) error {
	snapshot, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	if err := saveState(snapshot, localState{version: version}); err != nil {
		snapshot.Close()
		return err
	}
	return snapshot.Close()
}

// adopt replaces the local database's contents with the published snapshot.
func (p *Publisher) adopt(published Info) error {
	copyPath := filepath.Join(p.workDir, "uebernahme.tmp.db")
	removeDatabaseFiles(copyPath)
	defer removeDatabaseFiles(copyPath)

	if err := copyFileAtomic(p.dbPath, copyPath); err != nil {
		return fmt.Errorf("Veroeffentlichten Stand kopieren: %w", err)
	}
	if err := verifySnapshotVersion(copyPath, published.Version); err != nil {
		return err
	}
	if err := db.ReplaceContents(p.database, copyPath); err != nil {
		return fmt.Errorf("Veroeffentlichten Stand uebernehmen: %w", err)
	}

	p.stopTimerLocked()
	p.lastError = nil
	log.Printf("Veroeffentlichten Stand uebernommen (Version %s von %s)", published.Version, published.User)
	return saveState(p.database, localState{version: published.Version})
}

// verifySnapshotVersion opens the copied snapshot (which also brings its
// schema up to date for ReplaceContents) and checks that it is the version
// the description announces.
func verifySnapshotVersion(path, want string) error {
	snapshot, err := db.OpenAt(path)
	if err != nil {
		return fmt.Errorf("Veroeffentlichten Stand oeffnen: %w", err)
	}
	defer snapshot.Close()

	state, err := loadState(snapshot)
	if err != nil {
		return err
	}
	if state.version != want {
		return ErrNotSynced
	}
	return nil
}

// verifyPublishedSnapshot checks that path is a database this app published:
// every published snapshot carries its version. Anything else, e.g. an
// unrelated or empty SQLite file, would wipe all data when restored.
func verifyPublishedSnapshot(path string) error {
	snapshot, err := db.OpenAt(path)
	if err != nil {
		return ErrNotASnapshot
	}
	defer snapshot.Close()

	state, err := loadState(snapshot)
	if err != nil || state.version == "" {
		return ErrNotASnapshot
	}
	return nil
}

// isOutdated reports whether someone published a state the local copy is
// not based on.
func isOutdated(published *Info, local localState) bool {
	return published != nil && published.Version != local.version
}

// isConflict reports whether the local copy is outdated and also holds
// unpublished changes, so neither state can simply replace the other.
func isConflict(published *Info, local localState) bool {
	return local.pending && isOutdated(published, local)
}

func newVersion() string {
	return rand.Text()
}
