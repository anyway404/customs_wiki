package editlock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeClock lets tests move time forward; both managers in a test share it,
// like two PCs with synchronized clocks.
type fakeClock struct{ current time.Time }

func newFakeClock() *fakeClock {
	return &fakeClock{current: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) now() time.Time { return c.current }

func (c *fakeClock) advance(d time.Duration) { c.current = c.current.Add(d) }

func newManager(dir, user string, c *fakeClock) *Manager {
	m := New(dir, user, "PC-"+user)
	m.now = c.now
	return m
}

// twoMachines returns managers for two users sharing one lock folder.
func twoMachines(t *testing.T) (anna, ben *Manager, clock *fakeClock) {
	t.Helper()
	dir := t.TempDir()
	clock = newFakeClock()
	return newManager(dir, "anna", clock), newManager(dir, "ben", clock), clock
}

func mustAcquire(t *testing.T, m *Manager) {
	t.Helper()
	if err := m.Acquire(); err != nil {
		t.Fatalf("Acquire: %v", err)
	}
}

func assertHeldBy(t *testing.T, err error, user string) {
	t.Helper()
	var held *HeldByOtherError
	if !errors.As(err, &held) {
		t.Fatalf("err = %v; want HeldByOtherError", err)
	}
	if held.Holder.User != user {
		t.Fatalf("held by %q; want %q", held.Holder.User, user)
	}
}

func TestAcquireBlocksOtherMachine(t *testing.T) {
	anna, ben, _ := twoMachines(t)

	mustAcquire(t, anna)
	mustAcquire(t, anna) // renewing the own lock is fine

	assertHeldBy(t, ben.Acquire(), "anna")

	status, err := ben.Status()
	if err != nil || status.Holder == nil || status.Holder.User != "anna" || status.Mine {
		t.Fatalf("Status (ben) = %+v, %v; want held by anna, not mine", status, err)
	}
	status, _ = anna.Status()
	if !status.Mine {
		t.Fatal("Status (anna): want mine")
	}
}

func TestStaleLockCanBeAcquired(t *testing.T) {
	anna, ben, clock := twoMachines(t)

	mustAcquire(t, anna)
	clock.advance(StaleAfter + time.Second)

	mustAcquire(t, ben)
	assertHeldBy(t, anna.Acquire(), "ben")
}

func TestTakeOverOverridesValidLock(t *testing.T) {
	anna, ben, _ := twoMachines(t)

	mustAcquire(t, anna)
	if err := ben.TakeOver(); err != nil {
		t.Fatal(err)
	}
	assertHeldBy(t, anna.Acquire(), "ben")
}

func TestReleaseOnlyRemovesOwnLock(t *testing.T) {
	anna, ben, _ := twoMachines(t)

	mustAcquire(t, anna)
	if err := ben.Release(); err != nil {
		t.Fatal(err)
	}
	assertHeldBy(t, ben.Acquire(), "anna")

	if err := anna.Release(); err != nil {
		t.Fatal(err)
	}
	mustAcquire(t, ben)
}

func TestMaintainRenewsWhileActiveAndReleasesWhenIdle(t *testing.T) {
	anna, ben, clock := twoMachines(t)
	const idleAfter = 15 * time.Minute

	mustAcquire(t, anna)

	// Renewed every few minutes, the lock outlives StaleAfter.
	for elapsed := time.Duration(0); elapsed < StaleAfter+time.Minute; elapsed += 2 * time.Minute {
		clock.advance(2 * time.Minute)
		mustAcquire(t, anna) // an edit
		if err := anna.Maintain(idleAfter); err != nil {
			t.Fatal(err)
		}
	}
	assertHeldBy(t, ben.Acquire(), "anna")

	clock.advance(idleAfter)
	if err := anna.Maintain(idleAfter); err != nil {
		t.Fatal(err)
	}
	mustAcquire(t, ben)
}

func TestAcquireKeepsOriginalAcquiredAt(t *testing.T) {
	anna, _, clock := twoMachines(t)

	mustAcquire(t, anna)
	first, _ := anna.Status()
	clock.advance(5 * time.Minute)
	mustAcquire(t, anna)
	second, _ := anna.Status()

	if !second.Holder.AcquiredAt.Equal(first.Holder.AcquiredAt) {
		t.Errorf("AcquiredAt changed from %v to %v", first.Holder.AcquiredAt, second.Holder.AcquiredAt)
	}
	if !second.Holder.RenewedAt.After(first.Holder.RenewedAt) {
		t.Error("RenewedAt was not updated")
	}
}

func TestBrokenLockFileCountsAsFree(t *testing.T) {
	anna, _, _ := twoMachines(t)

	if err := os.WriteFile(anna.path, []byte("{halb synchroni"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustAcquire(t, anna)
}

func TestLockFileWithBOMIsHonored(t *testing.T) {
	anna, ben, _ := twoMachines(t)

	mustAcquire(t, anna)
	data, err := os.ReadFile(anna.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(anna.path, append(utf8BOM, data...), 0o644); err != nil {
		t.Fatal(err)
	}
	assertHeldBy(t, ben.Acquire(), "anna")
}

func TestLockFileLocation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "_CustomsWiki")
	m := New(dir, "anna", "PC-anna")
	mustAcquire(t, m)

	if _, err := os.Stat(filepath.Join(dir, FileName)); err != nil {
		t.Fatalf("lock file not created in app folder: %v", err)
	}
}

func TestStripDomain(t *testing.T) {
	for in, want := range map[string]string{`FIRMA\anna`: "anna", "anna": "anna", `A\B\c`: "c"} {
		if got := stripDomain(in); got != want {
			t.Errorf("stripDomain(%q) = %q; want %q", in, got, want)
		}
	}
}
