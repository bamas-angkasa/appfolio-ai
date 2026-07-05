# AppFolio AI Assistant

Reports-first AppFolio ingestion and a read-only maintenance inbox. AppFolio is a report producer, not a CRUD API. Raw report rows are committed before normalization into PostgreSQL.

## Run locally

Requirements: Docker with Compose, or Go 1.23, Node 22, and PostgreSQL 16.

```powershell
Copy-Item .env.example .env
# Add APPFOLIO_BASE_URL, APPFOLIO_CLIENT_ID, and APPFOLIO_CLIENT_SECRET.
docker compose --env-file .env -f infra/docker-compose.yml up --build
```

Dashboard: `http://localhost:3000`; readiness: `http://localhost:8080/health/ready`.

Trigger reports in order: `property_directory`, `unit_directory`, `tenant_directory`, `owner_directory`, `vendor_directory`, then `work_order`.

```powershell
$body = @{ report_key = 'property_directory'; filters = @{} } | ConvertTo-Json
$headers = @{ Authorization = "Bearer $env:APP_MANAGER_TOKEN" }
Invoke-RestMethod -Method Post -Headers $headers -ContentType application/json -Body $body http://localhost:8080/api/v1/sync-runs
```

Standard filters are allow-listed. Saved UUIDs come from environment variables and saved reports reject runtime filters.

## Verify

```powershell
.\scripts\verify.ps1
```

Set `TEST_DATABASE_URL` to a disposable PostgreSQL database before running the verifier to include destructive migration, RLS, idempotency, raw-row preservation, and six-report integration coverage.

After the Compose stack is running in fixture mode:

```powershell
.\scripts\smoke.ps1
```

No AppFolio writes, AI sending, or core browser-cookie dependency exists. The MVP includes manager/staff bearer-token authorization, forced PostgreSQL RLS, database-backed queued jobs, and mapper replay. Production identity-provider integration, scheduling, and retention automation remain documented follow-up work.
