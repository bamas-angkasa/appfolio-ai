# AppFolio Reports API Sync Architecture

AppFolio is integrated as a report producer, not an object CRUD service. Standard reports are executed with `POST /api/v2/reports/{report_name}.json`; saved reports are read with `GET /api/v2/reports/saved/{uuid}.json`. Basic Auth uses an AppFolio Client ID and Client Secret.

The system persists every raw page and row before mapping. Dashboard APIs read only canonical PostgreSQL tables and never call AppFolio live.

```text
registry → runner → 7/15s limiter → report API → next_page_url
        → committed raw rows → versioned mapper → canonical upsert → API → inbox
```

Initial report calls are limited to seven per rolling 15 seconds. Cached `next_page_url` requests are not charged to that limiter and are followed immediately because they expire after roughly 30 minutes. Pagination stays enabled and page size never exceeds 5,000.

Standard cached pages use `POST next_page_url` with exactly `{}`; saved-report cached pages use `GET next_page_url`. Reusing the initial standard filters on a cached URL is invalid.

Retries cover 429, 5xx, and transient network failures with bounded exponential backoff and jitter. Authentication, invalid filters, malformed contracts, repeated pagination URLs, and exhausted cached pages fail the run. Logs contain safe identifiers only.

The browser-cookie connector is excluded. Phase 4 may introduce a disabled, read-only adapter for communication history after a separate security review.
