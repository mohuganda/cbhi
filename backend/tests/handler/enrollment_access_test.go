package handler_test

import (
	"context"
	"errors"
	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type enrollmentScopeStub struct {
	handler.PolicyManager
	user, policy int64
	err          error
}

func (s *enrollmentScopeStub) CanEnrollPolicy(_ context.Context, user, policy int64) (bool, error) {
	s.user = user
	s.policy = policy
	return false, s.err
}
func (s *enrollmentScopeStub) ListEnrollmentPolicies(_ context.Context, user int64) ([]model.Policy, error) {
	s.user = user
	return []model.Policy{}, s.err
}
func TestEnrollmentRejectsOutsideOrganisation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{{"outside scope", nil, 403}, {"lookup error", errors.New("unavailable"), 500}} {
		t.Run(tc.name, func(t *testing.T) {
			s := &enrollmentScopeStub{err: tc.err}
			h := handler.NewWithPolicyManager(s)
			r := httptest.NewRequest("POST", "/api/v1/policy-members", strings.NewReader(`{"member_id":1,"policy_id":99,"is_principal":true,"effective_date":"2026-09-14","status":"active","created_by":"tester"}`))
			r.Header.Set("Authorization", "Bearer test")
			w := httptest.NewRecorder()
			middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.EnrollPolicyMember)).ServeHTTP(w, r)
			if w.Code != tc.status || s.user != 7 || s.policy != 99 {
				t.Fatalf("status/scope mismatch: %d %+v", w.Code, s)
			}
		})
	}
}
func TestEnrollmentPackageListUsesAuthenticatedUser(t *testing.T) {
	s := &enrollmentScopeStub{}
	h := handler.NewWithPolicyManager(s)
	r := httptest.NewRequest("GET", "/api/v1/enrollment-packages?user_id=999", nil)
	r.Header.Set("Authorization", "Bearer test")
	w := httptest.NewRecorder()
	middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.ListEnrollmentPolicies)).ServeHTTP(w, r)
	if w.Code != 200 || s.user != 7 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
}

type enrollmentPremiumStub struct {
	handler.PolicyManager
	allowed      bool
	lookupErr    error
	loadErr      error
	loaded       bool
	user, policy int64
}

func (s *enrollmentPremiumStub) CanEnrollPolicy(_ context.Context, user, policy int64) (bool, error) {
	s.user = user
	s.policy = policy
	return s.allowed, s.lookupErr
}
func (s *enrollmentPremiumStub) FindByID(_ context.Context, id int64) (*model.Policy, error) {
	s.loaded = true
	amount := 5000.0
	return &model.Policy{ID: id, Name: "Private package configuration", Services: []model.PolicyService{{ServiceID: 1}}, Premiums: []model.PolicyPremium{{PremiumAmount: &amount}}}, s.loadErr
}
func TestEnrollmentPremiumAccess(t *testing.T) {
	for _, tc := range []struct {
		name, id               string
		authenticated, allowed bool
		lookupErr, loadErr     error
		status                 int
	}{
		{"no login", "1", false, true, nil, nil, 401},
		{"invalid id", "bad", true, true, nil, nil, 400},
		{"outside scope", "1", true, false, nil, nil, 403},
		{"scope lookup failed", "1", true, true, errors.New("database unavailable"), nil, 500},
		{"premium load failed", "1", true, true, nil, errors.New("database unavailable"), 500},
		{"enrollment user without admin role", "1", true, true, nil, nil, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &enrollmentPremiumStub{allowed: tc.allowed, lookupErr: tc.lookupErr, loadErr: tc.loadErr}
			h := handler.NewWithPolicyManager(s)
			req := httptest.NewRequest("GET", "/api/v1/enrollment-packages/"+tc.id+"/premium?user_id=999", nil)
			req.SetPathValue("id", tc.id)
			res := httptest.NewRecorder()
			if tc.authenticated {
				req.Header.Set("Authorization", "Bearer test")
				middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.GetEnrollmentPremium)).ServeHTTP(res, req)
			} else {
				h.GetEnrollmentPremium(res, req)
			}
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", res.Code, tc.status, res.Body.String())
			}
			if s.loaded && (!tc.authenticated || !tc.allowed || tc.lookupErr != nil) {
				t.Fatal("premium loaded before permission check")
			}
			if tc.status == 200 {
				if s.user != 7 || s.policy != 1 {
					t.Fatal("incorrect authenticated scope")
				}
				body := res.Body.String()
				if !strings.Contains(body, `"premium_amount":5000`) {
					t.Fatal("premium fields missing")
				}
				if strings.Contains(body, "Private package") || strings.Contains(body, "services") {
					t.Fatal("configuration details leaked")
				}
			}
		})
	}
}
