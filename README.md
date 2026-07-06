# AppFolio AI Assistant

Reports-first AppFolio ingestion and a read-only maintenance inbox. AppFolio is a report producer, not a CRUD API. Raw report rows are committed before normalization into PostgreSQL.

## Run everything locally without Docker

### Prerequisites

- Go 1.23 or newer
- Bun 1.3.14
- PostgreSQL 16 or newer
- PowerShell

The commands below assume Windows and that PostgreSQL is listening on `127.0.0.1:5432`.

### 1. Create the PostgreSQL user and database

Open `psql` as a PostgreSQL administrator and run this once:

```sql
CREATE USER appfolio WITH PASSWORD 'appfolio_local_only';
CREATE DATABASE appfolio_ai OWNER appfolio;
GRANT ALL PRIVILEGES ON DATABASE appfolio_ai TO appfolio;
```

If the role or database already exists, do not recreate it.

### 2. Configure the environment

From the repository root:

```powershell
Copy-Item .env.example .env
```

For local fixture mode, set these values in `.env`:

```dotenv
DATABASE_URL=postgres://appfolio:appfolio_local_only@127.0.0.1:5432/appfolio_ai?sslmode=disable
HTTP_ADDR=:8080
WEB_ORIGIN=http://localhost:3000
APP_ORGANIZATION_ID=00000000-0000-0000-0000-000000000001
APP_MANAGER_TOKEN=replace-with-a-random-manager-token-at-least-24-characters
APP_STAFF_TOKEN=replace-with-a-random-staff-token-at-least-24-characters
APPFOLIO_MODE=fixtures
API_INTERNAL_URL=http://localhost:8080
API_SERVER_TOKEN=replace-with-the-same-value-as-APP_MANAGER_TOKEN
```

Fixture mode uses the six sanitized local report fixtures and does not call AppFolio. To use the official Reports API instead, change `APPFOLIO_MODE=official` and configure:

```dotenv
APPFOLIO_BASE_URL=https://YOUR_DATABASE.appfolio.com
APPFOLIO_CLIENT_ID=your-client-id
APPFOLIO_CLIENT_SECRET=your-client-secret
```

Never commit `.env` or real credentials.

### 3. Load `.env` into each PowerShell terminal

The Go services intentionally do not parse `.env` files. Run this from the repository root in every terminal before starting a process:

```powershell
Get-Content .env |
  Where-Object { $_ -match '^\s*[^#][^=]*=' } |
  ForEach-Object {
    $name, $value = $_ -split '=', 2
    Set-Item -Path "Env:$($name.Trim())" -Value $value.Trim()
  }
```

### 4. Install frontend dependencies

Run once:

```powershell
cd app/frontend
bun install --frozen-lockfile
cd ../..
```

Go dependencies download automatically during the first Go command.

### 5. Apply database migrations

From a terminal with `.env` loaded:

```powershell
cd app/backend
go run ./cmd/migrate
```

The migration runner records applied migrations and is safe to run again.

### 6. Start the API

Open a new terminal, load `.env`, then run:

```powershell
cd app/backend
go run ./cmd/api
```

Readiness should return `{"status":"ok"}`:

```powershell
Invoke-RestMethod http://localhost:8080/health/ready
```

### 7. Start the sync worker

Open another terminal, load `.env`, then run:

```powershell
cd app/backend
go run ./cmd/worker
```

The API queues report runs in PostgreSQL; the worker claims and executes them.

### 8. Start the frontend

Open another terminal, load `.env`, then run:

```powershell
cd app/frontend
bun run dev
```

Open `http://localhost:3000`. The frontend reads the local API using `API_INTERNAL_URL` and `API_SERVER_TOKEN`.

### 9. Load all six fixture reports

With the API and worker running, open a terminal at the repository root, load `.env`, and run:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\smoke.ps1
```

This queues and verifies, in dependency order:

1. `property_directory`
2. `unit_directory`
3. `tenant_directory`
4. `owner_directory`
5. `vendor_directory`
6. `work_order`

It also verifies inbox filtering and manager/staff data boundaries. Refresh `http://localhost:3000` after it passes.

## Trigger one report manually

```powershell
$headers = @{ Authorization = "Bearer $env:APP_MANAGER_TOKEN" }
$body = @{ report_key = "property_directory"; filters = @{} } | ConvertTo-Json
Invoke-RestMethod `
  -Method Post `
  -Uri http://localhost:8080/api/v1/sync-runs `
  -Headers $headers `
  -ContentType application/json `
  -Body $body
```

Inspect queued and completed runs:

```powershell
Invoke-RestMethod http://localhost:8080/api/v1/sync-runs -Headers $headers
Invoke-RestMethod http://localhost:8080/api/v1/integration-health -Headers $headers
```

Standard report filters are allow-listed. Saved report UUIDs come from environment variables, and saved reports reject runtime filters.

## Verify the codebase

Static and unit verification:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\verify.ps1
```

For destructive PostgreSQL integration coverage, create a separate disposable database—never use `appfolio_ai`—then run:

```powershell
$env:TEST_DATABASE_URL = "postgres://postgres:YOUR_PASSWORD@127.0.0.1:5432/appfolio_ai_test?sslmode=disable"
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\verify.ps1
```

No AppFolio writes, AI sending, or core browser-cookie dependency exists. The MVP includes manager/staff bearer-token authorization, forced PostgreSQL row-level security, database-backed queued jobs, mapper replay, and a PostgreSQL-only maintenance dashboard. Production identity-provider integration, scheduling, and retention automation remain follow-up work.
