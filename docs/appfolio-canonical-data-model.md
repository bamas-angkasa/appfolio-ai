# Canonical Data Model

The model represents maintenance operations independently of AppFolio column names. Immutable `appfolio_report_runs` and `appfolio_report_rows` are evidence; canonical tables are rebuildable projections.

- Property owns units.
- People receive tenant, owner, homeowner, or vendor roles without duplicating identity.
- Tenant occupancies link tenants to units.
- Work orders link to properties and optionally units; participants link tenant/homeowner/vendor/owner people.
- Costs and financial snapshots remain separate, manager-only projections.
- Canonical entities retain stable AppFolio IDs, checksums, source precedence, first/last-seen and last-sync timestamps, plus a source raw-row reference. `canonical_external_refs` records source report provenance independently of AppFolio report names.

Stable AppFolio IDs drive upserts. Checksums avoid changing unchanged projected fields while freshness/provenance advances. The current MVP configures no fallback key, so name/address-only rows fail mapping; ambiguous fallback matches can never mutate canonical records. Full refresh records what was seen and does not delete absent rows until each report's absence semantics are verified.
