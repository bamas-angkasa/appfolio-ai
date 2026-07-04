package reports

import (
	"fmt"
	"strings"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
)

type Kind string

const (
	Standard Kind = "standard"
	Saved    Kind = "saved"
)

type Definition struct {
	Key            string         `json:"key"`
	DisplayName    string         `json:"display_name"`
	Kind           Kind           `json:"kind"`
	Endpoint       string         `json:"endpoint,omitempty"`
	UUID           string         `json:"uuid,omitempty"`
	Entity         string         `json:"entity"`
	SyncMode       string         `json:"sync_mode"`
	RequiredFields []string       `json:"required_fields"`
	OptionalIDs    []string       `json:"optional_ids,omitempty"`
	AllowedFilters []string       `json:"allowed_filters,omitempty"`
	DefaultPayload map[string]any `json:"default_payload,omitempty"`
	Enabled        bool           `json:"enabled"`
}
type Registry map[string]Definition

func DefaultRegistry(cfg config.Config) Registry {
	r := Registry{}
	add := func(key, entity, mode string, required, optional, filters []string, payload map[string]any, enabled bool) {
		r[key] = Definition{Key: key, DisplayName: key, Kind: Standard, Endpoint: key + ".json", Entity: entity, SyncMode: mode, RequiredFields: required, OptionalIDs: optional, AllowedFilters: filters, DefaultPayload: payload, Enabled: enabled}
	}
	directoryFilters := []string{"property_ids", "property_visibility", "columns"}
	add("property_directory", "property", "full_refresh", []string{"property_id", "property_name"}, nil, directoryFilters, map[string]any{"property_visibility": "active", "columns": []string{}}, true)
	add("unit_directory", "unit", "full_refresh", []string{"unit_id", "property_id"}, nil, directoryFilters, map[string]any{"property_visibility": "active", "columns": []string{}}, true)
	add("tenant_directory", "tenant", "full_refresh", []string{"tenant_id"}, []string{"property_id", "unit_id", "occupancy_id"}, []string{"property_ids", "tenant_statuses", "columns"}, map[string]any{"tenant_statuses": []string{"current"}, "columns": []string{}}, true)
	add("rent_roll", "occupancy", "full_refresh", []string{"property_id", "unit_id"}, []string{"tenant_id", "occupancy_id"}, []string{"property_ids", "tenant_statuses", "as_of_date", "columns"}, map[string]any{"columns": []string{}}, false)
	add("rent_roll_itemized", "financial_snapshot", "snapshot", []string{"property_id", "unit_id"}, []string{"tenant_id", "occupancy_id", "transaction_id"}, []string{"property_ids", "as_of_date", "columns"}, map[string]any{"columns": []string{}}, false)
	add("owner_directory", "owner", "full_refresh", []string{"owner_id"}, []string{"property_id", "company_id"}, directoryFilters, map[string]any{"property_visibility": "active", "columns": []string{}}, true)
	add("homeowner_directory", "homeowner", "full_refresh", []string{"homeowner_id"}, []string{"property_id", "unit_id"}, directoryFilters, map[string]any{"property_visibility": "active", "columns": []string{}}, false)
	add("vendor_directory", "vendor", "full_refresh", []string{"vendor_id"}, []string{"company_id"}, []string{"vendor_statuses", "columns"}, map[string]any{"vendor_statuses": []string{"active"}, "columns": []string{}}, true)
	add("work_order", "work_order", "date_range", []string{"work_order_id", "property_id", "status"}, []string{"unit_id", "tenant_id", "homeowner_id", "owner_id", "vendor_id", "project_id"}, []string{"property_ids", "from_date", "to_date", "work_order_statuses", "work_order_types", "priority", "assigned_user", "created_by", "columns"}, map[string]any{"property_visibility": "active", "priority": "All", "assigned_user": "All", "created_by": "All", "status_date": "all", "work_order_statuses": []string{"0", "10", "1", "2", "9", "3", "6", "8", "12"}, "work_order_types": []string{"unit_turn", "tenant_requested", "internal"}, "columns": []string{}}, true)
	add("work_order_labor_summary", "work_order_cost", "date_range", []string{"work_order_id"}, []string{"vendor_id", "transaction_id"}, []string{"property_ids", "from_date", "to_date", "columns"}, map[string]any{"columns": []string{}}, false)
	add("purchase_order", "work_order_cost", "date_range", []string{"transaction_id"}, []string{"work_order_id", "vendor_id", "project_id"}, []string{"property_ids", "from_date", "to_date", "columns"}, map[string]any{"columns": []string{}}, false)
	add("tenant_unpaid_charges_summary", "financial_snapshot", "snapshot", []string{"tenant_id"}, []string{"property_id", "unit_id", "occupancy_id", "transaction_id"}, []string{"property_ids", "as_of_date", "tenant_statuses", "columns"}, map[string]any{"columns": []string{}}, false)

	display := map[string]string{"build_review_properties_associations": "BUILD REVIEW - Properties & Associations", "build_review_owners": "BUILD REVIEW - Owners", "build_review_homeowner_directory": "BUILD REVIEW - Homeowner Directory", "build_review_rent_roll": "BUILD REVIEW - Rent Roll", "build_review_rent_roll_itemized": "BUILD REVIEW - Rent Roll (Itemized)", "build_review_rentable_items": "BUILD REVIEW - Rentable Items", "build_review_security_deposits": "BUILD REVIEW - Security Deposits", "build_review_tenant_late_fees": "BUILD REVIEW - Tenant Late Fees", "build_review_vendors": "BUILD REVIEW - Vendors", "smart_maintenance_property_directory": "Smart Maintenance Property Directory", "urgent_wo": "Urgent WO", "old_wo": "old WO", "copy_of_old_wo": "Copy of old WO", "maintenance_bill_detail": "Maintenance Bill Detail", "financial_review_tenant_balances": "FINANCIAL REVIEW - Tenant Balances", "financial_review_tenant_prepayments": "FINANCIAL REVIEW - Tenant Prepayments"}
	for key, name := range display {
		uuid := cfg.SavedReportUUIDs[key]
		r[key] = Definition{Key: key, DisplayName: name, Kind: Saved, UUID: uuid, Entity: "enrichment", SyncMode: "saved_report", RequiredFields: []string{}, Enabled: uuid != ""}
	}
	r["urgent_wo"] = withRequired(r["urgent_wo"], "work_order", []string{"work_order_id"})
	return r
}

func withRequired(d Definition, entity string, fields []string) Definition {
	d.Entity = entity
	d.RequiredFields = fields
	return d
}
func (r Registry) Resolve(key string, filters map[string]any) (Definition, map[string]any, error) {
	d, ok := r[key]
	if !ok || !d.Enabled {
		return Definition{}, nil, fmt.Errorf("report %q is unknown or disabled", key)
	}
	if d.Kind == Saved && len(filters) > 0 {
		return Definition{}, nil, fmt.Errorf("saved reports do not accept runtime filters")
	}
	allowed := map[string]bool{}
	for _, k := range d.AllowedFilters {
		allowed[k] = true
	}
	payload := map[string]any{}
	for k, v := range d.DefaultPayload {
		payload[k] = v
	}
	for k, v := range filters {
		if !allowed[k] {
			return Definition{}, nil, fmt.Errorf("filter %q is not allowed", k)
		}
		payload[k] = v
	}
	return d, payload, nil
}
func NormalizeField(s string) string {
	return strings.Trim(strings.ToLower(strings.NewReplacer(" ", "_", "-", "_").Replace(s)), "_")
}
