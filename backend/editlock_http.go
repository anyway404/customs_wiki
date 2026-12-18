package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"customswiki/internal/editlock"
)

const (
	// editLockMaintainInterval is how often this machine renews its lock.
	// Together with OneDrive's sync delay it must stay well below
	// editlock.StaleAfter.
	editLockMaintainInterval = time.Minute
	// editLockIdleAfter releases the lock after this long without an edit.
	editLockIdleAfter = 15 * time.Minute
	// shutdownTimeout bounds how long running requests may finish on exit;
	// Windows kills a closed console app after about five seconds anyway.
	shutdownTimeout = 3 * time.Second
)

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// requireEditLock lets requests that change data through only while this
// machine holds the edit lock, acquiring it on the first edit. Reading
// requests pass unchanged. Another machine's valid lock yields 423 Locked
// with a message naming the holder, which the frontend shows as is.
func requireEditLock(lock *editlock.Manager, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next(w, r)
			return
		}

		if err := lock.Acquire(); err != nil {
			status := http.StatusInternalServerError
			var held *editlock.HeldByOtherError
			if errors.As(err, &held) {
				status = http.StatusLocked
			}
			writeJSONError(w, status, err.Error())
			return
		}
		next(w, r)
	}
}

// handleEditLock reports the lock state (GET) or ends this machine's editing
// session (DELETE, "Bearbeitung beenden").
func handleEditLock(lock *editlock.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
		case http.MethodDelete:
			if err := lock.Release(); err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		writeEditLockStatus(w, lock)
	}
}

// handleEditLockTakeOver takes the lock from another machine (emergency).
func handleEditLockTakeOver(lock *editlock.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := lock.TakeOver(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		log.Printf("Bearbeitungssperre im Notfall uebernommen")
		writeEditLockStatus(w, lock)
	}
}

func writeEditLockStatus(w http.ResponseWriter, lock *editlock.Manager) {
	status, err := lock.Status()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

// releaseEditLockOnExit waits for Ctrl+C or the console window being closed
// (both arrive as signals on Windows), releases this machine's lock so
// colleagues can edit right away instead of waiting for it to expire, and
// stops the server.
func releaseEditLockOnExit(server *http.Server, lock *editlock.Manager) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals

	if err := lock.Release(); err != nil {
		log.Printf("Bearbeitungssperre konnte beim Beenden nicht freigegeben werden: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Server konnte nicht sauber beendet werden: %v", err)
	}
}

// maintainEditLock renews or releases this machine's lock (see
// editlock.Manager.Maintain) until the process exits.
func maintainEditLock(lock *editlock.Manager) {
	ticker := time.NewTicker(editLockMaintainInterval)
	defer ticker.Stop()
	for range ticker.C {
		if err := lock.Maintain(editLockIdleAfter); err != nil {
			log.Printf("Bearbeitungssperre konnte nicht erneuert werden: %v", err)
		}
	}
}
