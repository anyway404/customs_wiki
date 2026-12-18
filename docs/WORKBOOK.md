# Workbook

Aktueller Stand und Begründungen. Kein Verlauf: Was erledigt oder überholt ist,
wird gelöscht. Der Verlauf steht in der Git-Historie.

## Aufteilung: was wo passiert

```
customs wiki/
├── backend/              Go-Server
│   ├── main.go           Programmstart
│   ├── routes.go         welche URL zu welchem Handler geht
│   ├── handlers_*.go     die HTTP-Handler, nach Bereich getrennt
│   ├── editing.go        Bearbeitungssitzung (Sperre + Veröffentlichen)
│   ├── respond.go        JSON-Antwort-Helfer
│   ├── internal/         die eigentliche Logik, ein Paket pro Thema
│   │   ├── config, db, documents, extract, index, search
│   │   ├── customers, tags, wiki
│   │   └── editlock, publish
│   └── web/              bettet den Frontend-Build in die EXE ein
├── frontend/             React/Vite
│   └── src/  api.js, utils/, constants/, components/<bereich>/, pages/
├── docs/                 WORKBOOK.md, Design-Referenz
├── build.ps1             baut alles zu release\customswiki.exe
└── README.md
```

## Aktueller Stand

- Branch `feature/onedrive-umbau`: Umbau auf Betrieb über einen gemeinsamen
  OneDrive-/SharePoint-Ordner, Phasen 1–5 abgeschlossen.
- Aufräumen von Funktionen und Ordnerstruktur abgeschlossen.
- Zwei unabhängige Prüfungen von Branch und `main` durchgeführt, Befunde
  behoben bzw. bewusst belassen (Entscheidungen unten).
- Durchlauf mit zwei Instanzen und erfundenen Daten (Kunden, Dokumente,
  Tags, Wiki, Veröffentlichen, Übernehmen, Suche) erfolgreich.
- Offen:
  - Test mit echtem OneDrive auf zwei Rechnern (Synchronisationszeiten,
    Platzhalter-Dateien, Freigabe beim Schliessen des Konsolenfensters,
    bleibt die Änderungszeit der Dateien erhalten)
  - Pull Request `feature/onedrive-umbau` → `main`
  - `oxlint`-Warnung `set-state-in-effect` an 10 Stellen im Frontend
    (Laden im `useEffect`), eigener Aufräum-Schritt
  - Tests fehlen noch für die meisten HTTP-Handler, `customers` und
    `extract`
  - Vite-Entwicklungsserver (`npm run dev`) mit den neuen
    Proxy-Einstellungen ausprobieren

## Betriebsmodell

- Die EXE und alle Dokumente liegen im gemeinsamen OneDrive-Ordner, ein
  Ordner pro Kunde. Etwa 5 Personen, 2–5 neue Dokumente pro Tag.
- Jeder darf bearbeiten; üblich ist eine fest benannte Person. Alle anderen
  suchen nur.
- Die bearbeitende Person veröffentlicht ihre Datenbank nach
  `_CustomsWiki\customswiki.db`; alle anderen übernehmen diesen Stand.

## Entscheidungen und Begründungen

**SQLite nie direkt im OneDrive-Ordner öffnen.** OneDrive synchronisiert
ganze Dateien ohne Sperren über Rechner hinweg. Gleichzeitiges Schreiben
erzeugt Konfliktkopien oder beschädigt die Datenbank (inkl. `-wal`/`-shm`).
Jeder Rechner arbeitet deshalb auf einer lokalen Kopie in
`%APPDATA%\CustomsWiki`.

**Eine Person veröffentlicht einen Snapshot statt JSON-Dateien pro Objekt.**
Bei einer bearbeitenden Person gibt es keine Konflikte, Tags, Kunden und Wiki
bleiben unverändert in SQLite, und Lesende erhalten den fertigen
Volltextindex. Ohne ihn müssten sie jede Datei lokal herunterladen, weil der
Scanner OneDrive-Platzhalter nicht auslesen kann.

**Dokumentpfade relativ zum Dokumentenordner.** Jeder Rechner synchronisiert
die Bibliothek unter einem anderen Pfad (`C:\Users\<name>\...`).

**Dokumentenordner = Ordner der EXE, aber nur mit `_CustomsWiki` daneben.**
Ohne diese Markierung würde eine auf den Desktop kopierte EXE den Desktop
indexieren und dort Ordner anlegen. Für die Entwicklung:
`CUSTOMSWIKI_ROOT`, sonst `C:\CustomsWiki\TestDocuments`.

