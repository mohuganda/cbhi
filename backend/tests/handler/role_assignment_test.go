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
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type roleAssignmentStub struct {
	primary  *int64
	replaced []model.RoleAssignment
}

func (s *roleAssignmentStub) List(context.Context) ([]model.Role, error) { return nil, nil }
func (s *roleAssignmentStub) ListActiveByUser(context.Context) (map[int64][]model.RoleAssignment, error) {
	return nil, nil
}
func (s *roleAssignmentStub) PrimaryUnit(context.Context, pgtype.UUID) (*int64, error) {
	return s.primary, nil
}
func (s *roleAssignmentStub) AssignPrimary(_ context.Context, _ pgtype.UUID, assignment model.RoleAssignment, _ string) error {
	s.replaced = []model.RoleAssignment{assignment}
	return nil
}
func (s *roleAssignmentStub) ReplaceActive(_ context.Context, _ pgtype.UUID, assignments []model.RoleAssignment, _ string) error {
	s.replaced = assignments
	return nil
}

// grantStub refuses the listed roles.
type grantStub map[string]bool

func (s grantStub) CanGrantRole(_ context.Context, _ int64, role string, _ int64) (bool, error) {
	return !s[role], nil
}

// outranksActor in a grantStub marks every target user as holding privileges the caller lacks.
const outranksActor = "<target outranks actor>"

func (s grantStub) CanManageUser(context.Context, int64, pgtype.UUID) (bool, error) {
	return !s[outranksActor], nil
}

// unitsStub allows only the listed units.
type unitsStub map[int64]bool

func (unitsStub) AccessibleUnits(context.Context, int64) ([]repository.OrganisationUnit, error) {
	return nil, nil
}
func (s unitsStub) CanAccessUnit(_ context.Context, _ int64, unit int64) (bool, error) {
	return s[unit], nil
}

func TestReplaceUserRolesAssignsRolesAtUnits(t *testing.T) {
	primary := int64(4)
	cases := []struct {
		name    string
		primary *int64
		body    string
		status  int
		units   []int64
	}{
		{"pairs", &primary, `{"roles":[{"role_name":"Clerk","organisation_unit_id":4},{"role_name":"Manager","organisation_unit_id":5}]}`, http.StatusOK, []int64{4, 5}},
		{"names use the primary unit", &primary, `{"role_names":["Clerk"]}`, http.StatusOK, []int64{4}},
		{"unit outside scope", &primary, `{"roles":[{"role_name":"Clerk","organisation_unit_id":9}]}`, http.StatusForbidden, nil},
		{"no primary unit", nil, `{"role_names":["Clerk"]}`, http.StatusBadRequest, nil},
		{"empty role name", &primary, `{"roles":[{"role_name":" ","organisation_unit_id":4}]}`, http.StatusBadRequest, nil},
		{"role with privileges the caller lacks", &primary, `{"roles":[{"role_name":"Clerk","organisation_unit_id":4},{"role_name":"IMIS Administrator","organisation_unit_id":4}]}`, http.StatusForbidden, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			roles := &roleAssignmentStub{primary: c.primary}
			h := handler.NewWithRoleManagement(roles, unitsStub{4: true, 5: true}, grantStub{"IMIS Administrator": true})
			req := httptest.NewRequest(http.MethodPut, "/api/v1/users/0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e/roles", strings.NewReader(c.body))
			req.SetPathValue("uuid", "0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e")
			res := httptest.NewRecorder()
			serveAs("admin", h.ReplaceUserRoles, res, req)
			if res.Code != c.status {
				t.Fatalf("got %d, want %d: %s", res.Code, c.status, res.Body.String())
			}
			if len(roles.replaced) != len(c.units) {
				t.Fatalf("replaced %v, want units %v", roles.replaced, c.units)
			}
			for i, unit := range c.units {
				if got := roles.replaced[i].OrganisationUnitID; got == nil || *got != unit {
					t.Fatalf("assignment %d unit %v, want %d", i, got, unit)
				}
			}
		})
	}
}

