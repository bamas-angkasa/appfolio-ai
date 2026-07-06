package http

import (
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	"github.com/example/appfolio-ai-assistant/backend/internal/reports"
	"github.com/example/appfolio-ai-assistant/backend/internal/repository"
	syncservice "github.com/example/appfolio-ai-assistant/backend/internal/sync"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

const actorKey = "actor"

type actor struct{ OrganizationID, Role string }
type handler struct {
	repo           *repository.Postgres
	registry       reports.Registry
	sync           *syncservice.Service
	attachmentRoot string
}

func New(cfg config.Config, repo *repository.Postgres, registry reports.Registry) *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.Use(middleware.RequestID(), middleware.Recover(), middleware.Secure(), middleware.CORSWithConfig(middleware.CORSConfig{AllowOrigins: []string{cfg.WebOrigin}, AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodOptions}, AllowHeaders: []string{echo.HeaderAuthorization, echo.HeaderContentType, echo.HeaderXRequestID}}))
	runner, _ := reports.NewConfiguredRunner(cfg)
	h := handler{repo: repo, registry: registry, sync: syncservice.New(repo, registry, runner), attachmentRoot: cfg.AttachmentRoot}
	e.GET("/health/live", func(c echo.Context) error { return c.JSON(200, map[string]string{"status": "ok"}) })
	e.GET("/health/ready", h.ready)
	g := e.Group("/api/v1", authenticate(cfg))
	g.POST("/sync-runs", h.runSync, requireManager)
	g.POST("/sync-runs/:id/replay", h.replaySync, requireManager)
	g.GET("/sync-runs", h.listRuns)
	g.GET("/sync-runs/:id", h.getRun)
	g.GET("/integration-health", h.health)
	g.GET("/work-orders", h.listWorkOrders)
	g.GET("/work-orders/:id", h.getWorkOrder)
	g.GET("/properties", func(c echo.Context) error { return h.directory(c, "properties") })
	g.GET("/units", func(c echo.Context) error { return h.directory(c, "units") })
	g.GET("/tenants", func(c echo.Context) error { return h.directory(c, "tenants") })
	g.GET("/owners", func(c echo.Context) error { return h.directory(c, "owners") }, requireManager)
	g.GET("/vendors", func(c echo.Context) error { return h.directory(c, "vendors") })
	g.GET("/occupancies", func(c echo.Context) error { return h.directory(c, "occupancies") })
	g.POST("/communication-runs", h.createCommunicationRun, requireManager)
	g.GET("/communication-runs", h.listCommunicationRuns, requireManager)
	g.GET("/communications", h.listCommunications, requireManager)
	g.GET("/communications/:id", h.getCommunication, requireManager)
	g.GET("/communications/:id/attachments/:attachmentId", h.downloadCommunicationAttachment, requireManager)
	g.GET("/reports", h.listReports, requireManager)
	return e
}

