package handler_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// A dependant enrolment that doesn't fit its principal's is a client error:
// 422 for an inactive or expired principal, 400 for dates outside its cover.
func TestPrincipalCoverErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{repository.ErrPrincipalCoverInactive, http.StatusUnprocessableEntity},
		{fmt.Errorf("%w on 2026-01-31", repository.ErrPrincipalCoverExpired), http.StatusUnprocessableEntity},
		{fmt.Errorf("%w: the principal's cover ends on 2026-12-31", repository.ErrDependantOutsidePrincipalCover), http.StatusBadRequest},
	} {
		h := handler.NewWithPolicyMemberEnrollment(allowAllPackagesStub{}, failingEnrolmentStub{err: tc.err})
		for name, call := range map[string]struct {
			serve  http.HandlerFunc
			method string
		}{"enrol": {h.EnrollPolicyMember, http.MethodPost}, "update": {h.UpdatePolicyMember, http.MethodPut}} {
			if w := serveEnrolment(call.serve, call.method, `{`+dependantEnrolment+`}`); w.Code != tc.want || !strings.Contains(w.Body.String(), "principal") {
				t.Fatalf("%s with %v: got %d %s, want %d", name, tc.err, w.Code, w.Body.String(), tc.want)
			}
		}
	}
}
