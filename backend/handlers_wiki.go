package main

import (
	"database/sql"
	"net/http"

	"customswiki/internal/wiki"
)

// WikiDocumentsFolder holds files attached to Wissensdatenbank-Artikel
// (Zollentscheide, Sitzungsprotokolle, ...) that aren't specific to any one
// customer. It's an ordinary folder under documentsRoot, so the existing
// scanner/upload/FTS pipeline (which groups documents by first-level
// subfolder) handles it with no extra code — it's simply never added to the
// customers table, so it never shows up in the Kunde filter/dropdowns, which
// are populated from that table rather than from raw document folders.
const WikiDocumentsFolder = "Wissensdatenbank"

type wikiArticleInput struct {
	Title    string `json:"title"`
	Category string `json:"category"`
	Content  string `json:"content"`
}

// handleWikiArticles serves the article list (GET) and article creation
// (POST) for the Wissensdatenbank.
func handleWikiArticles(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := wiki.List(database)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if list == nil {
				list = []wiki.Article{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"articles": list})

		case http.MethodPost:
			var body wikiArticleInput
			if !decodeJSON(w, r, &body) {
				return
			}
			created, err := wiki.Create(database, body.Title, body.Category, body.Content)
			if err != nil {
				status := http.StatusInternalServerError
				if err == wiki.ErrTitleRequired {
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

func handleWikiArticleByID(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "Ungueltige Artikel-ID")
		if !ok {
			return
		}

		switch r.Method {
		case http.MethodGet:
			writeWikiArticle(w, database, id)

		case http.MethodPut:
			var body wikiArticleInput
			if !decodeJSON(w, r, &body) {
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
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)

		case http.MethodDelete:
			if err := wiki.Delete(database, id); err != nil {
				status := http.StatusInternalServerError
				if err == wiki.ErrNotFound {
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

		id, ok := pathID(w, r, "Ungueltige Artikel-ID")
		if !ok {
			return
		}

		var body struct {
			DocumentIDs []int64 `json:"documentIds"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}

		if err := wiki.AssignDocuments(database, id, body.DocumentIDs); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeWikiArticle(w, database, id)
	}
}

// writeWikiArticle responds with the article including its linked documents.
func writeWikiArticle(w http.ResponseWriter, database *sql.DB, id int64) {
	article, err := wiki.Get(database, id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if article == nil {
		writeJSONError(w, http.StatusNotFound, "Artikel nicht gefunden")
		return
	}
	writeJSON(w, http.StatusOK, article)
}
