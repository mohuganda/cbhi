package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

type accessReviewerStub struct{ days int }

func (s *accessReviewerStub) AccessReview(_ context.Context, _ int64, days int) ([]model.AccessReviewEntry, error) {
	s.days = days
	return []model.AccessReviewEntry{}, nil
}

func TestAccessReviewDormantDays(t *testing.T) {
	for _, tc := range []struct {
		query    string
		want     int
		wantDays int
	}{{"", http.StatusOK, 90}, {"?dormant_days=30", http.StatusOK, 30}, {"?dormant_days=0", http.StatusBadRequest, 0}, {"?dormant_days=x", http.StatusBadRequest, 0}} {
		reviewer := &accessReviewerStub{}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/access-review"+tc.query, nil)
		res := httptest.NewRecorder()
		serveAs("admin", handler.NewWithAccessReviewer(reviewer).AccessReview(90), res, req)
		if res.Code != tc.want || reviewer.days != tc.wantDays {
			t.Fatalf("%q: status %d, days %d: %s", tc.query, res.Code, reviewer.days, res.Body.String())
		}
	}
}
