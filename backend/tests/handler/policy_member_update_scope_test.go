package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type policyScopeStub struct {
	handler.PolicyManager
	enrollable map[int64]bool
}

func (s policyScopeStub) CanEnrollPolicy(_ context.Context, _ int64, policyID int64) (bool, error) {
	return s.enrollable[policyID], nil
}

type policyMemberLocatorStub struct {
	memberID, policyID int64
	err                error
}

func (s policyMemberLocatorStub) Locate(context.Context, int64) (int64, int64, error) {
	return s.memberID, s.policyID, s.err
}

type policyMemberUpdateStub struct {
	handler.PolicyMemberManager
	updated *model.PolicyMember
}

func (s *policyMemberUpdateStub) Update(_ context.Context, item *model.PolicyMember, _ string) (*model.PolicyMember, error) {
	s.updated = item
	return item, nil
}

func TestUpdatePolicyMemberRequiresExistingEnrolmentInScope(t *testing.T) {
	// Enrolment 5 belongs to member 12 in package 10; the request moves it to package 20.
	const body = `{"policy_id":20,"status":"active","is_principal":true,"effective_date":"2026-09-14","updated_by":"tester"}`
	own := map[int64]bool{10: true, 20: true}
	for _, tc := range []struct {
		name     string
		locator  policyMemberLocatorStub
		access   *memberAccessStub
		packages map[int64]bool
		want     int
	}{
		{"enrolment and target in scope", policyMemberLocatorStub{memberID: 12, policyID: 10}, &memberAccessStub{allowed: true}, own, http.StatusOK},
		{"enrolment does not exist", policyMemberLocatorStub{err: repository.ErrPolicyMemberNotFound}, &memberAccessStub{allowed: true}, own, http.StatusNotFound},
		{"member outside scope", policyMemberLocatorStub{memberID: 12, policyID: 10}, &memberAccessStub{allowed: false}, own, http.StatusNotFound},
		// Moving another organisation's enrolment into one of the caller's packages.
		{"current package outside scope", policyMemberLocatorStub{memberID: 12, policyID: 10}, &memberAccessStub{allowed: true}, map[int64]bool{20: true}, http.StatusNotFound},
		{"target package outside scope", policyMemberLocatorStub{memberID: 12, policyID: 10}, &memberAccessStub{allowed: true}, map[int64]bool{10: true}, http.StatusForbidden},
		{"lookup failure", policyMemberLocatorStub{err: errors.New("down")}, &memberAccessStub{allowed: true}, own, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updater := &policyMemberUpdateStub{}
			h := handler.NewWithPolicyMemberUpdate(policyScopeStub{enrollable: tc.packages}, updater, tc.locator, tc.access)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/policy-members/5", strings.NewReader(body))
			req.SetPathValue("id", "5")
			res := httptest.NewRecorder()
			authenticated(h.UpdatePolicyMember, res, req)
			if res.Code != tc.want || (updater.updated != nil) != (tc.want == http.StatusOK) {
				t.Fatalf("status %d updated %v, want %d: %s", res.Code, updater.updated != nil, tc.want, res.Body.String())
			}
			if tc.want == http.StatusNotFound && !strings.Contains(res.Body.String(), "policy member enrollment not found") {
				t.Fatalf("out-of-scope enrolment must look like a missing one: %s", res.Body.String())
			}
			if tc.access.calls > 0 && (tc.access.userID != 7 || tc.access.id != 12) {
				t.Fatalf("member access checked for user %d member %d, want user 7 member 12", tc.access.userID, tc.access.id)
			}
		})
	}
}

func TestUpdatePolicyMemberWithoutCheckersFailsClosed(t *testing.T) {
	updater := &policyMemberUpdateStub{}
	h := handler.NewWithPolicyMemberUpdate(policyScopeStub{enrollable: map[int64]bool{10: true, 20: true}}, updater, nil, &memberAccessStub{allowed: true})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/policy-members/5", strings.NewReader(`{"policy_id":20,"status":"active","is_principal":true,"effective_date":"2026-09-14","updated_by":"tester"}`))
	req.SetPathValue("id", "5")
	res := httptest.NewRecorder()
	authenticated(h.UpdatePolicyMember, res, req)
	if res.Code != http.StatusServiceUnavailable || updater.updated != nil {
		t.Fatalf("status %d updated %v; want 503 and no update", res.Code, updater.updated != nil)
	}
}
