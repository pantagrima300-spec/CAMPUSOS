param([switch]$StopDb)
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$state = Join-Path $root '.demo'
foreach ($name in 'web', 'api') {
  $file = Join-Path $state "$name.pid"
  if (Test-Path $file) {
    $id = [int](Get-Content $file -Raw).Trim()
    if (Get-Process -Id $id -ErrorAction SilentlyContinue) {
      taskkill /PID $id /T /F *> $null
      Write-Host "[demo] stopped $name (pid $id)"
    }
    Remove-Item $file -ErrorAction SilentlyContinue
  }
}
Remove-Item (Join-Path $state 'ports.txt') -ErrorAction SilentlyContinue
if ($StopDb) { docker compose stop db; Write-Host '[demo] database stopped (data kept)' }
else { Write-Host '[demo] database container left running (use -StopDb to stop it)' }
