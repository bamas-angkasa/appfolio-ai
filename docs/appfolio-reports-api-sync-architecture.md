# AppFolio Reports API Sync Architecture

AppFolio is integrated as a report producer, not an object CRUD service. Standard reports execute with `POST /api/v2/reports/{report_name}.json`; saved reports execute with `GET /api/v2/reports/saved/{uuid}.json`. Both use JSON and HTTP Basic Auth from `APPFOLIO_CLIENT_ID` and `APPFOLIO_CLIENT_SECRET`.

```text
typed registry -> queued sync run -> report runner -> 7/15s limiter
  -> standard POST or saved GET -> cached-page traversal
  -> committed raw page/rows -> versioned mapper -> canonical upsert
  -> PostgreSQL-only internal API -> read-only maintenance inbox
```

Initial report executions are limited to seven per rolling 15 seconds. Cached `next_page_url` requests bypass that limiter and are followed promptly because the cached run expires after roughly 30 minutes. Pagination stays enabled and the requested page size never exceeds 5,000. Standard cached pages use `POST next_page_url` with exactly `{}`; saved-report cached pages use `GET next_page_url`. A repeated URL is rejected as a loop.

Retries cover 429, transient 5xx, and network failures with bounded exponential backoff and jitter; `Retry-After` is honored. Authentication, invalid filters, malformed contracts, repeated URLs, and expired cached pages are not retried indefinitely. Logs contain report key, run ID, page, duration, status/request ID, and counts—not authorization headers, credentials, raw rows, or pagination query strings.

Each page transaction commits `appfolio_report_rows` before mapping starts. Rows retain raw JSON, checksum, page/row identity, discovered IDs, mapper version/status, and mapping errors. Stable AppFolio IDs drive canonical upserts; a rerun creates a new immutable run while reusing canonical identities. Duplicate delivery within a run is idempotent. Stored rows can be replayed after mapper upgrades. Mapping failures retain the evidence and produce `partially_failed`; report/pagination/contract failures produce `failed` plus a structured `sync_errors` record.

The API and worker set organization context on every PostgreSQL connection, and forced row-level security provides defense in depth. Dashboard reads never invoke AppFolio. The browser-cookie connector is excluded from Phases 0–3; Phase 4+ may assess a disabled, read-only communication-history adapter after a separate security review.
