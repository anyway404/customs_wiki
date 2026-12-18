package main

import (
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
// published in the meantime (see editSession.forcePublish).
func handlePublishForce(session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := session.forcePublish(); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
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
		if err := session.discard(); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
		writePublishStatus(w, session)
	}
}

// maxRestoreSize caps the uploaded database for a restore. The database
// mostly holds extracted document text and stays far below this.
const maxRestoreSize = 1 << 30

// handlePublishRestore makes an uploaded earlier version of the published
// database the current state for everyone (see publish.Publisher.Restore).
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

		if err := session.restore(file); err != nil {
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
