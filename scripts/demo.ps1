<#
Starts CampusOS on this computer for a demo: PostgreSQL (Docker), the API and the website.
  scripts\demo.ps1                 start (or report that it is already running)
  scripts\demo.ps1 -ApiPort 8082 -WebPort 5190
Stop with scripts\demo-stop.ps1. Logs and process ids are in .demo\ (git-ignored).
Creates .env from .env.example with fresh random secrets if you have none; it never prints them.
Nothing here is for production: see docs/deployment.md for that.
#>
param([int]$ApiPort = 8081, [int]$WebPort = 5180)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$state = Join-Path $root '.demo'
New-Item -ItemType Directory -Force $state | Out-Null

function Say($m) { Write-Host "[demo] $m" }
function Fail($m) { Write-Host "[demo] $m" -ForegroundColor Red; exit 1 }
function Test-Pid($file) {
  if (-not (Test-Path $file)) { return $false }
  $id = [int](Get-Content $file -Raw).Trim()
  return [bool](Get-Process -Id $id -ErrorAction SilentlyContinue)
}
function Test-Port($port) {
  return [bool](Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue)
}
function New-Secret([int]$bytes, [bool]$hex) {
  $b = New-Object byte[] $bytes
  $rng = [Security.Cryptography.RandomNumberGenerator]::Create(); $rng.GetBytes($b); $rng.Dispose()
  if ($hex) { return (($b | ForEach-Object { $_.ToString('x2') }) -join '') }
  return [Convert]::ToBase64String($b)
}
function Wait-Http($url, $seconds) {
  $end = (Get-Date).AddSeconds($seconds)
  while ((Get-Date) -lt $end) {
    try { if ((Invoke-WebRequest $url -UseBasicParsing -TimeoutSec 3).StatusCode -eq 200) { return $true } } catch {}
    Start-Sleep -Milliseconds 700
  }
  return $false
}

# 0. Already running?
$apiUp = Test-Pid (Join-Path $state 'api.pid'); $webUp = Test-Pid (Join-Path $state 'web.pid')
if ($apiUp -and $webUp) {
  $cfg = Get-Content (Join-Path $state 'ports.txt') -Raw
  Say "Already running. $cfg"
  exit 0
}
if ($apiUp -or $webUp) { Fail 'Only part of the demo is running. Run scripts\demo-stop.ps1 first, then start again.' }

# 1. Tools
foreach ($t in 'docker', 'go', 'node', 'npm') {
  if (-not (Get-Command $t -ErrorAction SilentlyContinue)) { Fail "$t is not installed or not on PATH." }
}
docker info *> $null
if ($LASTEXITCODE -ne 0) { Fail 'Docker is not running. Start Docker Desktop, wait until it says running, then run this again.' }
if (-not (Test-Path 'node_modules')) { Say 'Installing npm packages (first run only)...'; npm install --no-audit --no-fund; if ($LASTEXITCODE -ne 0) { Fail 'npm install failed.' } }

# 2. .env
if (-not (Test-Path '.env')) {
  Say 'No .env found: creating one with fresh random secrets (it stays on this computer, git ignores it).'
  $pw = New-Secret 18 $true
  $jwt = New-Secret 48 $false
  $lines = Get-Content '.env.example' | ForEach-Object {
    if ($_ -match '^POSTGRES_PASSWORD=') { "POSTGRES_PASSWORD=$pw" }
    elseif ($_ -match '^JWT_SECRET=') { "JWT_SECRET=$jwt" }
    elseif ($_ -match '^DATABASE_URL=') { "DATABASE_URL=postgres://campusos:$pw@localhost:5432/campusos?sslmode=disable" }
    else { $_ }
  }
  [IO.File]::WriteAllText((Join-Path $root '.env'), (($lines -join "`n") + "`n"), (New-Object Text.UTF8Encoding $false))
}
Get-Content '.env' | ForEach-Object {
  if ($_ -match '^\s*([A-Z][A-Z0-9_]*)=(.*)$') {
    [Environment]::SetEnvironmentVariable($Matches[1], (($Matches[2] -replace '\s+#.*$', '').Trim()), 'Process')
  }
}
foreach ($v in 'POSTGRES_PASSWORD', 'JWT_SECRET', 'DATABASE_URL') {
  if (-not [Environment]::GetEnvironmentVariable($v)) { Fail "$v is empty in .env." }
}

