# Workbook

Aktueller Stand und Begründungen. Kein Verlauf: Was erledigt oder überholt ist,
wird gelöscht. Der Verlauf steht in der Git-Historie.

## Aktueller Stand

- Branch `feature/onedrive-umbau`: Umbau auf Betrieb über einen gemeinsamen
  OneDrive-/SharePoint-Ordner, Phasen 1–5 abgeschlossen.
- In Arbeit: Aufräumen von Funktionen und Ordnerstruktur (ein Commit pro
  Schritt, Verhalten der App bleibt gleich), danach unabhängige Prüfung von
  Branch und `main`.
- Offen:
  - Test mit echtem OneDrive auf zwei Rechnern (Synchronisationszeiten,
    Platzhalter-Dateien, Freigabe beim Schliessen des Konsolenfensters)
  - Pull Request `feature/onedrive-umbau` → `main`
  - `oxlint`-Warnung `set-state-in-effect` an 10 Stellen im Frontend
    (Laden im `useEffect`), eigener Aufräum-Schritt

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

## Arbeitsweise

- Jede Phase bzw. jeder Aufräum-Schritt ist ein eigener Commit, jeder Commit
  wird vorher bestätigt.
- Vor jedem Commit: `go vet ./...`, `go test ./...`, `npm run build`,
  `npx oxlint`.
- Zeilenenden: im Repo immer LF (`.gitattributes`), im Arbeitsordner je nach
  `core.autocrlf` CRLF.
