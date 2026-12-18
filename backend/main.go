package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"customswiki/internal/backup"
	"customswiki/internal/config"
	"customswiki/internal/customers"
	"customswiki/internal/db"
	"customswiki/internal/documents"
	"customswiki/internal/editlock"
	"customswiki/internal/index"
	"customswiki/internal/publish"
	"customswiki/internal/search"
	"customswiki/internal/tags"
	"customswiki/internal/wiki"
	"customswiki/web"
)

// documentsRoot is the shared document folder (the synced OneDrive/
// SharePoint library) on this machine, resolved once at startup by
// config.ResolveRoot. Document paths in the database and the API are
// relative to it.
var (
	documentsRoot       string
	documentsRootSource string
)

// WikiDocumentsFolder holds files attached to Wissensdatenbank-Artikel
// (Zollentscheide, Sitzungsprotokolle, ...) that aren't specific to any one
// customer. It's an ordinary folder under documentsRoot, so the existing
// scanner/upload/FTS pipeline (which groups documents by first-level
// subfolder) handles it with no extra code — it's simply never added to the
// customers table, so it never shows up in the Kunde filter/dropdowns, which
// are populated from that table rather than from raw document folders.
const WikiDocumentsFolder = "Wissensdatenbank"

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
	w.Header().Set("Content-Type", "application/json")

	resp := documentsResponse{Root: documentsRoot, Documents: docs}
	if err != nil {
		resp.Error = err.Error()
		w.WriteHeader(http.StatusInternalServerError)
	}
	if docs == nil {
		resp.Documents = []documents.Document{}
	}
	json.NewEncoder(w).Encode(resp)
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
		http.Error(w, "Ungueltige Anfrage: 'path' fehlt", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if err := documents.Open(documentsRoot, body.Path); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	json.NewEncoder(w).Encode(map[string]bool{"opened": true})
}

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
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if status == nil {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "noch keine Indexierung durchgefuehrt"})
		return
	}
	json.NewEncoder(w).Encode(status)
}

