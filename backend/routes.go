package main

import (
	"database/sql"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"customswiki/internal/publish"
	"customswiki/web"
)

// newRouter wires every API route and the embedded frontend for a server
// listening on addr. Routes that change shared data run inside an editing
// session (requireEditSession).
func newRouter(database *sql.DB, session *editSession, addr, dbPath, appDir string) (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/health", handleHealth(dbPath, appDir))

	mux.HandleFunc("/api/documents/open", handleOpenDocument(database))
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
	mux.HandleFunc("/api/publish/restore", handlePublishRestore(session))
	// Unknown API paths get a JSON 404 instead of falling through to the
	// frontend's index.html below.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusNotFound, "Unbekannte API-Adresse: "+r.URL.Path)
	})

	frontendFS, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return nil, err
	}
	mux.Handle("/", spaHandler(frontendFS))

	return requireOwnOrigin(addr, mux), nil
}

// requireOwnOrigin only lets requests through that address the app itself.
// The server listens on this PC only, but any website open in the browser
// could still send requests to it: changing requests from another page
// (cross-site request forgery) and, via a domain that resolves to
// 127.0.0.1, even reading ones (DNS rebinding). The browser always reports
// the page a request comes from (Origin) and the address it went to (Host),
// and a foreign page can't fake either.
func requireOwnOrigin(addr string, next http.Handler) http.Handler {
	allowedHosts := map[string]bool{addr: true}
	if host, port, err := net.SplitHostPort(addr); err == nil && host == "127.0.0.1" {
		allowedHosts["localhost:"+port] = true
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHosts[r.Host] {
			writeJSONError(w, http.StatusForbidden, "Unerwartete Adresse: "+r.Host)
			return
		}
		// Requests without Origin don't come from a web page's script.
		if origin := r.Header.Get("Origin"); origin != "" && r.Method != http.MethodGet && r.Method != http.MethodHead {
			originURL, err := url.Parse(origin)
			if err != nil || !allowedHosts[originURL.Host] {
				writeJSONError(w, http.StatusForbidden, "Anfrage von fremder Seite abgelehnt")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// handleHealth reports the program version and where this instance keeps
// its data, for the settings page and for support.
func handleHealth(dbPath, appDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":         "ok",
			"service":        "customs-wiki-backend",
			"version":        version,
			"db":             dbPath,
			"sharedDatabase": filepath.Join(appDir, publish.DatabaseFileName),
			"root":           documentsRoot,
			"rootSource":     documentsRootSource,
		})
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
