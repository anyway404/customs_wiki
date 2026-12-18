// Package editlock coordinates who may change the shared data.
//
// Everyone in the team may edit, but only one machine at a time: the
// database is published as a single snapshot file, and two editors would
// overwrite each other's work. The lock is a small JSON file in the shared
// OneDrive folder. OneDrive syncs it with a delay of seconds to minutes, so
// this is a coordination aid for a small team with one designated editor,
// not a hard guarantee; publishing (phase 3) adds its own conflict check.
//
// Lifecycle: the first edit acquires the lock, the app renews it every
// minute while edits keep coming in, and releases it after a period without
// edits or when the app exits. A lock whose holder stopped renewing it
// (crashed PC, sleep, no network) expires after StaleAfter.
package editlock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// FileName is the lock file inside the app folder of the document root.
const FileName = "bearbeitung.json"

// StaleAfter is how long a lock stays valid without being renewed. It must
// comfortably exceed the renew interval plus OneDrive's sync delay, or other
// machines would see a lock in active use as expired.
const StaleAfter = 10 * time.Minute

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Holder identifies the machine holding the lock.
type Holder struct {
	User       string    `json:"user"`
	Machine    string    `json:"machine"`
	AcquiredAt time.Time `json:"acquiredAt"`
	RenewedAt  time.Time `json:"renewedAt"`
}

func (h Holder) isSameOwner(other Holder) bool {
	return strings.EqualFold(h.User, other.User) && strings.EqualFold(h.Machine, other.Machine)
}

// Status is the lock state as seen from this machine. Holder is nil when
// nobody holds a valid lock.
type Status struct {
	Holder *Holder `json:"holder"`
	Mine   bool    `json:"mine"`
}

// HeldByOtherError reports that another machine holds a valid lock.
type HeldByOtherError struct {
	Holder Holder
}

func (e *HeldByOtherError) Error() string {
	return fmt.Sprintf(
		"%s (PC %s) bearbeitet gerade seit %s. Aenderungen sind bis dahin gesperrt.",
		e.Holder.User, e.Holder.Machine, e.Holder.AcquiredAt.Local().Format("02.01.2006 15:04"),
	)
}

// Manager reads and writes the lock file on behalf of this machine.
type Manager struct {
	path         string
	self         Holder
	now          func() time.Time
	mu           sync.Mutex
	lastActivity time.Time
}

// New returns a Manager for the lock file in dir, acting as user on machine.
func New(dir, user, machine string) *Manager {
	return &Manager{
		path: filepath.Join(dir, FileName),
		self: Holder{User: user, Machine: machine},
		now:  time.Now,
	}
}

// Status returns the current lock state.
func (m *Manager) Status() (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	holder, err := m.readValid()
	if err != nil || holder == nil {
		return Status{}, err
	}
	return Status{Holder: holder, Mine: holder.isSameOwner(m.self)}, nil
}

// Acquire takes the lock for this machine, or renews it if this machine
// already holds it. It fails with *HeldByOtherError while another machine
// holds a valid lock. Every call counts as edit activity for Maintain.
func (m *Manager) Acquire() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	holder, err := m.readValid()
	if err != nil {
		return err
	}
	if holder != nil && !holder.isSameOwner(m.self) {
		return &HeldByOtherError{Holder: *holder}
	}

	acquiredAt := m.now()
	if holder != nil {
		acquiredAt = holder.AcquiredAt
	}
	if err := m.write(acquiredAt); err != nil {
		return err
	}
	m.lastActivity = m.now()
	return nil
}

// TakeOver takes the lock regardless of who holds it. Meant for emergencies
// (designated editor absent, their PC off with the lock still valid); the
// previous holder's next edit is then refused.
func (m *Manager) TakeOver() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.write(m.now()); err != nil {
		return err
	}
	m.lastActivity = m.now()
	return nil
}

// Release removes the lock if this machine holds it. A lock held by someone
// else is left untouched.
func (m *Manager) Release() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	holder, err := m.readValid()
	if err != nil || holder == nil || !holder.isSameOwner(m.self) {
		return err
	}
	if err := os.Remove(m.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// RenewUnlessIdle is called periodically. While this machine holds the lock
// and edited within idleAfter, it renews the lock. Otherwise it leaves the
// lock alone and reports idle, so the caller can finish the editing session
// (publish, then Release) and an app left open doesn't block everyone else.
func (m *Manager) RenewUnlessIdle(idleAfter time.Duration) (idle bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	holder, err := m.readValid()
	if err != nil || holder == nil || !holder.isSameOwner(m.self) {
		return false, err
	}
	if m.now().Sub(m.lastActivity) >= idleAfter {
		return true, nil
	}
	return false, m.write(holder.AcquiredAt)
}

// Renew keeps this machine's lock valid without counting as edit activity,
// e.g. while the session can't end yet because publishing fails. A lock
// held by someone else (or none) is left untouched.
func (m *Manager) Renew() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	holder, err := m.readValid()
	if err != nil || holder == nil || !holder.isSameOwner(m.self) {
		return err
	}
	return m.write(holder.AcquiredAt)
}

// readValid returns the holder of a valid lock, or nil if there is no lock
// file or the lock has expired. An unreadable or half-synced file counts as
// no lock: refusing all edits because of a broken coordination file would be
// worse than the rare overlap it might allow.
func (m *Manager) readValid() (*Holder, error) {
	data, err := os.ReadFile(m.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Bearbeitungssperre konnte nicht gelesen werden: %w", err)
	}

	// Windows tools (Notepad, PowerShell 5) like to prepend a UTF-8 BOM,
	// which encoding/json rejects; a lock edited that way must still count.
	data = bytes.TrimPrefix(data, utf8BOM)

	var holder Holder
	if err := json.Unmarshal(data, &holder); err != nil {
		return nil, nil
	}
	if m.now().Sub(holder.RenewedAt) > StaleAfter {
		return nil, nil
	}
	return &holder, nil
}

// write stores this machine as holder. The file is written under a
// temporary name and then renamed, so OneDrive never uploads a half-written
// lock.
func (m *Manager) write(acquiredAt time.Time) error {
	holder := m.self
	holder.AcquiredAt = acquiredAt
	holder.RenewedAt = m.now()

	data, err := json.MarshalIndent(holder, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return fmt.Errorf("Ordner fuer die Bearbeitungssperre konnte nicht erstellt werden: %w", err)
	}

	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("Bearbeitungssperre konnte nicht geschrieben werden: %w", err)
	}
	if err := os.Rename(tmp, m.path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("Bearbeitungssperre konnte nicht gespeichert werden: %w", err)
	}
	return nil
}
