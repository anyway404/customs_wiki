# Customs Wiki

Internes Nachschlagewerk für die Zollabwicklung: Kundendokumente
durchsuchen (Volltext in PDF, Word, Excel, E-Mail), Kundenstammdaten, Tags
und eine Wissensdatenbank mit Wiki-Artikeln.

Die App ist eine einzelne EXE (Go-Backend mit eingebettetem React-Frontend).
Sie läuft lokal auf jedem Rechner und öffnet sich im Browser unter
`http://127.0.0.1:8090`. Die Daten teilt sie über einen gemeinsamen
OneDrive-/SharePoint-Ordner.

## Bauen

Voraussetzungen: Go und Node.js (mit npm) im `PATH`.

```powershell
.\build.ps1              # prüft das Backend (go vet, go test), baut alles
.\build.ps1 -SkipTests   # ohne Prüfungen
```

Ergebnis: `release\customswiki.exe`. Die Versionsnummer (Datum und
Git-Commit) steht in der App unter Einstellungen.

## Verteilen

1. `customswiki.exe` in den gemeinsamen OneDrive-Dokumentenordner kopieren.
2. Daneben muss ein Ordner `_CustomsWiki` liegen. Nur dann verwendet die
   App den Ordner der EXE als Dokumentenordner.
3. Jede Person startet die EXE aus ihrem synchronisierten OneDrive-Ordner.

## Wo was liegt

| Was | Wo |
|---|---|
| Dokumente | Dokumentenordner, ein Unterordner pro Kunde, `Wissensdatenbank` für Dateien zu Wiki-Artikeln |
| Gemeinsame Datenbank (Kunden, Tags, Beschreibungen, Wiki, Suchindex) | `_CustomsWiki\customswiki.db` und `_CustomsWiki\veroeffentlichung.json` |
| Bearbeitungssperre | `_CustomsWiki\bearbeitung.json` |
| Lokale Arbeitskopie der Datenbank | `%APPDATA%\CustomsWiki\customswiki.db` |

Die Datenbank wird nie direkt im OneDrive-Ordner geöffnet. Jeder Rechner
arbeitet auf seiner lokalen Kopie.

## Bearbeiten und Veröffentlichen

- **Bearbeitungssperre:** Alle dürfen bearbeiten, aber immer nur ein Rechner
  zur selben Zeit. Die erste Änderung holt die Sperre automatisch. Hält sie
  jemand anderes, zeigt ein Banner, wer gerade bearbeitet; im Notfall lässt
  sie sich übernehmen. Nach 15 Minuten ohne Änderung, mit „Bearbeitung
  beenden“ oder beim Schliessen der App wird sie freigegeben.
- **Veröffentlichen:** 30 Sekunden nach der letzten Änderung (sowie beim
  Beenden der Bearbeitung) legt die App eine Kopie ihrer Datenbank in
  `_CustomsWiki` ab.
- **Übernehmen:** Alle anderen übernehmen den neuesten Stand beim Start und
  alle 2 Minuten, wer bearbeiten will, vorher auch. Die Statusleiste zeigt
  den aktuellen Datenstand.
- **Konflikt:** Hat jemand anderes veröffentlicht, während lokal noch
  Änderungen offen sind, fragt ein Banner, welcher Stand gelten soll.
- **Fehlende Dateien:** Fehlt eine Datei mit Tags, Beschreibung oder
  Wiki-Verknüpfung (z. B. noch nicht synchronisiert), wird sie nur
  ausgeblendet. Taucht sie wieder auf, sind alle Angaben noch da.

## Sicherung und Wiederherstellung

OneDrive bzw. SharePoint bewahrt frühere Versionen jeder Datei auf, auch der
gemeinsamen Datenbank. Eine eigene Sicherung gibt es deshalb nicht.

Älteren Stand wiederherstellen: Im Browser bei
`_CustomsWiki\customswiki.db` den Versionsverlauf öffnen, die gewünschte
Version herunterladen und in der App unter Einstellungen wiederherstellen.
Die Datei nicht direkt in OneDrive wiederherstellen; die App muss sie
übernehmen und neu veröffentlichen.

## Entwicklung

```powershell
# Backend (Port 8090) mit lokalem Testordner
cd backend
$env:CUSTOMSWIKI_NO_BROWSER = "1"
go run .

# Frontend mit Hot Reload (leitet /api an das Backend weiter)
cd frontend
npm install
npm run dev
```

Umgebungsvariablen:

| Variable | Wirkung |
|---|---|
| `CUSTOMSWIKI_ROOT` | Dokumentenordner; ohne sie und ohne `_CustomsWiki` neben der EXE gilt `C:\CustomsWiki\TestDocuments` |
| `CUSTOMSWIKI_ADDR` | Adresse des Servers, Standard `127.0.0.1:8090`; nur für einen anderen lokalen Port gedacht, im Netzwerk erreichbar machen ist nicht vorgesehen (keine Anmeldung) |
| `CUSTOMSWIKI_NO_BROWSER` | gesetzt: Browser beim Start nicht öffnen |

Entscheidungen und ihre Begründungen stehen in
[docs/WORKBOOK.md](docs/WORKBOOK.md).
