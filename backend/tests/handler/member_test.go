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
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type memberRegistrarStub struct {
	registration *model.MemberRegistration
	members      []model.Member
	member       *model.Member
	err          error
	filters      service.MemberSearchFilters
}

func (s *memberRegistrarStub) List(context.Context) ([]model.Member, error) {
	return s.members, s.err
}

func (s *memberRegistrarStub) Search(_ context.Context, filters service.MemberSearchFilters) ([]model.Member, error) {
	s.filters = filters
	return s.members, s.err
}

func (s *memberRegistrarStub) GetByID(context.Context, int64) (*model.Member, error) {
	return s.member, s.err
}

func (s *memberRegistrarStub) Register(_ context.Context, registration *model.MemberRegistration) (*model.Member, error) {
	s.registration = registration
	registration.Member.ID = 1
	return &registration.Member, nil
}

func TestListMembers(t *testing.T) {
	t.Parallel()

	registrar := &memberRegistrarStub{members: []model.Member{{ID: 1, Number: "MEM-001"}}}
	h := handler.NewWithMemberRegistrar(registrar)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/members", nil)
	request.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.ListMembers)).ServeHTTP(response, request)
	if registrar.filters.UserID != 7 {
		t.Fatal("member listing must use authenticated user scope")
	}

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"number":"MEM-001"`) {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
	}
}

func TestSearchMembers(t *testing.T) {
	t.Parallel()

	registrar := &memberRegistrarStub{members: []model.Member{}}
	h := handler.NewWithMemberRegistrar(registrar)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/members?name=Jane&phone_number=0700&nin=CM12", nil)
	request.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.ListMembers)).ServeHTTP(response, request)
	if registrar.filters.UserID != 7 {
		t.Fatal("member listing must use authenticated user scope")
	}

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
	if registrar.filters.Name == nil || *registrar.filters.Name != "Jane" ||
		registrar.filters.PhoneNumber == nil || *registrar.filters.PhoneNumber != "0700" ||
		registrar.filters.NIN == nil || *registrar.filters.NIN != "CM12" {
		t.Fatalf("unexpected filters: %#v", registrar.filters)
	}
}

func TestGetMember(t *testing.T) {
	t.Parallel()

	h := handler.NewWithMemberRegistrar(&memberRegistrarStub{member: &model.Member{ID: 7, Number: "MEM-007"}})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/members/7", nil)
	request.SetPathValue("id", "7")
	response := httptest.NewRecorder()
	h.GetMember(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"number":"MEM-007"`) {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
	}
}

func TestRegisterMember(t *testing.T) {
	t.Parallel()

	registrar := &memberRegistrarStub{}
	h := handler.NewWithMemberRegistrar(registrar)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(`{
		"number":"MEM-002",
		"first_name":"Jane",
		"last_name":"Doe",
		"date_of_birth":"1995-04-20",
		"status":"active",
		"created_by":"forged",
		"address":{
			"country":"Uganda",
			"sub_region":"Central",
			"district":"Kampala",
			"county":"Kampala",
			"subcounty":"Nakawa",
			"parish":"Bukoto I",
			"village":"Bukoto",
			"address_type_code":"HOME",
			"status":"active",
			"effective_start_date":"2026-08-13T10:00:00+03:00"
		},
		"relationship":{
			"related_member_number":"MEM-001",
			"relationship_type_code":"CHILD",
			"status":"active",
			"effective_from":"2026-08-13T10:00:00+03:00"
		},
		"group_assignment":{
			"group_number":"GRP-001",
			"member_role":"Member",
			"membership_number":"GM-002",
			"join_date":"2026-08-13",
			"created_by":"forged"
		}
	}`))
	response := httptest.NewRecorder()

	serveAs("admin", h.RegisterMember, response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	if registrar.registration == nil || registrar.registration.Address.Village == nil || *registrar.registration.Address.Village != "Bukoto" {
		t.Fatal("registration was not passed to the service")
	}
	if !registrar.registration.Member.IsCurrent || !registrar.registration.Address.IsPrimary || !registrar.registration.Relationship.IsCurrent {
		t.Fatal("expected current and primary fields to default to true")
	}
	if registrar.registration.GroupAssignment == nil ||
		registrar.registration.GroupAssignment.GroupNumber != "GRP-001" ||
		registrar.registration.GroupAssignment.MemberNumber != "MEM-002" ||
		registrar.registration.GroupAssignment.GroupMember.CreatedBy != "admin" {
		t.Fatalf("unexpected group assignment: %#v", registrar.registration.GroupAssignment)
	}
	if registrar.registration.Member.CreatedBy != "admin" {
		t.Fatalf("member created_by = %q, want authenticated admin", registrar.registration.Member.CreatedBy)
	}
}

