package wiki

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"customswiki/internal/db"
)

// tagSeparator matches the one used in internal/search for the same reason:
// a control character can't appear in a user-entered tag name, unlike a comma.
const tagSeparator = "\x1f"

// Article is a Wissensdatenbank entry, ready for JSON encoding.
type Article struct {
	ID            int64            `json:"id"`
	Title         string           `json:"title"`
	Category      string           `json:"category"`
	Content       string           `json:"content"`
	CreatedAt     string           `json:"createdAt"`
	UpdatedAt     string           `json:"updatedAt"`
	DocumentCount int              `json:"documentCount"`
	Documents     []LinkedDocument `json:"documents,omitempty"`
}

// LinkedDocument is a document attached to an article (e.g. a Zollentscheid
// or a Sitzungsprotokoll uploaded via drag-and-drop on the article page).
// These are ordinary rows in the documents table, found via
// internal/documents.ScanFolder like any other file — they just live in a
// non-customer folder and are linked here through wiki_article_documents
// instead of through a customer folder.
type LinkedDocument struct {
	ID          int64    `json:"id"`
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Size        int64    `json:"size"`
	ModifiedAt  string   `json:"modifiedAt"`
	Available   bool     `json:"available"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

var (
	ErrTitleRequired = errors.New("Titel ist erforderlich")
	ErrNotFound      = errors.New("Artikel nicht gefunden")
)

const listSelect = `
	SELECT a.id, a.title, a.category, a.content, a.created_at, a.updated_at,
	       (SELECT COUNT(*) FROM wiki_article_documents ad JOIN documents d ON d.id = ad.document_id WHERE ad.article_id = a.id AND d.missing_since IS NULL) AS document_count
	FROM wiki_articles a
`

// List returns every article, most recently updated first.
func List(db *sql.DB) ([]Article, error) {
	rows, err := db.Query(listSelect + " ORDER BY a.updated_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanArticles(rows)
}

// Get returns one article by ID, including its linked documents, or nil if
// it doesn't exist.
func Get(db *sql.DB, id int64) (*Article, error) {
	rows, err := db.Query(listSelect+" WHERE a.id = ?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results, err := scanArticles(rows)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}

	article := results[0]
	docs, err := linkedDocuments(db, id)
	if err != nil {
		return nil, err
	}
	article.Documents = docs
	return &article, nil
}

func scanArticles(rows *sql.Rows) ([]Article, error) {
	var results []Article
	for rows.Next() {
		var a Article
		if err := rows.Scan(&a.ID, &a.Title, &a.Category, &a.Content, &a.CreatedAt, &a.UpdatedAt, &a.DocumentCount); err != nil {
			return nil, err
		}
		results = append(results, a)
	}
	return results, rows.Err()
}

// Create adds a new article with no documents attached yet.
func Create(db *sql.DB, title, category, content string) (Article, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Article{}, ErrTitleRequired
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := db.Exec(
		`INSERT INTO wiki_articles (title, category, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		title, category, content, now, now,
	)
	if err != nil {
		return Article{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Article{}, err
	}

	return Article{ID: id, Title: title, Category: category, Content: content, CreatedAt: now, UpdatedAt: now}, nil
}

// Update edits an article's title/category/content; its linked documents are
// untouched (see AssignDocuments for that).
func Update(db *sql.DB, id int64, title, category, content string) (Article, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Article{}, ErrTitleRequired
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := db.Exec(
		`UPDATE wiki_articles SET title = ?, category = ?, content = ?, updated_at = ? WHERE id = ?`,
		title, category, content, now, id,
	)
	if err != nil {
		return Article{}, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return Article{}, err
	}
	if rowsAffected == 0 {
		return Article{}, ErrNotFound
	}

	updated, err := Get(db, id)
	if err != nil {
		return Article{}, err
	}
	return *updated, nil
}

// Delete removes an article; ON DELETE CASCADE removes its
// wiki_article_documents rows too. The linked documents themselves (and
// their files on disk) are untouched — only the link is deleted.
func Delete(db *sql.DB, id int64) error {
	result, err := db.Exec(`DELETE FROM wiki_articles WHERE id = ?`, id)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// AssignDocuments replaces articleID's links to visible documents with
// exactly documentIDs, completely or not at all. Links to hidden documents
// (file currently missing) are kept: the user can't see them, so leaving
// them out of documentIDs doesn't mean removing them, and they come back
// with the file.
func AssignDocuments(database *sql.DB, articleID int64, documentIDs []int64) error {
	return db.InTx(database, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`
			DELETE FROM wiki_article_documents
			WHERE article_id = ?
			  AND document_id IN (SELECT id FROM documents WHERE missing_since IS NULL)
		`, articleID); err != nil {
			return err
		}
		for _, documentID := range documentIDs {
			if _, err := tx.Exec(
				`INSERT OR IGNORE INTO wiki_article_documents (article_id, document_id) VALUES (?, ?)`, articleID, documentID,
			); err != nil {
				return err
			}
		}
		return nil
	})
}

const linkedDocumentsSelect = `
	SELECT d.id, d.path, d.name, d.type, d.size, d.modified_at, d.available, d.description,
	       (
	           SELECT group_concat(t.name, '` + tagSeparator + `')
	           FROM document_tags dt JOIN tags t ON t.id = dt.tag_id
	           WHERE dt.document_id = d.id
	       ) AS tags_concat
	FROM wiki_article_documents ad
	JOIN documents d ON d.id = ad.document_id
	WHERE ad.article_id = ? AND d.missing_since IS NULL
	ORDER BY d.modified_at DESC
`

func linkedDocuments(db *sql.DB, articleID int64) ([]LinkedDocument, error) {
	rows, err := db.Query(linkedDocumentsSelect, articleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []LinkedDocument
	for rows.Next() {
		var doc LinkedDocument
		var availableInt int
		var description, tagsConcat sql.NullString
		if err := rows.Scan(
			&doc.ID, &doc.Path, &doc.Name, &doc.Type, &doc.Size, &doc.ModifiedAt, &availableInt, &description, &tagsConcat,
		); err != nil {
			return nil, err
		}
		doc.Available = availableInt == 1
		doc.Description = description.String
		if tagsConcat.Valid && tagsConcat.String != "" {
			doc.Tags = strings.Split(tagsConcat.String, tagSeparator)
		} else {
			doc.Tags = []string{}
		}
		results = append(results, doc)
	}
	return results, rows.Err()
}
