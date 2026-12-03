package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type capturingEnrolmentStub struct {
	handler.PolicyMemberManager
	enrolled, updated *model.PolicyMember
	updateErr         error
}

func (s *capturingEnrolmentStub) Enroll(_ context.Context, item *model.PolicyMember) (*model.PolicyMember, error) {
	s.enrolled = item
	return item, nil
}

func (s *capturingEnrolmentStub) Update(_ context.Context, item *model.PolicyMember, _ string) (*model.PolicyMember, error) {
	s.updated = item
	return item, s.updateErr
}

func todayInUganda() time.Time {
	year, month, day := time.Now().In(time.FixedZone("EAT", 3*60*60)).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func serveEnrolment(serve http.HandlerFunc, method, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/v1/policy-members/9", strings.NewReader(body))
	r.SetPathValue("id", "9")
	r.Header.Set("Authorization", "Bearer test")
	w := httptest.NewRecorder()
	middleware.Authenticate(schemeTokenStub{})(serve).ServeHTTP(w, r)
	return w
}

const dependantEnrolment = `"member_id":5,"policy_id":1,"is_principal":false,"principal_policy_member_id":2,"relationship_type":1,"status":"active","created_by":"tester","updated_by":"tester"`

// A back-dated or future-dated effective_date is ignored: enrolments start today.
func TestEnrolmentStartsTodayWhateverTheRequestSays(t *testing.T) {
	for _, sent := range []string{`,"effective_date":"2020-01-01"`, `,"effective_date":"2099-01-01"`, ``} {
		stub := &capturingEnrolmentStub{}
		h := handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, stub)
		w := serveEnrolment(h.EnrollPolicyMember, http.MethodPost, `{`+dependantEnrolment+sent+`}`)
		if w.Code != http.StatusCreated || stub.enrolled == nil || !stub.enrolled.EffectiveDate.Equal(todayInUganda()) {
			t.Fatalf("sent %q: got %d %s, effective date %v", sent, w.Code, w.Body.String(), stub.enrolled)
		}
	}
}

func TestEnrolmentExpiryCannotPrecedeToday(t *testing.T) {
	stub := &capturingEnrolmentStub{}
	h := handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, stub)
	w := serveEnrolment(h.EnrollPolicyMember, http.MethodPost, `{`+dependantEnrolment+`,"effective_date":"2020-01-01","expiry_date":"2020-12-31"}`)
	if w.Code != http.StatusBadRequest || stub.enrolled != nil || !strings.Contains(w.Body.String(), "enrolment start date") {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

// An update never changes the start date, and the repository's check of the
// expiry date against the stored start date is reported as a client error.
func TestEnrolmentUpdateKeepsTheStartDate(t *testing.T) {
	stub := &capturingEnrolmentStub{}
	h := handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, stub)
	w := serveEnrolment(h.UpdatePolicyMember, http.MethodPut, `{`+dependantEnrolment+`,"effective_date":"2020-01-01"}`)
	if w.Code != http.StatusOK || stub.updated == nil || !stub.updated.EffectiveDate.IsZero() {
		t.Fatalf("got %d %s; the start date must not be passed on: %v", w.Code, w.Body.String(), stub.updated)
	}
	stub = &capturingEnrolmentStub{updateErr: repository.ErrExpiryBeforeEnrolmentStart}
	h = handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, stub)
	if w := serveEnrolment(h.UpdatePolicyMember, http.MethodPut, `{`+dependantEnrolment+`,"expiry_date":"2020-12-31"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("expiry before the stored start: got %d %s", w.Code, w.Body.String())
	}
}
