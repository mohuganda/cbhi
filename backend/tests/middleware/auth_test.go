package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func TestAuthenticateAndRequireRoles(t *testing.T) {
	t.Parallel()
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	token, err := tokens.Issue(model.Principal{UserID: 1, UserUUID: "uuid", Username: "admin", Roles: []string{"Administrator"}})
	if err != nil {
		t.Fatal(err)
	}
	handler := middleware.Authenticate(tokens)(middleware.RequireRoles("Administrator")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected %d, got %d", http.StatusNoContent, response.Code)
	}
}

func TestRequireRolesForbidsMissingRole(t *testing.T) {
	t.Parallel()
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	token, _ := tokens.Issue(model.Principal{UserID: 1, UserUUID: "uuid", Username: "user", Roles: []string{"Member"}})
	handler := middleware.Authenticate(tokens)(middleware.RequireRoles("Administrator")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})))
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("expected %d, got %d", http.StatusForbidden, response.Code)
	}
}

func TestSchemeAdministratorRoleMatching(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	for _, tc := range []struct {
		roles   []string
		allowed bool
	}{
		{[]string{model.RoleSchemeAdministrator}, true},
		{[]string{"Member", " scheme_administrator "}, true},
		{[]string{"SCHEME_ADMINISTRATOR_ASSISTANT"}, false},
		// The editable display name no longer grants access; only the code does.
		{[]string{"Scheme Administrator"}, false},
		{[]string{"Administrator"}, false},
		{nil, false},
	} {
		token, err := tokens.Issue(model.Principal{UserID: 1, UserUUID: "test", Roles: tc.roles})
		if err != nil {
			t.Fatal(err)
		}
		called := false
		h := middleware.Authenticate(tokens)(middleware.RequireRoles(model.RoleSchemeAdministrator)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(204) })))
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		want := 403
		if tc.allowed {
			want = 204
		}
		if res.Code != want || called != tc.allowed {
			t.Fatalf("roles %v: status %d, handler called %v", tc.roles, res.Code, called)
		}
	}
}

func TestRequirePrivilege(t *testing.T) {
	for _, tc := range []struct {
		name string
		held []string
		want int
	}{
		{"holds the privilege", []string{"MEMBER_VIEW"}, http.StatusNoContent},
		{"holds one of several", []string{"POLICY_VIEW"}, http.StatusNoContent},
		{"case and spaces do not matter", []string{" member_view "}, http.StatusNoContent},
		{"holds others only", []string{"MEMBER_SEARCH"}, http.StatusForbidden},
		{"holds none", nil, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request = request.WithContext(middleware.WithPrincipal(request.Context(), model.Principal{UserID: 1, Privileges: tc.held}))
			response := httptest.NewRecorder()
			middleware.RequirePrivilege("MEMBER_VIEW", "POLICY_VIEW")(next).ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("got %d, want %d", response.Code, tc.want)
			}
		})
	}
	response := httptest.NewRecorder()
	middleware.RequirePrivilege("MEMBER_VIEW")(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: got %d", response.Code)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a check with no privileges would let everyone through, so it must panic")
		}
	}()
	middleware.RequirePrivilege()
}
