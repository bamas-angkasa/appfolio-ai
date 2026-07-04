package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	"github.com/labstack/echo/v4"
)

func TestAuthenticationAndManagerAuthorization(t *testing.T) {
	cfg := config.Config{OrganizationID: "org-1", ManagerToken: "manager-token-at-least-24", StaffToken: "staff-token-at-least-24--"}
	tests := []struct {
		name, token string
		managerOnly bool
		want        int
	}{{"missing", "", false, 401}, {"invalid", "wrong", false, 401}, {"staff read", cfg.StaffToken, false, 204}, {"staff manager endpoint", cfg.StaffToken, true, 403}, {"manager", cfg.ManagerToken, true, 204}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			final := func(c echo.Context) error {
				a := currentActor(c)
				if a.OrganizationID != "org-1" {
					t.Errorf("organization=%s", a.OrganizationID)
				}
				return c.NoContent(204)
			}
			var endpoint echo.HandlerFunc = final
			if tt.managerOnly {
				endpoint = requireManager(endpoint)
			}
			e.GET("/test", endpoint, authenticate(cfg))
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			if tt.token != "" {
				req.Header.Set(echo.HeaderAuthorization, "Bearer "+tt.token)
			}
			res := httptest.NewRecorder()
			e.ServeHTTP(res, req)
			if res.Code != tt.want {
				t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
			}
		})
	}
}

func TestSecureEqual(t *testing.T) {
	if secureEqual("", " ") || secureEqual("same", "different") || !secureEqual("same", "same") {
		t.Fatal("constant-time token comparison returned an invalid result")
	}
}