func TestUserChangesRequireHoldingTheTargetsPrivileges(t *testing.T) {
	const target = "0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e"
	primary := int64(4)
	for _, c := range []struct {
		name, method, path, body string
		serve                    func(*handler.Handler) http.HandlerFunc
	}{
		{"deactivate", http.MethodPut, "/api/v1/users/" + target, `{"username":"kisenyi","email":"k@example.com","status":"inactive","is_active":false}`,
			func(h *handler.Handler) http.HandlerFunc { return h.UpdateUser }},
		{"replace roles", http.MethodPut, "/api/v1/users/" + target + "/roles", `{"role_names":["Clerk"]}`,
			func(h *handler.Handler) http.HandlerFunc { return h.ReplaceUserRoles }},
		{"assign primary role", http.MethodPut, "/api/v1/users/" + target + "/role", `{"role_name":"Clerk"}`,
			func(h *handler.Handler) http.HandlerFunc { return h.AssignUserRole }},
		{"delete", http.MethodDelete, "/api/v1/users/" + target, ``,
			func(h *handler.Handler) http.HandlerFunc { return h.DeleteResource("users") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			roles := &roleAssignmentStub{primary: &primary}
			h := handler.NewWithRoleManagement(roles, unitsStub{4: true}, grantStub{outranksActor: true})
			req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			req.SetPathValue("uuid", target)
			res := httptest.NewRecorder()
			serveAs("district_admin", c.serve(h), res, req)
			if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "holds privileges you don't") {
				t.Fatalf("got %d: %s", res.Code, res.Body.String())
			}
			if roles.replaced != nil {
				t.Fatalf("roles changed: %v", roles.replaced)
			}
		})
	}
}

// scopeStub puts only the listed user IDs in scope; CanAccessUser answers for every UUID.
type scopeStub struct {
	ids     map[int64]bool
	allowed bool
}

func (s scopeStub) CanAccessUser(context.Context, int64, pgtype.UUID) (bool, error) {
	return s.allowed, nil
}
func (s scopeStub) AccessibleUserIDs(context.Context, int64) (map[int64]bool, error) {
	return s.ids, nil
}

type usersStub []model.User

func (s usersStub) List(context.Context) ([]model.User, error) {
	return append([]model.User(nil), s...), nil
}

func TestUserManagementIsLimitedToTheAdministratorsUnits(t *testing.T) {
	users := usersStub{{ID: 1, Username: "inside"}, {ID: 2, Username: "outside"}}
	h := handler.NewWithUserManagement(users, &roleAssignmentStub{}, nil, scopeStub{ids: map[int64]bool{1: true}}, unitsStub{}, grantStub{})
	res := httptest.NewRecorder()
	serveAs("admin", h.ListUsers, res, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"inside"`) || strings.Contains(res.Body.String(), `"outside"`) {
		t.Fatalf("list: %d %s", res.Code, res.Body.String())
	}
	const target = "0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e"
	for _, c := range []struct {
		name, body string
		serve      http.HandlerFunc
	}{
		{"update", `{"username":"outside","email":"o@example.com"}`, h.UpdateUser},
		{"replace roles", `{"role_names":["Clerk"]}`, h.ReplaceUserRoles},
		{"assign role", `{"role_name":"Clerk"}`, h.AssignUserRole},
		{"delete", ``, h.DeleteResource("users")},
	} {
		name, serve := c.name, c.serve
		req := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+target, strings.NewReader(c.body))
		req.SetPathValue("uuid", target)
		res := httptest.NewRecorder()
		serveAs("admin", serve, res, req)
		if res.Code != http.StatusNotFound {
			t.Fatalf("%s outside scope: %d %s", name, res.Code, res.Body.String())
		}
	}
}

type levelRoleStub struct{ roleAssignmentStub }

func (*levelRoleStub) ReplaceActive(context.Context, pgtype.UUID, []model.RoleAssignment, string) error {
	return fmt.Errorf("replace roles: %w: Receptionist can only be assigned at levels 6 to 7", repository.ErrRoleLevel)
}

func TestRoleOutsideItsLevelRangeIsBadRequest(t *testing.T) {
	primary := int64(4)
	h := handler.NewWithRoleManagement(&levelRoleStub{roleAssignmentStub{primary: &primary}}, unitsStub{4: true}, grantStub{})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/users/0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e/roles", strings.NewReader(`{"role_names":["Receptionist"]}`))
	req.SetPathValue("uuid", "0b4f2a2e-7a4e-4d6b-9c51-3f2a1b0c9d8e")
	res := httptest.NewRecorder()
	serveAs("admin", h.ReplaceUserRoles, res, req)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "Receptionist can only be assigned at levels 6 to 7") || strings.Contains(res.Body.String(), "replace roles:") {
		t.Fatalf("got %d %s", res.Code, res.Body.String())
	}
}
