package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

const targetUUID = "11111111-2222-3333-4444-555555555555"

type userUpdaterStub struct{ called bool }

func (s *userUpdaterStub) Update(_ context.Context, user *model.User) (*model.User, error) {
	s.called = true
	return user, nil
}

// selfTokenStub authenticates as the target user of these requests.
type selfTokenStub struct{}

func (selfTokenStub) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 7, UserUUID: targetUUID, Username: "admin"}, nil
}

func asTarget(h http.HandlerFunc, w http.ResponseWriter, r *http.Request) {
	r.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(selfTokenStub{})(h).ServeHTTP(w, r)
}

func TestAdministratorsCannotChangeTheirOwnAccess(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		serve                    func(*handler.Handler) http.HandlerFunc
		want                     int
		message                  string
	}{
		{"assign own role", http.MethodPut, "/role", `{"role_name":"Clerk","assigned_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.AssignUserRole }, http.StatusForbidden, "you cannot change your own roles"},
		{"replace own roles", http.MethodPut, "/roles", `{"role_names":["Clerk"],"assigned_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceUserRoles }, http.StatusForbidden, "you cannot change your own roles"},
		{"deactivate own account", http.MethodPut, "", `{"username":"admin","status":"active","is_active":false,"updated_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateUser }, http.StatusForbidden, "you cannot deactivate your own account"},
		{"suspend own account", http.MethodPut, "", `{"username":"admin","status":"suspended","is_active":true,"updated_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateUser }, http.StatusForbidden, "you cannot deactivate your own account"},
		// Editing your own profile while staying active is still allowed.
		{"edit own profile", http.MethodPut, "", `{"username":"admin","status":"Active","is_active":true,"updated_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateUser }, http.StatusOK, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			primary := int64(4)
			roles, updater := &roleAssignmentStub{primary: &primary}, &userUpdaterStub{}
			h := handler.NewWithUserManagement(nil, roles, updater, scopeStub{allowed: true}, unitsStub{4: true}, grantStub{})
			req := httptest.NewRequest(tc.method, "/api/v1/users/"+targetUUID+tc.path, strings.NewReader(tc.body))
			req.SetPathValue("uuid", targetUUID)
			res := httptest.NewRecorder()
			asTarget(tc.serve(h), res, req)
			if res.Code != tc.want || !strings.Contains(res.Body.String(), tc.message) {
				t.Fatalf("got %d %s, want %d %q", res.Code, res.Body.String(), tc.want, tc.message)
			}
			if changed := roles.replaced != nil || updater.called; changed != (tc.want == http.StatusOK) {
				t.Fatalf("changed = %v for status %d", changed, res.Code)
			}
		})
	}
}

func TestAdministratorsCannotDeleteTheirOwnAccount(t *testing.T) {
	stub := &deleteStub{}
	h := handler.NewWithSoftDeleter(stub)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/users/"+targetUUID, nil)
	req.SetPathValue("uuid", targetUUID)
	res := httptest.NewRecorder()
	asTarget(h.DeleteResource("users"), res, req)
	if res.Code != http.StatusForbidden || stub.calls != 0 || !strings.Contains(res.Body.String(), "you cannot delete your own account") {
		t.Fatalf("got %d calls %d %s", res.Code, stub.calls, res.Body.String())
	}
}

var lastAdministrator = fmt.Errorf("%w: SCHEME_ADMINISTRATOR", repository.ErrLastAdministrator)

type lastAdminRoleStub struct{ roleAssignmentStub }

func (*lastAdminRoleStub) AssignPrimary(context.Context, pgtype.UUID, model.RoleAssignment, string) error {
	return lastAdministrator
}
func (*lastAdminRoleStub) ReplaceActive(context.Context, pgtype.UUID, []model.RoleAssignment, string) error {
	return lastAdministrator
}

type lastAdminUpdaterStub struct{}

func (lastAdminUpdaterStub) Update(context.Context, *model.User) (*model.User, error) {
	return nil, lastAdministrator
}

// Removing the last administrator is refused with 409 on every route that can.
func TestRemovingTheLastAdministratorIsConflict(t *testing.T) {
	primary := int64(4)
	h := handler.NewWithUserManagement(nil, &lastAdminRoleStub{roleAssignmentStub{primary: &primary}}, lastAdminUpdaterStub{}, scopeStub{allowed: true}, unitsStub{4: true}, grantStub{})
	for name, call := range map[string]struct {
		path, body string
		serve      http.HandlerFunc
	}{
		"assign role":     {"/role", `{"role_name":"Clerk","assigned_by":"admin"}`, h.AssignUserRole},
		"replace roles":   {"/roles", `{"role_names":["Clerk"],"assigned_by":"admin"}`, h.ReplaceUserRoles},
		"deactivate user": {"", `{"username":"target","status":"inactive","is_active":false,"updated_by":"admin"}`, h.UpdateUser},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+targetUUID+call.path, strings.NewReader(call.body))
			req.SetPathValue("uuid", targetUUID)
			res := httptest.NewRecorder()
			serveAs("admin", call.serve, res, req)
			if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "no active administrator") {
				t.Fatalf("got %d %s, want 409", res.Code, res.Body.String())
			}
		})
	}
	stub := &deleteStub{err: lastAdministrator}
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/users/"+targetUUID, nil)
	req.SetPathValue("uuid", targetUUID)
	res := httptest.NewRecorder()
	serveAs("admin", handler.NewWithSoftDeleter(stub).DeleteResource("users"), res, req)
	if res.Code != http.StatusConflict {
		t.Fatalf("delete: got %d %s, want 409", res.Code, res.Body.String())
	}
}

type inactiveRoleStub struct{ roleAssignmentStub }

func (*inactiveRoleStub) AssignPrimary(context.Context, pgtype.UUID, model.RoleAssignment, string) error {
	return repository.ErrRoleInactive
}
func (*inactiveRoleStub) ReplaceActive(context.Context, pgtype.UUID, []model.RoleAssignment, string) error {
	return repository.ErrRoleInactive
}

// Giving someone an inactive role is a single 400 that says why.
func TestAssigningAnInactiveRoleIsRefused(t *testing.T) {
	primary := int64(4)
	h := handler.NewWithUserManagement(nil, &inactiveRoleStub{roleAssignmentStub{primary: &primary}}, lastAdminUpdaterStub{}, scopeStub{allowed: true}, unitsStub{4: true}, grantStub{})
	for name, call := range map[string]struct {
		path, body string
		serve      http.HandlerFunc
	}{
		"assign role":   {"/role", `{"role_name":"Clerk","assigned_by":"admin"}`, h.AssignUserRole},
		"replace roles": {"/roles", `{"role_names":["Clerk"],"assigned_by":"admin"}`, h.ReplaceUserRoles},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+targetUUID+call.path, strings.NewReader(call.body))
			req.SetPathValue("uuid", targetUUID)
			res := httptest.NewRecorder()
			serveAs("admin", call.serve, res, req)
			if res.Code != http.StatusBadRequest || strings.Count(res.Body.String(), "{") != 1 || !strings.Contains(res.Body.String(), "role is inactive") {
				t.Fatalf("got %d %q, want one 400 body", res.Code, res.Body.String())
			}
		})
	}
}
