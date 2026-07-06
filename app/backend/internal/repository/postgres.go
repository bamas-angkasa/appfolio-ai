package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/example/appfolio-ai-assistant/backend/internal/reports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct{ Pool *pgxpool.Pool }

func NewPostgres(ctx context.Context, url, organizationID string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SELECT set_config('app.organization_id',$1,false)`, organizationID)
		return err
	}
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err = p.Ping(ctx); err != nil {
		p.Close()
		return nil, err
	}
	return &Postgres{Pool: p}, nil
}
func (p *Postgres) Close()                          { p.Pool.Close() }
func (p *Postgres) Ready(ctx context.Context) error { return p.Pool.Ping(ctx) }

func (p *Postgres) UpsertReportSources(ctx context.Context, org string, registry reports.Registry) error {
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, definition := range registry {
		required, _ := json.Marshal(definition.RequiredFields)
		configuration, _ := json.Marshal(map[string]any{"display_name": definition.DisplayName, "optional_ids": definition.OptionalIDs, "allowed_filters": definition.AllowedFilters, "default_payload": definition.DefaultPayload})
		if _, err = tx.Exec(ctx, `INSERT INTO appfolio_report_sources(organization_id,registry_key,kind,endpoint,saved_uuid,entity_target,sync_mode,required_fields,config,enabled) VALUES($1,$2,$3,NULLIF($4,''),NULLIF($5,''),$6,$7,$8,$9,$10) ON CONFLICT(organization_id,registry_key) DO UPDATE SET kind=excluded.kind,endpoint=excluded.endpoint,saved_uuid=excluded.saved_uuid,entity_target=excluded.entity_target,sync_mode=excluded.sync_mode,required_fields=excluded.required_fields,config=excluded.config,enabled=excluded.enabled`, org, definition.Key, definition.Kind, definition.Endpoint, definition.UUID, definition.Entity, definition.SyncMode, required, configuration, definition.Enabled); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (p *Postgres) CreateRun(ctx context.Context, org, source string, filters map[string]any) (string, error) {
	var id string
	b, _ := json.Marshal(filters)
	err := p.Pool.QueryRow(ctx, `INSERT INTO appfolio_report_runs(organization_id,source_key,status,request_filters) VALUES($1,$2,'pending',$3) RETURNING id`, org, source, b).Scan(&id)
	return id, err
}
func (p *Postgres) SetRunStatus(ctx context.Context, id, status, summary string) error {
	_, err := p.Pool.Exec(ctx, `UPDATE appfolio_report_runs SET status=$2::sync_status,error_summary=NULLIF($3,''),started_at=CASE WHEN $2::text='running' THEN coalesce(started_at,now()) ELSE started_at END,finished_at=CASE WHEN $2::text IN ('succeeded','failed','partially_failed') THEN now() ELSE finished_at END WHERE id=$1`, id, status, summary)
	return err
}
func (p *Postgres) UpdateRunCounts(ctx context.Context, id string, mapped, failed int) error {
	_, err := p.Pool.Exec(ctx, `UPDATE appfolio_report_runs SET rows_mapped=$2,rows_failed=$3 WHERE id=$1`, id, mapped, failed)
	return err
}

func (p *Postgres) RecordRunError(ctx context.Context, runID, stage string, retryable bool, code, message string) error {
	_, err := p.Pool.Exec(ctx, `INSERT INTO sync_errors(run_id,stage,retryable,code,safe_message) VALUES($1,$2,$3,$4,$5)`, runID, stage, retryable, code, message)
	return err
}

type RawRow struct {
	ID  string
	Raw map[string]any
}

type ReplayRow struct {
	ID, Source string
	Raw        map[string]any
}

const CurrentMapperVersion = 1

func (p *Postgres) StorePage(ctx context.Context, runID, source string, page int, rows []map[string]any) ([]RawRow, error) {
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	stored := make([]RawRow, 0, len(rows))
	insertedRows := 0
	for i, row := range rows {
		raw, _ := json.Marshal(row)
		sum := sha256.Sum256(raw)
		ids := discoverIDs(row)
		var id string
		err = tx.QueryRow(ctx, `INSERT INTO appfolio_report_rows(run_id,source_key,page_number,row_number,raw_row,raw_checksum,discovered_ids) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(run_id,page_number,row_number,raw_checksum) DO NOTHING RETURNING id`, runID, source, page, i+1, raw, hex.EncodeToString(sum[:]), ids).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT id FROM appfolio_report_rows WHERE run_id=$1 AND page_number=$2 AND row_number=$3 AND raw_checksum=$4`, runID, page, i+1, hex.EncodeToString(sum[:])).Scan(&id)
		} else if err == nil {
			insertedRows++
		}
		if err != nil {
			return nil, err
		}
		stored = append(stored, RawRow{ID: id, Raw: row})
	}
	if _, err = tx.Exec(ctx, `UPDATE appfolio_report_runs SET pages_processed=GREATEST(pages_processed,$2),rows_received=rows_received+$3 WHERE id=$1`, runID, page, insertedRows); err != nil {
		return nil, err
	}
	return stored, tx.Commit(ctx)
}

