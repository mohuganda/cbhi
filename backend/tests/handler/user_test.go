package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type userCreatorStub struct {
	user     *model.User
	password string
	role     model.UserRole
	err      error
}

func (s *userCreatorStub) Create(_ context.Context, user *model.User, password string, role model.UserRole) (*model.User, error) {
	s.user = user
	s.password = password
	s.role = role
	if s.err != nil {
		return nil, s.err
	}
	user.ID = 1
	user.PasswordHash = "private-hash"
	return user, nil
}

func TestCreateUser(t *testing.T) {
	t.Parallel()

	creator := &userCreatorStub{}
	h := handler.NewWithUserCreatorAndOrganisationAccess(creator, unitAccessStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{
		"organisation_unit_id": 1,
 "username":"solema",
		"password":"secret-password",
		"email":"solema@example.com",
		"status":"active",
		"created_by":"admin",
		"role_name":"Administrator"
	}`))
	response := httptest.NewRecorder()

	request.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(userTokenStub{})(http.HandlerFunc(h.CreateUser)).ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	if creator.password != "secret-password" {
		t.Fatalf("unexpected password passed to service: %q", creator.password)
	}
	if creator.user == nil || !creator.user.IsActive {
		t.Fatal("expected is_active to default to true")
	}
	if creator.role.RoleName != "Administrator" || !creator.role.IsPrimary {
		t.Fatalf("unexpected role assignment: %#v", creator.role)
	}
	if strings.Contains(response.Body.String(), "private-hash") || strings.Contains(response.Body.String(), "password") {
		t.Fatalf("response exposed password data: %s", response.Body.String())
	}
}

func TestCreateUserRejectsMalformedJSON(t *testing.T) {
	t.Parallel()

	h := handler.NewWithUserCreator(&userCreatorStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{"username":`))
	response := httptest.NewRecorder()

	request.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(userTokenStub{})(http.HandlerFunc(h.CreateUser)).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
	}
}

func TestCreateUserRejectsUnknownRole(t *testing.T) {
	t.Parallel()

	h := handler.NewWithUserCreatorAndOrganisationAccess(&userCreatorStub{err: repository.ErrRoleNotFound}, unitAccessStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{
		"organisation_unit_id": 1,
 "username":"solema",
		"password":"secret-password",
		"email":"solema@example.com",
		"status":"active",
		"created_by":"admin",
		"role_name":"Unknown"
	}`))
	response := httptest.NewRecorder()

	request.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(userTokenStub{})(http.HandlerFunc(h.CreateUser)).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
	}
}

type unitAccessStub struct{}

func (unitAccessStub) AccessibleUnits(context.Context, int64) ([]repository.OrganisationUnit, error) {
	return nil, nil
}
func (unitAccessStub) CanAccessUnit(context.Context, int64, int64) (bool, error) { return true, nil }

type userTokenStub struct{}

func (userTokenStub) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 1, Username: "admin"}, nil
}

func TestCreateUserRequiresOrganisation(t *testing.T) {
	creator := &userCreatorStub{}
	h := handler.NewWithUserCreator(creator)
	response := httptest.NewRecorder()
	h.CreateUser(response, httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{"username":"test"}`)))
	if response.Code != http.StatusBadRequest || creator.user != nil {
		t.Fatal("missing organisation must be rejected before creation")
	}
}

type deniedUnitAccessStub struct{ unitAccessStub }

func (deniedUnitAccessStub) CanAccessUnit(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func TestCreateUserRejectsOrganisationOutsideScope(t *testing.T) {
	creator := &userCreatorStub{}
	h := handler.NewWithUserCreatorAndOrganisationAccess(creator, deniedUnitAccessStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{"organisation_unit_id":99,"username":"test","password":"secret","email":"test@example.com","status":"active","role_name":"Administrator"}`))
	request.Header.Set("Authorization", "Bearer test")
	response := httptest.NewRecorder()
	middleware.Authenticate(userTokenStub{})(http.HandlerFunc(h.CreateUser)).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || creator.user != nil {
		t.Fatalf("expected forbidden without creating user, got %d", response.Code)
	}
}

type passwordResetterStub struct {
	err   error
	admin int64
}

func (s *passwordResetterStub) ResetPassword(_ context.Context, adminID int64, _ pgtype.UUID, _ string) (string, int64, error) {
	s.admin = adminID
	return "k7Qm-xR4p-9tWz", 1, s.err
}

func TestResetUserPassword(t *testing.T) {
	const target = "00000000-0000-0000-0000-000000000009"
	for _, tc := range []struct {
		name, uuid string
		err        error
		want       int
		contains   string
	}{
		{"returns the temporary password once", target, nil, http.StatusOK, `"temporary_password":"k7Qm-xR4p-9tWz"`},
		{"invalid uuid", "x", nil, http.StatusBadRequest, "invalid user UUID"},
		{"outside your units or missing", target, repository.ErrUserNotFound, http.StatusNotFound, "user not found"},
		{"your own account", target, repository.ErrOwnPassword, http.StatusBadRequest, "your own password"},
		{"inactive account", target, repository.ErrUserInactive, http.StatusBadRequest, "not active"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &passwordResetterStub{err: tc.err}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/users/"+tc.uuid+"/password-reset", nil)
			req.SetPathValue("uuid", tc.uuid)
			res := httptest.NewRecorder()
			serveAs("admin", handler.NewWithPasswordResetter(stub).ResetUserPassword, res, req)
			if res.Code != tc.want || !strings.Contains(res.Body.String(), tc.contains) {
				t.Fatalf("got %d %s, want %d containing %q", res.Code, res.Body.String(), tc.want, tc.contains)
			}
			if tc.want == http.StatusOK && (stub.admin != 7 || res.Header().Get("Cache-Control") != "no-store" || !strings.Contains(res.Body.String(), `"sessions_ended":1`)) {
				t.Fatalf("admin %d, cache %q, body %s", stub.admin, res.Header().Get("Cache-Control"), res.Body.String())
			}
		})
	}
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/"+target+"/password-reset", nil)
	req.SetPathValue("uuid", target)
	handler.NewWithPasswordResetter(&passwordResetterStub{}).ResetUserPassword(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: got %d", res.Code)
	}
}
