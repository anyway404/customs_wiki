package main

import (
	"database/sql"
	"net/http"

	"customswiki/internal/index"
)

// handleRunIndex adopts a newer published state, triggers a manual reindex
// and responds with the resulting status (same shape as handleIndexStatus),
// so the frontend can show the outcome right after the user clicks "Neu
// indexieren" or "Ordner neu einlesen".
func handleRunIndex(database *sql.DB, session *editSession) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		session.refresh()
		index.Run(database, documentsRoot, "manual")
		writeIndexStatus(w, database)
	}
}

// handleIndexStatus returns the most recent indexing run (startup, manual,
// or scheduled), so the status bar can show real state on page load without
// triggering a new scan.
func handleIndexStatus(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		writeIndexStatus(w, database)
	}
}

func writeIndexStatus(w http.ResponseWriter, database *sql.DB) {
	status, err := index.LatestStatus(database)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if status == nil {
		writeJSONError(w, http.StatusNotFound, "noch keine Indexierung durchgefuehrt")
		return
	}
	writeJSON(w, http.StatusOK, status)
}