func discoverIDs(row map[string]any) []byte {
	out := map[string]any{}
	for k, v := range row {
		switch normalize(k) {
		case "property_id", "unit_id", "tenant_id", "occupancy_id", "owner_id", "homeowner_id", "vendor_id", "company_id", "work_order_id", "project_id", "transaction_id":
			out[normalize(k)] = v
		}
	}
	b, _ := json.Marshal(out)
	return b
}
func normalize(s string) string {
	out := make([]rune, 0, len(s))
	underscore := false
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 32
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			out = append(out, r)
			underscore = false
		} else if !underscore {
			out = append(out, '_')
			underscore = true
		}
	}
	for len(out) > 0 && out[len(out)-1] == '_' {
		out = out[:len(out)-1]
	}
	return string(out)
}

func (p *Postgres) MapRow(ctx context.Context, org, source, rowID string, row map[string]any) error {
	n := map[string]any{}
	for k, v := range row {
		n[normalize(k)] = v
	}
	required := map[string][]string{"property_directory": {"property_id", "property_name"}, "unit_directory": {"unit_id", "property_id"}, "tenant_directory": {"tenant_id"}, "owner_directory": {"owner_id"}, "vendor_directory": {"vendor_id"}, "work_order": {"work_order_id", "property_id", "status"}}[source]
	for _, k := range required {
		if fmt.Sprint(n[k]) == "<nil>" || fmt.Sprint(n[k]) == "" {
			return p.mappingFailure(ctx, rowID, "missing required field: "+k)
		}
	}
	raw, _ := json.Marshal(n)
	sum := sha256.Sum256(raw)
	checksum := hex.EncodeToString(sum[:])
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	value := func(k string) string {
		if n[k] == nil {
			return ""
		}
		return fmt.Sprint(n[k])
	}
	mappedEntity, mappedExternalID, mappedEntityID := "", "", ""
	switch source {
	case "property_directory":
		mappedEntity, mappedExternalID = "property", value("property_id")
		err = tx.QueryRow(ctx, `INSERT INTO properties(organization_id,appfolio_id,name,address,canonical_checksum,last_synced_at,source_row_id) VALUES($1,$2,$3,NULLIF($4,''),$5,now(),$6) ON CONFLICT(organization_id,appfolio_id) DO UPDATE SET name=CASE WHEN properties.canonical_checksum<>excluded.canonical_checksum THEN excluded.name ELSE properties.name END,address=CASE WHEN properties.canonical_checksum<>excluded.canonical_checksum THEN excluded.address ELSE properties.address END,canonical_checksum=excluded.canonical_checksum,last_seen_at=now(),last_synced_at=now(),source_row_id=excluded.source_row_id RETURNING id`, org, mappedExternalID, value("property_name"), value("address"), checksum, rowID).Scan(&mappedEntityID)
	case "unit_directory":
		mappedEntity, mappedExternalID = "unit", value("unit_id")
		err = tx.QueryRow(ctx, `INSERT INTO units(organization_id,appfolio_id,property_id,label,address,canonical_checksum,last_synced_at,source_row_id) SELECT $1,$2,p.id,NULLIF($4,''),NULLIF($5,''),$6,now(),$7 FROM properties p WHERE p.organization_id=$1 AND p.appfolio_id=$3 ON CONFLICT(organization_id,appfolio_id) DO UPDATE SET property_id=CASE WHEN units.canonical_checksum<>excluded.canonical_checksum THEN excluded.property_id ELSE units.property_id END,label=CASE WHEN units.canonical_checksum<>excluded.canonical_checksum THEN excluded.label ELSE units.label END,address=CASE WHEN units.canonical_checksum<>excluded.canonical_checksum THEN excluded.address ELSE units.address END,canonical_checksum=excluded.canonical_checksum,last_seen_at=now(),last_synced_at=now(),source_row_id=excluded.source_row_id RETURNING id`, org, mappedExternalID, value("property_id"), first(value("unit_name"), value("unit")), value("address"), checksum, rowID).Scan(&mappedEntityID)
	case "tenant_directory", "owner_directory", "vendor_directory":
		role := map[string]string{"tenant_directory": "tenant", "owner_directory": "owner", "vendor_directory": "vendor"}[source]
		external := value(role + "_id")
		name := value(role + "_name")
		if name == "" {
			name = value("name")
		}
		if name == "" {
			name = external
		}
		mappedEntity, mappedExternalID = role, external
		err = tx.QueryRow(ctx, `INSERT INTO people(organization_id,appfolio_type,appfolio_id,display_name,email,phone,canonical_checksum,last_synced_at,source_row_id) VALUES($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),$7,now(),$8) ON CONFLICT(organization_id,appfolio_type,appfolio_id) DO UPDATE SET display_name=CASE WHEN people.canonical_checksum<>excluded.canonical_checksum THEN excluded.display_name ELSE people.display_name END,email=CASE WHEN people.canonical_checksum<>excluded.canonical_checksum THEN excluded.email ELSE people.email END,phone=CASE WHEN people.canonical_checksum<>excluded.canonical_checksum THEN excluded.phone ELSE people.phone END,canonical_checksum=excluded.canonical_checksum,last_seen_at=now(),last_synced_at=now(),source_row_id=excluded.source_row_id RETURNING id`, org, role, external, name, first(value(role+"_email"), value("email")), first(value(role+"_phone"), value("phone")), checksum, rowID).Scan(&mappedEntityID)
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO person_roles(organization_id,person_id,role) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, org, mappedEntityID, role)
		}
		if err == nil && role == "owner" {
			_, err = tx.Exec(ctx, `INSERT INTO owners(organization_id,person_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, org, mappedEntityID)
		}
		if err == nil && role == "vendor" {
			_, err = tx.Exec(ctx, `INSERT INTO vendors(organization_id,person_id,company_id) VALUES($1,$2,NULLIF($3,'')) ON CONFLICT(organization_id,person_id) DO UPDATE SET company_id=COALESCE(excluded.company_id,vendors.company_id)`, org, mappedEntityID, value("company_id"))
		}
		if err == nil && role == "tenant" && value("occupancy_id") != "" {
			tag, occupancyErr := tx.Exec(ctx, `INSERT INTO tenant_occupancies(organization_id,appfolio_id,tenant_id,unit_id,status,started_at,ended_at,canonical_checksum,last_synced_at,source_row_id) SELECT $1,$2,$3,u.id,NULLIF($5,''),NULLIF($6,'')::date,NULLIF($7,'')::date,$8,now(),$9 FROM units u WHERE u.organization_id=$1 AND u.appfolio_id=$4 ON CONFLICT(organization_id,appfolio_id) DO UPDATE SET tenant_id=excluded.tenant_id,unit_id=excluded.unit_id,status=excluded.status,started_at=excluded.started_at,ended_at=excluded.ended_at,canonical_checksum=excluded.canonical_checksum,last_seen_at=now(),last_synced_at=now(),source_row_id=excluded.source_row_id`, org, value("occupancy_id"), mappedEntityID, value("unit_id"), first(value("tenant_status"), value("status")), value("move_in_date"), value("move_out_date"), checksum, rowID)
			if occupancyErr != nil {
				err = occupancyErr
			} else if tag.RowsAffected() == 0 {
				err = fmt.Errorf("unit ID %s is not mapped for occupancy %s", value("unit_id"), value("occupancy_id"))
			}
		}
	case "work_order":
		mappedEntity, mappedExternalID = "work_order", value("work_order_id")
		err = tx.QueryRow(ctx, `INSERT INTO work_orders(organization_id,appfolio_id,property_id,unit_id,status,priority,work_order_type,description,assigned_user,created_at,completed_at,canonical_checksum,last_synced_at,source_row_id,source_report) SELECT $1,$2,p.id,u.id,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,'')::timestamptz,NULLIF($10,'')::timestamptz,$11,now(),$12,$13 FROM properties p LEFT JOIN units u ON u.organization_id=$1 AND u.appfolio_id=NULLIF($3,'') WHERE p.organization_id=$1 AND p.appfolio_id=$14 AND (NULLIF($3,'') IS NULL OR u.id IS NOT NULL) ON CONFLICT(organization_id,appfolio_id) DO UPDATE SET property_id=excluded.property_id,unit_id=excluded.unit_id,status=excluded.status,priority=excluded.priority,work_order_type=excluded.work_order_type,description=excluded.description,assigned_user=excluded.assigned_user,created_at=excluded.created_at,completed_at=excluded.completed_at,canonical_checksum=excluded.canonical_checksum,last_seen_at=now(),last_synced_at=now(),source_row_id=excluded.source_row_id RETURNING id`, org, mappedExternalID, value("unit_id"), value("status"), value("priority"), first(value("work_order_type"), value("type")), first(value("description"), value("issue_summary")), value("assigned_user"), first(value("created_date"), value("created_at")), first(value("completed_date"), value("completed_at")), checksum, rowID, source, value("property_id")).Scan(&mappedEntityID)
		if err == nil {
			for role, field := range map[string]string{"tenant": "tenant_id", "homeowner": "homeowner_id", "owner": "owner_id", "vendor": "vendor_id"} {
				external := value(field)
				if external == "" {
					continue
				}
				tag, linkErr := tx.Exec(ctx, `INSERT INTO work_order_participants(organization_id,work_order_id,person_id,role) SELECT $1,$2,id,$3 FROM people WHERE organization_id=$1 AND appfolio_type=$3 AND appfolio_id=$4 ON CONFLICT(work_order_id,person_id,role) DO UPDATE SET match_method=excluded.match_method,match_confidence=excluded.match_confidence`, org, mappedEntityID, role, external)
				if linkErr != nil {
					err = linkErr
					break
				}
				if tag.RowsAffected() == 0 {
					err = fmt.Errorf("%s ID %s is not mapped", role, external)
					break
				}
			}
		}
	default:
		err = fmt.Errorf("no mapper registered for report %s", source)
	}
	if err != nil {
		return p.mappingFailure(ctx, rowID, err.Error())
	}
	if _, err = tx.Exec(ctx, `INSERT INTO canonical_external_refs(organization_id,entity_type,entity_id,external_id,source_key,source_row_id) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,source_system,entity_type,external_id) DO UPDATE SET entity_id=excluded.entity_id,source_key=excluded.source_key,source_row_id=excluded.source_row_id,last_seen_at=now()`, org, mappedEntity, mappedEntityID, mappedExternalID, source, rowID); err != nil {
		return p.mappingFailure(ctx, rowID, err.Error())
	}
	if _, err = tx.Exec(ctx, `UPDATE appfolio_report_rows SET mapping_status='mapped',mapper_version=$2,mapped_at=now(),mapping_error=NULL WHERE id=$1`, rowID, CurrentMapperVersion); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func first(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (p *Postgres) mappingFailure(ctx context.Context, rowID, message string) error {
	_, _ = p.Pool.Exec(ctx, `UPDATE appfolio_report_rows SET mapping_status='failed',mapper_version=$2,mapping_error=$3 WHERE id=$1`, rowID, CurrentMapperVersion, message)
	_, _ = p.Pool.Exec(ctx, `INSERT INTO sync_errors(run_id,row_id,stage,retryable,code,safe_message) SELECT run_id,id,'mapping',false,'row_mapping_failed',$2 FROM appfolio_report_rows WHERE id=$1`, rowID, message)
	return fmt.Errorf("mapping row %s: %s", rowID, message)
}

func (p *Postgres) RowsForReplay(ctx context.Context, org, runID string) ([]ReplayRow, error) {
	rows, err := p.Pool.Query(ctx, `SELECT rr.id,rr.source_key,rr.raw_row FROM appfolio_report_rows rr JOIN appfolio_report_runs r ON r.id=rr.run_id WHERE r.organization_id=$1 AND r.id=$2 AND (rr.mapping_status='failed' OR coalesce(rr.mapper_version,0)<$3) ORDER BY rr.page_number,rr.row_number`, org, runID, CurrentMapperVersion)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReplayRow
	for rows.Next() {
		var item ReplayRow
		var raw []byte
		if err = rows.Scan(&item.ID, &item.Source, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &item.Raw); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type Run struct {
	ID           string      `json:"id"`
	SourceKey    string      `json:"source_key"`
	Status       string      `json:"status"`
	Pages        int         `json:"pages_processed"`
	Rows         int         `json:"rows_received"`
	Mapped       int         `json:"rows_mapped"`
	Failed       int         `json:"rows_failed"`
	StartedAt    *time.Time  `json:"started_at,omitempty"`
	FinishedAt   *time.Time  `json:"finished_at,omitempty"`
	ErrorSummary *string     `json:"error_summary,omitempty"`
	Errors       []SyncError `json:"errors,omitempty"`
}

type SyncError struct {
	ID        string    `json:"id"`
	RowID     *string   `json:"row_id,omitempty"`
	Stage     string    `json:"stage"`
	Retryable bool      `json:"retryable"`
	Code      string    `json:"code"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type PendingRun struct {
	ID, OrganizationID, SourceKey string
	Filters                       map[string]any
}

