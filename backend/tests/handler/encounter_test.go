package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type encounterStarterStub struct {
	input *model.StartEncounter
	item  *model.ServiceEncounter
	err   error
}

func (s *encounterStarterStub) Start(_ context.Context, input *model.StartEncounter) (*model.ServiceEncounter, error) {
	s.input = input
	return s.item, s.err
}

// packageScopeStub answers the package (policy) scope check.
type packageScopeStub struct {
	handler.PolicyManager
	allowed      bool
	err          error
	user, policy int64
}

func (s *packageScopeStub) CanEnrollPolicy(_ context.Context, user, policy int64) (bool, error) {
	s.user, s.policy = user, policy
	return s.allowed, s.err
}

func TestStartEncounter(t *testing.T) {
	t.Parallel()
	stub := &encounterStarterStub{item: &model.ServiceEncounter{ID: 1, EncounterNumber: "ENC-001", ProviderID: 9, ProviderName: "Kampala Clinic", Status: "IN_PROGRESS"}}
	h := handler.NewWithEncounterStarterAndMemberAccess(stub, &memberAccessStub{allowed: true}, &packageScopeStub{allowed: true})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"outpatient","notes":"Initial visit","created_by":"forged"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusCreated || stub.input == nil || stub.input.MemberNumber != "CBHI-001" || stub.input.PolicyID != 4 || stub.input.EncounterType != "OUTPATIENT" || stub.input.CreatedBy != "admin" {
		t.Fatalf("unexpected response: %d %s input=%#v", response.Code, response.Body.String(), stub.input)
	}
	if !strings.Contains(response.Body.String(), `"encounter_number":"ENC-001"`) || !strings.Contains(response.Body.String(), `"provider_name":"Kampala Clinic"`) {
		t.Fatalf("encounter details missing: %s", response.Body.String())
	}
}

func TestStartEncounterRejectsInactiveEnrollment(t *testing.T) {
	t.Parallel()
	h := handler.NewWithEncounterStarterAndMemberAccess(&encounterStarterStub{err: repository.ErrNoActivePolicyEnrollment}, &memberAccessStub{allowed: true}, &packageScopeStub{allowed: true})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", response.Code, response.Body.String())
	}
}

func TestStartEncounterRejectsDuplicateForToday(t *testing.T) {
	t.Parallel()
	h := handler.NewWithEncounterStarterAndMemberAccess(&encounterStarterStub{err: repository.ErrEncounterAlreadyExists}, &memberAccessStub{allowed: true}, &packageScopeStub{allowed: true})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "already has an encounter") {
		t.Fatalf("expected duplicate conflict, got %d: %s", response.Code, response.Body.String())
	}
}

func TestStartEncounterRequiresMemberAccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		access  *memberAccessStub
		want    int
		started bool
	}{
		{"member in scope", &memberAccessStub{allowed: true}, http.StatusCreated, true},
		// Indistinguishable from a member that does not exist.
		{"member outside scope", &memberAccessStub{allowed: false}, http.StatusBadRequest, false},
		{"access check fails", &memberAccessStub{err: errors.New("down")}, http.StatusInternalServerError, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &encounterStarterStub{}
			h := handler.NewWithEncounterStarterAndMemberAccess(stub, tc.access, &packageScopeStub{allowed: true})
			request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":" CBHI-OTHER ","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
			response := httptest.NewRecorder()
			serveAs("admin", h.StartEncounter, response, request)
			if response.Code != tc.want || (stub.input != nil) != tc.started {
				t.Fatalf("status %d started %v, want %d started %v: %s", response.Code, stub.input != nil, tc.want, tc.started, response.Body.String())
			}
			if tc.access.userID != 7 || tc.access.id != 0 || tc.access.number != "CBHI-OTHER" {
				t.Fatalf("access checked for user %d member %d/%q, want user 7 member CBHI-OTHER", tc.access.userID, tc.access.id, tc.access.number)
			}
			if tc.want == http.StatusBadRequest && !strings.Contains(response.Body.String(), "member not found") {
				t.Fatalf("out-of-scope member must look like a missing member: %s", response.Body.String())
			}
		})
	}
}

func TestStartEncounterWithoutAccessCheckerFailsClosed(t *testing.T) {
	stub := &encounterStarterStub{}
	h := handler.NewWithEncounterStarter(stub)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusServiceUnavailable || stub.input != nil {
		t.Fatalf("status %d started %v; want 503 and no encounter", response.Code, stub.input != nil)
	}
}

func TestStartEncounterRequiresPackageInScope(t *testing.T) {
	for _, tc := range []struct {
		name    string
		scope   *packageScopeStub
		want    int
		started bool
	}{
		{"package in scope", &packageScopeStub{allowed: true}, http.StatusCreated, true},
		// An in-scope member enrolled in another organisation's scheme.
		{"package outside scope", &packageScopeStub{allowed: false}, http.StatusForbidden, false},
		{"scope check fails", &packageScopeStub{err: errors.New("down")}, http.StatusInternalServerError, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &encounterStarterStub{}
			h := handler.NewWithEncounterStarterAndMemberAccess(stub, &memberAccessStub{allowed: true}, tc.scope)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
			response := httptest.NewRecorder()
			serveAs("admin", h.StartEncounter, response, request)
			if response.Code != tc.want || (stub.input != nil) != tc.started {
				t.Fatalf("status %d started %v, want %d started %v: %s", response.Code, stub.input != nil, tc.want, tc.started, response.Body.String())
			}
			if tc.scope.user != 7 || tc.scope.policy != 4 {
				t.Fatalf("package checked for user %d policy %d, want user 7 policy 4", tc.scope.user, tc.scope.policy)
			}
		})
	}
}

func TestStartEncounterChecksMemberBeforePackage(t *testing.T) {
	scope := &packageScopeStub{allowed: true}
	h := handler.NewWithEncounterStarterAndMemberAccess(&encounterStarterStub{}, &memberAccessStub{allowed: false}, scope)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-OTHER","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusBadRequest || scope.policy != 0 {
		t.Fatalf("status %d package checked %v; an out-of-scope member must be rejected first", response.Code, scope.policy != 0)
	}
}

func TestStartEncounterWithoutPackageCheckerFailsClosed(t *testing.T) {
	stub := &encounterStarterStub{}
	h := handler.NewWithEncounterStarterAndMemberAccess(stub, &memberAccessStub{allowed: true}, nil)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusServiceUnavailable || stub.input != nil {
		t.Fatalf("status %d started %v; want 503 and no encounter", response.Code, stub.input != nil)
	}
}

func TestStartEncounterRequiresAuthenticatedActor(t *testing.T) {
	t.Parallel()
	stub := &encounterStarterStub{}
	h := handler.NewWithEncounterStarter(stub)
	// A body naming a creator is not enough: the actor comes only from the token.
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	h.StartEncounter(response, request)
	if response.Code != http.StatusUnauthorized || stub.input != nil {
		t.Fatalf("got %d with input %#v, want 401 and no encounter", response.Code, stub.input)
	}
}
