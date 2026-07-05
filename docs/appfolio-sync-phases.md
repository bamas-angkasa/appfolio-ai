# Reports-First Delivery Phases

1. **Phase 0:** validate report methods, filters, headings, stable IDs, saved UUIDs, and sanitized fixtures; maintain the contract matrix.
2. **Phase 1:** establish PostgreSQL raw/canonical schemas, report registry, API/worker boundaries, organization scoping, and operational logging.
3. **Phase 2:** run the six enabled reports, persist raw rows first, normalize idempotently, expose immutable run status, and support manual development triggers.
4. **Phase 3:** ship a read-only maintenance inbox and detail view from canonical data.
5. **Phase 4+:** optionally assess read-only browser/cookie email/SMS enrichment. It is never a prerequisite for official sync.

## TODO

- Capture sanitized fixtures and exact column headings for every enabled report.
- Supply and validate saved-report UUID environment variables.
- Confirm standard report filter payloads against the client account.
- Add rent-roll occupancy and owner/vendor work-order participant mappers after stable join fields are confirmed.
- Replace MVP bearer tokens with production identity-provider/session integration.
- Add scheduled report execution and raw-row retention automation.
- Add saved-report UUIDs and sanitized contracts as each custom report is validated.
