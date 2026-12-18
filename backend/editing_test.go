package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"customswiki/internal/db"
	"customswiki/internal/editlock"
	"customswiki/internal/publish"
)

func newTestSession(t *testing.T, appDir, user string) *editSession {
	t.Helper()
	workDir := t.TempDir()
	database, err := db.OpenAt(filepath.Join(workDir, "customswiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	session := &editSession{
		lock:      editlock.New(appDir, user, "PC-"+user),
		publisher: publish.New(database, appDir, workDir, user, "PC-"+user),
	}
	t.Cleanup(session.publisher.Stop)
	return session
}

func respondWith(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, status, map[string]bool{"ok": status < 400})
	}
}

func serve(handler http.HandlerFunc, method string) int {
	recorder := httptest.NewRecorder()
	handler(recorder, httptest.NewRequest(method, "/api/tags", nil))
	return recorder.Code
}

func TestRequireEditSession(t *testing.T) {
	appDir := t.TempDir()
	anna := newTestSession(t, appDir, "anna")
	ben := newTestSession(t, appDir, "ben")

	// Reading and unsupported methods neither need nor take the lock.
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		if code := serve(requireEditSession(anna, respondWith(http.StatusOK)), method); code != http.StatusOK {
			t.Fatalf("%s: status %d; want 200", method, code)
		}
	}
	if status, _ := anna.lock.Status(); status.Holder != nil {
		t.Fatal("lock taken by a request that changes nothing")
	}

	// A failed change takes the lock but leaves nothing to publish.
	if code := serve(requireEditSession(anna, respondWith(http.StatusBadRequest)), http.MethodPost); code != http.StatusBadRequest {
		t.Fatalf("status %d; want 400", code)
	}
	if status, _ := anna.publisher.Status(); status.Pending {
		t.Fatal("failed change marked as pending")
	}

	// A successful change is marked for publishing.
	if code := serve(requireEditSession(anna, respondWith(http.StatusCreated)), http.MethodPost); code != http.StatusCreated {
		t.Fatalf("status %d; want 201", code)
	}
	if status, _ := anna.publisher.Status(); !status.Pending {
		t.Fatal("successful change not marked as pending")
	}

	// Meanwhile a colleague can't change anything.
	if code := serve(requireEditSession(ben, respondWith(http.StatusOK)), http.MethodPut); code != http.StatusLocked {
		t.Fatalf("colleague: status %d; want 423", code)
	}

	// Ending the session publishes and frees the lock for the colleague,
	// who then starts from the published state.
	if err := anna.end(); err != nil {
		t.Fatal(err)
	}
	if code := serve(requireEditSession(ben, respondWith(http.StatusOK)), http.MethodPut); code != http.StatusOK {
		t.Fatalf("colleague after end: status %d; want 200", code)
	}
}
