# Baut die portable Customs-Wiki-EXE: Frontend produktiv bauen, in den
# Go-Build einbetten (backend/web/dist), dann die Go-Binary erzeugen.
#
# Aufruf: .\build.ps1
# Ergebnis: backend\customswiki.exe

$ErrorActionPreference = "Stop"

$root = $PSScriptRoot
$frontendDir = Join-Path $root "frontend"
$backendDir = Join-Path $root "backend"
$embedDir = Join-Path $backendDir "web\dist"

Write-Host "1/3 Frontend wird gebaut (npm run build) ..." -ForegroundColor Cyan
Push-Location $frontendDir
npm run build
Pop-Location

Write-Host "2/3 Build-Ausgabe wird fuer go:embed kopiert ..." -ForegroundColor Cyan
if (Test-Path $embedDir) {
    Remove-Item $embedDir -Recurse -Force
}
Copy-Item (Join-Path $frontendDir "dist") $embedDir -Recurse

Write-Host "3/3 Go-Binary wird gebaut ..." -ForegroundColor Cyan
Push-Location $backendDir
go build -o customswiki.exe .
Pop-Location

Write-Host "Fertig: backend\customswiki.exe" -ForegroundColor Green