// handleCustomers serves the customer list (GET) and customer creation
// (POST) on the same collection route.
func handleCustomers(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			list, err := customers.List(database)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			if list == nil {
				list = []customers.Customer{}
			}
			json.NewEncoder(w).Encode(map[string]any{"customers": list})

		case http.MethodPost:
			var body customers.Input
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
				return
			}
			created, err := customers.Create(database, documentsRoot, body)
			if err != nil {
				status := http.StatusInternalServerError
				if err == customers.ErrNameRequired || err == customers.ErrNameTaken {
					status = http.StatusBadRequest
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(created)

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}

func handleCustomerByID(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Kunden-ID"})
			return
		}

		switch r.Method {
		case http.MethodGet:
			customer, err := customers.Get(database, id)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			if customer == nil {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": "Kunde nicht gefunden"})
				return
			}
			json.NewEncoder(w).Encode(customer)

		case http.MethodPut:
			var body customers.Input
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
				return
			}
			updated, err := customers.Update(database, id, body)
			if err != nil {
				status := http.StatusInternalServerError
				switch err {
				case customers.ErrNameRequired, customers.ErrNameTaken:
					status = http.StatusBadRequest
				case customers.ErrNotFound:
					status = http.StatusNotFound
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(updated)

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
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
		w.Header().Set("Content-Type", "application/json")

		if err := r.ParseMultipartForm(10 << 20); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage: " + err.Error()})
			return
		}

		customerFolder := r.FormValue("customer")
		if customerFolder == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Kunde ist erforderlich"})
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Datei fehlt"})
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
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		index.Run(database, documentsRoot, "upload")

		var documentID int64
		if err := database.QueryRow(`SELECT id FROM documents WHERE path = ?`, path).Scan(&documentID); err != nil {
			log.Printf("Upload: indexierte Dokument-ID fuer %s nicht gefunden: %v", path, err)
		} else {
			if description := strings.TrimSpace(r.FormValue("description")); description != "" {
				if _, err := database.Exec(`UPDATE documents SET description = ? WHERE id = ?`, description, documentID); err != nil {
					log.Printf("Upload: Beschreibung konnte nicht gespeichert werden: %v", err)
				}
			}

			if tagNames := splitTagsInput(r.FormValue("tags")); len(tagNames) > 0 {
				tagIDs, err := tags.EnsureAll(database, tagNames)
				if err != nil {
					log.Printf("Upload: Tags konnten nicht angelegt werden: %v", err)
				} else if err := tags.AssignToDocument(database, documentID, tagIDs); err != nil {
					log.Printf("Upload: Tags konnten nicht zugeordnet werden: %v", err)
				}
			}
		}

		json.NewEncoder(w).Encode(map[string]any{
			"id":         documentID,
			"path":       path,
			"name":       filepath.Base(path),
			"size":       size,
			"modifiedAt": modTime.UTC().Format(time.RFC3339Nano),
			"customer":   customerFolder,
		})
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

// handleTags serves the tag list (GET) and tag creation (POST) — creation
// here is for the "Tags & Kategorien" management page, independent of
// assigning a tag to any particular document.
func handleTags(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			list, err := tags.List(database)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			if list == nil {
				list = []tags.Tag{}
			}
			json.NewEncoder(w).Encode(map[string]any{"tags": list})

		case http.MethodPost:
			var body struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
				return
			}
			created, err := tags.Create(database, body.Name)
			if err != nil {
				status := http.StatusInternalServerError
				if err == tags.ErrNameRequired || err == tags.ErrNameTaken {
					status = http.StatusBadRequest
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(created)

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}

func handleTagByID(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Tag-ID"})
			return
		}

		switch r.Method {
		case http.MethodPut:
			var body struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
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
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(updated)

		case http.MethodDelete:
			if err := tags.Delete(database, id); err != nil {
				status := http.StatusInternalServerError
				if err == tags.ErrNotFound {
					status = http.StatusNotFound
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(map[string]bool{"deleted": true})

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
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
		w.Header().Set("Content-Type", "application/json")

		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Dokument-ID"})
			return
		}

		var body struct {
			Customer    string   `json:"customer"`
			Tags        []string `json:"tags"`
			Description string   `json:"description"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
			return
		}

		var currentPath, currentCustomer string
		err = database.QueryRow(`SELECT path, customer FROM documents WHERE id = ?`, id).Scan(&currentPath, &currentCustomer)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Dokument nicht gefunden"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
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
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			targetPath = newPath
			index.Run(database, documentsRoot, "edit")
		}

		var documentID int64
		if err := database.QueryRow(`SELECT id FROM documents WHERE path = ?`, targetPath).Scan(&documentID); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Dokument nach dem Speichern nicht gefunden: " + err.Error()})
			return
		}

		if _, err := database.Exec(`UPDATE documents SET description = ? WHERE id = ?`, body.Description, documentID); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		tagIDs, err := tags.EnsureAll(database, body.Tags)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		if err := tags.AssignToDocument(database, documentID, tagIDs); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		json.NewEncoder(w).Encode(map[string]any{"id": documentID, "path": targetPath})
	}
}

// handleWikiArticles serves the article list (GET) and article creation
// (POST) for the Wissensdatenbank.
func handleWikiArticles(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			list, err := wiki.List(database)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			if list == nil {
				list = []wiki.Article{}
			}
			json.NewEncoder(w).Encode(map[string]any{"articles": list})

		case http.MethodPost:
			var body struct {
				Title    string `json:"title"`
				Category string `json:"category"`
				Content  string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
				return
			}
			created, err := wiki.Create(database, body.Title, body.Category, body.Content)
			if err != nil {
				status := http.StatusInternalServerError
				if err == wiki.ErrTitleRequired {
					status = http.StatusBadRequest
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(created)

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}

func handleWikiArticleByID(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Artikel-ID"})
			return
		}

		switch r.Method {
		case http.MethodGet:
			article, err := wiki.Get(database, id)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			if article == nil {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": "Artikel nicht gefunden"})
				return
			}
			json.NewEncoder(w).Encode(article)

		case http.MethodPut:
			var body struct {
				Title    string `json:"title"`
				Category string `json:"category"`
				Content  string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
				return
			}
			updated, err := wiki.Update(database, id, body.Title, body.Category, body.Content)
			if err != nil {
				status := http.StatusInternalServerError
				switch err {
				case wiki.ErrTitleRequired:
					status = http.StatusBadRequest
				case wiki.ErrNotFound:
					status = http.StatusNotFound
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(updated)

		case http.MethodDelete:
			if err := wiki.Delete(database, id); err != nil {
				status := http.StatusInternalServerError
				if err == wiki.ErrNotFound {
					status = http.StatusNotFound
				}
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(map[string]bool{"deleted": true})

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}

// handleWikiArticleDocuments replaces which documents are linked to an
// article. The frontend calls this right after a drag-and-drop upload into
// WikiDocumentsFolder, sending the full set of already-linked document IDs
// plus the newly uploaded one (same "replace all" shape as tag assignment).
func handleWikiArticleDocuments(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Artikel-ID"})
			return
		}

		var body struct {
			DocumentIDs []int64 `json:"documentIds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Ungueltige Anfrage"})
			return
		}

		if err := wiki.AssignDocuments(database, id, body.DocumentIDs); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		article, err := wiki.Get(database, id)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		if article == nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Artikel nicht gefunden"})
			return
		}
		json.NewEncoder(w).Encode(article)
	}
}

