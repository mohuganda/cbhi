package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

// adminOnly lists the routes that needed the Scheme Administrator role before privileges were
// enforced. Their privileges must not be needed by any other route, so granting Scheme User the
// privileges of the other routes kept its access unchanged.
var adminOnly = map[string]bool{
	"DELETE /api/v1/group-types/{id}":                      true,
	"DELETE /api/v1/locations/{id}":                        true,
	"DELETE /api/v1/organisation-types/{id}":               true,
	"DELETE /api/v1/organisation-units/{id}":               true,
	"DELETE /api/v1/organisations/{id}":                    true,
	"DELETE /api/v1/policies/{id}":                         true,
	"DELETE /api/v1/policy-premiums/{id}":                  true,
	"DELETE /api/v1/policy-services/{id}":                  true,
	"DELETE /api/v1/provider-services/{id}":                true,
	"DELETE /api/v1/providers/{id}":                        true,
	"DELETE /api/v1/relationship-types/{id}":               true,
	"DELETE /api/v1/schemes/{id}":                          true,
	"DELETE /api/v1/services/{id}":                         true,
	"DELETE /api/v1/users/{uuid}":                          true,
	"DELETE /api/v1/users/{uuid}/sessions":                 true,
	"GET /api/v1/audit-logs":                               true,
	"GET /api/v1/policies":                                 true,
	"GET /api/v1/policies/{id}":                            true,
	"GET /api/v1/provider-services":                        true,
	"GET /api/v1/providers":                                true,
	"GET /api/v1/roles":                                    true,
	"GET /api/v1/schemes":                                  true,
	"GET /api/v1/schemes/organisation-units":               true,
	"GET /api/v1/schemes/organisation-units/{id}/services": true,
	"GET /api/v1/schemes/{id}/services":                    true,
	"GET /api/v1/services":                                 true,
	"GET /api/v1/users":                                    true,
	"POST /api/v1/policies":                                true,
	"POST /api/v1/provider-services":                       true,
	"POST /api/v1/schemes":                                 true,
	"POST /api/v1/users":                                   true,
	"PUT /api/v1/policies/{id}":                            true,
	"PUT /api/v1/provider-services/{id}":                   true,
	"PUT /api/v1/schemes/{id}":                             true,
	"PUT /api/v1/users/{uuid}":                             true,
	"PUT /api/v1/users/{uuid}/role":                        true,
	"PUT /api/v1/users/{uuid}/roles":                       true,
}

// samplePath fills a route pattern's wildcards.
func samplePath(pattern string) (string, string) {
	method, path, _ := strings.Cut(pattern, " ")
	return method, regexp.MustCompile(`\{[a-z_]+\}`).ReplaceAllString(path, "1")
}

func TestEveryRouteRequiresSignInAndFailsClosed(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	app := server.New(":0", nil, tokens, []string{"UGANDA"}, config.RateLimits{})
	token, err := tokens.Issue(model.Principal{UserID: 1, UserUUID: "test", Roles: []string{model.RoleSchemeAdministrator}})
	if err != nil {
		t.Fatal(err)
	}
	for pattern := range server.RouteAccess() {
		method, path := samplePath(pattern)
		for _, authenticated := range []bool{false, true} {
			req := httptest.NewRequest(method, path, nil)
			want := http.StatusUnauthorized
			if authenticated {
				// Without the account store no privileges can be loaded, so nothing gets through.
				req.Header.Set("Authorization", "Bearer "+token)
				want = http.StatusServiceUnavailable
			}
			res := httptest.NewRecorder()
			app.Handler.ServeHTTP(res, req)
			if res.Code != want {
				t.Fatalf("%s (signed in: %v): got %d, want %d: %s", pattern, authenticated, res.Code, want, res.Body.String())
			}
		}
	}
}

func TestAdminOnlyRoutesKeepTheirOwnPrivileges(t *testing.T) {
	access := server.RouteAccess()
	others := map[string]string{}
	for pattern, codes := range access {
		if !adminOnly[pattern] {
			for _, code := range codes {
				others[code] = pattern
			}
		}
	}
	for pattern := range adminOnly {
		codes, ok := access[pattern]
		if !ok {
			t.Fatalf("%s is no longer a route; update adminOnly", pattern)
		}
		if len(codes) == 0 {
			t.Fatalf("%s was for administrators only but is now open to everyone", pattern)
		}
		for _, code := range codes {
			if other, shared := others[code]; shared {
				t.Fatalf("%s needs %s, which %s also needs: granting one widens the other", pattern, code, other)
			}
		}
	}
}

// Opt-in PostgreSQL check after migrating: each system role reaches exactly what it did before.
func TestSystemRoleGrantsKeepTodaysAccess(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	held := func(role string) map[string]bool {
		rows, err := db.Query(ctx, `SELECT privilege.privilege_code FROM role_privilege grant_row
 JOIN role ON role.id = grant_row.role_id JOIN privilege ON privilege.id = grant_row.privilege_id AND UPPER(privilege.status) = 'ACTIVE'
 WHERE role.role_code = $1 AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
 AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)`, role)
		if err != nil {
			t.Fatal(err)
		}
		codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		set := map[string]bool{}
		for _, code := range codes {
			set[code] = true
		}
		return set
	}
	admin, user := held(model.RoleSchemeAdministrator), held(model.RoleSchemeUser)
	reaches := func(grants map[string]bool, codes []string) bool {
		if len(codes) == 0 {
			return true
		}
		for _, code := range codes {
			if grants[code] {
				return true
			}
		}
		return false
	}
	for pattern, codes := range server.RouteAccess() {
		for _, code := range codes {
			var exists bool
			if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM privilege WHERE privilege_code = $1 AND UPPER(status) = 'ACTIVE')`, code).Scan(&exists); err != nil || !exists {
				t.Fatalf("%s needs %s, which is not an active privilege (%v)", pattern, code, err)
			}
		}
		if !reaches(admin, codes) {
			t.Fatalf("Scheme Administrator can no longer reach %s (needs one of %v)", pattern, codes)
		}
		if got := reaches(user, codes); got == adminOnly[pattern] {
			t.Fatalf("Scheme User reaches %s: %v; before privileges it was %v", pattern, got, !adminOnly[pattern])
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
