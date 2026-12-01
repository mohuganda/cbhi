package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type encounterAccessStub struct {
	allowed  bool
	err      error
	called   bool
	user, id int64
}

func (s *encounterAccessStub) CanAccessEncounter(_ context.Context, user, id int64) (bool, error) {
	s.called, s.user, s.id = true, user, id
	return s.allowed, s.err
}

func TestEncounterObjectAccess(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	token, _ := tokens.Issue(model.Principal{UserID: 7, UserUUID: "test", Roles: []string{model.RoleSchemeAdministrator}})
	for _, tc := range []struct {
		name           string
		login, allowed bool
		id             string
		err            error
		status         int
	}{
		{"anonymous", false, true, "31", nil, http.StatusUnauthorized},
		{"outside organisation even for admin", true, false, "31", nil, http.StatusNotFound},
		{"lookup failure", true, false, "31", errors.New("database unavailable"), http.StatusInternalServerError},
		{"invalid id", true, true, "abc", nil, http.StatusBadRequest},
		{"non-positive id", true, true, "0", nil, http.StatusBadRequest},
		{"within organisation", true, true, "31", nil, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := &encounterAccessStub{allowed: tc.allowed, err: tc.err}
			called := false
			endpoint := middleware.Authenticate(tokens)(middleware.RequireEncounterAccess(check)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			})))
			req := httptest.NewRequest(http.MethodGet, "/api/v1/encounters/"+tc.id+"/invoice", nil)
			req.SetPathValue("id", tc.id)
			if tc.login {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			res := httptest.NewRecorder()
			endpoint.ServeHTTP(res, req)
			if res.Code != tc.status || called != (tc.status == http.StatusNoContent) {
				t.Fatalf("status %d, handler called %v", res.Code, called)
			}
			if check.called && (check.user != 7 || check.id != 31) {
				t.Fatalf("checked user %d encounter %d, want the authenticated user 7 and encounter 31", check.user, check.id)
			}
			if tc.status == http.StatusBadRequest && check.called {
				t.Fatal("an invalid id must be rejected before the access lookup")
			}
		})
	}
}
