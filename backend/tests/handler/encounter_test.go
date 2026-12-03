package handler_test

import (
	"context"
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

func TestStartEncounter(t *testing.T) {
	t.Parallel()
	stub := &encounterStarterStub{item: &model.ServiceEncounter{ID: 1, EncounterNumber: "ENC-001", ProviderID: 9, ProviderName: "Kampala Clinic", Status: "IN_PROGRESS"}}
	h := handler.NewWithEncounterStarter(stub)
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
	h := handler.NewWithEncounterStarter(&encounterStarterStub{err: repository.ErrNoActivePolicyEnrollment})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", response.Code, response.Body.String())
	}
}

func TestStartEncounterRejectsDuplicateForToday(t *testing.T) {
	t.Parallel()
	h := handler.NewWithEncounterStarter(&encounterStarterStub{err: repository.ErrEncounterAlreadyExists})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(`{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT","created_by":"admin"}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.StartEncounter, response, request)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "already has an encounter") {
		t.Fatalf("expected duplicate conflict, got %d: %s", response.Code, response.Body.String())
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
