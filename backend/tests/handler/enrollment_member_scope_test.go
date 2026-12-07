package handler_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type enrollablePolicyStub struct{ handler.PolicyManager }

func (enrollablePolicyStub) CanEnrollPolicy(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type policyEnrollStub struct {
	handler.PolicyMemberManager
	enrolled *model.PolicyMember
}

func (s *policyEnrollStub) Enroll(_ context.Context, item *model.PolicyMember) (*model.PolicyMember, error) {
	s.enrolled = item
	return item, nil
}

func TestEnrollPolicyMemberRequiresMemberAccess(t *testing.T) {
	const dependant = `{"member_id":12,"policy_id":99,"is_principal":false,"relationship_type":2,"principal_policy_member_id":5,"effective_date":"2026-09-14","status":"active","created_by":"tester"}`
	const principal = `{"member_id":12,"policy_id":99,"is_principal":true,"effective_date":"2026-09-14","status":"active","created_by":"tester",
		"payment":{"payment_status":"WAIVED","waiver_reason":"Indigent household","total_amount_payable":"10000","dependants_covered":0,"payment_date":"2026-09-14T10:00"}}`
	for _, tc := range []struct {
		name   string
		body   string
		access *memberAccessStub
		want   int
		saved  bool
	}{
		{"dependant in scope", dependant, &memberAccessStub{allowed: true}, http.StatusCreated, true},
		{"principal in scope", principal, &memberAccessStub{allowed: true}, http.StatusCreated, true},
		// Looks exactly like a member that does not exist.
		{"dependant outside scope", dependant, &memberAccessStub{allowed: false}, http.StatusBadRequest, false},
		{"principal outside scope", principal, &memberAccessStub{allowed: false}, http.StatusBadRequest, false},
		{"access check fails", dependant, &memberAccessStub{err: errors.New("down")}, http.StatusInternalServerError, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enroller := &policyEnrollStub{}
			h := handler.NewWithPolicyEnrollment(enrollablePolicyStub{}, enroller, tc.access)
			res := httptest.NewRecorder()
			authenticated(h.EnrollPolicyMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/policy-members", strings.NewReader(tc.body)))
			if res.Code != tc.want || (enroller.enrolled != nil) != tc.saved {
				t.Fatalf("status %d enrolled %v, want %d enrolled %v: %s", res.Code, enroller.enrolled != nil, tc.want, tc.saved, res.Body.String())
			}
			if tc.access.userID != 7 || tc.access.id != 12 || tc.access.number != "" {
				t.Fatalf("access checked for user %d member %d/%q, want user 7 member 12", tc.access.userID, tc.access.id, tc.access.number)
			}
			if tc.want == http.StatusBadRequest && !strings.Contains(res.Body.String(), "member not found") {
				t.Fatalf("out-of-scope member must look like a missing member: %s", res.Body.String())
			}
		})
	}
}

func TestEnrollPolicyMemberWithoutAccessCheckerFailsClosed(t *testing.T) {
	enroller := &policyEnrollStub{}
	h := handler.NewWithPolicyEnrollment(enrollablePolicyStub{}, enroller, nil)
	res := httptest.NewRecorder()
	authenticated(h.EnrollPolicyMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/policy-members", strings.NewReader(
		`{"member_id":12,"policy_id":99,"is_principal":false,"relationship_type":2,"principal_policy_member_id":5,"effective_date":"2026-09-14","status":"active","created_by":"tester"}`)))
	if res.Code != http.StatusServiceUnavailable || enroller.enrolled != nil {
		t.Fatalf("status %d enrolled %v; want 503 and nothing enrolled", res.Code, enroller.enrolled != nil)
	}
}

// waiverPolicyStub allows enrolment but grants PREMIUM_WAIVE only when waive is set.
type waiverPolicyStub struct {
	handler.PolicyManager
	waive bool
}

func (s waiverPolicyStub) CanEnrollPolicy(ctx context.Context, _ int64, _ int64) (bool, error) {
	for _, code := range model.ScopePrivileges(ctx) {
		if code == "PREMIUM_WAIVE" {
			return s.waive, nil
		}
	}
	return true, nil
}

// Task 60: waiving a premium needs PREMIUM_WAIVE at the package's scheme and a reason.
func TestWaivedPremiumNeedsPrivilegeAndReason(t *testing.T) {
	const waived = `{"member_id":12,"policy_id":99,"is_principal":true,"effective_date":"2026-09-14","status":"active",
		"payment":{"payment_status":"WAIVED"%s,"total_amount_payable":"10000","dependants_covered":0,"payment_date":"2026-09-14T10:00"}}`
	for _, tc := range []struct {
		name, reason string
		waive        bool
		want         int
	}{
		{"holder with a reason", `,"waiver_reason":"Indigent household"`, true, http.StatusCreated},
		{"no PREMIUM_WAIVE", `,"waiver_reason":"Indigent household"`, false, http.StatusForbidden},
		{"no reason", ``, true, http.StatusBadRequest},
		{"blank reason", `,"waiver_reason":"   "`, true, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enroller := &policyEnrollStub{}
			h := handler.NewWithPolicyEnrollment(waiverPolicyStub{waive: tc.waive}, enroller, &memberAccessStub{allowed: true})
			res := httptest.NewRecorder()
			authenticated(h.EnrollPolicyMember, res, httptest.NewRequest(http.MethodPost, "/api/v1/policy-members", strings.NewReader(fmt.Sprintf(waived, tc.reason))))
			if res.Code != tc.want || (enroller.enrolled != nil) != (tc.want == http.StatusCreated) {
				t.Fatalf("status %d enrolled %v, want %d: %s", res.Code, enroller.enrolled != nil, tc.want, res.Body.String())
			}
		})
	}
}
