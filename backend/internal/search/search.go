package search

import (
	"database/sql"
	"fmt"
	"strings"
	"unicode"
)

// Params are the user-supplied search text and optional equality filters.
type Params struct {
	Text     string
	Customer string
	Type     string
	Tags     []string // documents matching ANY of these tags
}

// Result is one row of a search response, ready for JSON encoding.
type Result struct {
	ID          int64    `json:"id"`
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Customer    string   `json:"customer"`
	Size        int64    `json:"size"`
	ModifiedAt  string   `json:"modifiedAt"`
	Available   bool     `json:"available"`
	Snippet     string   `json:"snippet"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// snippetMarkStart and snippetMarkEnd bracket matched terms inside the
// snippet text returned to the frontend. They're control characters rather
// than HTML tags on purpose: the snippet text comes from indexed document
// content (including email bodies), which is not trusted input, so the
// frontend must render highlighting itself (splitting on these markers)
// instead of ever interpreting snippet text as HTML.
const (
	snippetMarkStart = "\x01"
	snippetMarkEnd   = "\x02"
	// tagSeparator joins a document's tag names in the SQL group_concat so
	// the frontend can split them back out. A control character is used
	// instead of a comma since a user-entered tag name could contain one.
	tagSeparator = "\x1f"
)

const tagsSubquery = `(
	SELECT group_concat(t.name, '` + tagSeparator + `')
	FROM document_tags dt JOIN tags t ON t.id = dt.tag_id
	WHERE dt.document_id = d.id
) AS tags_concat`

// Query searches the documents table. When Text is empty, it falls back to
// a plain metadata listing (newest first) so the customer/type filters also
// work as a browse mode without requiring search terms. When Text is set,
// it runs an FTS5 MATCH over name/customer/type/content, ranked by bm25,
// with a highlighted snippet of the matching content.
func Query(db *sql.DB, p Params) ([]Result, error) {
	matchQuery := buildMatchQuery(p.Text)

	var fromClause, selectExtra string
	// Hidden rows belong to files that are currently missing (see
	// index.removeMissing).
	whereParts := []string{"d.missing_since IS NULL"}
	var args []any

	if matchQuery != "" {
		fromClause = "FROM documents_fts JOIN documents d ON d.id = documents_fts.rowid"
		selectExtra = ", snippet(documents_fts, 3, ?, ?, ' … ', 12) AS snippet, bm25(documents_fts) AS rank"
		args = append(args, snippetMarkStart, snippetMarkEnd)
		whereParts = append(whereParts, "documents_fts MATCH ?")
		args = append(args, matchQuery)
	} else {
		fromClause = "FROM documents d"
		selectExtra = ", NULL AS snippet, 0 AS rank"
	}

	if p.Customer != "" {
		whereParts = append(whereParts, "d.customer = ?")
		args = append(args, p.Customer)
	}
	if p.Type != "" {
		whereParts = append(whereParts, "d.type = ?")
		args = append(args, p.Type)
	}
	if len(p.Tags) > 0 {
		placeholders := make([]string, len(p.Tags))
		for i, tag := range p.Tags {
			placeholders[i] = "?"
			args = append(args, tag)
		}
		whereParts = append(whereParts, fmt.Sprintf(
			`EXISTS (SELECT 1 FROM document_tags dt JOIN tags t ON t.id = dt.tag_id WHERE dt.document_id = d.id AND t.name IN (%s))`,
			strings.Join(placeholders, ","),
		))
	}

	query := "SELECT d.id, d.path, d.name, d.type, d.customer, d.size, d.modified_at, d.available, d.description, " +
		tagsSubquery + selectExtra + " " + fromClause + " WHERE " + strings.Join(whereParts, " AND ")
	if matchQuery != "" {
		query += " ORDER BY rank LIMIT 100"
	} else {
		query += " ORDER BY d.modified_at DESC LIMIT 100"
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []Result
	for rows.Next() {
		var res Result
		var availableInt int
		var description, tagsConcat sql.NullString
		var snippet sql.NullString
		var rank float64
		if err := rows.Scan(
			&res.ID, &res.Path, &res.Name, &res.Type, &res.Customer, &res.Size, &res.ModifiedAt, &availableInt,
			&description, &tagsConcat, &snippet, &rank,
		); err != nil {
			return nil, err
		}
		res.Available = availableInt == 1
		res.Description = description.String
		if tagsConcat.Valid && tagsConcat.String != "" {
			res.Tags = strings.Split(tagsConcat.String, tagSeparator)
		} else {
			res.Tags = []string{}
		}
		if snippet.Valid {
			res.Snippet = snippet.String
		}
		results = append(results, res)
	}
	return results, rows.Err()
}

// buildMatchQuery turns free-text user input into an FTS5 query. It splits
// on every run of non-letter/non-digit characters — the same thing FTS5's
// default tokenizer does to the indexed content — so a query like
// "CH-2024-4711" becomes separate "CH" "2024" "4711" terms instead of one
// token that would never match anything, and query syntax characters FTS5
// would otherwise interpret (quotes, colons, minus, ...) can't leak through.
// Each term gets a trailing "*" for prefix matching, so "Bewill" already
// matches "Bewilligung". Multiple terms are implicitly AND-ed by FTS5.
func buildMatchQuery(text string) string {
	tokens := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(tokens) == 0 {
		return ""
	}
	parts := make([]string, len(tokens))
	for i, token := range tokens {
		parts[i] = token + "*"
	}
	return strings.Join(parts, " ")
}
