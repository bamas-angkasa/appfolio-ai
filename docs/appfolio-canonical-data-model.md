# Canonical Data Model

The model represents maintenance operations independently of AppFolio column names. Immutable `appfolio_report_runs` and `appfolio_report_rows` are evidence; canonical tables are rebuildable projections.

- Property owns units.
- People receive tenant, owner, homeowner, or vendor roles without duplicating identity.
- Tenant occupancies link tenants to units.
- Work orders link to properties and optionally units; participants link tenant/homeowner/vendor/owner people.
- Costs and financial snapshots remain separate, manager-only projections.
- Every canonical record retains its AppFolio ID, checksum, sync timestamps, source report, and source raw-row reference.

Stable AppFolio IDs drive upserts. Checksums skip unchanged projections. Ambiguous fallback matches never mutate canonical records. Full refresh does not delete absent rows during MVP.
