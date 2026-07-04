# AppFolio Reports API v2: Go Integration Guide

This document describes how to call AppFolio Property Manager's Reports API v2 and how to implement a reliable Go client. It combines the supplied AppFolio API documentation snapshot with live, read-only verification against the Vantage Asset Management AppFolio database on 2026-07-04.

Do not treat the Reports API as an object CRUD API. Each endpoint executes a report and returns rows whose fields are selected by the report's `columns` option or by a saved report's stored configuration.

## Base URL and authentication

```text
https://{database}.appfolio.com/api/v2/reports
```

Every request uses HTTP Basic Authentication:

```text
username = AppFolio Client ID
password = AppFolio Client Secret
```

Required headers:

```http
Accept: application/json
Content-Type: application/json
```

Keep credentials in environment variables and never place them in source code, URLs, logs, error messages, fixtures, or committed curl examples.

```text
APPFOLIO_BASE_URL=https://your-database.appfolio.com
APPFOLIO_CLIENT_ID=...
APPFOLIO_CLIENT_SECRET=...
```

In Go, use `request.SetBasicAuth(clientID, clientSecret)`. Do not construct a URL containing the credentials.

## Two report execution models

| Report type | Initial request | Filters | Columns | Subsequent pages |
|---|---|---|---|---|
| Standard report | `POST /api/v2/reports/{report}.json` | JSON request body | Selected in `columns` | `POST next_page_url` with `{}` |
| Saved report | `GET /api/v2/reports/saved/{uuid}.json` | Stored in AppFolio; runtime filters rejected | Stored in AppFolio | `GET next_page_url` |

The saved-report pagination method above was verified live. Standard-report pagination was also verified live: `GET` returned 404, reposting the original filters returned 400, and `POST` with `{}` returned the next page successfully.

This distinction must be retained in client state. Do not unconditionally change every `next_page_url` request to GET.

## Standard reports

Execute a standard report with a JSON body:

```http
POST /api/v2/reports/homeowner_directory.json?limit=5000
Content-Type: application/json
```

```json
{
  "property_visibility": "active",
  "properties": {
    "properties_ids": [],
    "property_groups_ids": [],
    "portfolios_ids": [],
    "owners_ids": []
  },
  "tenant_statuses": ["0"],
  "homeowner_visibility": "active",
  "display_only_primary_homeowners": "1",
  "hoa_homeowner_directory_exclusions": "1",
  "columns": [
    "homeowner",
    "first_name",
    "last_name",
    "property_name",
    "property_id",
    "unit",
    "unit_id",
    "selected_tenant_id",
    "occupancy_id",
    "status",
    "emails",
    "phone_numbers"
  ]
}
```

This exact column selection returned HTTP 200 in the live probe. Prefer stable ID columns such as `property_id`, `unit_id`, `occupancy_id`, `tenant_id`, `owner_id`, `vendor_id`, `work_order_id`, and `transaction_id` whenever a report exposes them. Names and formatted addresses are not safe relational keys.

Common request conventions:

- `columns` selects returned fields. Omitting it generally requests all available columns.
- Property filters commonly contain `properties_ids`, `property_groups_ids`, `portfolios_ids`, and `owners_ids`.
- Visibility and status values are report-specific. Do not invent friendly values; preserve the values specified by that report's schema.
- Dates use `YYYY-MM-DD`, months use `YYYY-MM`, and timestamps use UTC ISO 8601.
- Amounts are commonly returned as decimal strings rather than JSON numbers.
- Some filters are mandatory. Validate them before sending the request.

The supplied documentation identifies these notable required-filter rules:

| Report | Required filter |
|---|---|
| Balance Sheet | properties |
| Check Register Detail | `from_date` |
| Deposit Register | `from_date`, `to_date` |
| Payment Plans | `from_date` |
| Prospect Source Tracking | `from_date` |
| Receivables Activity | `from_date` |
| Rental Applications | `from_date` |
| Survey Responses | `from_date` |

Always consult the individual endpoint schema when adding a report to the registry; other report-specific fields may also be required.

## Saved reports

