param(
  [string]$TestDatabaseUrl = $env:TEST_DATABASE_URL,
  [switch]$CheckCompose
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$goCommand = Get-Command go.exe -ErrorAction SilentlyContinue
$bunCommand = Get-Command bun.exe -ErrorAction SilentlyContinue
$go = if ($goCommand) { $goCommand.Source } else { "C:\Program Files (x86)\Go\bin\go.exe" }
$bun = if ($bunCommand) { $bunCommand.Source } else { Join-Path $env:USERPROFILE ".bun\bin\bun.exe" }
if (-not (Test-Path $go)) { throw "Go was not found in PATH or the default installation directory" }
if (-not (Test-Path $bun)) { throw "Bun was not found in PATH or the default installation directory" }
$env:GOCACHE = Join-Path (Split-Path -Parent $root) ".cache\go-build"
$env:GOMODCACHE = Join-Path (Split-Path -Parent $root) ".cache\go-mod"
$env:BUN_INSTALL_CACHE_DIR = Join-Path (Split-Path -Parent $root) ".cache\bun"
if ($TestDatabaseUrl) { $env:TEST_DATABASE_URL = $TestDatabaseUrl }

Push-Location (Join-Path $root "app\backend")
try { & $go test ./...; if ($LASTEXITCODE) { throw "go test failed" }; & $go vet ./...; if ($LASTEXITCODE) { throw "go vet failed" } } finally { Pop-Location }
Push-Location (Join-Path $root "app\frontend")
try {
  & $bun test; if ($LASTEXITCODE) { throw "frontend tests failed" }
  & $bun run typecheck; if ($LASTEXITCODE) { throw "frontend typecheck failed" }
  & $bun run build; if ($LASTEXITCODE) { throw "frontend build failed" }
  $auditPassed = $false
  foreach ($attempt in 1..3) {
    & $bun audit --prod
    if (-not $LASTEXITCODE) { $auditPassed = $true; break }
    Start-Sleep -Seconds $attempt
  }
  if (-not $auditPassed) { throw "production dependency audit failed after three attempts" }
} finally { Pop-Location }
if ($CheckCompose) {
  $dockerComposeCommand = Get-Command docker-compose.exe -ErrorAction SilentlyContinue
  $dockerCompose = if ($dockerComposeCommand) { $dockerComposeCommand.Source } else { "C:\Program Files\Docker\Docker\resources\bin\docker-compose.exe" }
  if (-not (Test-Path $dockerCompose)) { throw "docker-compose was not found" }
  & $dockerCompose --env-file (Join-Path $root ".env") -f (Join-Path $root "infra\docker-compose.yml") config --quiet
  if ($LASTEXITCODE) { throw "Compose configuration is invalid" }
}
Write-Host "Static verification passed. Set TEST_DATABASE_URL to include destructive PostgreSQL integration coverage."