**Bearbeitungssperre als Datei (`_CustomsWiki\bearbeitung.json`).** Kein
Server nötig. Die erste Änderung holt sie automatisch, kein Knopf nötig. Sie
wird jede Minute erneuert, gilt nach 10 Minuten ohne Erneuerung als
abgelaufen (abgestürzter PC) und wird nach 15 Minuten ohne Änderung
freigegeben. OneDrive synchronisiert mit Verzögerung, die Sperre ist daher
eine Absprachehilfe, keine harte Garantie; die Konfliktprüfung beim
Veröffentlichen fängt den Rest ab.

**Versionsnummer in `veroeffentlichung.json` und im Snapshot selbst.**
OneDrive synchronisiert beide Dateien unabhängig. Nur wenn beide Versionen
übereinstimmen, ist der Snapshot vollständig angekommen. Die lokale Kopie
merkt sich die Version, auf der sie beruht; daran wird erkannt, ob jemand
anderes inzwischen veröffentlicht hat.

**Konflikte entscheidet ein Mensch.** Hat jemand anderes veröffentlicht,
während lokal Änderungen offen sind, wird weder bearbeitet noch
veröffentlicht. Die Oberfläche lässt wählen, welcher Stand gilt; ein
automatisches Zusammenführen zweier Datenbanken wäre fehleranfällig.

**Nie veröffentlichte Daten gelten als unveröffentlicht.** Schützt bei der
Einführung bestehende Daten davor, durch einen leeren Stand eines Kollegen
ersetzt zu werden.

**Übernehmen ersetzt den Inhalt in der laufenden Datenbank.** Eine
Transaktion mit `ATTACH`; der `*sql.DB` bleibt derselbe, kein Neustart und
kein Umbau aller Handler nötig.

**Platzhalter behalten den übernommenen Volltext.** Eine unveränderte Datei,
die nur zum OneDrive-Platzhalter wurde, wird nicht neu indexiert, sonst ginge
der vom Bearbeiter übernommene Text verloren. Voraussetzung: OneDrive behält
die Änderungszeit der Dateien bei (noch mit echtem OneDrive zu prüfen).

**Sicherung über den OneDrive-Versionsverlauf, Wiederherstellung in der
App.** Eine eigene Backup-Funktion hätte auf jedem Rechner täglich in den
gemeinsamen Ordner geschrieben. Eine alte `customswiki.db` direkt in OneDrive
wiederherzustellen funktioniert nicht (Version passt nicht mehr zur
Beschreibung, nächste Veröffentlichung überschreibt sie); die App übernimmt
sie deshalb und veröffentlicht sie neu.

**Ein- und Auslesen der Ordner alle 2 Minuten statt Dateiüberwachung.**
Dateiüberwachung verhält sich in OneDrive-Ordnern mit Dateien bei Bedarf
unzuverlässig.

**Der lokale Stand gilt erst als veröffentlicht, wenn alles auf OneDrive
liegt.** Die neue Version wird in die Snapshot-Kopie geschrieben, die lokale
Datenbank erst nach `veroeffentlichung.json` angepasst. Wird die App beim
Veröffentlichen beendet (Konsolenfenster zu, Absturz), bleiben die
Änderungen offen und werden beim nächsten Start veröffentlicht, statt vom
älteren Stand überschrieben zu werden.

**Fehlende Dateien mit Tags, Beschreibung oder Wiki-Verknüpfung werden
ausgeblendet, nicht gelöscht** (`documents.missing_since`). Auf einem Rechner
kann eine Datei nur fehlen, weil OneDrive sie noch nicht synchronisiert hat.
Löschen würde die Angaben verlieren, und sobald dieser Rechner
veröffentlicht, für alle. Taucht die Datei wieder auf, ist der Eintrag mit
allen Angaben zurück. Einträge ohne solche Angaben werden wie bisher
gelöscht. Folge: Eine neue Datei am selben Pfad übernimmt die Angaben einer
früher gelöschten. Ausgeblendete Einträge bleiben in der Datenbank, das ist
bei 2–5 Dokumenten pro Tag vernachlässigbar. Beim Ändern der
Wiki-Verknüpfungen bleiben Verknüpfungen zu ausgeblendeten Dokumenten
erhalten: Wer sie nicht sieht, kann sie nicht bewusst entfernen.

