package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type DirectoryPage struct {
	Items    []map[string]any `json:"items"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
	Total    int              `json:"total"`
	NextPage *int             `json:"next_page,omitempty"`
}

func (p *Postgres) DirectoryPage(ctx context.Context, org, kind string, page, size int) (DirectoryPage, error) {
	queries := map[string]string{
		"properties":  `SELECT id,appfolio_id,name,address,last_synced_at FROM properties WHERE organization_id=$1 ORDER BY name,id LIMIT $2 OFFSET $3`,
		"units":       `SELECT u.id,u.appfolio_id,u.label,u.address,p.name AS property,p.appfolio_id AS property_appfolio_id,u.last_synced_at FROM units u JOIN properties p ON p.id=u.property_id WHERE u.organization_id=$1 ORDER BY p.name,u.label,u.id LIMIT $2 OFFSET $3`,
		"tenants":     `SELECT id,appfolio_id,display_name,email,phone,last_synced_at FROM people WHERE organization_id=$1 AND appfolio_type='tenant' ORDER BY display_name,id LIMIT $2 OFFSET $3`,
		"owners":      `SELECT id,appfolio_id,display_name,email,phone,last_synced_at FROM people WHERE organization_id=$1 AND appfolio_type='owner' ORDER BY display_name,id LIMIT $2 OFFSET $3`,
		"vendors":     `SELECT id,appfolio_id,display_name,email,phone,last_synced_at FROM people WHERE organization_id=$1 AND appfolio_type='vendor' ORDER BY display_name,id LIMIT $2 OFFSET $3`,
		"occupancies": `SELECT o.id,o.appfolio_id,p.display_name AS tenant,p.appfolio_id AS tenant_appfolio_id,u.label AS unit,u.appfolio_id AS unit_appfolio_id,pr.name AS property,o.status,o.started_at,o.ended_at,o.last_synced_at FROM tenant_occupancies o JOIN people p ON p.id=o.tenant_id JOIN units u ON u.id=o.unit_id JOIN properties pr ON pr.id=u.property_id WHERE o.organization_id=$1 ORDER BY pr.name,u.label,p.display_name,o.id LIMIT $2 OFFSET $3`,
	}
	countQueries := map[string]string{
		"properties": `SELECT count(*) FROM properties WHERE organization_id=$1`, "units": `SELECT count(*) FROM units WHERE organization_id=$1`,
		"tenants": `SELECT count(*) FROM people WHERE organization_id=$1 AND appfolio_type='tenant'`, "owners": `SELECT count(*) FROM people WHERE organization_id=$1 AND appfolio_type='owner'`,
		"vendors": `SELECT count(*) FROM people WHERE organization_id=$1 AND appfolio_type='vendor'`, "occupancies": `SELECT count(*) FROM tenant_occupancies WHERE organization_id=$1`,
	}
	q, ok := queries[kind]
	if !ok {
		return DirectoryPage{}, fmt.Errorf("unknown directory")
	}
	var total int
	if err := p.Pool.QueryRow(ctx, countQueries[kind], org).Scan(&total); err != nil {
		return DirectoryPage{}, err
	}
	rows, err := p.Pool.Query(ctx, q, org, size, (page-1)*size)
	if err != nil {
		return DirectoryPage{}, err
	}
	defer rows.Close()
	items := []map[string]any{}
	fields := rows.FieldDescriptions()
	for rows.Next() {
		values, scanErr := rows.Values()
		if scanErr != nil {
			return DirectoryPage{}, scanErr
		}
		item := map[string]any{}
		for i, f := range fields {
			item[string(f.Name)] = values[i]
		}
		items = append(items, item)
	}
	result := DirectoryPage{Items: items, Page: page, PageSize: size, Total: total}
	if page*size < total {
		next := page + 1
		result.NextPage = &next
	}
	return result, rows.Err()
}

type SourceHealth struct {
	Key                                             string     `json:"key"`
	Enabled                                         bool       `json:"enabled"`
	Entity                                          string     `json:"entity"`
	Status                                          string     `json:"status"`
	Pages, Received, Mapped, Failed, CanonicalCount int        `json:"pages_processed"`
	StartedAt, FinishedAt, CanonicalFreshness       *time.Time `json:"started_at,omitempty"`
	ErrorSummary                                    *string    `json:"error_summary,omitempty"`
}

func (p *Postgres) IntegrationHealth(ctx context.Context, org string) ([]map[string]any, error) {
	rows, err := p.Pool.Query(ctx, `SELECT s.registry_key,s.enabled,s.entity_target,coalesce(r.status::text,'never_run'),coalesce(r.pages_processed,0),coalesce(r.rows_received,0),coalesce(r.rows_mapped,0),coalesce(r.rows_failed,0),r.started_at,r.finished_at,r.error_summary FROM appfolio_report_sources s LEFT JOIN LATERAL (SELECT * FROM appfolio_report_runs x WHERE x.organization_id=s.organization_id AND x.source_key=s.registry_key ORDER BY x.created_at DESC LIMIT 1) r ON true WHERE s.organization_id=$1 ORDER BY s.registry_key`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var key, entity, status string
		var enabled bool
		var pages, received, mapped, failed int
		var started, finished *time.Time
		var summary *string
		if err = rows.Scan(&key, &enabled, &entity, &status, &pages, &received, &mapped, &failed, &started, &finished, &summary); err != nil {
			return nil, err
		}
		count, fresh := 0, (*time.Time)(nil)
		table := map[string]string{"property": "properties", "unit": "units", "tenant": "people", "owner": "people", "vendor": "people", "work_order": "work_orders"}[entity]
		if table != "" {
			condition := ""
			if table == "people" {
				condition = " AND appfolio_type='" + entity + "'"
			}
			_ = p.Pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*),max(last_synced_at) FROM %s WHERE organization_id=$1%s`, table, condition), org).Scan(&count, &fresh)
		}
		out = append(out, map[string]any{"key": key, "enabled": enabled, "entity": entity, "status": status, "pages_processed": pages, "rows_received": received, "rows_mapped": mapped, "rows_failed": failed, "started_at": started, "finished_at": finished, "error_summary": summary, "canonical_count": count, "canonical_freshness": fresh})
	}
	return out, rows.Err()
}