func authenticate(cfg config.Config) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			token := strings.TrimPrefix(c.Request().Header.Get(echo.HeaderAuthorization), "Bearer ")
			role := ""
			if secureEqual(token, cfg.ManagerToken) {
				role = "manager"
			} else if secureEqual(token, cfg.StaffToken) {
				role = "staff"
			}
			if role == "" {
				return problem(c, 401, "unauthorized", "valid bearer token required")
			}
			c.Set(actorKey, actor{OrganizationID: cfg.OrganizationID, Role: role})
			return next(c)
		}
	}
}
func requireManager(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if currentActor(c).Role != "manager" {
			return problem(c, 403, "forbidden", "manager role required")
		}
		return next(c)
	}
}
func secureEqual(a, b string) bool {
	return len(a) == len(b) && len(a) > 0 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func currentActor(c echo.Context) actor { value, _ := c.Get(actorKey).(actor); return value }

func (h handler) ready(c echo.Context) error {
	if err := h.repo.Ready(c.Request().Context()); err != nil {
		return problem(c, 503, "database_unavailable", err.Error())
	}
	return c.JSON(200, map[string]string{"status": "ok"})
}

type syncRequest struct {
	ReportKey string         `json:"report_key"`
	Filters   map[string]any `json:"filters"`
}

func (h handler) runSync(c echo.Context) error {
	var req syncRequest
	if err := c.Bind(&req); err != nil {
		return problem(c, 400, "invalid_request", err.Error())
	}
	id, err := h.sync.Queue(c.Request().Context(), currentActor(c).OrganizationID, req.ReportKey, req.Filters)
	if err != nil {
		return problem(c, 502, "sync_failed", err.Error())
	}
	return c.JSON(202, map[string]string{"id": id, "status": "pending"})
}
func (h handler) replaySync(c echo.Context) error {
	result, err := h.sync.Replay(c.Request().Context(), currentActor(c).OrganizationID, c.Param("id"))
	if err != nil {
		return problem(c, 500, "replay_failed", err.Error())
	}
	return c.JSON(200, result)
}
func (h handler) listRuns(c echo.Context) error {
	items, err := h.repo.ListRuns(c.Request().Context(), currentActor(c).OrganizationID)
	if err != nil {
		return problem(c, 500, "query_failed", err.Error())
	}
	return c.JSON(200, map[string]any{"items": items})
}
func (h handler) getRun(c echo.Context) error {
	item, err := h.repo.GetRun(c.Request().Context(), currentActor(c).OrganizationID, c.Param("id"))
	if err != nil {
		return problem(c, 404, "not_found", "sync run not found")
	}
	return c.JSON(200, item)
}
func (h handler) directory(c echo.Context, kind string) error {
	page, size, err := pageParams(c)
	if err != nil {
		return problem(c, 400, "invalid_pagination", err.Error())
	}
	result, err := h.repo.DirectoryPage(c.Request().Context(), currentActor(c).OrganizationID, kind, page, size)
	if err != nil {
		return problem(c, 500, "query_failed", err.Error())
	}
	return c.JSON(200, result)
}
func (h handler) listWorkOrders(c echo.Context) error {
	limit := 50
	if value := c.QueryParam("limit"); value != "" {
		parsed, parseErr := strconv.Atoi(value)
		if parseErr != nil || parsed < 1 || parsed > 100 {
			return problem(c, 400, "invalid_limit", "limit must be 1..100")
		}
		limit = parsed
	}
	var cursorTime *time.Time
	cursorID := ""
	if encoded := c.QueryParam("cursor"); encoded != "" {
		decoded, decodeErr := base64.RawURLEncoding.DecodeString(encoded)
		parts := strings.SplitN(string(decoded), "|", 2)
		if decodeErr != nil || len(parts) != 2 {
			return problem(c, 400, "invalid_cursor", "cursor is invalid")
		}
		parsed, parseErr := time.Parse(time.RFC3339Nano, parts[0])
		if parseErr != nil {
			return problem(c, 400, "invalid_cursor", "cursor is invalid")
		}
		cursorTime = &parsed
		cursorID = parts[1]
	}
	filter := repository.WorkOrderFilter{Query: c.QueryParam("query"), PropertyID: c.QueryParam("property_id"), UnitID: c.QueryParam("unit_id"), TenantID: c.QueryParam("tenant_id"), Status: c.QueryParam("status"), Priority: c.QueryParam("priority"), Source: c.QueryParam("source"), CursorTime: cursorTime, CursorID: cursorID, Limit: limit}
	a := currentActor(c)
	items, err := h.repo.ListWorkOrders(c.Request().Context(), a.OrganizationID, filter, a.Role == "manager")
	if err != nil {
		return problem(c, 500, "query_failed", err.Error())
	}
	next := ""
	if len(items) > limit {
		last := items[limit-1]
		next = base64.RawURLEncoding.EncodeToString([]byte(last.LastSyncedAt.Format(time.RFC3339Nano) + "|" + last.ID))
		items = items[:limit]
	}
	return c.JSON(200, map[string]any{"items": items, "next_cursor": nullable(next)})
}
func (h handler) getWorkOrder(c echo.Context) error {
	a := currentActor(c)
	item, err := h.repo.GetWorkOrder(c.Request().Context(), a.OrganizationID, c.Param("id"), a.Role == "manager")
	if err != nil {
		return problem(c, 404, "not_found", "work order not found")
	}
	return c.JSON(200, item)
}
func (h handler) health(c echo.Context) error {
	sources, err := h.repo.IntegrationHealth(c.Request().Context(), currentActor(c).OrganizationID)
	if err != nil {
		return problem(c, 500, "query_failed", err.Error())
	}
	communicationRuns, _ := h.repo.ListCommunicationRuns(c.Request().Context(), currentActor(c).OrganizationID)
	return c.JSON(200, map[string]any{"official_source": "appfolio_reports_api", "report_sources": sources, "experimental_source": "browser_cookie", "communication_runs": communicationRuns})
}

func pageParams(c echo.Context) (int, int, error) {
	page, size := 1, 50
	var err error
	if v := c.QueryParam("page"); v != "" {
		page, err = strconv.Atoi(v)
		if err != nil || page < 1 {
			return 0, 0, fmt.Errorf("page must be positive")
		}
	}
	if v := c.QueryParam("page_size"); v != "" {
		size, err = strconv.Atoi(v)
		if err != nil || size < 1 || size > 100 {
			return 0, 0, fmt.Errorf("page_size must be 1..100")
		}
	}
	return page, size, nil
}

func (h handler) createCommunicationRun(c echo.Context) error {
	id, err := h.repo.CreateCommunicationRun(c.Request().Context(), currentActor(c).OrganizationID)
	if err != nil {
		if strings.Contains(err.Error(), "one_active_communication_run") {
			return problem(c, 409, "run_active", "a communication run is already pending or running")
		}
		return problem(c, 500, "queue_failed", err.Error())
	}
	return c.JSON(202, map[string]string{"id": id, "status": "pending"})
}
func (h handler) listCommunicationRuns(c echo.Context) error {
	items, err := h.repo.ListCommunicationRuns(c.Request().Context(), currentActor(c).OrganizationID)
	if err != nil {
		return problem(c, 500, "query_failed", err.Error())
	}
	return c.JSON(200, map[string]any{"items": items})
}
func (h handler) listCommunications(c echo.Context) error {
	page, size, err := pageParams(c)
	if err != nil {
		return problem(c, 400, "invalid_pagination", err.Error())
	}
	items, total, err := h.repo.ListCommunications(c.Request().Context(), currentActor(c).OrganizationID, c.QueryParam("channel"), c.QueryParam("party_id"), c.QueryParam("query"), size, (page-1)*size)
	if err != nil {
		return problem(c, 500, "query_failed", err.Error())
	}
	var next any
	if page*size < total {
		next = page + 1
	}
	return c.JSON(200, map[string]any{"items": items, "page": page, "page_size": size, "total": total, "next_page": next})
}
func (h handler) getCommunication(c echo.Context) error {
	item, err := h.repo.GetCommunication(c.Request().Context(), currentActor(c).OrganizationID, c.Param("id"))
	if err != nil {
		return problem(c, 404, "not_found", "communication not found")
	}
	return c.JSON(200, item)
}
func (h handler) downloadCommunicationAttachment(c echo.Context) error {
	path, name, contentType, err := h.repo.CommunicationAttachment(c.Request().Context(), currentActor(c).OrganizationID, c.Param("id"), c.Param("attachmentId"))
	if err != nil {
		return problem(c, 404, "not_found", "attachment not found")
	}
	root, err := filepath.Abs(h.attachmentRoot)
	if err != nil {
		return problem(c, 500, "storage_error", "attachment storage unavailable")
	}
	resolved, err := filepath.Abs(filepath.Join(root, path))
	if err != nil || resolved == root || !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
		return problem(c, 400, "invalid_path", "invalid attachment path")
	}
	c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="`+strings.ReplaceAll(filepath.Base(name), `"`, "")+`"`)
	c.Response().Header().Set(echo.HeaderContentType, contentType)
	return c.File(resolved)
}
func (h handler) listReports(c echo.Context) error {
	return c.JSON(200, map[string]any{"items": h.registry})
}
func problem(c echo.Context, status int, code, detail string) error {
	return c.JSON(status, map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "code": code, "detail": detail, "request_id": c.Response().Header().Get(echo.HeaderXRequestID)})
}
func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}