**Indexläufe und Verschieben nacheinander** (Sperre im Paket `index`).
Überlappende Läufe hätten gegenseitig frisch Hinzugefügtes wieder entfernt,
z. B. ein gerade hochgeladenes Dokument. Beim Verschieben zu einem anderen
Kunden wird der Eintrag mitverschoben statt neu angelegt, damit Id,
Tags und Wiki-Verknüpfungen bleiben. Ein ausgeblendeter Eintrag am Zielpfad
blockiert das Verschieben wie eine vorhandene Datei, sonst würden die
Angaben zweier Dokumente vermischt. Lässt sich der Eintrag nicht anpassen,
wird die Datei zurückverschoben.

**Tags und Wiki-Verknüpfungen ganz oder gar nicht** (Transaktion,
`db.InTx`). Vorher wurden erst alle alten entfernt und dann die neuen
einzeln eingetragen; ein Fehler dazwischen hinterliess einen halben Stand.

**Eine Bearbeitungssitzung nach der anderen** (`editSession.mu`). Eine
Änderung (Sperre holen, speichern, vormerken), das Übernehmen eines neueren
Stands, die Konfliktlösung und das Beenden der Sitzung laufen nie
gleichzeitig, sonst könnte eine Übernahme eine gerade gespeicherte Änderung
überschreiben. Scheitert das Veröffentlichen beim Beenden nach Leerlauf,
wird die Sperre weiter erneuert, damit niemand von einem Stand ohne diese
Änderungen weiterarbeitet. Verwerfen ist nur bei einem Konflikt möglich.

**Veröffentlichen 30 Sekunden nach der letzten Änderung, immer mit
Sperre.** Der Zeitgeber gehört zur Bearbeitungssitzung, nicht zum
Veröffentlichen, damit er nie neben einer Änderung oder Übernahme läuft.
Änderungen aus einem früheren Lauf (App beim Veröffentlichen beendet) werden
beim Start veröffentlicht, sonst sobald die Sperre frei ist; dafür wird die
Sperre kurz geholt und wieder freigegeben. Bei einem Konflikt warten sie auf
die Entscheidung in der Oberfläche.

**Abgelehnte Änderungen blockieren niemanden.** Eine Anfrage, die mit einem
4xx-Fehler abgelehnt wird (z. B. doppelter Tag), hat nichts geändert; hat sie
die Sitzung erst begonnen, wird die Sperre gleich wieder freigegeben. Dasselbe
gilt für ein fehlgeschlagenes Wiederherstellen oder erzwungenes
Veröffentlichen. Ein Serverfehler (5xx) wird dagegen als Änderung gezählt und
veröffentlicht: Die Anfrage kann auf halbem Weg schon etwas gespeichert
haben, und das darf nicht nur auf diesem Rechner bleiben.

**Bei einem Konflikt behält der Rechner die Sperre** (bewusst so belassen).
Kollegen können in dieser Zeit nicht bearbeiten, bis jemand im Konfliktdialog
entschieden hat; im Notfall übernehmen sie die Sperre. Gäbe der Rechner sie
frei, könnte ein Kollege weiterarbeiten und der Konflikt würde grösser.

**Nur Anfragen an die eigene Adresse.** Der Server lauscht nur auf diesem
Rechner, aber jede im Browser offene Webseite könnte ihn aufrufen und z. B.
einen manipulierten Stand für alle wiederherstellen. Er nimmt deshalb nur
Anfragen an `127.0.0.1:<port>` bzw. `localhost:<port>` an, ändernde nur von
der eigenen Seite (`Origin`). Der Vite-Entwicklungsserver gibt seine
Weiterleitungen entsprechend aus. Ein Betrieb im Netzwerk
(`CUSTOMSWIKI_ADDR=0.0.0.0:...`) ist bewusst nicht vorgesehen.

**Dokumente über die Windows-Shell öffnen, nicht über `cmd /C start`.** `cmd`
hätte Zeichen wie `&` in Dateinamen als weitere Befehle ausgeführt. Geöffnet
wird nur ein Dokument, das die App anzeigt (sichtbarer Eintrag im Index),
nicht jede beliebige Datei im Dokumentenordner wie die EXE selbst.

**Keine Programm- und Hilfsdateien im Index.** `customswiki.exe` liegt im
Dokumentenordner; dazu kommen Office-Sperrdateien (`~$...`), `*.tmp`,
`*.part`, `desktop.ini` und `Thumbs.db`.

## Arbeitsweise

- Jede Phase bzw. jeder Aufräum-Schritt ist ein eigener Commit, jeder Commit
  wird vorher bestätigt.
- Vor jedem Commit: `go vet ./...`, `go test ./...`, `npm run build`,
  `npx oxlint`.
- Zeilenenden: im Repo immer LF (`.gitattributes`), im Arbeitsordner je nach
  `core.autocrlf` CRLF.
