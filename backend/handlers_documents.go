package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"customswiki/internal/documents"
	"customswiki/internal/index"
	"customswiki/internal/tags"
)

type documentsResponse struct {
	Root      string               `json:"root"`
	Documents []documents.Document `json:"documents"`
	Error     string               `json:"error,omitempty"`
}

func handleListDocuments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	docs, err := documents.ScanFolder(documentsRoot)
	resp := documentsResponse{Root: documentsRoot, Documents: docs}
	status := http.StatusOK
	if err != nil {
		resp.Error = err.Error()
		status = http.StatusInternalServerError
	}
	if docs == nil {
		resp.Documents = []documents.Document{}
	}
	writeJSON(w, status, resp)
}

func handleOpenDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		writeJSONError(w, http.StatusBadRequest, "Ungueltige Anfrage: 'path' fehlt")
		return
	}

	if err := documents.Open(documentsRoot, body.Path); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"opened": true})
}

// handleUploadDocument accepts a multipart file upload, assigns it to a
// customer folder, immediately reindexes it (so it's searchable right
// away), and attaches the optional description/tags submitted alongside it.
func handleUploadDocument(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeJSONError(w, http.StatusBadRequest, "Ungueltige Anfrage: "+err.Error())
			return
		}

		customerFolder := r.FormValue("customer")
		if customerFolder == "" {
			writeJSONError(w, http.StatusBadRequest, "Kunde ist erforderlich")
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "Datei fehlt")
			return
		}
		defer file.Close()

		path, size, modTime, err := documents.SaveUpload(documentsRoot, customerFolder, header.Filename, file)
		if err != nil {
			status := http.StatusInternalServerError
			switch err {
			case documents.ErrUnsupportedExtension, documents.ErrFileTooLarge, documents.ErrInvalidFilename:
				status = http.StatusBadRequest
			case documents.ErrAlreadyExists:
				status = http.StatusConflict
			case documents.ErrCustomerFolderMissing:
				status = http.StatusNotFound
			}
			writeJSONError(w, status, err.Error())
			return
		}

		index.Run(database, documentsRoot, "upload")

		var documentID int64
		if err := database.QueryRow(`SELECT id FROM documents WHERE path = ?`, path).Scan(&documentID); err != nil {
			log.Printf("Upload: indexierte Dokument-ID fuer %s nicht gefunden: %v", path, err)
		} else {
			saveUploadDetails(database, documentID, r.FormValue("description"), r.FormValue("tags"))
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"id":         documentID,
			"path":       path,
			"name":       filepath.Base(path),
			"size":       size,
			"modifiedAt": modTime.UTC().Format(time.RFC3339Nano),
			"customer":   customerFolder,
		})
	}
}

// saveUploadDetails stores the description and tags sent with an upload.
// The file itself is already saved, so failures are only logged.
func saveUploadDetails(database *sql.DB, documentID int64, description, tagsInput string) {
	if description = strings.TrimSpace(description); description != "" {
		if _, err := database.Exec(`UPDATE documents SET description = ? WHERE id = ?`, description, documentID); err != nil {
			log.Printf("Upload: Beschreibung konnte nicht gespeichert werden: %v", err)
		}
	}

	tagNames := splitTagsInput(tagsInput)
	if len(tagNames) == 0 {
		return
	}
	tagIDs, err := tags.EnsureAll(database, tagNames)
	if err != nil {
		log.Printf("Upload: Tags konnten nicht angelegt werden: %v", err)
		return
	}
	if err := tags.AssignToDocument(database, documentID, tagIDs); err != nil {
		log.Printf("Upload: Tags konnten nicht zugeordnet werden: %v", err)
	}
}

func splitTagsInput(raw string) []string {
	var names []string
	for _, part := range strings.Split(raw, ",") {
		if name := tags.Normalize(part); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// handleDocumentByID edits an already-indexed document's customer
// assignment, tags, and description. Reassigning the customer actually
// moves the file on disk (see documents.MoveToCustomer) — a document's
// customer is derived from its folder at scan time, so a database-only
// change would be silently undone by the next reindex.
func handleDocumentByID(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		id, ok := pathID(w, r, "Ungueltige Dokument-ID")
		if !ok {
			return
		}

		var body struct {
			Customer    string   `json:"customer"`
			Tags        []string `json:"tags"`
			Description string   `json:"description"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}

		var currentPath, currentCustomer string
		err := database.QueryRow(`SELECT path, customer FROM documents WHERE id = ?`, id).Scan(&currentPath, &currentCustomer)
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusNotFound, "Dokument nicht gefunden")
			return
		}
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		targetPath := currentPath
		if body.Customer != "" && body.Customer != currentCustomer {
			newPath, err := documents.MoveToCustomer(documentsRoot, currentPath, body.Customer)
			if err != nil {
				status := http.StatusInternalServerError
				switch err {
				case documents.ErrCustomerFolderMissing:
					status = http.StatusNotFound
				case documents.ErrDestinationExists:
					status = http.StatusConflict
				}
				writeJSONError(w, status, err.Error())
				return
			}
			targetPath = newPath
			index.Run(database, documentsRoot, "edit")
		}

		var documentID int64
		if err := database.QueryRow(`SELECT id FROM documents WHERE path = ?`, targetPath).Scan(&documentID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Dokument nach dem Speichern nicht gefunden: "+err.Error())
			return
		}

		if _, err := database.Exec(`UPDATE documents SET description = ? WHERE id = ?`, body.Description, documentID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		tagIDs, err := tags.EnsureAll(database, body.Tags)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := tags.AssignToDocument(database, documentID, tagIDs); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{"id": documentID, "path": targetPath})
	}
}
