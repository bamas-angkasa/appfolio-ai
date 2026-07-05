# AppFolio Report Contract

All standard reports use `POST /api/v2/reports/{endpoint}?limit=5000`; their cached pages use `POST next_page_url` with `{}`. Saved reports use `GET /api/v2/reports/saved/{uuid}.json?limit=5000`, including cached pages, and reject runtime filters. `columns` is deliberately configurable while sanitized production fixtures and exact account-specific headings are collected.

| Registry key / endpoint | Allowed filters | Required fields | Optional IDs | Canonical destination | Precedence | Fixture and unresolved contract |
|---|---|---|---|---|---|---|
| `property_directory.json` | property IDs/visibility, columns | property_id, property_name | none | properties | Primary | `internal/reports/fixtures/property_directory.json`; confirm address heading |
| `unit_directory.json` | property IDs/visibility, columns | unit_id, property_id | none | units | Primary | `internal/reports/fixtures/unit_directory.json`; confirm unit label/address headings |
| `tenant_directory.json` | property IDs, tenant statuses, columns | tenant_id | property_id, unit_id, occupancy_id | people; tenant occupancies when stable IDs exist | Primary person source | `internal/reports/fixtures/tenant_directory.json`; validate occupancy fields across statuses |
| `rent_roll.json` | property IDs, tenant statuses, as-of date, columns | property_id, unit_id | tenant_id, occupancy_id | tenant_occupancies | Primary relationship source | No fixture; capture date/status semantics |
| `rent_roll_itemized.json` | property IDs, as-of date, columns | property_id, unit_id | tenant_id, occupancy_id, transaction_id | financial_snapshots | Enrichment, manager-only | No fixture; confirm transaction and amount headings |
| `owner_directory.json` | property IDs/visibility, columns | owner_id | property_id, company_id | people; owners | Primary | `internal/reports/fixtures/owner_directory.json`; confirm property ownership join |
| `homeowner_directory.json` | property IDs/visibility, columns | homeowner_id | property_id, unit_id | people; homeowners | Primary | Disabled; capture fixture and association fields |
| `vendor_directory.json` | vendor statuses, columns | vendor_id | company_id | people; vendors | Primary | `internal/reports/fixtures/vendor_directory.json`; confirm company relationship |
| `work_order.json` | property/date/status/type/priority/user filters, columns | work_order_id, property_id, status | unit_id, tenant_id, homeowner_id, owner_id, vendor_id, project_id | work_orders; participants | Primary | `internal/reports/fixtures/work_order.json`; confirm completion and cost fields |
| `work_order_labor_summary.json` | property/date filters, columns | work_order_id | vendor_id, transaction_id | work_order_costs | Enrichment | Disabled; confirm labor amount and transaction headings |
| `purchase_order.json` | property/date filters, columns | transaction_id | work_order_id, vendor_id, project_id | work_order_costs | Enrichment | Disabled; confirm work-order join |
| `tenant_unpaid_charges_summary.json` | property/as-of/status filters, columns | tenant_id | property_id, unit_id, occupancy_id, transaction_id | financial_snapshots | Enrichment, manager-only | Disabled; confirm as-of date and charge fields |

Primary standard reports win when a saved report supplies the same canonical attribute. The saved definitions below are disabled until their environment-backed UUIDs and sanitized fixtures are supplied; their stored AppFolio filters cannot be changed at runtime:

- BUILD REVIEW - Properties & Associations; Owners; Homeowner Directory; Rent Roll; Rent Roll (Itemized); Rentable Items; Security Deposits; Tenant Late Fees; Vendors
- Smart Maintenance Property Directory; Urgent WO; old WO; Copy of old WO; Maintenance Bill Detail
- FINANCIAL REVIEW - Tenant Balances; Tenant Prepayments

Every raw row extracts `property_id`, `unit_id`, `tenant_id`, `occupancy_id`, `owner_id`, `homeowner_id`, `vendor_id`, `company_id`, `work_order_id`, `project_id`, and `transaction_id` when present. A missing stable ID preserves and flags the row. Fallback matching is currently unconfigured and therefore rejected; a future report may enable normalized name + property + unit + address only after ambiguity tests establish a unique match. Ambiguous matches must never mutate canonical data.
