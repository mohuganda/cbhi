package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type roleManagerStub struct {
	err   error
	codes []string
	actor int64
	role  model.Role
}

func (s *roleManagerStub) ListPrivileges(context.Context) ([]model.Privilege, error) {
	return []model.Privilege{{ID: 1, Code: "MEMBER_VIEW", Name: "View members"}}, nil
}
func (s *roleManagerStub) RolePrivileges(context.Context, int64) ([]string, error) {
	return []string{"MEMBER_VIEW"}, s.err
}
func (s *roleManagerStub) UpdateRole(_ context.Context, role model.Role, _ string) (*model.Role, error) {
	s.role = role
	role.RoleCode = "SCHEME_USER"
	return &role, s.err
}
func (s *roleManagerStub) CreateRole(_ context.Context, role model.Role, codes []string, actor int64, _ string) (*model.Role, error) {
	s.role, s.codes, s.actor = role, codes, actor
	role.ID, role.RoleCode = 15, "DATA_CLERK"
	return &role, s.err
}
func (s *roleManagerStub) DeleteRole(context.Context, int64, string) error { return s.err }
func (s *roleManagerStub) ReplaceRolePrivileges(_ context.Context, _ int64, codes []string, actor int64, _ string) error {
	s.codes, s.actor = codes, actor
	return s.err
}

func TestRoleManagementEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		stub                     *roleManagerStub
		serve                    func(*handler.Handler) http.HandlerFunc
		want                     int
		contains                 string
	}{
		{"rename", http.MethodPut, "/api/v1/roles/3", `{"role_name":"Scheme Operator","description":"Day-to-day work"}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusOK, `"role_code":"SCHEME_USER"`},
		{"duplicate name", http.MethodPut, "/api/v1/roles/3", `{"role_name":"Scheme Administrator"}`, &roleManagerStub{err: repository.ErrDuplicateRole},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusConflict, "already exists"},
		{"blank name", http.MethodPut, "/api/v1/roles/3", `{"role_name":" "}`, &roleManagerStub{err: repository.ErrInvalidRoleName},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusBadRequest, "role_name is required"},
		{"the code cannot change", http.MethodPut, "/api/v1/roles/3", `{"role_name":"Clerk","role_code":"CLERK"}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusBadRequest, "invalid request body"},
		{"one object only", http.MethodPut, "/api/v1/roles/3", `{"role_name":"A"}{"role_name":"B"}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusBadRequest, "one JSON object"},
		{"inactive or unknown role", http.MethodPut, "/api/v1/roles/3", `{"role_name":"Clerk"}`, &roleManagerStub{err: repository.ErrRoleNotFound},
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateRole }, http.StatusNotFound, "role not found"},
		{"privileges not held", http.MethodPut, "/api/v1/roles/3/privileges", `{"privilege_codes":["CLAIM_APPROVE"]}`, &roleManagerStub{err: repository.ErrPrivilegeNotHeld},
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceRolePrivileges }, http.StatusForbidden, "privileges that one of your roles grants"},
		{"unknown privilege", http.MethodPut, "/api/v1/roles/3/privileges", `{"privilege_codes":["NOPE"]}`, &roleManagerStub{err: repository.ErrPrivilegeNotFound},
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceRolePrivileges }, http.StatusBadRequest, "not found"},
		{"privileges required", http.MethodPut, "/api/v1/roles/3/privileges", `{}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceRolePrivileges }, http.StatusBadRequest, "privilege_codes is required"},
		{"privileges cleared", http.MethodPut, "/api/v1/roles/3/privileges", `{"privilege_codes":[]}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceRolePrivileges }, http.StatusOK, `"privilege_codes":[]`},
		{"role privileges", http.MethodGet, "/api/v1/roles/3/privileges", ``, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.GetRolePrivileges }, http.StatusOK, "MEMBER_VIEW"},
		{"missing role", http.MethodGet, "/api/v1/roles/3/privileges", ``, &roleManagerStub{err: repository.ErrRoleNotFound},
			func(h *handler.Handler) http.HandlerFunc { return h.GetRolePrivileges }, http.StatusNotFound, "role not found"},
		{"create", http.MethodPost, "/api/v1/roles", `{"role_name":"Data Clerk","privilege_codes":["member_view"]}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.CreateRole }, http.StatusCreated, `"role_code":"DATA_CLERK"`},
		{"create with a taken name", http.MethodPost, "/api/v1/roles", `{"role_name":"Scheme User"}`, &roleManagerStub{err: repository.ErrDuplicateRole},
			func(h *handler.Handler) http.HandlerFunc { return h.CreateRole }, http.StatusConflict, "already exists"},
		{"create cannot set the code", http.MethodPost, "/api/v1/roles", `{"role_name":"Clerk","role_code":"CLERK"}`, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.CreateRole }, http.StatusBadRequest, "invalid request body"},
		{"create with privileges not held", http.MethodPost, "/api/v1/roles", `{"role_name":"Claims","privilege_codes":["CLAIM_APPROVE"]}`, &roleManagerStub{err: repository.ErrPrivilegeNotHeld},
			func(h *handler.Handler) http.HandlerFunc { return h.CreateRole }, http.StatusForbidden, "privileges that one of your roles grants"},
		{"delete", http.MethodDelete, "/api/v1/roles/3", ``, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.DeleteRole }, http.StatusOK, `"is_current":false`},
		{"delete a system role", http.MethodDelete, "/api/v1/roles/3", ``, &roleManagerStub{err: repository.ErrSystemRole},
			func(h *handler.Handler) http.HandlerFunc { return h.DeleteRole }, http.StatusConflict, "cannot be deleted"},
		{"delete a role users hold", http.MethodDelete, "/api/v1/roles/3", ``, &roleManagerStub{err: repository.RoleInUseError{Users: 2}},
			func(h *handler.Handler) http.HandlerFunc { return h.DeleteRole }, http.StatusConflict, "2 users have this role"},
		{"delete a missing role", http.MethodDelete, "/api/v1/roles/3", ``, &roleManagerStub{err: repository.ErrRoleNotFound},
			func(h *handler.Handler) http.HandlerFunc { return h.DeleteRole }, http.StatusNotFound, "role not found"},
		{"privilege catalogue", http.MethodGet, "/api/v1/privileges", ``, &roleManagerStub{},
			func(h *handler.Handler) http.HandlerFunc { return h.ListPrivileges }, http.StatusOK, "View members"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handler.NewWithRoleManager(tc.stub)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.SetPathValue("id", "3")
			res := httptest.NewRecorder()
			serveAs("admin", tc.serve(h), res, req)
			if res.Code != tc.want || !strings.Contains(res.Body.String(), tc.contains) {
				t.Fatalf("got %d %s, want %d containing %q", res.Code, res.Body.String(), tc.want, tc.contains)
			}
		})
	}
}

