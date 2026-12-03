package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

const enrolmentWithoutStatus = `"member_id":5,"policy_id":1,"is_principal":false,"principal_policy_member_id":2,"relationship_type":1,"created_by":"tester","updated_by":"tester"`

// Enrolment status is one of active, inactive or suspended, stored in lower case.
func TestEnrolmentStatusIsValidated(t *testing.T) {
	for _, tc := range []struct {
		status, stored string
		want           int
	}{
		{" ACTIVE ", "active", http.StatusCreated},
		{"Suspended", "suspended", http.StatusCreated},
		{"inactive", "inactive", http.StatusCreated},
		{"paid", "", http.StatusBadRequest},
		{"cancelled", "", http.StatusBadRequest},
	} {
		stub := &capturingEnrolmentStub{}
		h := handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, stub)
		w := serveEnrolment(h.EnrollPolicyMember, http.MethodPost, `{`+enrolmentWithoutStatus+`,"status":"`+tc.status+`"}`)
		if w.Code != tc.want {
			t.Fatalf("enrol %q: got %d %s", tc.status, w.Code, w.Body.String())
		}
		if tc.want == http.StatusCreated && stub.enrolled.Status != tc.stored {
			t.Fatalf("enrol %q stored %q, want %q", tc.status, stub.enrolled.Status, tc.stored)
		}
		if tc.want == http.StatusBadRequest && (stub.enrolled != nil || !strings.Contains(w.Body.String(), "active, inactive or suspended")) {
			t.Fatalf("enrol %q: %s", tc.status, w.Body.String())
		}
		stub = &capturingEnrolmentStub{}
		h = handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, stub)
		if w := serveEnrolment(h.UpdatePolicyMember, http.MethodPut, `{`+enrolmentWithoutStatus+`,"status":"`+tc.status+`"}`); (w.Code == http.StatusOK) != (tc.want == http.StatusCreated) {
			t.Fatalf("update %q: got %d %s", tc.status, w.Code, w.Body.String())
		}
	}
}

func TestRegistrationEnrolmentStatusIsValidated(t *testing.T) {
	registrar := &memberRegistrarStub{}
	w := httptest.NewRecorder()
	handler.NewWithMemberRegistrar(registrar).RegisterMember(w, httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(`{
		"first_name":"Jane","last_name":"Doe","date_of_birth":"1995-04-20","created_by":"admin","status":"active",
		"address":{"address_type_code":"HOME","status":"active","effective_start_date":"2026-08-13T10:00:00+03:00"},
		"policy_enrollment":{"policy_id":1,"is_principal":false,"principal_policy_member_id":2,"relationship_type":1,"status":"paid"}}`)))
	if w.Code != http.StatusBadRequest || registrar.registration != nil || !strings.Contains(w.Body.String(), "policy_enrollment.status") {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

// Starting an encounter under an unpaid enrolment is refused with 422.
func TestStartEncounterUnderUnpaidPremium(t *testing.T) {
	h := handler.NewWithEncounterStarter(&encounterStarterStub{err: repository.ErrPremiumUnpaid})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	h.StartEncounter(response, request)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "not paid") {
		t.Fatalf("got %d %s", response.Code, response.Body.String())
	}
}
