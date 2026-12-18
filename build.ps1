# Baut die portable Customs-Wiki-EXE: Backend pruefen, Frontend produktiv
# bauen, in den Go-Build einbetten (backend/web/dist), dann die Go-Binary
# erzeugen.
#
# Aufruf:   .\build.ps1              (mit go vet und go test)
#           .\build.ps1 -SkipTests   (ohne Pruefungen, z. B. fuer schnelle Tests)
# Ergebnis: release\customswiki.exe

param(
    [switch]$SkipTests
)

$ErrorActionPreference = "Stop"

$root = $PSScriptRoot
$frontendDir = Join-Path $root "frontend"
$backendDir = Join-Path $root "backend"
$embedDir = Join-Path $backendDir "web\dist"
$releaseDir = Join-Path $root "release"
$exePath = Join-Path $releaseDir "customswiki.exe"

# Runs an external program in a folder and stops the build if it fails.
# $ErrorActionPreference does not catch failing external programs (npm, go),
# so their exit code has to be checked explicitly.
function Invoke-BuildCommand {
    param(
        [string]$Directory,
        [scriptblock]$Command
    )
    Push-Location $Directory
    try {
        & $Command
        if ($LASTEXITCODE -ne 0) {
            throw "Befehl fehlgeschlagen (Exit-Code $LASTEXITCODE): $Command"
        }
    }
    finally {
        Pop-Location
    }
}

function Write-Step {
    param([string]$Message)
    Write-Host $Message -ForegroundColor Cyan
}

function Assert-Tool {
    param([string]$Name)
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "'$Name' wurde nicht gefunden. Bitte installieren und im PATH verfuegbar machen."
    }
}

# Date plus commit, e.g. 2026.12.18-6e39559, or ...-dirty for uncommitted
# changes. Shown in the app's settings to tell deployed versions apart.
function Get-BuildVersion {
    $date = Get-Date -Format "yyyy.MM.dd"
    $commit = git -C $root describe --always --dirty 2>$null
    if ($LASTEXITCODE -ne 0 -or -not $commit) {
        $commit = "ohne-git"
    }
    return "$date-$commit"
}

Assert-Tool "npm"
Assert-Tool "go"
$version = Get-BuildVersion
Write-Host "Customs Wiki $version" -ForegroundColor Green

if ($SkipTests) {
    Write-Step "1/4 Pruefungen uebersprungen (-SkipTests)"
}
else {
    Write-Step "1/4 Backend wird geprueft (go vet, go test) ..."
    Invoke-BuildCommand $backendDir { go vet ./... }
    Invoke-BuildCommand $backendDir { go test ./... }
}

Write-Step "2/4 Frontend wird gebaut (npm ci, npm run build) ..."
Invoke-BuildCommand $frontendDir { npm ci --no-audit --no-fund }
Invoke-BuildCommand $frontendDir { npm run build }

Write-Step "3/4 Build-Ausgabe wird fuer go:embed kopiert ..."
if (Test-Path $embedDir) {
    Remove-Item $embedDir -Recurse -Force
}
Copy-Item (Join-Path $frontendDir "dist") $embedDir -Recurse

Write-Step "4/4 Go-Binary wird gebaut ..."
New-Item -ItemType Directory -Force $releaseDir | Out-Null
$buildEnv = @{ CGO_ENABLED = "0"; GOOS = "windows"; GOARCH = "amd64" }
$previousEnv = @{}
foreach ($name in $buildEnv.Keys) {
    $previousEnv[$name] = [Environment]::GetEnvironmentVariable($name, "Process")
    [Environment]::SetEnvironmentVariable($name, $buildEnv[$name], "Process")
}
try {
    Invoke-BuildCommand $backendDir {
        go build -trimpath -ldflags "-s -w -X main.version=$version" -o $exePath .
    }
}
finally {
    foreach ($name in $previousEnv.Keys) {
        [Environment]::SetEnvironmentVariable($name, $previousEnv[$name], "Process")
    }
}

$sizeMb = [math]::Round((Get-Item $exePath).Length / 1MB, 1)
Write-Host ""
Write-Host "Fertig: $exePath ($sizeMb MB, Version $version)" -ForegroundColor Green
Write-Host "Verteilen: customswiki.exe in den OneDrive-Dokumentenordner kopieren."
Write-Host "Daneben muss ein Ordner _CustomsWiki liegen, sonst verwendet die App"
Write-Host "nicht diesen Ordner als Dokumentenordner."
