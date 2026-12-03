package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type fullPrincipalStub struct{ handler.PolicyMemberManager }

var errFull = fmt.Errorf("%w: it covers 1 and 1 already enrolled", repository.ErrDependantLimitReached)

func (fullPrincipalStub) Enroll(context.Context, *model.PolicyMember) (*model.PolicyMember, error) {
	return nil, errFull
}

func (fullPrincipalStub) Update(context.Context, *model.PolicyMember, string) (*model.PolicyMember, error) {
	return nil, errFull
}

type allowAllPackagesStub struct{ handler.PolicyManager }

func (allowAllPackagesStub) CanEnrollPolicy(context.Context, int64, int64) (bool, error) {
	return true, nil
}

// A dependant beyond the principal's covered places is a conflict, not a 500.
func TestDependantBeyondPrincipalCoverIsConflict(t *testing.T) {
	h := handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, fullPrincipalStub{})
	body := `{"member_id":5,"policy_id":1,"is_principal":false,"principal_policy_member_id":2,"relationship_type":1,"effective_date":"2026-09-14","status":"active","created_by":"tester","updated_by":"tester"}`
	for name, call := range map[string]struct {
		method, path string
		serve        http.HandlerFunc
	}{
		"enrol":  {http.MethodPost, "/api/v1/policy-members", h.EnrollPolicyMember},
		"update": {http.MethodPut, "/api/v1/policy-members/9", h.UpdatePolicyMember},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(call.method, call.path, strings.NewReader(body))
			r.SetPathValue("id", "9")
			r.Header.Set("Authorization", "Bearer test")
			w := httptest.NewRecorder()
			middleware.Authenticate(schemeTokenStub{})(call.serve).ServeHTTP(w, r)
			if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "covers no more dependants") {
				t.Fatalf("got %d %s, want 409", w.Code, w.Body.String())
			}
		})
	}
}
