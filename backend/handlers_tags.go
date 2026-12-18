package main

import (
	"database/sql"
	"net/http"

	"customswiki/internal/tags"
)

type tagNameInput struct {
	Name string `json:"name"`
}

// handleTags serves the tag list (GET) and tag creation (POST) — creation
// here is for the "Tags & Kategorien" management page, independent of
// assigning a tag to any particular document.
func handleTags(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := tags.List(database)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if list == nil {
				list = []tags.Tag{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"tags": list})

		case http.MethodPost:
			var body tagNameInput
			if !decodeJSON(w, r, &body) {
				return
			}
			created, err := tags.Create(database, body.Name)
			if err != nil {
				status := http.StatusInternalServerError
				if err == tags.ErrNameRequired || err == tags.ErrNameTaken {
					status = http.StatusBadRequest
				}
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, created)

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}

func handleTagByID(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "Ungueltige Tag-ID")
		if !ok {
			return
		}

		switch r.Method {
		case http.MethodPut:
			var body tagNameInput
			if !decodeJSON(w, r, &body) {
				return
			}
			updated, err := tags.Rename(database, id, body.Name)
			if err != nil {
				status := http.StatusInternalServerError
				switch err {
				case tags.ErrNameRequired, tags.ErrNameTaken:
					status = http.StatusBadRequest
				case tags.ErrNotFound:
					status = http.StatusNotFound
				}
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)

		case http.MethodDelete:
			if err := tags.Delete(database, id); err != nil {
				status := http.StatusInternalServerError
				if err == tags.ErrNotFound {
					status = http.StatusNotFound
				}
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}
