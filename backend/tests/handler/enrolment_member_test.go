package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type failingEnrolmentStub struct {
	handler.PolicyMemberManager
	err error
}

func (s failingEnrolmentStub) Enroll(context.Context, *model.PolicyMember) (*model.PolicyMember, error) {
	return nil, s.err
}

func (s failingEnrolmentStub) Update(context.Context, *model.PolicyMember, string) (*model.PolicyMember, error) {
	return nil, s.err
}

// A member who isn't current is 404, not a 500 (Task 64); a deceased or
// inactive member is 422 (Task 65). Both enrol and update report them.
func TestEnrolmentMemberErrors(t *testing.T) {
	for _, tc := range []struct {
		err     error
		want    int
		message string
	}{
		{repository.ErrMemberNotFound, http.StatusNotFound, "member not found"},
		{repository.ErrEnrolmentMemberDeceased, http.StatusUnprocessableEntity, "member is deceased"},
		{repository.ErrEnrolmentMemberInactive, http.StatusUnprocessableEntity, "member is not active"},
	} {
		h := handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, failingEnrolmentStub{err: tc.err})
		for name, call := range map[string]struct {
			serve  http.HandlerFunc
			method string
		}{"enrol": {h.EnrollPolicyMember, http.MethodPost}, "update": {h.UpdatePolicyMember, http.MethodPut}} {
			if w := serveEnrolment(call.serve, call.method, `{`+dependantEnrolment+`}`); w.Code != tc.want || !strings.Contains(w.Body.String(), tc.message) {
				t.Fatalf("%s with %v: got %d %s, want %d", name, tc.err, w.Code, w.Body.String(), tc.want)
			}
		}
	}
}

// Registering a deceased or inactive member with an enrolment is refused
// before anything is saved.
func TestRegistrationCannotEnrolDeceasedOrInactiveMembers(t *testing.T) {
	for _, member := range []string{`"status":"active","deceased":true`, `"status":"inactive"`, `"status":"pending"`} {
		registrar := &memberRegistrarStub{}
		w := httptest.NewRecorder()
		handler.NewWithMemberRegistrar(registrar).RegisterMember(w, httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(`{
			"first_name":"Jane","last_name":"Doe","date_of_birth":"1995-04-20","created_by":"admin",`+member+`,
			"address":{"address_type_code":"HOME","status":"active","effective_start_date":"2026-08-13T10:00:00+03:00"},
			"policy_enrollment":{"policy_id":1,"is_principal":false,"principal_policy_member_id":2,"relationship_type":1,"status":"active"}}`)))
		if w.Code != http.StatusBadRequest || registrar.registration != nil || !strings.Contains(w.Body.String(), "enrolled") {
			t.Fatalf("%s: got %d %s", member, w.Code, w.Body.String())
		}
	}
}
