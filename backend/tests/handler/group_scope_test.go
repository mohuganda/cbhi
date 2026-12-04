package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type groupAccessStub struct {
	allowed bool
	err     error
	userID  int64
	number  string
}

func (s *groupAccessStub) CanAccessGroup(_ context.Context, userID int64, number string) (bool, error) {
	s.userID, s.number = userID, number
	return s.allowed, s.err
}

// asUser runs handler as authenticated user 7 (see schemeTokenStub).
func asUser(h http.HandlerFunc, w http.ResponseWriter, r *http.Request) {
	r.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(schemeTokenStub{})(h).ServeHTTP(w, r)
}

func TestAssignGroupMemberRequiresGroupInScope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		access *groupAccessStub
		want   int
		saved  bool
	}{
		{"group in hierarchy", &groupAccessStub{allowed: true}, http.StatusCreated, true},
		{"group outside hierarchy", &groupAccessStub{allowed: false}, http.StatusBadRequest, false},
		{"access check fails", &groupAccessStub{err: errors.New("down")}, http.StatusInternalServerError, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assigner := &groupMemberAssignerStub{}
			h := handler.NewWithGroupMemberAssignerAndAccess(assigner, &memberAccessStub{allowed: true}, tc.access)
			res := httptest.NewRecorder()
			asUser(h.AssignGroupMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/group-members",
				strings.NewReader(`{"group_number":" GRP-OTHER ","member_id":3,"join_date":"2026-08-14"}`)))
			if res.Code != tc.want || (assigner.assignment != nil) != tc.saved {
				t.Fatalf("status %d saved %v, want %d saved %v: %s", res.Code, assigner.assignment != nil, tc.want, tc.saved, res.Body.String())
			}
			if tc.access.userID != 7 || tc.access.number != "GRP-OTHER" {
				t.Fatalf("checked user %d group %q", tc.access.userID, tc.access.number)
			}
			if tc.want == http.StatusBadRequest && !strings.Contains(res.Body.String(), "group not found") {
				t.Fatalf("out-of-scope group must look like a missing group: %s", res.Body.String())
			}
		})
	}
}

func TestAssignGroupMemberWithoutGroupCheckerFailsClosed(t *testing.T) {
	assigner := &groupMemberAssignerStub{}
	h := handler.NewWithGroupMemberAssigner(assigner)
	res := httptest.NewRecorder()
	asUser(h.AssignGroupMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/group-members",
		strings.NewReader(`{"group_number":"GRP-1","member_id":3,"join_date":"2026-08-14"}`)))
	if res.Code != http.StatusServiceUnavailable || assigner.assignment != nil {
		t.Fatalf("status %d saved %v; want 503 and nothing saved", res.Code, assigner.assignment != nil)
	}
}

func TestRegisterMemberRejectsGroupOutsideScope(t *testing.T) {
	registrar := &memberRegistrarStub{}
	access := &groupAccessStub{allowed: false}
	h := handler.NewWithMemberRegistrarAndGroupAccess(registrar, access)
	body := `{"first_name":"Jane","last_name":"Doe","date_of_birth":"1995-04-20","status":"active",
		"address":{"country":"Uganda","status":"active","effective_start_date":"2026-08-13T10:00:00+03:00"},
		"group_assignment":{"group_number":"GRP-OTHER","join_date":"2026-08-13"}}`
	res := httptest.NewRecorder()
	asUser(h.RegisterMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(body)))
	if res.Code != http.StatusBadRequest || registrar.registration != nil || access.number != "GRP-OTHER" {
		t.Fatalf("status %d registered %v checked %q: %s", res.Code, registrar.registration != nil, access.number, res.Body.String())
	}
}

type memberUpdaterStub struct{ called bool }

func (s *memberUpdaterStub) Update(_ context.Context, member *model.Member) (*model.Member, error) {
	s.called = true
	return member, nil
}

func TestUpdateMemberChecksGroupBeforeChangingAnything(t *testing.T) {
	updater := &memberUpdaterStub{}
	h := handler.NewWithMemberUpdaterAndGroupAccess(updater, &groupAccessStub{allowed: false})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/members/4", strings.NewReader(
		`{"first_name":"Jane","last_name":"Doe","date_of_birth":"1995-04-20","status":"active","group_assignment":{"group_number":"GRP-OTHER"}}`))
	req.SetPathValue("id", "4")
	res := httptest.NewRecorder()
	asUser(h.UpdateMember, res, req)
	if res.Code != http.StatusBadRequest || updater.called {
		t.Fatalf("status %d, member updated %v; want 400 and no update", res.Code, updater.called)
	}
}

type groupListUpdateStub struct {
	listUser, updateUser int64
	updateErr            error
}

func (s *groupListUpdateStub) List(_ context.Context, userID int64) ([]model.Group, error) {
	s.listUser = userID
	return []model.Group{}, nil
}

func (s *groupListUpdateStub) Update(_ context.Context, userID int64, group *model.Group, _ string) (*model.Group, error) {
	s.updateUser = userID
	return group, s.updateErr
}

func TestGroupListAndUpdateAreScopedToTheCaller(t *testing.T) {
	stub := &groupListUpdateStub{updateErr: repository.ErrGroupNotFound}
	h := handler.NewWithGroupListerAndUpdater(stub, stub)

	res := httptest.NewRecorder()
	asUser(h.ListGroups, res, httptest.NewRequest(http.MethodGet, "/api/v1/groups", nil))
	if res.Code != http.StatusOK || stub.listUser != 7 {
		t.Fatalf("list: status %d for user %d, want 200 for user 7", res.Code, stub.listUser)
	}

	req := httptest.NewRequest(http.MethodPut, "/api/v1/groups/9", strings.NewReader(
		`{"group_number":"GRP-9","group_name":"Traders","group_type":"Community Group","status":"active"}`))
	req.SetPathValue("id", "9")
	res = httptest.NewRecorder()
	asUser(h.UpdateGroup, res, req)
	// A group outside the hierarchy is reported as not found.
	if res.Code != http.StatusNotFound || stub.updateUser != 7 {
		t.Fatalf("update: status %d for user %d, want 404 for user 7: %s", res.Code, stub.updateUser, res.Body.String())
	}
}

func TestRegisterGroupIsOwnedByTheCreator(t *testing.T) {
	body := `{"group_number":"GRP-N","group_name":"New","group_type":"Community Group","status":"active",
		"address":{"country":"Uganda","status":"active","effective_start_date":"2026-08-14T10:00:00+03:00"}}`

	registrar := &groupRegistrarStub{}
	res := httptest.NewRecorder()
	asUser(handler.NewWithGroupRegistrar(registrar).RegisterGroup, res, httptest.NewRequest(http.MethodPost, "/api/v1/groups", strings.NewReader(body)))
	if res.Code != http.StatusCreated || registrar.registration == nil || registrar.registration.CreatorUserID != 7 {
		t.Fatalf("status %d, creator %v; want 201 owned by user 7", res.Code, registrar.registration)
	}

	failing := &groupRegistrarErrStub{err: repository.ErrNoOrganisationUnit}
	res = httptest.NewRecorder()
	asUser(handler.NewWithGroupRegistrar(failing).RegisterGroup, res, httptest.NewRequest(http.MethodPost, "/api/v1/groups", strings.NewReader(body)))
	if res.Code != http.StatusForbidden {
		t.Fatalf("creator without a unit: status %d, want 403: %s", res.Code, res.Body.String())
	}
}

type groupRegistrarErrStub struct{ err error }

func (s *groupRegistrarErrStub) Register(context.Context, *model.GroupRegistration) (*model.Group, error) {
	return nil, s.err
}