# 3. Ports
foreach ($p in $ApiPort, $WebPort) {
  if (Test-Port $p) { Fail "Port $p is already in use by another program. Choose others: scripts\demo.ps1 -ApiPort <n> -WebPort <n>" }
}

# 4. Database
Say 'Starting PostgreSQL (Docker)...'
docker compose up -d db
if ($LASTEXITCODE -ne 0) { Fail 'docker compose could not start the database. Is another program using the database port (POSTGRES_PORT in .env)?' }
$user = $env:POSTGRES_USER; if (-not $user) { $user = 'campusos' }
$db = $env:POSTGRES_DB; if (-not $db) { $db = 'campusos' }
$ready = $false
for ($i = 0; $i -lt 40; $i++) {
  docker compose exec -T db pg_isready -U $user -d $db *> $null
  if ($LASTEXITCODE -eq 0) { $ready = $true; break }
  Start-Sleep -Seconds 1
}
if (-not $ready) { Fail 'The database did not become ready in 40 seconds. Check: docker compose logs db' }

# 5. API (built once, then run from .demo\)
Say 'Building the API...'
Push-Location (Join-Path $root 'services\api')
go build -o (Join-Path $state 'api.exe') ./cmd/api
if ($LASTEXITCODE -ne 0) { Pop-Location; Fail 'go build of the API failed.' }
go build -o (Join-Path $state 'pdfworker.exe') ./cmd/pdfworker
if ($LASTEXITCODE -ne 0) { Pop-Location; Fail 'go build of the PDF worker failed.' }
Pop-Location
$env:CAMPUSOS_ENV = 'development'
$env:API_HTTP_ADDR = ":$ApiPort"
$env:API_AUTO_MIGRATE = 'true'
$env:PDF_WORKER_PATH = (Join-Path $state 'pdfworker.exe')
$env:CORS_ALLOWED_ORIGINS = "http://localhost:$WebPort"
$api = Start-Process -FilePath (Join-Path $state 'api.exe') -WorkingDirectory (Join-Path $root 'services\api') `
  -RedirectStandardOutput (Join-Path $state 'api.log') -RedirectStandardError (Join-Path $state 'api.err.log') -WindowStyle Hidden -PassThru
Set-Content (Join-Path $state 'api.pid') $api.Id
Say "Starting the API on port $ApiPort (applies migrations on first start)..."
if (-not (Wait-Http "http://localhost:$ApiPort/readyz" 60)) {
  Say 'Last lines of the API log:'; Get-Content (Join-Path $state 'api.err.log') -Tail 8 -ErrorAction SilentlyContinue; Get-Content (Join-Path $state 'api.log') -Tail 8 -ErrorAction SilentlyContinue
  Stop-Process -Id $api.Id -Force -ErrorAction SilentlyContinue; Remove-Item (Join-Path $state 'api.pid')
  Fail 'The API did not become ready. See .demo\api.log and .demo\api.err.log.'
}

# 6. Website (Vite dev server; it proxies /api to the API, so no CORS setup is needed)
$env:API_PROXY_TARGET = "http://localhost:$ApiPort"
$web = Start-Process -FilePath 'cmd.exe' -WorkingDirectory $root -WindowStyle Hidden -PassThru `
  -RedirectStandardOutput (Join-Path $state 'web.cmd.log') -RedirectStandardError (Join-Path $state 'web.cmd.err.log') `
  -ArgumentList '/c', "npm run dev -w @campusos/web -- --port $WebPort --strictPort --bypass-lock > .demo\web.log 2>&1"
Set-Content (Join-Path $state 'web.pid') $web.Id
Say "Starting the website on port $WebPort..."
if (-not (Wait-Http "http://localhost:$WebPort/" 60)) {
  Say 'Last lines of the web log:'; Get-Content (Join-Path $state 'web.log') -Tail 8 -ErrorAction SilentlyContinue
  & (Join-Path $PSScriptRoot 'demo-stop.ps1'); Fail 'The website did not start. See .demo\web.log.'
}

$summary = "Website http://localhost:$WebPort   API http://localhost:$ApiPort"
Set-Content (Join-Path $state 'ports.txt') $summary
Write-Host ''
Say 'CampusOS is running.'
Write-Host "  $summary"
if (-not $env:AI_API_KEY) { Write-Host '  AI assistant: no AI_API_KEY in .env, so it will say it cannot answer (documents still upload and search).' }
Write-Host '  Stop with: scripts\demo-stop.ps1'
