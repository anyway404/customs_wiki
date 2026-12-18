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
	// publishDelay collects changes made in quick succession (several tags,
	// an upload with description) into one publication.
	publishDelay = 30 * time.Second
	// shutdownTimeout bounds how long running requests may finish on exit;
	// Windows kills a closed console app after about five seconds anyway.
	shutdownTimeout = 3 * time.Second
)

// editSession ties the edit lock to publishing. An editing session begins
// with the first edit: take the lock, then make sure the local database is
// the newest published state. Changes are published shortly after they were
// made. The session ends after a period without edits, on "Bearbeitung
// beenden" or when the app exits: publish, then release.
type editSession struct {
	lock      *editlock.Manager
	publisher *publish.Publisher

	// mu serializes everything that decides on or changes how the local
	// database relates to the published one: an edit (lock, handler,
	// recording the change), publishing, adopting a newer state, conflict
	// resolution and ending the session. Without it, adopting between an
	// edit and its recording, publishing half of a request, or ending the
	// session during an edit could drop or split changes.
	mu           sync.Mutex
	publishTimer *time.Timer
}

func newEditSession(lock *editlock.Manager, publisher *publish.Publisher) *editSession {
	return &editSession{lock: lock, publisher: publisher}
}

// edit runs change within the editing session of this machine, beginning
// one if needed. change reports whether it may have changed data; then the
// change is scheduled for publishing. A request that changed nothing and
// began the session ends it again, so a rejected edit doesn't block
// colleagues.
func (s *editSession) edit(change func() (changed bool)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	began, err := s.beginLocked()
	if err != nil {
		return err
	}
	if !change() {
		if began {
			s.releaseLocked()
		}
		return nil
	}
	if err := s.publisher.MarkChanged(); err != nil {
		log.Printf("Aenderung konnte nicht zur Veroeffentlichung vorgemerkt werden: %v", err)
	}
	s.schedulePublishLocked()
	return nil
}

// beginLocked takes the lock and makes sure the local database is the newest
// published state. began reports whether this call started the session.
func (s *editSession) beginLocked() (began bool, err error) {
	status, err := s.lock.Status()
	if err != nil {
		return false, err
	}
	began = !status.Mine
	if err := s.lock.Acquire(); err != nil {
		return false, err
	}
	if err := s.publisher.PrepareForEditing(); err != nil {
		if began {
			s.releaseLocked()
		}
		return false, err
	}
	return began, nil
}

func (s *editSession) releaseLocked() {
	if err := s.lock.Release(); err != nil {
		log.Printf("Bearbeitungssperre konnte nicht freigegeben werden: %v", err)
	}
}

func (s *editSession) schedulePublishLocked() {
	s.stopPublishTimerLocked()
	s.publishTimer = time.AfterFunc(publishDelay, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.publishPendingLocked(); err != nil {
			log.Printf("Automatische Veroeffentlichung fehlgeschlagen: %v", err)
		}
	})
}

func (s *editSession) stopPublishTimerLocked() {
	if s.publishTimer != nil {
		s.publishTimer.Stop()
		s.publishTimer = nil
	}
}

// publishPendingLocked publishes unpublished changes, always holding the
// lock: within this machine's session, or, for changes left over from an
// earlier run, by taking the lock just for publishing. While someone else
// holds the lock, the changes wait; publishing them then would only end in
// a conflict.
func (s *editSession) publishPendingLocked() error {
	pending, err := s.publisher.HasPending()
	if err != nil || !pending {
		return err
	}
	status, err := s.lock.Status()
	if err != nil {
		return err
	}
	if !status.Mine {
		if err := s.lock.Acquire(); err != nil {
			return err
		}
		defer s.releaseLocked()
	}
	return s.publisher.PublishPending()
}

// publishLeftovers publishes changes an earlier run could not publish
// anymore, e.g. because the app was closed during publishing.
func (s *editSession) publishLeftovers() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.publishPendingLocked(); err != nil {
		log.Printf("Unveroeffentlichte Aenderungen konnten noch nicht veroeffentlicht werden: %v", err)
	}
}

// retryLeftoversLocked publishes leftover changes once nobody holds the
// lock anymore. In a conflict it waits for a person to resolve it.
func (s *editSession) retryLeftoversLocked() {
	lockStatus, err := s.lock.Status()
	if err != nil || lockStatus.Holder != nil {
		return
	}
	status, err := s.publisher.Status()
	if err != nil || !status.Pending || status.Conflict {
		return
	}
	if err := s.publishPendingLocked(); err != nil {
		log.Printf("Unveroeffentlichte Aenderungen konnten noch nicht veroeffentlicht werden: %v", err)
	}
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
	s.stopPublishTimerLocked()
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

	return s.withLockLocked(func() error {
		if err := s.publisher.Publish(true); err != nil {
			return err
		}
		log.Printf("Konflikt aufgeloest: lokaler Stand trotzdem veroeffentlicht")
		return nil
	})
}

// discard replaces the local state with the published one (conflict
// resolution: "the published state wins").
func (s *editSession) discard() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.publisher.DiscardLocalChanges(); err != nil {
		return err
	}
	s.stopPublishTimerLocked()
	log.Printf("Konflikt aufgeloest: lokale Aenderungen verworfen, veroeffentlichter Stand uebernommen")
	return nil
}

// restore makes an earlier published snapshot the current state for
// everyone. Like any edit it needs the edit lock.
func (s *editSession) restore(snapshot io.Reader) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.withLockLocked(func() error { return s.publisher.Restore(snapshot) })
}

// withLockLocked runs action holding the edit lock. If action fails and the
// lock was only taken for it, the lock is released again.
func (s *editSession) withLockLocked(action func() error) error {
	status, err := s.lock.Status()
	if err != nil {
		return err
	}
	if err := s.lock.Acquire(); err != nil {
		return err
	}
	if err := action(); err != nil {
		if !status.Mine {
			s.releaseLocked()
		}
		return err
	}
	return nil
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
		s.retryLeftoversLocked()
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
	s.stopPublishTimerLocked()
	if err := s.publisher.PublishPending(); err != nil {
		// The changes stay marked locally and are published on the next
		// start; releasing the lock anyway beats blocking colleagues for
		// the stale timeout, and a conflict is detected if they publish.
		log.Printf("Aenderungen konnten beim Beenden nicht veroeffentlicht werden: %v", err)
	}
	s.releaseLocked()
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
//
// A handler that refused the request (4xx) changed nothing. Any other
// outcome is recorded as a change, including server errors: a request that
// failed halfway may have left changes behind, and those must be published
// too, not silently stay on this machine.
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
			refused := recorder.status >= http.StatusBadRequest && recorder.status < http.StatusInternalServerError
			return !refused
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
