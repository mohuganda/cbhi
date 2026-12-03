package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

type privilegeListerStub struct {
	codes []string
	err   error
	user  int64
}

func (s *privilegeListerStub) ListActivePrivilegeCodes(_ context.Context, user int64) ([]string, error) {
	s.user = user
	return s.codes, s.err
}

func currentUser(h *handler.Handler) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	r.Header.Set("Authorization", "Bearer test")
	w := httptest.NewRecorder()
	middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.CurrentUser)).ServeHTTP(w, r)
	return w
}

func TestCurrentUserReturnsFreshPrivileges(t *testing.T) {
	lister := &privilegeListerStub{codes: []string{"MEMBER_VIEW", "USER_CREATE"}}
	w := currentUser(handler.NewWithPrivilegeLister(lister))
	var body struct {
		UserID     int64    `json:"user_id"`
		Privileges []string `json:"privileges"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if lister.user != 7 || body.UserID != 7 || len(body.Privileges) != 2 || body.Privileges[1] != "USER_CREATE" {
		t.Fatalf("privileges for user %d: %+v", lister.user, body)
	}
}

func TestCurrentUserWithNoPrivilegesReturnsEmptyList(t *testing.T) {
	w := currentUser(handler.NewWithPrivilegeLister(&privilegeListerStub{codes: []string{}}))
	if w.Code != http.StatusOK || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), `"privileges":[]`) {
		t.Fatalf("got %d %s, want an empty privileges list", w.Code, w.Body.String())
	}
}

func TestCurrentUserPrivilegeFailures(t *testing.T) {
	if w := currentUser(handler.NewWithPrivilegeLister(&privilegeListerStub{err: errors.New("down")})); w.Code != http.StatusInternalServerError {
		t.Fatalf("lookup failure: got %d", w.Code)
	}
	if w := currentUser(handler.NewWithPrivilegeLister(nil)); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing lister: got %d", w.Code)
	}
}
