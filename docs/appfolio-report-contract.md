# AppFolio Report Contract

| Registry key | Method | Required IDs/fields | Canonical target | Role | Fixture / unresolved work |
|---|---|---|---|---|---|
| property_directory | POST | property_id, property_name | properties | Primary | Capture sanitized response; confirm address headings |
| unit_directory | POST | unit_id, property_id | units | Primary | Confirm unit label/address headings |
| tenant_directory | POST | tenant_id | people/tenant role | Primary | Confirm occupancy_id availability |
| rent_roll | POST | property_id, unit_id; tenant_id/occupancy_id expected | tenant_occupancies | Primary relationship | Capture fixture and date/status filters |
| rent_roll_itemized | POST | property_id, unit_id, transaction_id if exposed | financial_snapshots | Enrichment | Restricted manager-only output |
| owner_directory | POST | owner_id; property_id preferred | people/owners | Primary | Confirm property ownership link fields |
| homeowner_directory | POST | homeowner_id; property_id preferred | people/homeowners | Primary | Disabled pending fixture |
| vendor_directory | POST | vendor_id; company_id optional | people/vendors | Primary | Confirm company relationship |
| work_order | POST | work_order_id, property_id, status; unit_id preferred | work_orders | Primary | Confirm tenant/vendor/assigned-user IDs |
| work_order_labor_summary | POST | work_order_id | work_order_costs | Enrichment | Confirm transaction/project IDs |
| purchase_order | POST | transaction_id; work_order_id preferred | work_order_costs | Enrichment | Confirm work-order join |
| tenant_unpaid_charges_summary | POST | tenant_id; occupancy_id preferred | financial_snapshots | Enrichment | Manager-only; confirm as-of date |
| configured saved reports | GET | UUID and report-specific IDs | validation/enrichment | Secondary | All UUIDs and columns remain TODO |

Standard report filters are allow-listed per registry definition. Saved report filters are stored by AppFolio and cannot be overridden at runtime. Primary reports win over saved enrichment when both provide the same canonical field.

All identifiers `property_id`, `unit_id`, `tenant_id`, `occupancy_id`, `owner_id`, `homeowner_id`, `vendor_id`, `company_id`, `work_order_id`, `project_id`, and `transaction_id` are extracted into raw-row metadata when present. Missing IDs remain visible as mapping errors. Fallback matching is disabled until an individual report contract defines an unambiguous normalized name/property/unit/address key.