func TestReplaceRolePrivilegesNormalisesCodesAndUsesTheCaller(t *testing.T) {
	stub := &roleManagerStub{}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/roles/3/privileges", strings.NewReader(`{"privilege_codes":[" policy_view ","MEMBER_VIEW","member_view",""]}`))
	req.SetPathValue("id", "3")
	res := httptest.NewRecorder()
	serveAs("admin", handler.NewWithRoleManager(stub).ReplaceRolePrivileges, res, req)
	if res.Code != http.StatusOK || !reflect.DeepEqual(stub.codes, []string{"POLICY_VIEW", "MEMBER_VIEW"}) || stub.actor != 7 {
		t.Fatalf("got %d %s, codes %v, actor %d", res.Code, res.Body.String(), stub.codes, stub.actor)
	}
	if !strings.Contains(res.Body.String(), `"privilege_codes":["MEMBER_VIEW","POLICY_VIEW"]`) {
		t.Fatalf("response should list the sorted codes: %s", res.Body.String())
	}
}

func TestCreateRoleNormalisesCodesAndUsesTheCaller(t *testing.T) {
	stub := &roleManagerStub{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/roles", strings.NewReader(`{"role_name":"Data Clerk","description":"Data entry","privilege_codes":[" member_view ","MEMBER_VIEW"]}`))
	res := httptest.NewRecorder()
	serveAs("admin", handler.NewWithRoleManager(stub).CreateRole, res, req)
	if res.Code != http.StatusCreated || stub.role.RoleName != "Data Clerk" || *stub.role.Description != "Data entry" || !reflect.DeepEqual(stub.codes, []string{"MEMBER_VIEW"}) || stub.actor != 7 {
		t.Fatalf("got %d %s, role %+v, codes %v, actor %d", res.Code, res.Body.String(), stub.role, stub.codes, stub.actor)
	}
}

func TestRoleManagementRejectsBadIDsAndAnonymousCallers(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/roles/x/privileges", nil)
	req.SetPathValue("id", "x")
	res := httptest.NewRecorder()
	handler.NewWithRoleManager(&roleManagerStub{}).GetRolePrivileges(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("bad id: got %d", res.Code)
	}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/roles/3/privileges", strings.NewReader(`{"privilege_codes":[]}`))
	req.SetPathValue("id", "3")
	res = httptest.NewRecorder()
	handler.NewWithRoleManager(&roleManagerStub{}).ReplaceRolePrivileges(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: got %d", res.Code)
	}
}
