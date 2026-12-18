package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"customswiki/internal/editlock"
	"customswiki/internal/publish"
)

const (
	// editLockMaintainInterval is how often this machine renews its lock.
	// Together with OneDrive's sync delay it must stay well below
	// editlock.StaleAfter.
	editLockMaintainInterval = time.Minute
	// editLockIdleAfter ends the editing session after this long without an
	// edit.
	editLockIdleAfter = 15 * time.Minute
	// shutdownTimeout bounds how long running requests may finish on exit;
	// Windows kills a closed console app after about five seconds anyway.
	shutdownTimeout = 3 * time.Second
)

// editSession ties the edit lock to publishing. An editing session begins
// with the first edit: take the lock, then make sure the local database is
// the newest published state. It ends after a period without edits, on
// "Bearbeitung beenden" or when the app exits: publish, then release.
type editSession struct {
	lock      *editlock.Manager
	publisher *publish.Publisher

	// mu serializes everything that decides on or changes how the local
	// database relates to the published one: an edit (lock, handler,
	// recording the change), adopting a newer state, conflict resolution and
	// ending the session. Without it, adopting between an edit and its
	// recording, or ending the session during an edit, could drop changes.
	mu sync.Mutex
}

// edit runs change within the editing session of this machine, beginning
// one if needed, and schedules the change for publishing if it succeeded.
func (s *editSession) edit(change func() (succeeded bool)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.lock.Acquire(); err != nil {
		return err
	}
	if err := s.publisher.PrepareForEditing(); err != nil {
		return err
	}
	if change() {
		if err := s.publisher.MarkChanged(); err != nil {
			log.Printf("Aenderung konnte nicht zur Veroeffentlichung vorgemerkt werden: %v", err)
		}
	}
	return nil
}

// end publishes outstanding changes and releases the lock. If publishing
// fails, the lock is kept: releasing it would let someone else start from a
// state that lacks these changes.
func (s *editSession) end() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endLocked()
}

func (s *editSession) endLocked() error {
	if err := s.publisher.PublishPending(); err != nil {
		return err
	}
	return s.lock.Release()
}

// refresh adopts a newer published state, unless this machine is editing:
// during its editing session the local copy is the newest state.
func (s *editSession) refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()

	lockStatus, err := s.lock.Status()
	if err != nil {
		log.Printf("Bearbeitungssperre konnte nicht gelesen werden: %v", err)
		return
	}
	if lockStatus.Mine {
		return
	}
	if _, err := s.publisher.Refresh(); err != nil {
		log.Printf("Veroeffentlichter Stand konnte nicht uebernommen werden: %v", err)
	}
}

// takeOver takes the lock from another machine (emergency) and adopts the
// newest published state, so editing continues from the previous holder's
// last publication.
func (s *editSession) takeOver() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.lock.TakeOver(); err != nil {
		return err
	}
	log.Printf("Bearbeitungssperre im Notfall uebernommen")
	return s.publisher.PrepareForEditing()
}

// forcePublish publishes the local state even though someone else published
// in the meantime (conflict resolution: "my state wins"). It needs the edit
// lock, so it can't overwrite a colleague who is editing right now.
func (s *editSession) forcePublish() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.lock.Acquire(); err != nil {
		return err
	}
	if err := s.publisher.Publish(true); err != nil {
		return err
	}
	log.Printf("Konflikt aufgeloest: lokaler Stand trotzdem veroeffentlicht")
	return nil
}

// discard replaces the local state with the published one (conflict
// resolution: "the published state wins").
func (s *editSession) discard() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.publisher.DiscardLocalChanges(); err != nil {
		return err
	}
	log.Printf("Konflikt aufgeloest: lokale Aenderungen verworfen, veroeffentlichter Stand uebernommen")
	return nil
}

// restore makes an earlier published snapshot the current state for
// everyone. Like any edit it needs the edit lock.
func (s *editSession) restore(snapshot io.Reader) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.lock.Acquire(); err != nil {
		return err
	}
	return s.publisher.Restore(snapshot)
}

// maintain renews the lock while edits keep coming in and ends the session
// once they stop, until the process exits.
func (s *editSession) maintain() {
	ticker := time.NewTicker(editLockMaintainInterval)
	defer ticker.Stop()
	for range ticker.C {
		s.maintainOnce()
	}
}

func (s *editSession) maintainOnce() {
	s.mu.Lock()
	defer s.mu.Unlock()

	idle, err := s.lock.RenewUnlessIdle(editLockIdleAfter)
	if err != nil {
		log.Printf("Bearbeitungssperre konnte nicht erneuert werden: %v", err)
		return
	}
	if !idle {
		return
	}
	if err := s.endLocked(); err != nil {
		log.Printf("Bearbeitung konnte nach Leerlauf nicht beendet werden: %v", err)
		// Keep the lock valid until publishing succeeds (see end).
		if err := s.lock.Renew(); err != nil {
			log.Printf("Bearbeitungssperre konnte nicht erneuert werden: %v", err)
		}
	}
}

// endOnExit waits for Ctrl+C or the console window being closed (both arrive
// as signals on Windows), ends the editing session so colleagues get the
// changes and can edit right away, and stops the server.
func (s *editSession) endOnExit(server *http.Server) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals

	s.mu.Lock()
	s.publisher.Stop()
	if err := s.publisher.PublishPending(); err != nil {
		// The changes stay marked locally and are published on the next
		// start; releasing the lock anyway beats blocking colleagues for
		// the stale timeout, and a conflict is detected if they publish.
		log.Printf("Aenderungen konnten beim Beenden nicht veroeffentlicht werden: %v", err)
	}
	if err := s.lock.Release(); err != nil {
		log.Printf("Bearbeitungssperre konnte beim Beenden nicht freigegeben werden: %v", err)
	}
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Server konnte nicht sauber beendet werden: %v", err)
	}
}

// requireEditSession lets requests that change data through only within an
// editing session of this machine, beginning one on the first edit. Other
// methods (reading, or not supported by the handler) pass unchanged.
// Successful changes are scheduled for publishing.
func requireEditSession(session *editSession, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			next(w, r)
			return
		}

		err := session.edit(func() bool {
			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next(recorder, r)
			return recorder.status < http.StatusBadRequest
		})
		if err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
		}
	}
}

// editErrorStatus maps editing errors to HTTP statuses; the frontend shows
// the error message as is.
func editErrorStatus(err error) int {
	var held *editlock.HeldByOtherError
	var conflict *publish.ConflictError
	switch {
	case errors.As(err, &held):
		return http.StatusLocked
	case errors.As(err, &conflict):
		return http.StatusConflict
	case errors.Is(err, publish.ErrNotSynced):
		return http.StatusServiceUnavailable
	case errors.Is(err, publish.ErrNothingPublished):
		return http.StatusNotFound
	case errors.Is(err, publish.ErrNotASnapshot), errors.Is(err, publish.ErrNoConflict):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// statusRecorder remembers the status code a handler wrote.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
