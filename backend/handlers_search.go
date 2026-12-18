package main

import (
	"database/sql"
	"net/http"
	"strings"

	"customswiki/internal/search"
)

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

		resp := searchResponse{Query: q, Results: results}
		status := http.StatusOK
		if err != nil {
			resp.Error = err.Error()
			status = http.StatusInternalServerError
		}
		if resp.Results == nil {
			resp.Results = []search.Result{}
		}
		writeJSON(w, status, resp)
	}
}
