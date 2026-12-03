package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type failingMemberRegistrar struct {
	memberRegistrarStub
	registerErr error
}

func (s *failingMemberRegistrar) Register(context.Context, *model.MemberRegistration) (*model.Member, error) {
	return nil, s.registerErr
}

type failingUserCreator struct {
	userCreatorStub
	createErr error
}

func (s *failingUserCreator) Create(context.Context, *model.User, string, model.UserRole) (*model.User, error) {
	return nil, s.createErr
}

type errorBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields"`
}

func decodeErrorBody(t *testing.T, response *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", response.Body.String(), err)
	}
	return body
}

const minimalMemberBody = `{
	"first_name":"John","last_name":"Doe","date_of_birth":"1990-01-01",
	"status":"active","created_by":"admin",
	"address":{"address_type_code":"HOME","status":"active","effective_start_date":"2026-08-13T10:00:00+03:00"}
}`

func TestRegisterMemberDuplicateNationalIDIsFieldConflict(t *testing.T) {
	t.Parallel()

	h := handler.NewWithMemberRegistrar(&failingMemberRegistrar{registerErr: repository.ErrDuplicateNationalID})
	response := httptest.NewRecorder()
	serveAs("admin", h.RegisterMember, response, httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(minimalMemberBody)))

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d: %s", http.StatusConflict, response.Code, response.Body.String())
	}
	body := decodeErrorBody(t, response)
	if body.Error == "" || body.Fields["national_id_number"] == "" {
		t.Fatalf("expected error and national_id_number field message, got %+v", body)
	}
}

func TestRegisterMemberFieldValidationErrorNamesField(t *testing.T) {
	t.Parallel()

	fieldErr := &service.FieldError{Kind: service.ErrInvalidMemberRegistration, Field: "primary_phone_number", Message: "primary_phone_number must be a valid Ugandan phone number"}
	h := handler.NewWithMemberRegistrar(&failingMemberRegistrar{registerErr: fieldErr})
	response := httptest.NewRecorder()
	serveAs("admin", h.RegisterMember, response, httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(minimalMemberBody)))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, response.Code, response.Body.String())
	}
	body := decodeErrorBody(t, response)
	if body.Error != fieldErr.Error() || body.Fields["primary_phone_number"] != fieldErr.Error() {
		t.Fatalf("expected field-keyed phone error, got %+v", body)
	}
}

func TestCreateUserDuplicateEmailIsFieldConflict(t *testing.T) {
	t.Parallel()

	h := handler.NewWithUserCreatorAndOrganisationAccess(&failingUserCreator{createErr: repository.ErrDuplicateEmail}, unitAccessStub{})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{
		"organisation_unit_id": 1, "username":"solema", "password":"secret-password",
		"email":"solema@example.com", "status":"active", "created_by":"admin", "role_name":"Administrator"
	}`))
	request.Header.Set("Authorization", "Bearer test")
	response := httptest.NewRecorder()
	middleware.Authenticate(userTokenStub{})(http.HandlerFunc(h.CreateUser)).ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d: %s", http.StatusConflict, response.Code, response.Body.String())
	}
	if body := decodeErrorBody(t, response); body.Fields["email"] == "" {
		t.Fatalf("expected email field message, got %+v", body)
	}
}