type CommunicationRun struct {
	ID                    string    `json:"id"`
	Status                string    `json:"status"`
	PartiesTotal          int       `json:"parties_total"`
	PartiesSucceeded      int       `json:"parties_succeeded"`
	PartiesFailed         int       `json:"parties_failed"`
	Pages                 int       `json:"pages_fetched"`
	Received              int       `json:"records_received"`
	Upserted              int       `json:"records_upserted"`
	Failed                int       `json:"records_failed"`
	CookieStatus          string    `json:"cookie_status"`
	ErrorSummary          *string   `json:"error_summary,omitempty"`
	CreatedAt             time.Time `json:"created_at"`
	StartedAt, FinishedAt *time.Time
}

func (p *Postgres) CreateCommunicationRun(ctx context.Context, org string) (string, error) {
	var id string
	err := p.Pool.QueryRow(ctx, `INSERT INTO communication_runs(organization_id) VALUES($1) RETURNING id`, org).Scan(&id)
	return id, err
}
func (p *Postgres) ListCommunicationRuns(ctx context.Context, org string) ([]CommunicationRun, error) {
	rows, err := p.Pool.Query(ctx, `SELECT id,status,parties_total,parties_succeeded,parties_failed,pages_fetched,records_received,records_upserted,records_failed,cookie_status,error_summary,created_at,started_at,finished_at FROM communication_runs WHERE organization_id=$1 ORDER BY created_at DESC LIMIT 100`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CommunicationRun{}
	for rows.Next() {
		var x CommunicationRun
		if err = rows.Scan(&x.ID, &x.Status, &x.PartiesTotal, &x.PartiesSucceeded, &x.PartiesFailed, &x.Pages, &x.Received, &x.Upserted, &x.Failed, &x.CookieStatus, &x.ErrorSummary, &x.CreatedAt, &x.StartedAt, &x.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (p *Postgres) ListCommunications(ctx context.Context, org, channel, partyID, query string, limit, offset int) ([]map[string]any, int, error) {
	var total int
	args := []any{org, channel, partyID, query}
	where := `c.organization_id=$1 AND ($2='' OR c.channel=$2) AND ($3='' OR c.party_id=$3::uuid) AND ($4='' OR coalesce(c.subject,'') ILIKE '%'||$4||'%' OR coalesce(c.body,'') ILIKE '%'||$4||'%')`
	if err := p.Pool.QueryRow(ctx, `SELECT count(*) FROM communications c WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := p.Pool.Query(ctx, `SELECT c.id,c.external_id,c.channel,c.direction,c.status,c.sender,c.recipients,c.subject,c.body,c.occurred_at,c.last_synced_at,c.party_id,p.display_name AS party_name,p.appfolio_type AS party_type FROM communications c LEFT JOIN people p ON p.id=c.party_id WHERE `+where+` ORDER BY c.occurred_at DESC NULLS LAST,c.id DESC LIMIT $5 OFFSET $6`, org, channel, partyID, query, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []map[string]any{}
	fields := rows.FieldDescriptions()
	for rows.Next() {
		v, e := rows.Values()
		if e != nil {
			return nil, 0, e
		}
		m := map[string]any{}
		for i, f := range fields {
			if b, ok := v[i].([]byte); ok && string(f.Name) == "recipients" {
				var decoded any
				_ = json.Unmarshal(b, &decoded)
				m[string(f.Name)] = decoded
			} else {
				m[string(f.Name)] = v[i]
			}
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}

func (p *Postgres) CommunicationAttachment(ctx context.Context, org, communicationID, attachmentID string) (string, string, string, error) {
	var path, name, contentType string
	err := p.Pool.QueryRow(ctx, `SELECT coalesce(storage_path,''),filename,coalesce(content_type,'application/octet-stream') FROM communication_attachments WHERE organization_id=$1 AND communication_id=$2 AND id=$3 AND download_status='downloaded'`, org, communicationID, attachmentID).Scan(&path, &name, &contentType)
	return path, name, contentType, err
}

func (p *Postgres) GetCommunication(ctx context.Context, org, id string) (map[string]any, error) {
	row := p.Pool.QueryRow(ctx, `SELECT c.id,c.external_id,c.channel,c.direction,c.status,c.sender,c.recipients,c.subject,c.body,c.occurred_at,c.last_synced_at,c.party_id,p.display_name,p.appfolio_type FROM communications c LEFT JOIN people p ON p.id=c.party_id WHERE c.organization_id=$1 AND c.id=$2`, org, id)
	var cid, external, channel string
	var direction, status, sender, subject, body *string
	var recipients []byte
	var occurred *time.Time
	var synced time.Time
	var partyID, partyName, partyType *string
	if err := row.Scan(&cid, &external, &channel, &direction, &status, &sender, &recipients, &subject, &body, &occurred, &synced, &partyID, &partyName, &partyType); err != nil {
		return nil, err
	}
	var recipientValues any
	_ = json.Unmarshal(recipients, &recipientValues)
	attachments := []map[string]any{}
	rows, err := p.Pool.Query(ctx, `SELECT id,external_id,filename,content_type,byte_size,download_status,safe_error FROM communication_attachments WHERE organization_id=$1 AND communication_id=$2 ORDER BY filename`, org, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	for rows.Next() {
		values, e := rows.Values()
		if e != nil {
			return nil, e
		}
		item := map[string]any{}
		for i, f := range fields {
			item[string(f.Name)] = values[i]
		}
		attachments = append(attachments, item)
	}
	return map[string]any{"id": cid, "external_id": external, "channel": channel, "direction": direction, "status": status, "sender": sender, "recipients": recipientValues, "subject": subject, "body": body, "occurred_at": occurred, "last_synced_at": synced, "party_id": partyID, "party_name": partyName, "party_type": partyType, "attachments": attachments}, rows.Err()
}
