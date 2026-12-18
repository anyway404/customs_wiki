package main

import (
	"log"
	"net/http"
)

// handleEditLock reports the lock state (GET) or ends this machine's editing
// session (DELETE, "Bearbeitung beenden"), publishing outstanding changes.
func handleEditLock(session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
		case http.MethodDelete:
			if err := session.end(); err != nil {
				writeJSONError(w, editErrorStatus(err), err.Error())
				return
			}
		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		writeEditLockStatus(w, session)
	}
}

// handleEditLockTakeOver takes the lock from another machine (emergency) and
// adopts the newest published state, so editing continues from the previous
// holder's last publication.
func handleEditLockTakeOver(session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := session.lock.TakeOver(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		log.Printf("Bearbeitungssperre im Notfall uebernommen")

		if err := session.publisher.PrepareForEditing(); err != nil {
			writeJSONError(w, editErrorStatus(err), err.Error())
			return
		}
		writeEditLockStatus(w, session)
	}
}

func writeEditLockStatus(w http.ResponseWriter, session *editSession) {
	status, err := session.lock.Status()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}
