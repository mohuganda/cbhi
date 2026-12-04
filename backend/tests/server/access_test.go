package server_test

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
	"github.com/moh-uganda/cbhi/backend/migrations"
)

// TestEveryRouteHasAnAccessDecision is the route-protection check: server.New panics on a route
// without a routeAccess entry, and every entry must be registered and fail closed.
func TestEveryRouteHasAnAccessDecision(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	app := server.New(":0", nil, tokens, []string{"UGANDA"}, config.RateLimits{})
	token, err := tokens.Issue(model.Principal{UserID: 1, UserUUID: "test", Roles: []string{model.RoleSchemeAdministrator}})
	if err != nil {
		t.Fatal(err)
	}
	public := map[string]bool{"GET /health": true, "POST /api/v1/auth/login": true}
	for route, access := range server.RouteAccess() {
		if len(access) == 0 {
			t.Errorf("%s: empty access decision", route)
			continue
		}
		if (access[0] == server.Public) != public[route] {
			t.Errorf("%s: unexpected public decision %v", route, access)
		}
		if public[route] {
			continue
		}
		method, pattern, _ := strings.Cut(route, " ")
		path := regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(pattern, "1")
		for _, authenticated := range []bool{false, true} {
			req := httptest.NewRequest(method, path, nil)
			want := http.StatusUnauthorized
			if authenticated {
				// Without the account store the request stops before any handler runs.
				req.Header.Set("Authorization", "Bearer "+token)
				want = http.StatusServiceUnavailable
			}
			res := httptest.NewRecorder()
			app.Handler.ServeHTTP(res, req)
			if res.Code != want {
				t.Errorf("%s (authenticated=%v): got %d, want %d", route, authenticated, res.Code, want)
			}
		}
	}
}

// TestRoutePrivilegesExist catches typos: every privilege must be seeded or added by a migration.
func TestRoutePrivilegesExist(t *testing.T) {
	seed, err := os.ReadFile("../../db/cbhi.sql")
	if err != nil {
		t.Skip("db/cbhi.sql is not available")
	}
	known := map[string]bool{server.Public: true, server.Authenticated: true}
	_, rows, _ := strings.Cut(string(seed), "COPY public.privilege (")
	rows, _, _ = strings.Cut(rows, "\\.")
	for _, row := range strings.Split(rows, "\n")[1:] {
		if fields := strings.Split(row, "\t"); len(fields) > 2 {
			known[fields[2]] = true
		}
	}
	entries, _ := fs.Glob(migrations.Files, "*.up.sql")
	for _, name := range entries {
		data, _ := fs.ReadFile(migrations.Files, name)
		for _, match := range regexp.MustCompile(`\('([A-Z_]+)',`).FindAllStringSubmatch(string(data), -1) {
			known[match[1]] = true
		}
	}
	for route, access := range server.RouteAccess() {
		for _, code := range access {
			if !known[code] {
				t.Errorf("%s: privilege %s is not seeded or migrated", route, code)
			}
		}
	}
}

func TestPrivilegedRoutesRequireCurrentAccount(t *testing.T) {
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
