package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

const targetUUID = "11111111-2222-3333-4444-555555555555"

type userScopeStub struct {
	allowed bool
	ids     map[int64]bool
	err     error
	admin   int64
	target  string
}

func (s *userScopeStub) CanManageUser(_ context.Context, admin int64, uuid pgtype.UUID) (bool, error) {
	s.admin = admin
	if value, err := uuid.Value(); err == nil && value != nil {
		s.target = value.(string)
	}
	return s.allowed, s.err
}

func (s *userScopeStub) ManageableUserIDs(_ context.Context, admin int64) (map[int64]bool, error) {
	s.admin = admin
	return s.ids, s.err
}

type userListerStub struct{ users []model.User }

func (s userListerStub) List(context.Context) ([]model.User, error) { return s.users, nil }

type roleStub struct {
	assigned, replaced bool
}

func (*roleStub) List(context.Context) ([]model.Role, error) { return nil, nil }
func (*roleStub) ListActiveByUser(context.Context) (map[int64][]string, error) {
	return map[int64][]string{}, nil
}
func (s *roleStub) AssignPrimary(context.Context, pgtype.UUID, string, string) error {
	s.assigned = true
	return nil
}
func (s *roleStub) ReplaceActive(context.Context, pgtype.UUID, []string, string) error {
	s.replaced = true
	return nil
}

type userUpdaterStub struct{ called bool }

func (s *userUpdaterStub) Update(_ context.Context, user *model.User) (*model.User, error) {
	s.called = true
	return user, nil
}

func asAdmin(h http.HandlerFunc, w http.ResponseWriter, r *http.Request) {
	r.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(schemeTokenStub{})(h).ServeHTTP(w, r)
}

func TestListUsersOnlyReturnsManageableUsers(t *testing.T) {
	scope := &userScopeStub{ids: map[int64]bool{1: true, 3: true}}
	h := handler.NewWithUserManagement(userListerStub{users: []model.User{{ID: 1, Username: "a"}, {ID: 2, Username: "b"}, {ID: 3, Username: "c"}}}, &roleStub{}, nil, scope, nil)
	res := httptest.NewRecorder()
	asAdmin(h.ListUsers, res, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))
	body := res.Body.String()
	if res.Code != http.StatusOK || scope.admin != 7 || !strings.Contains(body, `"username":"a"`) || strings.Contains(body, `"username":"b"`) || !strings.Contains(body, `"username":"c"`) {
		t.Fatalf("status %d admin %d body %s; want users a and c for admin 7", res.Code, scope.admin, body)
	}
}

func TestUserManagementRequiresTargetInScope(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		serve                    func(*handler.Handler) http.HandlerFunc
		changed                  func(*roleStub, *userUpdaterStub) bool
	}{
		{"assign role", http.MethodPut, "/api/v1/users/" + targetUUID + "/role", `{"role_name":"Clerk","assigned_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.AssignUserRole }, func(r *roleStub, _ *userUpdaterStub) bool { return r.assigned }},
		{"replace roles", http.MethodPut, "/api/v1/users/" + targetUUID + "/roles", `{"role_names":["Clerk"],"assigned_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceUserRoles }, func(r *roleStub, _ *userUpdaterStub) bool { return r.replaced }},
		// No organisation change in the request: the target is still checked.
		{"update user", http.MethodPut, "/api/v1/users/" + targetUUID, `{"username":"target","status":"active","is_active":true,"updated_by":"admin"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateUser }, func(_ *roleStub, u *userUpdaterStub) bool { return u.called }},
	} {
		for _, access := range []struct {
			label   string
			scope   *userScopeStub
			want    int
			changes bool
		}{
			{"outside scope", &userScopeStub{allowed: false}, http.StatusNotFound, false},
			{"check fails", &userScopeStub{err: errors.New("down")}, http.StatusInternalServerError, false},
			{"inside scope", &userScopeStub{allowed: true}, http.StatusOK, true},
		} {
			t.Run(tc.name+" "+access.label, func(t *testing.T) {
				roles, updater := &roleStub{}, &userUpdaterStub{}
				h := handler.NewWithUserManagement(nil, roles, updater, access.scope, nil)
				req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
				req.SetPathValue("uuid", targetUUID)
				res := httptest.NewRecorder()
				asAdmin(tc.serve(h), res, req)
				if res.Code != access.want || tc.changed(roles, updater) != access.changes {
					t.Fatalf("status %d changed %v, want %d changed %v: %s", res.Code, tc.changed(roles, updater), access.want, access.changes, res.Body.String())
				}
				if access.scope.admin != 7 || access.scope.target != targetUUID {
					t.Fatalf("checked admin %d target %q", access.scope.admin, access.scope.target)
				}
			})
		}
	}
}

func TestUserManagementWithoutScopeFailsClosed(t *testing.T) {
	roles := &roleStub{}
	h := handler.NewWithUserManagement(userListerStub{}, roles, nil, nil, nil)
	res := httptest.NewRecorder()
	asAdmin(h.ListUsers, res, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("list: status %d, want 503", res.Code)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+targetUUID+"/role", strings.NewReader(`{"role_name":"Clerk","assigned_by":"admin"}`))
	req.SetPathValue("uuid", targetUUID)
	res = httptest.NewRecorder()
	asAdmin(h.AssignUserRole, res, req)
	if res.Code != http.StatusServiceUnavailable || roles.assigned {
		t.Fatalf("assign: status %d assigned %v, want 503 and no change", res.Code, roles.assigned)
	}
}
