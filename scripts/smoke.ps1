param(
  [string]$ApiUrl = "http://localhost:8080",
  [string]$ManagerToken = $env:APP_MANAGER_TOKEN,
  [string]$StaffToken = $env:APP_STAFF_TOKEN
)
$ErrorActionPreference = "Stop"
if (-not $ManagerToken -or -not $StaffToken) { throw "APP_MANAGER_TOKEN and APP_STAFF_TOKEN are required" }
$managerHeaders = @{ Authorization = "Bearer $ManagerToken" }
$staffHeaders = @{ Authorization = "Bearer $StaffToken" }

Invoke-RestMethod "$ApiUrl/health/live" | Out-Null
Invoke-RestMethod "$ApiUrl/health/ready" | Out-Null

$runIds = @()
foreach ($report in @("property_directory", "unit_directory", "tenant_directory", "owner_directory", "vendor_directory", "work_order")) {
  $response = Invoke-RestMethod -Method Post -Uri "$ApiUrl/api/v1/sync-runs" -Headers $managerHeaders -ContentType "application/json" -Body (@{ report_key = $report; filters = @{} } | ConvertTo-Json)
  if ($response.status -ne "pending") { throw "$report did not enter pending state" }
  $runIds += $response.id
  $deadline = (Get-Date).AddSeconds(60)
  do {
    Start-Sleep -Milliseconds 250
    $run = Invoke-RestMethod "$ApiUrl/api/v1/sync-runs/$($response.id)" -Headers $managerHeaders
    if ((Get-Date) -gt $deadline) { throw "$report did not finish before timeout" }
  } while ($run.status -in @("pending", "running"))
  if ($run.status -ne "succeeded") { throw "$report ended as $($run.status): $($run.error_summary)" }
}

$inbox = Invoke-RestMethod "$ApiUrl/api/v1/work-orders?status=Open&priority=Urgent&source=work_order&limit=10" -Headers $staffHeaders
if ($inbox.items.Count -lt 1) { throw "fixture work order is missing from the filtered inbox" }
if (-not $inbox.items[0].tenant -or -not $inbox.items[0].vendor) { throw "staff inbox is missing linked non-private participants" }
if ($inbox.items[0].owner -or $inbox.items[0].cost_total) { throw "staff inbox leaked manager-only context" }
$managerInbox = Invoke-RestMethod "$ApiUrl/api/v1/work-orders?status=Open&priority=Urgent&source=work_order&limit=10" -Headers $managerHeaders
if (-not $managerInbox.items[0].owner) { throw "manager inbox is missing owner context" }
$detailAsStaff = Invoke-RestMethod "$ApiUrl/api/v1/work-orders/$($inbox.items[0].id)" -Headers $staffHeaders
if ($detailAsStaff.owner -or $detailAsStaff.cost_total) { throw "staff response leaked manager-only context" }
$detailAsManager = Invoke-RestMethod "$ApiUrl/api/v1/work-orders/$($inbox.items[0].id)" -Headers $managerHeaders
if (-not $detailAsManager.owner -or -not $detailAsManager.vendor -or -not $detailAsManager.tenant) { throw "manager detail is missing linked context" }

try {
  Invoke-RestMethod "$ApiUrl/api/v1/owners" -Headers $staffHeaders | Out-Null
  throw "staff unexpectedly accessed owner directory"
} catch {
  if ($_.Exception.Response.StatusCode.value__ -ne 403) { throw }
}

foreach ($directory in @("properties", "units", "tenants", "occupancies", "owners", "vendors")) {
  $headers = if ($directory -eq "owners") { $managerHeaders } else { $staffHeaders }
  $page = Invoke-RestMethod "$ApiUrl/api/v1/$directory?page=1&page_size=10" -Headers $headers
  if ($page.total -lt 1) { throw "$directory canonical directory is empty after successful report sync" }
}
$health = Invoke-RestMethod "$ApiUrl/api/v1/integration-health" -Headers $managerHeaders
foreach ($report in @("property_directory", "unit_directory", "tenant_directory", "owner_directory", "vendor_directory", "work_order")) {
  $source = $health.report_sources | Where-Object { $_.key -eq $report }
  if (-not $source -or $source.status -ne "succeeded" -or $source.canonical_count -lt 1) { throw "$report health does not prove a successful canonical sync" }
}
try {
  Invoke-RestMethod "$ApiUrl/api/v1/communications" -Headers $staffHeaders | Out-Null
  throw "staff unexpectedly accessed communications"
} catch {
  if ($_.Exception.Response.StatusCode.value__ -ne 403) { throw }
}

Write-Host "Smoke test passed: six reports, canonical directories, health evidence, filters, and sensitive-data authorization are correct."
