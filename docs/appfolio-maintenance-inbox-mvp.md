# Maintenance Inbox MVP

The inbox is read-only and backed entirely by normalized PostgreSQL data. Dashboard requests never call AppFolio. List and detail responses expose work-order ID, status, priority, type, dates, property/unit, assigned user, description, source report/raw-row reference, and sync freshness. Tenant/homeowner, owner, vendor, and costs appear only after stable report links exist.

Missing values render as "Not provided by official source." Owner and financial context is manager-only and must not enter future tenant DTOs. There are no AI drafts, send controls, scraper calls, or AppFolio mutations.

The API supports cursor pagination and filters for search text, property, unit, tenant, status, priority, and source report. Property, unit, tenant, owner, and vendor directories are canonical lookups; owner lookup requires manager authorization.