A saved report is executed by UUID:

```http
GET /api/v2/reports/saved/{uuid}.json?limit=5000
```

Saved reports use filters, visible columns, sorting, and configuration stored in AppFolio. They do not accept runtime report filters. The UUID is available in the URL when the saved report is opened in AppFolio.

Saved report query parameters:

| Parameter | Meaning |
|---|---|
| `page` | Zero-indexed page number; normally use the value in `next_page_url` |
| `limit` | Maximum rows per page, up to 5,000; default 5,000 |
| `metadata_id` | Cached execution identifier supplied by `next_page_url` |
| `paginate_results` | Defaults to `true`; disabling it changes the response shape |

Report Builder saved reports are supported, with constraints:

- Reports combining more than three reports return 422.
- Only columns visible in the UI are returned.
- Combined reports may contain duplicate column names.
- The component report schemas are needed to interpret fields correctly.

The live saved report `9b1318b1-8605-11eb-8c51-06ec505b113e` returned only `name`, `properties_owned`, `phone_numbers`, `email`, and `address`. It is useful for display or enrichment, but it lacks stable owner and property IDs and must not be the sole source for relational owner-property links.

## Response shapes

With pagination enabled, standard and saved reports return:

```json
{
  "results": [
    {
      "property_id": 123,
      "property_name": "Example Property"
    }
  ],
  "next_page_url": "/api/v2/reports/example.json?limit=5000&metadata_id=...&page=1"
}
```

`next_page_url` is commonly a relative path. Resolve it against the configured AppFolio base URL. Do not assume it is an absolute URL.

When `paginate_results=false`, the response is a bare JSON array rather than an object containing `results`. Avoid this option for production syncs: it can create very large responses and long-running report generation. If it is unavoidable, use a restrictive date range and support both response shapes explicitly.

## Pagination protocol

Use AppFolio's returned URL exactly. It carries `metadata_id`, page number, selected columns, and other cached-execution information.

### Standard report pagination

```text
1. POST report endpoint with filters and selected columns.
2. Persist/process response.results.
3. Resolve response.next_page_url against APPFOLIO_BASE_URL.
4. POST the resolved URL with the JSON body {}.
5. Repeat until next_page_url is null or empty.
```

Do not resend the initial filters on later pages. AppFolio returns 400 because `metadata_id` and report filters cannot be supplied together.

### Saved report pagination

```text
1. GET saved report endpoint with limit.
2. Persist/process response.results.
3. Resolve response.next_page_url against APPFOLIO_BASE_URL.
4. GET the resolved URL.
5. Repeat until next_page_url is null or empty.
```

Cached report results expire after approximately 30 minutes. Consume all pages promptly. An expired `metadata_id` can return 410; restart from the initial report request instead of retrying the expired page forever.

Pagination requests using `next_page_url` are exempt from the normal rate limit. Still use bounded timeouts and cancellation.

## Rate limits and retries

Initial report executions are limited to seven requests per rolling 15 seconds. Stagger concurrent syncs through a shared process-level limiter.

Recommended retry policy:

| Condition | Retry? | Action |
|---|---|---|
| Network timeout/reset | Yes | Bounded exponential backoff with jitter |
| 429 | Yes | Honor `Retry-After`, otherwise back off |
| 500 and other 5xx | Yes | Bounded exponential backoff with jitter |
| 400 | No | Correct request syntax, filters, or pagination body |
| 401 | No | Correct or rotate credentials |
| 403 | No | Grant saved-report/report permission |
| 404 | No | Correct endpoint/UUID/method |
| 406 | No | Send both JSON headers correctly |
| 410 | Restart run | Cached `metadata_id` expired |
| 422 | No | Correct report generation or Report Builder composition |

Use a retry budget, propagate `context.Context`, and never retry indefinitely.

## Go data types

Report rows vary by endpoint and selected columns, so the transport layer should preserve raw JSON:

```go
type Page struct {
	Results     []map[string]any `json:"results"`
	NextPageURL string           `json:"next_page_url"`
}

type ReportKind string

const (
	StandardReport ReportKind = "standard"
	SavedReport    ReportKind = "saved"
)
```

