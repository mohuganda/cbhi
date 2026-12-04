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
)

type memberAccessStub struct {
	allowed bool
	err     error
	calls   int
	userID  int64
	id      int64
	number  string
}

func (s *memberAccessStub) CanAccessMember(_ context.Context, userID, memberID int64, number string) (bool, error) {
	s.calls++
	s.userID, s.id, s.number = userID, memberID, number
	return s.allowed, s.err
}

func authenticated(h http.HandlerFunc, w http.ResponseWriter, r *http.Request) {
	r.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(schemeTokenStub{})(h).ServeHTTP(w, r)
}

func TestAssignGroupMemberRequiresMemberAccess(t *testing.T) {
	for _, tc := range []struct {
		name       string
		body       string
		access     *memberAccessStub
		want       int
		wantAssign bool
		wantID     int64
		wantNumber string
	}{
		{"accessible member by number", `{"group_number":"GRP-1","member_number":" MEM-1 ","join_date":"2026-08-14"}`, &memberAccessStub{allowed: true}, http.StatusCreated, true, 0, "MEM-1"},
		{"accessible member by id", `{"group_number":"GRP-1","member_id":9,"join_date":"2026-08-14"}`, &memberAccessStub{allowed: true}, http.StatusCreated, true, 9, ""},
		// Indistinguishable from a member that does not exist.
		{"member outside scope", `{"group_number":"GRP-1","member_number":"MEM-2","join_date":"2026-08-14"}`, &memberAccessStub{allowed: false}, http.StatusBadRequest, false, 0, "MEM-2"},
		{"access check fails", `{"group_number":"GRP-1","member_id":9,"join_date":"2026-08-14"}`, &memberAccessStub{err: errors.New("down")}, http.StatusInternalServerError, false, 9, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assigner := &groupMemberAssignerStub{}
			h := handler.NewWithGroupMemberAssignerAndAccess(assigner, tc.access, &groupAccessStub{allowed: true})
			res := httptest.NewRecorder()
			authenticated(h.AssignGroupMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/group-members", strings.NewReader(tc.body)))
			if res.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", res.Code, tc.want, res.Body.String())
			}
			if (assigner.assignment != nil) != tc.wantAssign {
				t.Fatalf("assignment saved = %v, want %v", assigner.assignment != nil, tc.wantAssign)
			}
			if tc.access.userID != 7 || tc.access.id != tc.wantID || tc.access.number != tc.wantNumber {
				t.Fatalf("access checked for user %d member %d/%q, want user 7 member %d/%q", tc.access.userID, tc.access.id, tc.access.number, tc.wantID, tc.wantNumber)
			}
			if tc.want == http.StatusBadRequest && !strings.Contains(res.Body.String(), "member not found") {
				t.Fatalf("out-of-scope response must look like not found: %s", res.Body.String())
			}
		})
	}
}

func TestAssignGroupMemberWithoutAccessCheckerFailsClosed(t *testing.T) {
	assigner := &groupMemberAssignerStub{}
	h := handler.NewWithGroupMemberAssigner(assigner)
	res := httptest.NewRecorder()
	authenticated(h.AssignGroupMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/group-members", strings.NewReader(`{"group_number":"GRP-1","member_id":9,"join_date":"2026-08-14"}`)))
	if res.Code != http.StatusServiceUnavailable || assigner.assignment != nil {
		t.Fatalf("status %d, saved %v; want 503 and nothing saved", res.Code, assigner.assignment != nil)
	}
}

func TestRegisterGroupRejectsMembersOutsideScope(t *testing.T) {
	registrar := &groupRegistrarStub{}
	access := &memberAccessStub{allowed: false}
	h := handler.NewWithGroupRegistrarAndMemberAccess(registrar, access)
	body := `{"group_number":"GRP-9","group_name":"Traders","group_type":"Community Group","status":"active",
		"address":{"country":"Uganda","status":"active","effective_start_date":"2026-08-14T10:00:00+03:00"},
		"members":[{"member_number":"MEM-OTHER-ORG","join_date":"2026-08-14"}]}`
	res := httptest.NewRecorder()
	authenticated(h.RegisterGroup, res, httptest.NewRequest(http.MethodPost, "/api/v1/groups", strings.NewReader(body)))
	if res.Code != http.StatusBadRequest || registrar.registration != nil || access.number != "MEM-OTHER-ORG" {
		t.Fatalf("status %d, registered %v, checked %q; want 400, nothing registered, MEM-OTHER-ORG checked", res.Code, registrar.registration != nil, access.number)
	}
}
