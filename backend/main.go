package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"customswiki/internal/config"
	"customswiki/internal/db"
	"customswiki/internal/editlock"
	"customswiki/internal/index"
	"customswiki/internal/publish"
)

// documentsRoot is the shared document folder (the synced OneDrive/
// SharePoint library) on this machine, resolved once at startup by
// config.ResolveRoot. Document paths in the database and the API are
// relative to it.
var (
	documentsRoot       string
	documentsRootSource string
)

// version is set at build time by build.ps1 (-ldflags "-X main.version=...").
var version = "dev"

// scheduledScanInterval is how often the newest published state and changes
// in the synced folder (new/edited/deleted files) are picked up without a
// manual reindex or restart. A fixed interval is simpler and more robust
// than filesystem-watching a cloud-synced (OneDrive Files-On-Demand)
// folder, which can behave unpredictably.
const scheduledScanInterval = 2 * time.Minute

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
	go runScheduledScans(database, session)

	addr := "127.0.0.1:8090"
	if override := os.Getenv("CUSTOMSWIKI_ADDR"); override != "" {
		addr = override
	}
	url := "http://" + addr

	router, err := newRouter(database, session, addr, dbPath, appDir)
	if err != nil {
		log.Fatalf("Eingebettetes Frontend konnte nicht geladen werden: %v", err)
	}

	if os.Getenv("CUSTOMSWIKI_NO_BROWSER") == "" {
		go func() {
			time.Sleep(200 * time.Millisecond)
			openBrowser(url)
		}()
	}

	server := &http.Server{Addr: addr, Handler: router}
	go session.endOnExit(server)

	log.Printf("Customs Wiki %s laeuft auf %s", version, url)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func runScheduledScans(database *sql.DB, session *editSession) {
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
}

// openBrowser launches the OS default browser at url, the same approach
// internal/documents.Open uses to open documents with their default app.
func openBrowser(url string) {
	if err := exec.Command("cmd", "/C", "start", "", url).Start(); err != nil {
		log.Printf("Browser konnte nicht automatisch geoeffnet werden: %v", err)
	}
}
