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

type privilegeLoaderStub struct {
	codes []string
	err   error
	user  int64
	calls int
}

func (s *privilegeLoaderStub) ListActivePrivilegeCodes(_ context.Context, user int64) ([]string, error) {
	s.calls++
	s.user = user
	return s.codes, s.err
}

func TestRequirePrivilege(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	// The token claims an administrator role; only database privileges count.
	token, _ := tokens.Issue(model.Principal{UserID: 7, UserUUID: "u", Roles: []string{model.RoleSchemeAdministrator}})
	for _, tc := range []struct {
		name     string
		login    bool
		loader   *privilegeLoaderStub
		required []string
		want     int
	}{
		{"anonymous", false, &privilegeLoaderStub{codes: []string{"MEMBER_VIEW"}}, []string{"MEMBER_VIEW"}, http.StatusUnauthorized},
		{"holds the privilege", true, &privilegeLoaderStub{codes: []string{"GROUP_VIEW", "MEMBER_VIEW"}}, []string{"MEMBER_VIEW"}, http.StatusNoContent},
		{"holds one of several", true, &privilegeLoaderStub{codes: []string{"CLAIM_CREATE"}}, []string{"ENCOUNTER_START", "CLAIM_CREATE"}, http.StatusNoContent},
		{"codes compare case-insensitively", true, &privilegeLoaderStub{codes: []string{" member_view "}}, []string{"Member_View"}, http.StatusNoContent},
		{"lacks the privilege despite an admin role in the token", true, &privilegeLoaderStub{codes: []string{"MEMBER_VIEW"}}, []string{"USER_CREATE"}, http.StatusForbidden},
		{"no privileges at all", true, &privilegeLoaderStub{}, []string{"MEMBER_VIEW"}, http.StatusForbidden},
		{"lookup failure", true, &privilegeLoaderStub{err: errors.New("down")}, []string{"MEMBER_VIEW"}, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := middleware.Authenticate(tokens)(middleware.RequirePrivilege(tc.loader, tc.required...)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			})))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.login {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != tc.want || called != (tc.want == http.StatusNoContent) {
				t.Fatalf("status %d called %v, want %d", res.Code, called, tc.want)
			}
			if tc.login && (tc.loader.calls != 1 || tc.loader.user != 7) {
				t.Fatalf("privileges loaded %d times for user %d, want once for user 7", tc.loader.calls, tc.loader.user)
			}
		})
	}
}

func TestRequirePrivilegeWithoutLoaderFailsClosed(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	token, _ := tokens.Issue(model.Principal{UserID: 7, UserUUID: "u"})
	h := middleware.Authenticate(tokens)(middleware.RequirePrivilege(nil, "MEMBER_VIEW")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run")
	})))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", res.Code)
	}
}

func TestRequirePrivilegeRejectsEmptyCodeList(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic: a route without privileges would allow everyone")
		}
	}()
	middleware.RequirePrivilege(&privilegeLoaderStub{}, " ")
}
