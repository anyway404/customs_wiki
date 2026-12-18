package publish

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"customswiki/internal/db"
)

// machine simulates one PC: its own local database and work folder, sharing
// the app folder with the other machines of a test.
type machine struct {
	db        *sql.DB
	publisher *Publisher
}

func newMachine(t *testing.T, sharedDir, user string) *machine {
	t.Helper()
	workDir := t.TempDir()
	database, err := db.OpenAt(filepath.Join(workDir, "customswiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	publisher := New(database, sharedDir, workDir, user, "PC-"+user)
	publisher.delay = time.Hour // tests publish explicitly
	t.Cleanup(publisher.Stop)
	return &machine{db: database, publisher: publisher}
}

// addTag simulates an edit made through the app.
func (m *machine) addTag(t *testing.T, name string) {
	t.Helper()
	if _, err := m.db.Exec(`INSERT INTO tags (name) VALUES (?)`, name); err != nil {
		t.Fatal(err)
	}
	if err := m.publisher.MarkChanged(); err != nil {
		t.Fatal(err)
	}
}

func (m *machine) tags(t *testing.T) []string {
	t.Helper()
	rows, err := m.db.Query(`SELECT name FROM tags ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		rows.Scan(&name)
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func (m *machine) mustPublish(t *testing.T) {
	t.Helper()
	if err := m.publisher.Publish(false); err != nil {
		t.Fatalf("Publish: %v", err)
	}
}

func (m *machine) mustPrepare(t *testing.T) {
	t.Helper()
	if err := m.publisher.PrepareForEditing(); err != nil {
		t.Fatalf("PrepareForEditing: %v", err)
	}
}

func assertTags(t *testing.T, m *machine, want ...string) {
	t.Helper()
	got := m.tags(t)
	if len(got) != len(want) {
		t.Fatalf("tags = %v; want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tags = %v; want %v", got, want)
		}
	}
}

func assertConflict(t *testing.T, err error, publishedBy string) {
	t.Helper()
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("err = %v; want ConflictError", err)
	}
	if conflict.Published.User != publishedBy {
		t.Fatalf("conflict with %q; want %q", conflict.Published.User, publishedBy)
	}
}

func TestPublishAndAdopt(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	anna.mustPrepare(t) // nothing published yet: nothing to adopt
	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)

	status, err := anna.publisher.Status()
	if err != nil || status.Pending || status.Conflict || status.Published == nil || status.Published.User != "anna" {
		t.Fatalf("Status (anna) = %+v, %v", status, err)
	}

	ben.mustPrepare(t)
	assertTags(t, ben, "Einfuhr")

	// Ben continues from Anna's state and publishes on top of it.
	ben.addTag(t, "Export")
	ben.mustPublish(t)
	anna.mustPrepare(t)
	assertTags(t, anna, "Einfuhr", "Export")
}

func TestAdoptKeepsSearchIndexConsistent(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	_, err := anna.db.Exec(`INSERT INTO documents (path, name, type, customer, size, modified_at, available, content)
		VALUES ('Kunde/a.pdf', 'a.pdf', 'pdf', 'Kunde', 1, '2026-12-01T00:00:00Z', 1, 'Ursprungsnachweis Textilien')`)
	if err != nil {
		t.Fatal(err)
	}
	anna.addTag(t, "Export")
	anna.mustPublish(t)
	ben.mustPrepare(t)

	var hits int
	if err := ben.db.QueryRow(`SELECT COUNT(*) FROM documents_fts WHERE documents_fts MATCH 'Textilien'`).Scan(&hits); err != nil || hits != 1 {
		t.Fatalf("Volltextsuche nach Uebernahme: %d Treffer, %v; want 1", hits, err)
	}
}

func TestPublishWithoutChangesDoesNothing(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	ben.mustPrepare(t)
	ben.addTag(t, "Export")
	ben.mustPublish(t)

	// Anna has nothing new and is outdated: publishing must not put her
	// older state over Ben's.
	anna.mustPublish(t)
	status, _ := ben.publisher.Status()
	if status.Published.User != "ben" {
		t.Fatalf("published by %q; want ben", status.Published.User)
	}
}

func TestConflictWhenBothChanged(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	ben.mustPrepare(t)

	// Both edit (e.g. after an emergency takeover); Ben publishes first.
	anna.addTag(t, "VonAnna")
	ben.addTag(t, "VonBen")
	ben.mustPublish(t)

	assertConflict(t, anna.publisher.PrepareForEditing(), "ben")
	assertConflict(t, anna.publisher.Publish(false), "ben")
	if status, _ := anna.publisher.Status(); !status.Conflict {
		t.Fatal("Status (anna): want conflict")
	}
	assertTags(t, anna, "Einfuhr", "VonAnna") // nothing was replaced
}

func TestResolveConflictByDiscarding(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	ben.mustPrepare(t)
	anna.addTag(t, "VonAnna")
	ben.addTag(t, "VonBen")
	ben.mustPublish(t)

	if err := anna.publisher.DiscardLocalChanges(); err != nil {
		t.Fatal(err)
	}
	assertTags(t, anna, "Einfuhr", "VonBen")
	if status, _ := anna.publisher.Status(); status.Conflict || status.Pending {
		t.Fatalf("Status (anna) = %+v; want clean", status)
	}
}

// Discarding is a conflict resolution; outside a conflict it would only
// throw away unpublished work.
func TestDiscardRequiresConflict(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")

	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	anna.addTag(t, "Unveroeffentlicht")

	if err := anna.publisher.DiscardLocalChanges(); !errors.Is(err, ErrNoConflict) {
		t.Fatalf("DiscardLocalChanges = %v; want ErrNoConflict", err)
	}
	assertTags(t, anna, "Einfuhr", "Unveroeffentlicht")
}

func TestResolveConflictByForcing(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	ben.mustPrepare(t)
	anna.addTag(t, "VonAnna")
	ben.addTag(t, "VonBen")
	ben.mustPublish(t)

	if err := anna.publisher.Publish(true); err != nil {
		t.Fatal(err)
	}
	// Ben's unpublished-free copy is now outdated and simply adopts.
	ben.mustPrepare(t)
	assertTags(t, ben, "Einfuhr", "VonAnna")
}

// Rollout: an existing database that was never published must not be
// replaced by whatever a colleague published first.
func TestNeverPublishedDataIsProtected(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	// Anna's data predates publishing: no MarkChanged was ever called.
	if _, err := anna.db.Exec(`INSERT INTO tags (name) VALUES ('Bestand')`); err != nil {
		t.Fatal(err)
	}
	ben.addTag(t, "Leer")
	ben.mustPublish(t)

	assertConflict(t, anna.publisher.PrepareForEditing(), "ben")
	assertTags(t, anna, "Bestand")
}

func TestRefreshAdoptsNewerStateForReaders(t *testing.T) {
	shared := t.TempDir()
	editor := newMachine(t, shared, "anna")
	reader := newMachine(t, shared, "ben")

	if adopted, err := reader.publisher.Refresh(); err != nil || adopted {
		t.Fatalf("Refresh ohne Veroeffentlichung = %v, %v; want false", adopted, err)
	}

	editor.addTag(t, "Einfuhr")
	editor.mustPublish(t)

	if status, _ := reader.publisher.Status(); !status.Outdated || status.Conflict {
		t.Fatalf("Status (reader) = %+v; want outdated", status)
	}
	if adopted, err := reader.publisher.Refresh(); err != nil || !adopted {
		t.Fatalf("Refresh = %v, %v; want adopted", adopted, err)
	}
	assertTags(t, reader, "Einfuhr")

	if adopted, err := reader.publisher.Refresh(); err != nil || adopted {
		t.Fatalf("zweites Refresh = %v, %v; want nothing to adopt", adopted, err)
	}
	if status, _ := reader.publisher.Status(); status.Outdated {
		t.Fatalf("Status (reader) = %+v; want up to date", status)
	}
}

func TestRefreshKeepsUnpublishedChanges(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	ben.addTag(t, "VonBen")

	if adopted, err := ben.publisher.Refresh(); err != nil || adopted {
		t.Fatalf("Refresh = %v, %v; want nothing adopted", adopted, err)
	}
	assertTags(t, ben, "VonBen")
	if status, _ := ben.publisher.Status(); !status.Conflict || status.Outdated {
		t.Fatalf("Status (ben) = %+v; want conflict, not outdated", status)
	}
}

func TestRestoreEarlierVersionForEveryone(t *testing.T) {
	shared := t.TempDir()
	editor := newMachine(t, shared, "anna")
	reader := newMachine(t, shared, "ben")

	editor.addTag(t, "Einfuhr")
	editor.mustPublish(t)
	earlierVersion, err := os.ReadFile(filepath.Join(shared, DatabaseFileName))
	if err != nil {
		t.Fatal(err)
	}
	editor.addTag(t, "Versehentlich")
	editor.mustPublish(t)
	reader.mustPrepare(t)

	if err := editor.publisher.Restore(bytes.NewReader(earlierVersion)); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	assertTags(t, editor, "Einfuhr")
	if status, _ := editor.publisher.Status(); status.Pending || status.Conflict {
		t.Fatalf("Status (editor) = %+v; want published", status)
	}

	if adopted, err := reader.publisher.Refresh(); err != nil || !adopted {
		t.Fatalf("Refresh (reader) = %v, %v; want adopted", adopted, err)
	}
	assertTags(t, reader, "Einfuhr")
}

func TestRestoreRejectsOtherFiles(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)

	unrelatedPath := filepath.Join(t.TempDir(), "andere.db")
	unrelated, err := db.OpenAt(unrelatedPath)
	if err != nil {
		t.Fatal(err)
	}
	unrelated.Close()
	unrelatedDB, err := os.ReadFile(unrelatedPath)
	if err != nil {
		t.Fatal(err)
	}

	for name, content := range map[string][]byte{
		"keine Datenbank":             []byte("PDF-Inhalt statt Datenbank"),
		"leere fremde Datenbank":      unrelatedDB,
		"lokale, nie veroeffentlicht": nil,
	} {
		if err := anna.publisher.Restore(bytes.NewReader(content)); !errors.Is(err, ErrNotASnapshot) {
			t.Errorf("%s: Restore = %v; want ErrNotASnapshot", name, err)
		}
	}
	assertTags(t, anna, "Einfuhr")
}

func TestAdoptWaitsForCompleteSync(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	ben := newMachine(t, shared, "ben")

	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	oldSnapshot, err := os.ReadFile(filepath.Join(shared, DatabaseFileName))
	if err != nil {
		t.Fatal(err)
	}
	anna.addTag(t, "Export")
	anna.mustPublish(t)

	// OneDrive delivered the new description but still the old snapshot.
	if err := os.WriteFile(filepath.Join(shared, DatabaseFileName), oldSnapshot, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ben.publisher.PrepareForEditing(); !errors.Is(err, ErrNotSynced) {
		t.Fatalf("PrepareForEditing = %v; want ErrNotSynced", err)
	}
	assertTags(t, ben)
}

// The app can be killed at any point while publishing (console window
// closed, crash). Until the new snapshot is announced, the local copy must
// still count as unpublished, or the next start would adopt the older
// published state over it. publishLocked guarantees this by changing the
// local state only after the announcement; this test covers the last step
// failing while the new snapshot already lies in the shared folder.
func TestInterruptedPublishKeepsChangesPending(t *testing.T) {
	shared := t.TempDir()
	anna := newMachine(t, shared, "anna")
	anna.addTag(t, "Einfuhr")
	anna.mustPublish(t)
	before, err := loadState(anna.db)
	if err != nil {
		t.Fatal(err)
	}

	// The snapshot reaches the shared folder, announcing it fails: the
	// state at the moment of an interruption just before the end.
	infoPath := filepath.Join(shared, InfoFileName)
	if err := os.Remove(infoPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(infoPath, 0o755); err != nil {
		t.Fatal(err)
	}
	anna.addTag(t, "Export")
	if err := anna.publisher.Publish(false); err == nil {
		t.Fatal("Publish: want error")
	}

	state, err := loadState(anna.db)
	if err != nil {
		t.Fatal(err)
	}
	if !state.pending || state.version != before.version {
		t.Fatalf("state = %+v; want pending on version %q", state, before.version)
	}

	// Once the folder is writable again, the changes are published.
	if err := os.Remove(infoPath); err != nil {
		t.Fatal(err)
	}
	ben := newMachine(t, shared, "ben")
	anna.mustPublish(t)
	ben.mustPrepare(t)
	assertTags(t, ben, "Einfuhr", "Export")
}

func TestFailedPublishKeepsChangesPending(t *testing.T) {
	parent := t.TempDir()
	shared := filepath.Join(parent, "_CustomsWiki")
	// A file where the folder should be makes every write into it fail.
	if err := os.WriteFile(shared, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	anna := newMachine(t, shared, "anna")

	anna.addTag(t, "Einfuhr")
	if err := anna.publisher.Publish(false); err == nil {
		t.Fatal("Publish: want error")
	}
	state, err := loadState(anna.db)
	if err != nil {
		t.Fatal(err)
	}
	if !state.pending || state.version != "" {
		t.Fatalf("state = %+v; want pending, no version", state)
	}
	if anna.publisher.lastError == nil {
		t.Fatal("lastError not recorded")
	}
}