Store raw rows before mapping them into typed canonical models. This preserves evidence when AppFolio adds, removes, or renames columns.

Amounts should be parsed with a decimal library or retained as strings until database insertion; avoid `float64` for money. Parse dates and timestamps only after checking for blank values and the expected format. External numeric IDs can be normalized to strings in canonical storage to avoid inconsistent JSON number/string representations between reports.

## Go request state machine

The runner needs to carry the report kind across every page:

```go
func nextRequest(kind ReportKind, nextURL string) (method string, body []byte) {
	switch kind {
	case StandardReport:
		return http.MethodPost, []byte(`{}`)
	case SavedReport:
		return http.MethodGet, nil
	default:
		panic("unsupported report kind")
	}
}
```

Initial request construction is separate:

```go
// Standard: POST /api/v2/reports/{endpoint}.json with report filters.
// Saved:    GET  /api/v2/reports/saved/{uuid}.json?limit={pageSize}.
```

For every request:

1. Resolve relative URLs against the configured base URL.
2. Reject schemes other than HTTPS in production.
3. Reject pagination hosts outside the configured AppFolio host boundary.
4. attach Basic Auth and `Accept: application/json`.
5. Set `Content-Type: application/json` for POST requests, including `{}` page requests.
6. Limit response body size before decoding.
7. Require a non-null `results` array when pagination is enabled.
8. Detect repeated pagination URLs to prevent loops.
9. Redact query strings because `metadata_id` is a short-lived access token to cached results.

## Curl examples

PowerShell standard report:

```powershell
curl.exe --request POST `
  "$env:APPFOLIO_BASE_URL/api/v2/reports/homeowner_directory.json?limit=5000" `
  --user "$($env:APPFOLIO_CLIENT_ID):$($env:APPFOLIO_CLIENT_SECRET)" `
  --header "Accept: application/json" `
  --header "Content-Type: application/json" `
  --data-binary "@homeowner-request.json"
```

PowerShell saved report:

```powershell
curl.exe --request GET `
  "$env:APPFOLIO_BASE_URL/api/v2/reports/saved/$env:APPFOLIO_SAVED_UUID.json?limit=5000" `
  --user "$($env:APPFOLIO_CLIENT_ID):$($env:APPFOLIO_CLIENT_SECRET)" `
  --header "Accept: application/json" `
  --header "Content-Type: application/json"
