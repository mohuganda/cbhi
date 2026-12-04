package handler_test

import (
	"context"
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
