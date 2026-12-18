package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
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
}

func (s *editSession) begin() error {
	if err := s.lock.Acquire(); err != nil {
		return err
	}
	return s.publisher.PrepareForEditing()
}

func (s *editSession) recordChange() {
	if err := s.publisher.MarkChanged(); err != nil {
		log.Printf("Aenderung konnte nicht zur Veroeffentlichung vorgemerkt werden: %v", err)
	}
}

// end publishes outstanding changes and releases the lock. If publishing
// fails, the lock is kept: releasing it would let someone else start from a
// state that lacks these changes.
func (s *editSession) end() error {
	if err := s.publisher.PublishPending(); err != nil {
		return err
	}
	return s.lock.Release()
}

// refresh adopts a newer published state, unless this machine is editing:
// during its editing session the local copy is the newest state, and
// adopting between taking the lock and recording a change could drop it.
func (s *editSession) refresh() {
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

// maintain renews the lock while edits keep coming in and ends the session
// once they stop, until the process exits.
func (s *editSession) maintain() {
	ticker := time.NewTicker(editLockMaintainInterval)
	defer ticker.Stop()
	for range ticker.C {
		idle, err := s.lock.RenewUnlessIdle(editLockIdleAfter)
		if err != nil {
			log.Printf("Bearbeitungssperre konnte nicht erneuert werden: %v", err)
			continue
		}
		if idle {
			if err := s.end(); err != nil {
				log.Printf("Bearbeitung konnte nach Leerlauf nicht beendet werden: %v", err)
			}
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

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Server konnte nicht sauber beendet werden: %v", err)
	}
}

// requireEditSession lets requests that change data through only within an
// editing session of this machine, beginning one on the first edit. Reading
// requests pass unchanged. Successful changes are scheduled for publishing.
func requireEditSession(session *editSession, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next(w, r)
			return
		}

		if err := session.begin(); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}

		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next(recorder, r)
		if recorder.status < http.StatusBadRequest {
			session.recordChange()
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
	case errors.Is(err, publish.ErrNotASnapshot):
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
