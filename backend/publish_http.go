package main

import (
	"log"
	"net/http"
)

// handlePublishStatus reports the publishing state for the status banner.
func handlePublishStatus(session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		writePublishStatus(w, session)
	}
}

// handlePublishForce publishes the local state even though someone else
// published in the meantime (conflict resolution: "my state wins"). It needs
// the edit lock, so it can't overwrite a colleague who is editing right now.
func handlePublishForce(session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := session.lock.Acquire(); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
		if err := session.publisher.Publish(true); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
		log.Printf("Konflikt aufgeloest: lokaler Stand trotzdem veroeffentlicht")
		writePublishStatus(w, session)
	}
}

// handlePublishDiscard replaces the local state with the published one
// (conflict resolution: "the published state wins").
func handlePublishDiscard(session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := session.publisher.DiscardLocalChanges(); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
		log.Printf("Konflikt aufgeloest: lokale Aenderungen verworfen, veroeffentlichter Stand uebernommen")
		writePublishStatus(w, session)
	}
}

// maxRestoreSize caps the uploaded database for a restore. The database
// mostly holds extracted document text and stays far below this.
const maxRestoreSize = 1 << 30

// handlePublishRestore makes an uploaded earlier version of the published
// database the current state for everyone (see publish.Publisher.Restore).
// Like any edit it needs the edit lock.
func handlePublishRestore(session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxRestoreSize)
		file, _, err := r.FormFile("file")
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "Datei fehlt oder ist zu gross")
			return
		}
		defer file.Close()

		if err := session.lock.Acquire(); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
		if err := session.publisher.Restore(file); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
		writePublishStatus(w, session)
	}
}

func writePublishStatus(w http.ResponseWriter, session *editSession) {
	status, err := session.publisher.Status()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}