type searchResponse struct {
	Query   string          `json:"query"`
	Results []search.Result `json:"results"`
	Error   string          `json:"error,omitempty"`
}

func handleSearch(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		var tagFilter []string
		if raw := r.URL.Query().Get("tags"); raw != "" {
			tagFilter = strings.Split(raw, ",")
		}

		q := r.URL.Query().Get("q")
		results, err := search.Query(database, search.Params{
			Text:     q,
			Customer: r.URL.Query().Get("customer"),
			Type:     r.URL.Query().Get("type"),
			Tags:     tagFilter,
		})

		w.Header().Set("Content-Type", "application/json")
		resp := searchResponse{Query: q, Results: results}
		if err != nil {
			resp.Error = err.Error()
			w.WriteHeader(http.StatusInternalServerError)
		}
		if resp.Results == nil {
			resp.Results = []search.Result{}
		}
		json.NewEncoder(w).Encode(resp)
	}
}

type backupsResponse struct {
	Folder   string        `json:"folder"`
	Database string        `json:"database"`
	Keep     int           `json:"keep"`
	Backups  []backup.Info `json:"backups"`
	Created  *backup.Info  `json:"created,omitempty"`
}

// handleBackups lists existing database backups (GET) or creates a new one
// right away (POST, the "Jetzt sichern" button). Both respond with the full
// list so the settings page can simply re-render.
func handleBackups(database *sql.DB, dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		var created *backup.Info
		switch r.Method {
		case http.MethodGet:
		case http.MethodPost:
			info, err := backup.Create(database, dir)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			log.Printf("Manuelles Backup erstellt: %s", info.Name)
			created = &info
		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		list, err := backup.List(dir)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		dbPath, _ := db.Path()
		json.NewEncoder(w).Encode(backupsResponse{
			Folder:   dir,
			Database: dbPath,
			Keep:     backup.Keep,
			Backups:  list,
			Created:  created,
		})
	}
}

// handleOpenBackupFolder opens the backup folder in Windows Explorer.
func handleOpenBackupFolder(dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		// explorer.exe returns exit code 1 even on success, so only a
		// failure to launch it at all counts as an error.
		if err := exec.Command("explorer", dir).Start(); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}