func (p *Postgres) ClaimPendingRun(ctx context.Context) (PendingRun, bool, error) {
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return PendingRun{}, false, err
	}
	defer tx.Rollback(ctx)
	var run PendingRun
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT id,organization_id,source_key,request_filters FROM appfolio_report_runs WHERE status='pending' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&run.ID, &run.OrganizationID, &run.SourceKey, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return PendingRun{}, false, nil
	}
	if err != nil {
		return PendingRun{}, false, err
	}
	if err = json.Unmarshal(raw, &run.Filters); err != nil {
		return PendingRun{}, false, err
	}
	if _, err = tx.Exec(ctx, `UPDATE appfolio_report_runs SET status='running',started_at=now() WHERE id=$1`, run.ID); err != nil {
		return PendingRun{}, false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return PendingRun{}, false, err
	}
	return run, true, nil
}

func (p *Postgres) ListRuns(ctx context.Context, org string) ([]Run, error) {
	rows, err := p.Pool.Query(ctx, `SELECT id,source_key,status,pages_processed,rows_received,rows_mapped,rows_failed,started_at,finished_at,error_summary FROM appfolio_report_runs WHERE organization_id=$1 ORDER BY created_at DESC LIMIT 100`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Run, 0)
	for rows.Next() {
		var r Run
		if err = rows.Scan(&r.ID, &r.SourceKey, &r.Status, &r.Pages, &r.Rows, &r.Mapped, &r.Failed, &r.StartedAt, &r.FinishedAt, &r.ErrorSummary); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (p *Postgres) GetRun(ctx context.Context, org, id string) (Run, error) {
	var r Run
	err := p.Pool.QueryRow(ctx, `SELECT id,source_key,status,pages_processed,rows_received,rows_mapped,rows_failed,started_at,finished_at,error_summary FROM appfolio_report_runs WHERE organization_id=$1 AND id=$2`, org, id).Scan(&r.ID, &r.SourceKey, &r.Status, &r.Pages, &r.Rows, &r.Mapped, &r.Failed, &r.StartedAt, &r.FinishedAt, &r.ErrorSummary)
	if err != nil {
		return r, err
	}
	rows, queryErr := p.Pool.Query(ctx, `SELECT id,row_id,stage,retryable,code,safe_message,created_at FROM sync_errors WHERE run_id=$1 ORDER BY created_at`, id)
	if queryErr != nil {
		return r, queryErr
	}
	defer rows.Close()
	for rows.Next() {
		var item SyncError
		if scanErr := rows.Scan(&item.ID, &item.RowID, &item.Stage, &item.Retryable, &item.Code, &item.Message, &item.CreatedAt); scanErr != nil {
			return r, scanErr
		}
		r.Errors = append(r.Errors, item)
	}
	err = rows.Err()
	return r, err
}

func (p *Postgres) Directory(ctx context.Context, org, kind string) ([]byte, error) {
	queries := map[string]string{"properties": `SELECT coalesce(json_agg(x),'[]') FROM (SELECT id,appfolio_id,name,address,last_synced_at FROM properties WHERE organization_id=$1 ORDER BY name) x`, "units": `SELECT coalesce(json_agg(x),'[]') FROM (SELECT u.id,u.appfolio_id,u.label,p.name property,u.last_synced_at FROM units u JOIN properties p ON p.id=u.property_id WHERE u.organization_id=$1 ORDER BY p.name,u.label) x`, "tenants": `SELECT coalesce(json_agg(x),'[]') FROM (SELECT p.id,p.appfolio_id,p.display_name,p.email,p.phone,p.last_synced_at FROM people p WHERE p.organization_id=$1 AND p.appfolio_type='tenant' ORDER BY p.display_name) x`, "owners": `SELECT coalesce(json_agg(x),'[]') FROM (SELECT p.id,p.appfolio_id,p.display_name,p.email,p.phone,p.last_synced_at FROM people p WHERE p.organization_id=$1 AND p.appfolio_type='owner' ORDER BY p.display_name) x`, "vendors": `SELECT coalesce(json_agg(x),'[]') FROM (SELECT p.id,p.appfolio_id,p.display_name,p.email,p.phone,p.last_synced_at FROM people p WHERE p.organization_id=$1 AND p.appfolio_type='vendor' ORDER BY p.display_name) x`}
	q, ok := queries[kind]
	if !ok {
		return nil, fmt.Errorf("unknown directory")
	}
	var raw []byte
	err := p.Pool.QueryRow(ctx, q, org).Scan(&raw)
	return raw, err
}

type WorkOrder struct {
	ID           string     `json:"id"`
	AppFolioID   string     `json:"appfolio_id"`
	Status       string     `json:"status"`
	Property     string     `json:"property"`
	SourceReport string     `json:"source_report"`
	Unit         *string    `json:"unit,omitempty"`
	Priority     *string    `json:"priority,omitempty"`
	Type         *string    `json:"type,omitempty"`
	Description  *string    `json:"description,omitempty"`
	AssignedUser *string    `json:"assigned_user,omitempty"`
	Tenant       *string    `json:"tenant,omitempty"`
	Homeowner    *string    `json:"homeowner,omitempty"`
	Owner        *string    `json:"owner,omitempty"`
	Vendor       *string    `json:"vendor,omitempty"`
	CostTotal    *float64   `json:"cost_total,omitempty"`
	CreatedAt    *time.Time `json:"created_at,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	LastSyncedAt time.Time  `json:"last_synced_at"`
	SourceRowID  string     `json:"source_row_id"`
}

type WorkOrderFilter struct {
	Query, PropertyID, UnitID, TenantID, Status, Priority, Source string
	CursorTime                                                    *time.Time
	CursorID                                                      string
	Limit                                                         int
}

func (p *Postgres) ListWorkOrders(ctx context.Context, org string, filter WorkOrderFilter, includePrivate bool) ([]WorkOrder, error) {
	rows, err := p.Pool.Query(ctx, `SELECT w.id,w.appfolio_id,w.status,p.name,u.label,w.priority,w.work_order_type,w.description,w.assigned_user,w.created_at,w.completed_at,w.last_synced_at,w.source_report,w.source_row_id,(SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='tenant' LIMIT 1),(SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='homeowner' LIMIT 1),CASE WHEN $12 THEN (SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='owner' LIMIT 1) END,(SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='vendor' LIMIT 1),CASE WHEN $12 THEN (SELECT sum(amount)::float8 FROM work_order_costs c WHERE c.work_order_id=w.id) END FROM work_orders w JOIN properties p ON p.id=w.property_id LEFT JOIN units u ON u.id=w.unit_id WHERE w.organization_id=$1 AND ($2='' OR w.status=$2) AND ($3='' OR w.priority=$3) AND ($4='' OR w.source_report=$4) AND ($5='' OR p.appfolio_id=$5) AND ($6='' OR u.appfolio_id=$6) AND ($7='' OR EXISTS(SELECT 1 FROM work_order_participants wp JOIN people pe ON pe.id=wp.person_id WHERE wp.work_order_id=w.id AND wp.role='tenant' AND pe.appfolio_id=$7)) AND ($8='' OR w.appfolio_id ILIKE '%'||$8||'%' OR coalesce(w.description,'') ILIKE '%'||$8||'%' OR p.name ILIKE '%'||$8||'%') AND ($9::timestamptz IS NULL OR (w.last_synced_at,w.id)<($9,$10::uuid)) ORDER BY w.last_synced_at DESC,w.id DESC LIMIT $11`, org, filter.Status, filter.Priority, filter.Source, filter.PropertyID, filter.UnitID, filter.TenantID, filter.Query, filter.CursorTime, nullableString(filter.CursorID), filter.Limit+1, includePrivate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WorkOrder, 0)
	for rows.Next() {
		var w WorkOrder
		if err = rows.Scan(&w.ID, &w.AppFolioID, &w.Status, &w.Property, &w.Unit, &w.Priority, &w.Type, &w.Description, &w.AssignedUser, &w.CreatedAt, &w.CompletedAt, &w.LastSyncedAt, &w.SourceReport, &w.SourceRowID, &w.Tenant, &w.Homeowner, &w.Owner, &w.Vendor, &w.CostTotal); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
func (p *Postgres) GetWorkOrder(ctx context.Context, org, id string, includePrivate bool) (WorkOrder, error) {
	var w WorkOrder
	err := p.Pool.QueryRow(ctx, `SELECT w.id,w.appfolio_id,w.status,p.name,u.label,w.priority,w.work_order_type,w.description,w.assigned_user,w.created_at,w.completed_at,w.last_synced_at,w.source_report,w.source_row_id,(SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='tenant' LIMIT 1),(SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='homeowner' LIMIT 1),CASE WHEN $3 THEN (SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='owner' LIMIT 1) END,(SELECT pe.display_name FROM work_order_participants x JOIN people pe ON pe.id=x.person_id WHERE x.work_order_id=w.id AND x.role='vendor' LIMIT 1),CASE WHEN $3 THEN (SELECT sum(amount)::float8 FROM work_order_costs c WHERE c.work_order_id=w.id) END FROM work_orders w JOIN properties p ON p.id=w.property_id LEFT JOIN units u ON u.id=w.unit_id WHERE w.organization_id=$1 AND w.id=$2`, org, id, includePrivate).Scan(&w.ID, &w.AppFolioID, &w.Status, &w.Property, &w.Unit, &w.Priority, &w.Type, &w.Description, &w.AssignedUser, &w.CreatedAt, &w.CompletedAt, &w.LastSyncedAt, &w.SourceReport, &w.SourceRowID, &w.Tenant, &w.Homeowner, &w.Owner, &w.Vendor, &w.CostTotal)
	return w, err
}
