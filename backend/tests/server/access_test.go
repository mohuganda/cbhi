package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func TestConfigurationRoutesRequireSchemeAdministrator(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	app := server.New(":0", nil, tokens, []string{"UGANDA"}, config.RateLimits{})
	routes := []string{
		"DELETE /api/v1/users/test", "DELETE /api/v1/schemes/1", "DELETE /api/v1/policies/1", "DELETE /api/v1/locations/1", "DELETE /api/v1/provider-services/1",
		"GET /api/v1/users", "POST /api/v1/users", "PUT /api/v1/users/test",
		"GET /api/v1/roles", "PUT /api/v1/users/test/role", "PUT /api/v1/users/test/roles",
		"GET /api/v1/schemes", "POST /api/v1/schemes", "PUT /api/v1/schemes/1",
		"GET /api/v1/schemes/organisation-units", "GET /api/v1/schemes/1/services",
		"GET /api/v1/services", "GET /api/v1/providers", "GET /api/v1/provider-services", "POST /api/v1/provider-services",
		"GET /api/v1/policies", "GET /api/v1/policies/1", "POST /api/v1/policies", "PUT /api/v1/policies/1",
		"POST /api/v1/group-types", "POST /api/v1/organisations",
	}
	for _, roles := range [][]string{nil, {"Member"}, {"Data Entry Clerk"}, {"Administrator"}} {
		token, err := tokens.Issue(model.Principal{UserID: 1, UserUUID: "test", Roles: roles})
		if err != nil {
			t.Fatal(err)
		}
		for _, route := range routes {
			t.Run(route+strings.Join(roles, ","), func(t *testing.T) {
				method, path, _ := strings.Cut(route, " ")
				for _, authenticated := range []bool{false, true} {
					req := httptest.NewRequest(method, path, nil)
					if authenticated {
						req.Header.Set("Authorization", "Bearer "+token)
					}
					res := httptest.NewRecorder()
					app.Handler.ServeHTTP(res, req)
					want := http.StatusUnauthorized
					if authenticated {
						want = http.StatusForbidden
					}
					if res.Code != want {
						t.Fatalf("got %d, want %d: %s", res.Code, want, res.Body.String())
					}
				}
			})
		}
	}
}

func TestSchemeAdministratorRequiresCurrentAccount(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	token, err := tokens.Issue(model.Principal{UserID: 1, UserUUID: "test", Roles: []string{model.RoleSchemeAdministrator}})
	if err != nil {
		t.Fatal(err)
	}
	app := server.New(":0", nil, tokens, []string{"UGANDA"}, config.RateLimits{})
	// Even a valid administrator token must pass the persisted account check.
	for _, path := range []string{"/api/v1/schemes", "/api/v1/policies", "/api/v1/provider-services", "/api/v1/users"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{"))
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		app.Handler.ServeHTTP(res, req)
		if res.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s: got %d: %s", path, res.Code, res.Body.String())
		}
	}
}