func TestRegisterMemberWithoutRelationship(t *testing.T) {
	t.Parallel()

	registrar := &memberRegistrarStub{}
	h := handler.NewWithMemberRegistrar(registrar)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(`{
		"number":"MEM-003",
		"first_name":"John",
		"last_name":"Doe",
		"date_of_birth":"1990-01-01",
		"status":"active",
		"created_by":"admin",
		"address":{
			"address_type_code":"HOME",
			"status":"active",
			"effective_start_date":"2026-08-13T10:00:00+03:00"
		}
	}`))
	response := httptest.NewRecorder()

	serveAs("admin", h.RegisterMember, response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	if registrar.registration == nil || registrar.registration.Relationship != nil {
		t.Fatal("expected registration without a relationship")
	}
}

func TestListMembersRequiresAuthentication(t *testing.T) {
	h := handler.NewWithMemberRegistrar(&memberRegistrarStub{})
	w := httptest.NewRecorder()
	h.ListMembers(w, httptest.NewRequest("GET", "/api/v1/members", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", w.Code)
	}
}

// Registration ownership must come from authentication, not client input.
type memberRegistrationTokenStub struct{}

func (memberRegistrationTokenStub) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 7, Username: "registrar"}, nil
}

func TestRegisterMemberUsesAuthenticatedCreator(t *testing.T) {
	registrar := &memberRegistrarStub{}
	h := handler.NewWithMemberRegistrar(registrar)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/members/register", strings.NewReader(`{
 "first_name":"Alice","last_name":"Test","date_of_birth":"2000-01-01",
 "created_by":"another-user","status":"active",
 "address":{"address_type_code":"HOME","status":"active","effective_start_date":"2026-08-13T10:00:00+03:00"}
 }`))
	request.Header.Set("Authorization", "Bearer test")
	response := httptest.NewRecorder()
	middleware.Authenticate(memberRegistrationTokenStub{})(http.HandlerFunc(h.RegisterMember)).ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
	}
	if registrar.registration.Member.CreatedBy != "registrar" {
		t.Fatalf("creator = %q, want authenticated registrar", registrar.registration.Member.CreatedBy)
	}
}

// failingRegistrarStub returns a repository error from Register.
type failingRegistrarStub struct {
	memberRegistrarStub
}

func (s *failingRegistrarStub) Register(context.Context, *model.MemberRegistration) (*model.Member, error) {
	return nil, s.err
}

// Registering into a missing or inactive group is a client error, not a 500.
func TestRegisterMemberRejectsMissingOrInactiveGroup(t *testing.T) {
	for _, tc := range []struct {
		err     error
		message string
	}{
		{repository.ErrGroupNotFound, "group not found"},
		{repository.ErrGroupInactive, "group is not active"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			h := handler.NewWithMemberRegistrar(&failingRegistrarStub{memberRegistrarStub{err: tc.err}})
			request := httptest.NewRequest(http.MethodPost, "/api/v1/members/register", strings.NewReader(`{
 "first_name":"Alice","last_name":"Test","date_of_birth":"2000-01-01","created_by":"admin","status":"active",
 "address":{"address_type_code":"HOME","status":"active","effective_start_date":"2026-08-13T10:00:00+03:00"}
 }`))
			request.Header.Set("Authorization", "Bearer test")
			response := httptest.NewRecorder()
			middleware.Authenticate(memberRegistrationTokenStub{})(http.HandlerFunc(h.RegisterMember)).ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), tc.message) {
				t.Fatalf("got %d %s, want 400 %q", response.Code, response.Body.String(), tc.message)
			}
		})
	}
}