```

Never commit the request file if it contains private filters or identifiers.

## Report registry design

Represent every enabled report as configuration rather than scattering endpoint knowledge throughout handlers:

```go
type Definition struct {
	Key            string
	Kind           ReportKind
	Endpoint       string // standard only
	UUID           string // saved only, loaded from environment
	RequiredFields []string
	OptionalIDs    []string
	AllowedFilters []string
	DefaultPayload map[string]any
	Enabled        bool
}
```

The registry should:

- Reject unknown or disabled report keys.
- Allow-list standard-report filters.
- Reject every runtime filter for saved reports.
- Keep saved UUIDs in environment configuration.
- Declare required stable fields for mapping.
- Disable a report until a sanitized fixture confirms its real response columns.

## Testing requirements

Use `httptest.Server` to lock down the protocol:

- Standard initial page is POST with filters, `limit`, and pagination enabled.
- Standard next page is POST with exactly `{}` and JSON content type.
- Saved initial and subsequent pages are GET with no body.
- Relative `next_page_url` values resolve correctly.
- Basic Auth is present without appearing in logs.
- A repeated next URL is rejected.
- 429/5xx/network errors retry; 400/401/403/404/406/422 do not.
- 410 restarts or fails the report run with a specific expired-cache classification.
- Malformed JSON and missing `results` fail safely.
- Cancellation stops waiting and retry sleep.
- Responses larger than the configured limit are rejected.
- Query strings and credentials are redacted from logs and errors.

Use sanitized fixtures captured from the actual account because AppFolio column availability depends on report type, selected columns, permissions, and saved-report configuration.

## Standard report endpoint catalog

All standard endpoints use `POST /api/v2/reports{path}`. The supplied API documentation snapshot exposes 108 standard report paths:

```text
/additional_fees.json
/aged_payables_summary.json
/aged_receivables_detail.json
/amenities_by_property.json
/annual_budget_comparative.json
/annual_budget_forecast.json
/association_work_order.json
/bill_detail.json
/board_of_directors.json
/budget_comparative.json
/budget_comparison.json
/cancelled_processes.json
/cash_flow.json
/cash_flow_comparison.json
/cash_flow_detail.json
/charge_detail.json
/completed_processes.json
/delinquency.json
/delinquency_as_of.json
/dues_roll.json
/dues_roll_itemized.json
/eligible_debt_summary.json
/email_delivery_errors.json
/expense_register.json
/fixed_assets.json
/flows_assigned_tasks.json
/fund_balance_sheet.json
/fund_balance_sheet_active_funds.json
/fund_income_statement.json
/guest_card_inquiries.json
/guest_cards.json
/historical_advertised_rent.json
/homeowner_delinquency.json
/homeowner_delinquency_as_of.json
/homeowner_directory.json
/homeowner_ledger.json
/homeowner_prepayment_balance.json
/homeowner_resale.json
/homeowner_vehicle_info.json
/in_progress_workflows.json
/inactive_guest_cards.json
/income_register.json
/inspection_detail.json
/inventory_status.json
/inventory_usage.json
/keys_detail.json
/late_fee_policy_comparison.json
/lease_expiration_detail.json
/lease_expiration_summary.json
/lease_history.json
/leasing_agent_performance.json
/leasing_funnel_performance.json
/leasing_summary.json
/occupancy_custom_fields.json
/occupancy_summary.json
/owner_custom_fields.json
/owner_directory.json
/owner_leasing.json
/owner_withholdings.json
/owner1099.json
/owner1099_detail.json
/payment_plans.json
/premium_leads_billing_detail.json
/project_budget_detail.json
/project_directory.json
/property_budget.json
/property_custom_fields.json
/property_directory.json
/property_group_directory.json
/property_staff_assignments.json
/prospect_source_tracking.json
/purchase_order.json
/receivables_activity.json
/renewal_summary.json
/rent_roll.json
/rent_roll_commercial.json
/rent_roll_itemized.json
/rentable_items.json
/rental_applications.json
/renter_directory.json
/resident_financial_activity.json
/security_deposit_funds_detail.json
/showings.json
/student_housing_rent_roll_by_bed.json
/surveys_summary.json
/tenant_debt_collections_status.json
/tenant_directory.json
/tenant_ledger.json
/tenant_tickler.json
/tenant_transactions_summary.json
/tenant_unpaid_charges_summary.json
/tenant_vehicle_info.json
/twelve_month_cash_flow.json
/unit_custom_fields.json
/unit_directory.json
/unit_inspection.json
/unit_turn_detail.json
/unit_vacancy.json
/unpaid_balances_by_month.json
/upcoming_activities.json
/vendor_custom_fields.json
/vendor_directory.json
/vendor_ledger.json
/vendor_ledger_enhanced.json
/vendor1099.json
/violation_detail.json
/work_order.json
/work_order_labor_summary.json
```

The saved endpoint is separate:

```text
GET /api/v2/reports/saved/{uuid}.json
```

Endpoint availability, permissions, filter schemas, enums, and columns may change. Before enabling a new endpoint, compare the current AppFolio schema, run a limited live probe, capture a sanitized fixture, declare stable IDs, and add contract tests.

## Production sync checklist

1. Select the smallest set of authoritative reports needed for canonical entities.
2. Include stable IDs and explicit columns.
3. Use pagination with a maximum page size of 5,000.
4. Follow the correct method/body for the report kind.
5. Persist raw run/page/row evidence before mapping.
6. Validate required fields per row and quarantine failures.
7. Apply rate limiting only to initial report generation calls.
8. Retry only transient failures.
9. Keep credentials, UUIDs, metadata IDs, and tenant data out of logs.
10. Monitor row counts, page counts, mapping failures, duration, and schema drift.

