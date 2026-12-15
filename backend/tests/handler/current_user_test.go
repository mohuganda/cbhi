package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type accountCheckerStub struct {
	active        bool
	activeErr     error
	roles         []string
	rolesErr      error
	ended         string
	privileges    []string
	privilegesErr error
}

func (s accountCheckerStub) SessionStatus(_ context.Context, _ int64, session string) (string, error) {
	if session != "sid" {
		return "", errors.New("session id not passed")
	}
	if s.active || s.activeErr != nil {
		return "", s.activeErr
	}
	if s.ended == "" {
		return "account_inactive", nil
	}
	return s.ended, nil
}

func (s accountCheckerStub) ListActiveRoleCodes(context.Context, int64) ([]string, error) {
	return s.roles, s.rolesErr
}

func (s accountCheckerStub) ListActivePrivilegeCodes(context.Context, int64) ([]string, error) {
	return s.privileges, s.privilegesErr
}

type rolesTokenStub struct{ roles []string }

func (s rolesTokenStub) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 7, Username: "user", Roles: s.roles, SessionID: "sid"}, nil
}

func TestRequireCurrentUser(t *testing.T) {
	tokenRoles := []string{"Old Role"}
	for _, tc := range []struct {
		name      string
		accounts  handler.AccountChecker
		want      int
		wantRoles []string
	}{
		{"active account gets current roles", accountCheckerStub{active: true, roles: []string{"Clerk"}}, http.StatusNoContent, []string{"Clerk"}},
		{"revoked roles are dropped", accountCheckerStub{active: true, roles: []string{}}, http.StatusNoContent, []string{}},
		{"deleted, disabled or non-active account", accountCheckerStub{active: false, roles: []string{"Clerk"}}, http.StatusUnauthorized, nil},
		{"account lookup failure", accountCheckerStub{activeErr: errors.New("down")}, http.StatusInternalServerError, nil},
		{"role lookup failure", accountCheckerStub{active: true, rolesErr: errors.New("down")}, http.StatusInternalServerError, nil},
		{"privilege lookup failure", accountCheckerStub{active: true, roles: []string{"Clerk"}, privilegesErr: errors.New("down")}, http.StatusInternalServerError, nil},
		{"no account store", nil, http.StatusServiceUnavailable, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handler.NewWithAccountChecker(tc.accounts)
			var seen []string
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				principal, _ := middleware.PrincipalFromContext(r.Context())
				seen = principal.Roles
				w.WriteHeader(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set("Authorization", "Bearer test")
			response := httptest.NewRecorder()
			middleware.Authenticate(rolesTokenStub{roles: tokenRoles})(h.RequireCurrentUser(next)).ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}
			if tc.want == http.StatusNoContent && !reflect.DeepEqual(seen, tc.wantRoles) {
				t.Fatalf("downstream roles = %v, want %v (token had %v)", seen, tc.wantRoles, tokenRoles)
			}
			if tc.want != http.StatusNoContent && seen != nil {
				t.Fatal("next handler ran for a rejected request")
			}
		})
	}
}

// Privileges are reloaded on every request, so removing one from a role takes effect at once.
func TestRemovedPrivilegeIsRejectedBeforeTokenExpires(t *testing.T) {
	for _, tc := range []struct {
		name string
		held []string
		want int
	}{
		{"privilege still granted", []string{"MEMBER_SEARCH", "MEMBER_VIEW"}, http.StatusNoContent},
		{"privilege removed after sign-in", []string{"MEMBER_SEARCH"}, http.StatusForbidden},
		{"no privileges", nil, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handler.NewWithAccountChecker(accountCheckerStub{active: true, roles: []string{model.RoleSchemeUser}, privileges: tc.held})
			var seen []string
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				principal, _ := middleware.PrincipalFromContext(r.Context())
				seen = principal.Privileges
				w.WriteHeader(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set("Authorization", "Bearer test")
			response := httptest.NewRecorder()
			middleware.Authenticate(rolesTokenStub{})(h.RequireCurrentUser(middleware.RequirePrivilege("MEMBER_VIEW")(next))).ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}
			if tc.want == http.StatusNoContent && !reflect.DeepEqual(seen, tc.held) {
				t.Fatalf("downstream privileges = %v, want %v", seen, tc.held)
			}
		})
	}
}

func TestRevokedAdminRoleIsRejectedBeforeTokenExpires(t *testing.T) {
	// Mirrors the scheme-administrator route wiring in server.New.
	admin := []string{model.RoleSchemeAdministrator}
	requireAdmin := middleware.RequireRoles(model.RoleSchemeAdministrator)
	for _, tc := range []struct {
		name    string
		dbRoles []string
		want    int
	}{
		{"role still assigned", admin, http.StatusNoContent},
		{"role revoked after the token was issued", []string{"Clerk"}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handler.NewWithAccountChecker(accountCheckerStub{active: true, roles: tc.dbRoles})
			route := middleware.Authenticate(rolesTokenStub{roles: admin})(requireAdmin(h.RequireCurrentUser(requireAdmin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})))))
			request := httptest.NewRequest(http.MethodGet, "/api/v1/schemes", nil)
			request.Header.Set("Authorization", "Bearer test")
			response := httptest.NewRecorder()
			route.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d", response.Code, tc.want)
			}
		})
	}
}

type sessionRevokerStub struct {
	called bool
	by     int64
}

func (s *sessionRevokerStub) RevokeUserSessions(_ context.Context, _ pgtype.UUID, by int64, _ string) (int64, error) {
	s.called, s.by = true, by
	return 2, nil
}

type sessionTokenStub struct{ uuid string }

func (s sessionTokenStub) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 7, UserUUID: s.uuid, Username: "admin"}, nil
}

func TestRevokeUserSessions(t *testing.T) {
	const self, other = "00000000-0000-0000-0000-000000000007", "00000000-0000-0000-0000-000000000009"
	for _, tc := range []struct {
		name, uuid string
		want       int
	}{
		{"ends the user's sessions", other, http.StatusOK},
		{"invalid uuid", "x", http.StatusBadRequest},
		{"own account", self, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessions := &sessionRevokerStub{}
			h := handler.NewWithSessionRevoker(sessions)
			req := httptest.NewRequest(http.MethodDelete, "/api/v1/users/"+tc.uuid+"/sessions", nil)
			req.SetPathValue("uuid", tc.uuid)
			req.Header.Set("Authorization", "Bearer test")
			res := httptest.NewRecorder()
			middleware.Authenticate(sessionTokenStub{uuid: self})(http.HandlerFunc(h.RevokeUserSessions)).ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", res.Code, tc.want, res.Body.String())
			}
			if sessions.called != (tc.want == http.StatusOK) || (sessions.called && sessions.by != 7) {
				t.Fatalf("revoked = %v by %d", sessions.called, sessions.by)
			}
		})
	}
}

func TestEndedSessionSaysWhy(t *testing.T) {
	for reason, want := range map[string]string{
		"signed_in_elsewhere": "another device",
		"revoked_by_admin":    "administrator",
		"something new":       "expired",
	} {
		h := handler.NewWithAccountChecker(accountCheckerStub{ended: reason})
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Authorization", "Bearer test")
		response := httptest.NewRecorder()
		middleware.Authenticate(rolesTokenStub{})(h.RequireCurrentUser(http.NotFoundHandler())).ServeHTTP(response, request)
		body := response.Body.String()
		if response.Code != http.StatusUnauthorized || !strings.Contains(body, `"code":"SESSION_`) || !strings.Contains(body, want) {
			t.Fatalf("%s: unexpected response %d: %s", reason, response.Code, body)
		}
	}
}
