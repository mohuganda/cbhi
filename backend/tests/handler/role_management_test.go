package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type roleManagerStub struct {
	national bool
	err      error
	codes    []string
}

func (s *roleManagerStub) ListPrivileges(context.Context) ([]model.Privilege, error) {
	return []model.Privilege{{ID: 1, Code: "ROLE_VIEW", Name: "View roles"}}, nil
}
func (s *roleManagerStub) RolePrivileges(context.Context, int64) ([]string, error) {
	return []string{"ROLE_VIEW"}, s.err
}
func (s *roleManagerStub) CreateRole(_ context.Context, role model.Role, _ string) (*model.Role, error) {
	role.ID = 9
	return &role, s.err
}
func (s *roleManagerStub) UpdateRole(_ context.Context, role model.Role, _ string) (*model.Role, error) {
	return &role, s.err
}
func (s *roleManagerStub) ReplaceRolePrivileges(_ context.Context, _ int64, codes []string, _ int64, _ string) error {
	s.codes = codes
	return s.err
}
func (s *roleManagerStub) SetRoleStatus(_ context.Context, id int64, status, _ string) (*model.Role, error) {
	if s.err == nil && status != "ACTIVE" && status != "INACTIVE" {
		return nil, repository.ErrInvalidRoleStatus
	}
	return &model.Role{ID: id, RoleCode: "CLERK", Status: status}, s.err
}
func (s *roleManagerStub) HoldsNationally(context.Context, int64, string) (bool, error) {
	return s.national, nil
}

func TestRoleManagementEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		stub                     *roleManagerStub
		serve                    func(*handler.Handler) http.HandlerFunc
		want                     int
		contains                 string
	}{
		{"create", http.MethodPost, "/api/v1/roles", `{"role_code":"FIELD_AGENT","role_name":"Field agent","min_level":5,"max_level":7}`, &roleManagerStub{national: true},
			func(h *handler.Handler) http.HandlerFunc { return h.CreateRole }, http.StatusCreated, `"role_code":"FIELD_AGENT"`},
		{"create needs a national holder", http.MethodPost, "/api/v1/roles", `{"role_code":"FIELD_AGENT","role_name":"Field agent","min_level":5,"max_level":7}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.CreateRole }, http.StatusForbidden, "at the national level"},
		{"duplicate", http.MethodPost, "/api/v1/roles", `{"role_code":"CLERK","role_name":"Clerk","min_level":1,"max_level":7}`, &roleManagerStub{national: true, err: repository.ErrDuplicateRole},
			func(h *handler.Handler) http.HandlerFunc { return h.CreateRole }, http.StatusConflict, "already exists"},
		{"update unknown field", http.MethodPut, "/api/v1/roles/3", `{"role_name":"Clerk","role_code":"X","min_level":1,"max_level":7,"extra":1}`, &roleManagerStub{national: true},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusBadRequest, "invalid request body"},
		{"invalid levels", http.MethodPut, "/api/v1/roles/3", `{"role_name":"Clerk","min_level":6,"max_level":2}`, &roleManagerStub{national: true, err: repository.ErrInvalidRoleLevels},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusBadRequest, "min_level"},
		{"privileges not held", http.MethodPut, "/api/v1/roles/3/privileges", `{"privilege_codes":["MEMBER_VIEW"]}`, &roleManagerStub{national: true, err: repository.ErrPrivilegeNotHeld},
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceRolePrivileges }, http.StatusForbidden, "privileges you hold"},
		{"privileges required", http.MethodPut, "/api/v1/roles/3/privileges", `{}`, &roleManagerStub{national: true},
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceRolePrivileges }, http.StatusBadRequest, "privilege_codes is required"},
		{"privileges replaced", http.MethodPut, "/api/v1/roles/3/privileges", `{"privilege_codes":[]}`, &roleManagerStub{national: true},
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceRolePrivileges }, http.StatusOK, `"privilege_codes":[]`},
		{"role privileges", http.MethodGet, "/api/v1/roles/3/privileges", ``, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.GetRolePrivileges }, http.StatusOK, "ROLE_VIEW"},
		{"missing role", http.MethodGet, "/api/v1/roles/3/privileges", ``, &roleManagerStub{err: repository.ErrRoleNotFound},
			func(h *handler.Handler) http.HandlerFunc { return h.GetRolePrivileges }, http.StatusNotFound, "role not found"},
		{"deactivate", http.MethodPut, "/api/v1/roles/3/status", `{"status":"inactive"}`, &roleManagerStub{national: true},
			func(h *handler.Handler) http.HandlerFunc { return h.SetRoleStatus }, http.StatusOK, `"status":"INACTIVE"`},
		{"bad status", http.MethodPut, "/api/v1/roles/3/status", `{"status":"paused"}`, &roleManagerStub{national: true},
			func(h *handler.Handler) http.HandlerFunc { return h.SetRoleStatus }, http.StatusBadRequest, "ACTIVE or INACTIVE"},
		{"last administrator", http.MethodPut, "/api/v1/roles/3/status", `{"status":"INACTIVE"}`, &roleManagerStub{national: true, err: repository.ErrLastAdministrator},
			func(h *handler.Handler) http.HandlerFunc { return h.SetRoleStatus }, http.StatusConflict, "no active administrator"},
		{"status needs a national holder", http.MethodPut, "/api/v1/roles/3/status", `{"status":"ACTIVE"}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.SetRoleStatus }, http.StatusForbidden, "at the national level"},
		{"privilege catalogue", http.MethodGet, "/api/v1/privileges", ``, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.ListPrivileges }, http.StatusOK, "View roles"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handler.NewWithRoleManager(tc.stub)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.SetPathValue("id", "3")
			res := httptest.NewRecorder()
			serveAs("imis", tc.serve(h), res, req)
			if res.Code != tc.want || !strings.Contains(res.Body.String(), tc.contains) {
				t.Fatalf("got %d %s, want %d containing %q", res.Code, res.Body.String(), tc.want, tc.contains)
			}
		})
	}
}
