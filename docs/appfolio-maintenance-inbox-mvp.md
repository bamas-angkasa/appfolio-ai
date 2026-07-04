# Maintenance Inbox MVP

The inbox is read-only and backed entirely by normalized PostgreSQL data. It displays work-order ID, status, priority, type, dates, property/unit, assigned user, description, source report/raw-row reference, and sync freshness. Tenant/homeowner, owner, vendor, and costs appear only after stable report links exist.

Missing values render as “Not provided by official source.” Owner and financial context is manager-only and must not enter future tenant DTOs. There are no AI drafts, send controls, scraper calls, or AppFolio mutations.
