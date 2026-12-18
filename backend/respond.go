package main

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

// writeJSONError responds with {"error": message}, the shape every frontend
// call site reads its error message from.
func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// decodeJSON reads the request body into target. On failure it has already
// answered with 400 and the caller only returns.
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Ungueltige Anfrage")
		return false
	}
	return true
}

// pathID parses the {id} route segment. On failure it has already answered
// with 400 and invalidMessage, and the caller only returns.
func pathID(w http.ResponseWriter, r *http.Request, invalidMessage string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, invalidMessage)
		return 0, false
	}
	return id, true
}