func main() {
	database, err := db.Open()
	if err != nil {
		log.Fatalf("Datenbank konnte nicht initialisiert werden: %v", err)
	}
	defer database.Close()

	dbPath, _ := db.Path()
	log.Printf("SQLite-Datenbank bereit: %s", dbPath)

	documentsRoot, documentsRootSource = config.ResolveRoot()
	log.Printf("Dokumentenordner: %s (%s)", documentsRoot, documentsRootSource)

	if migrated, err := index.MigrateAbsolutePaths(database, documentsRoot); err != nil {
		log.Printf("Umstellung auf relative Pfade fehlgeschlagen: %v", err)
	} else if migrated > 0 {
		log.Printf("%d Dokumentpfade auf relative Pfade umgestellt", migrated)
	}

	if err := os.MkdirAll(filepath.Join(documentsRoot, WikiDocumentsFolder), 0o755); err != nil {
		log.Printf("Wissensdatenbank-Ordner konnte nicht erstellt werden: %v", err)
	}

	appDir := filepath.Join(documentsRoot, config.AppFolderName)
	userName, machine := editlock.CurrentIdentity()
	session := &editSession{
		lock:      editlock.New(appDir, userName, machine),
		publisher: publish.New(database, appDir, filepath.Dir(dbPath), userName, machine),
	}
	if err := session.publisher.ScheduleIfPending(); err != nil {
		log.Printf("Unveroeffentlichte Aenderungen konnten nicht geprueft werden: %v", err)
	}
	go session.maintain()

	// Adopting before the first scan means the scan only has to index files
	// the published state doesn't know yet.
	session.refresh()
	if result, err := index.Run(database, documentsRoot, "startup"); err != nil {
		log.Printf("Initiale Indexierung fehlgeschlagen: %v", err)
	} else {
		log.Printf(
			"Initiale Indexierung abgeschlossen: %d gescannt, %d indexiert, %d unveraendert, %d uebersprungen, %d Fehler, %d entfernt (%s)",
			result.Scanned, result.Indexed, result.Unchanged, result.Skipped, result.Errors, result.Deleted, result.Duration,
		)
	}

	// Picks up the newest published state and changes in the synced folder
	// (new/edited/deleted files) without requiring a manual reindex or app
	// restart. A fixed interval is simpler and more robust than
	// filesystem-watching a cloud-synced (OneDrive Files-On-Demand) folder,
	// which can behave unpredictably.
	const scheduledScanInterval = 2 * time.Minute
	go func() {
		ticker := time.NewTicker(scheduledScanInterval)
		defer ticker.Stop()
		for range ticker.C {
			session.refresh()
			result, err := index.Run(database, documentsRoot, "scheduled")
			if err != nil {
				log.Printf("Geplante Indexierung fehlgeschlagen: %v", err)
				continue
			}
			if result.Indexed > 0 || result.Deleted > 0 || result.Errors > 0 {
				log.Printf(
					"Geplante Indexierung: %d gescannt, %d indexiert, %d unveraendert, %d uebersprungen, %d Fehler, %d entfernt (%s)",
					result.Scanned, result.Indexed, result.Unchanged, result.Skipped, result.Errors, result.Deleted, result.Duration,
				)
			}
		}
	}()

	// Automatic daily backup: checked at startup and then hourly, so it also
	// happens when the app simply stays open for days. A backup is only
	// created if the newest one is older than backupMaxAge.
	const backupMaxAge = 24 * time.Hour
	backupDir := backup.Dir(documentsRoot)
	runAutoBackup := func() {
		created, err := backup.EnsureRecent(database, backupDir, backupMaxAge)
		if err != nil {
			log.Printf("Automatisches Backup fehlgeschlagen: %v", err)
		} else if created {
			log.Printf("Automatisches Backup erstellt in %s", backupDir)
		}
	}
	go func() {
		runAutoBackup()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			runAutoBackup()
		}
	}()

	mux := http.NewServeMux()

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":     "ok",
			"service":    "customs-wiki-backend",
			"db":         dbPath,
			"root":       documentsRoot,
			"rootSource": documentsRootSource,
		})
	})

	mux.HandleFunc("/api/documents", handleListDocuments)
	mux.HandleFunc("/api/documents/open", handleOpenDocument)
	mux.HandleFunc("/api/index/run", handleRunIndex(database, session))
	mux.HandleFunc("/api/index/status", handleIndexStatus(database))
	mux.HandleFunc("/api/search", handleSearch(database))
	mux.HandleFunc("/api/customers", requireEditSession(session, handleCustomers(database)))
	mux.HandleFunc("/api/customers/{id}", requireEditSession(session, handleCustomerByID(database)))
	mux.HandleFunc("/api/documents/upload", requireEditSession(session, handleUploadDocument(database)))
	mux.HandleFunc("/api/documents/{id}", requireEditSession(session, handleDocumentByID(database)))
	mux.HandleFunc("/api/tags", requireEditSession(session, handleTags(database)))
	mux.HandleFunc("/api/tags/{id}", requireEditSession(session, handleTagByID(database)))
	mux.HandleFunc("/api/wiki", requireEditSession(session, handleWikiArticles(database)))
	mux.HandleFunc("/api/wiki/{id}", requireEditSession(session, handleWikiArticleByID(database)))
	mux.HandleFunc("/api/wiki/{id}/documents", requireEditSession(session, handleWikiArticleDocuments(database)))
	mux.HandleFunc("/api/edit-lock", handleEditLock(session))
	mux.HandleFunc("/api/edit-lock/takeover", handleEditLockTakeOver(session))
	mux.HandleFunc("/api/publish", handlePublishStatus(session))
	mux.HandleFunc("/api/publish/force", handlePublishForce(session))
	mux.HandleFunc("/api/publish/discard", handlePublishDiscard(session))
	mux.HandleFunc("/api/backups", handleBackups(database, backupDir))
	mux.HandleFunc("/api/backups/open-folder", handleOpenBackupFolder(backupDir))

	frontendFS, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatalf("Eingebettetes Frontend konnte nicht geladen werden: %v", err)
	}
	mux.Handle("/", spaHandler(frontendFS))

	addr := "127.0.0.1:8090"
	if override := os.Getenv("CUSTOMSWIKI_ADDR"); override != "" {
		addr = override
	}
	url := "http://" + addr

	if os.Getenv("CUSTOMSWIKI_NO_BROWSER") == "" {
		go func() {
			time.Sleep(200 * time.Millisecond)
			openBrowser(url)
		}()
	}

	server := &http.Server{Addr: addr, Handler: mux}
	go session.endOnExit(server)

	log.Printf("Customs Wiki laeuft auf %s", url)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// spaHandler serves the embedded frontend build. Requests for a path that
// doesn't match an actual built file (e.g. "/kunden/3", a React Router
// route) fall back to index.html so the client-side router can handle it —
// without this, reloading the browser on any route but "/" would 404.
func spaHandler(fsys fs.FS) http.HandlerFunc {
	fileServer := http.FileServer(http.FS(fsys))
	return func(w http.ResponseWriter, r *http.Request) {
		requestPath := strings.TrimPrefix(r.URL.Path, "/")
		if requestPath == "" {
			requestPath = "index.html"
		}
		if _, err := fs.Stat(fsys, requestPath); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	}
}

// openBrowser launches the OS default browser at url, the same approach
// internal/documents.Open uses to open documents with their default app.
func openBrowser(url string) {
	if err := exec.Command("cmd", "/C", "start", "", url).Start(); err != nil {
		log.Printf("Browser konnte nicht automatisch geoeffnet werden: %v", err)
	}
}
