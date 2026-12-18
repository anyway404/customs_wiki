package publish

import (
	"database/sql"
	"errors"
)

const (
	stateKeyVersion = "published_version"
	stateKeyPending = "pending_changes"
)

// localState is what a database copy knows about its relation to the
// published database.
type localState struct {
	// version is the published version this copy is based on ("" = never
	// published or adopted).
	version string
	// pending means this copy holds changes that were not published yet.
	pending bool
}

func loadState(database *sql.DB) (localState, error) {
	version, err := readStateValue(database, stateKeyVersion)
	if err != nil {
		return localState{}, err
	}
	pending, err := readStateValue(database, stateKeyPending)
	if err != nil {
		return localState{}, err
	}

	state := localState{version: version, pending: pending == "1"}
	if state.version == "" && !state.pending {
		// A database from before publishing existed has never been
		// published. If it holds anything a person entered, treat that as
		// unpublished, so it is never silently replaced by a colleague's
		// (possibly empty) published state during the rollout.
		hasData, err := hasUserData(database)
		if err != nil {
			return localState{}, err
		}
		state.pending = hasData
	}
	return state, nil
}

func saveState(database *sql.DB, state localState) error {
	pending := "0"
	if state.pending {
		pending = "1"
	}
	_, err := database.Exec(
		`INSERT INTO sync_state (key, value) VALUES (?, ?), (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		stateKeyVersion, state.version, stateKeyPending, pending,
	)
	return err
}

func markPending(database *sql.DB) error {
	_, err := database.Exec(
		`INSERT INTO sync_state (key, value) VALUES (?, '1')
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		stateKeyPending,
	)
	return err
}

func readStateValue(database *sql.DB, key string) (string, error) {
	var value string
	err := database.QueryRow(`SELECT value FROM sync_state WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// hasUserData reports whether the database holds anything entered by a
// person, as opposed to what indexing the document folder produces.
func hasUserData(database *sql.DB) (bool, error) {
	var exists bool
	err := database.QueryRow(`SELECT
		EXISTS (SELECT 1 FROM customers) OR
		EXISTS (SELECT 1 FROM tags) OR
		EXISTS (SELECT 1 FROM wiki_articles) OR
		EXISTS (SELECT 1 FROM documents WHERE description IS NOT NULL AND description <> '')`,
	).Scan(&exists)
	return exists, err
}
