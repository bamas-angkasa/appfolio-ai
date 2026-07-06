param(
  [string]$TestDatabaseUrl = $env:TEST_DATABASE_URL,
  [switch]$CheckCompose
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$goCommand = Get-Command go.exe -ErrorAction SilentlyContinue
$npmCommand = Get-Command npm.cmd -ErrorAction SilentlyContinue
$go = if ($goCommand) { $goCommand.Source } else { "C:\Program Files (x86)\Go\bin\go.exe" }
$npm = if ($npmCommand) { $npmCommand.Source } else { "C:\Program Files\nodejs\npm.cmd" }
if (-not (Test-Path $go)) { throw "Go was not found in PATH or the default installation directory" }
if (-not (Test-Path $npm)) { throw "npm was not found in PATH or the default installation directory" }
$env:GOCACHE = Join-Path (Split-Path -Parent $root) ".cache\go-build"
$env:GOMODCACHE = Join-Path (Split-Path -Parent $root) ".cache\go-mod"
$env:npm_config_cache = Join-Path (Split-Path -Parent $root) ".cache\npm"
if ($TestDatabaseUrl) { $env:TEST_DATABASE_URL = $TestDatabaseUrl }

Push-Location (Join-Path $root "app\backend")
try { & $go test ./...; if ($LASTEXITCODE) { throw "go test failed" }; & $go vet ./...; if ($LASTEXITCODE) { throw "go vet failed" } } finally { Pop-Location }
Push-Location (Join-Path $root "app\frontend")
try {
  $env:Path = "C:\Program Files\nodejs;" + $env:Path
  & $npm test; if ($LASTEXITCODE) { throw "frontend tests failed" }
  & $npm run typecheck; if ($LASTEXITCODE) { throw "frontend typecheck failed" }
  & $npm run build; if ($LASTEXITCODE) { throw "frontend build failed" }
  $auditPassed = $false
  foreach ($attempt in 1..3) {
    & $npm audit --omit=dev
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
