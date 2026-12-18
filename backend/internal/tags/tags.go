package tags

import (
	"database/sql"
	"errors"
	"strings"

	"customswiki/internal/db"
)

// Tag is a reusable label that can be attached to documents.
type Tag struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	DocumentCount int    `json:"documentCount"`
}

var (
	ErrNameRequired = errors.New("Name ist erforderlich")
	ErrNameTaken    = errors.New("Ein Tag mit diesem Namen existiert bereits")
	ErrNotFound     = errors.New("Tag nicht gefunden")
)

// Normalize trims whitespace and collapses internal whitespace, used
// consistently whenever tag names are compared/stored so "VOC", " VOC ",
// and "VOC  " are treated as the same tag.
func Normalize(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

// EnsureAll makes sure every name in names exists in the tags table
// (creating missing ones) and returns their IDs. Empty and duplicate names
// are skipped.
func EnsureAll(db *sql.DB, names []string) ([]int64, error) {
	seen := make(map[string]bool, len(names))
	var ids []int64
	for _, raw := range names {
		name := Normalize(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true

		id, err := ensureOne(db, name)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func ensureOne(db *sql.DB, name string) (int64, error) {
	if _, err := db.Exec(`INSERT OR IGNORE INTO tags (name) VALUES (?)`, name); err != nil {
		return 0, err
	}
	var id int64
	if err := db.QueryRow(`SELECT id FROM tags WHERE name = ?`, name).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// Create adds a new tag with no documents attached yet — used by the
// "Tags & Kategorien" management page, as opposed to EnsureAll which is
// used when tags are assigned to a document inline.
func Create(db *sql.DB, name string) (Tag, error) {
	normalized := Normalize(name)
	if normalized == "" {
		return Tag{}, ErrNameRequired
	}

	result, err := db.Exec(`INSERT INTO tags (name) VALUES (?)`, normalized)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return Tag{}, ErrNameTaken
		}
		return Tag{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Tag{}, err
	}
	return Tag{ID: id, Name: normalized}, nil
}

// Rename changes a tag's name; every document already tagged with it keeps
// the association since it points at the (unchanged) tag ID.
func Rename(db *sql.DB, id int64, name string) (Tag, error) {
	normalized := Normalize(name)
	if normalized == "" {
		return Tag{}, ErrNameRequired
	}

	result, err := db.Exec(`UPDATE tags SET name = ? WHERE id = ?`, normalized, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return Tag{}, ErrNameTaken
		}
		return Tag{}, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return Tag{}, err
	}
	if rowsAffected == 0 {
		return Tag{}, ErrNotFound
	}
	return Tag{ID: id, Name: normalized}, nil
}

// Delete removes a tag; ON DELETE CASCADE removes its document_tags rows
// too, so documents simply lose that one tag.
func Delete(db *sql.DB, id int64) error {
	result, err := db.Exec(`DELETE FROM tags WHERE id = ?`, id)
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

// AssignToDocument replaces documentID's tag associations with exactly
// tagIDs, completely or not at all.
func AssignToDocument(database *sql.DB, documentID int64, tagIDs []int64) error {
	return db.InTx(database, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM document_tags WHERE document_id = ?`, documentID); err != nil {
			return err
		}
		for _, tagID := range tagIDs {
			if _, err := tx.Exec(
				`INSERT OR IGNORE INTO document_tags (document_id, tag_id) VALUES (?, ?)`, documentID, tagID,
			); err != nil {
				return err
			}
		}
		return nil
	})
}

// List returns every known tag, alphabetically, with how many documents
// currently carry it.
func List(db *sql.DB) ([]Tag, error) {
	rows, err := db.Query(`
		SELECT t.id, t.name, (SELECT COUNT(*) FROM document_tags dt JOIN documents d ON d.id = dt.document_id WHERE dt.tag_id = t.id AND d.missing_since IS NULL) AS document_count
		FROM tags t
		ORDER BY t.name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.DocumentCount); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}
