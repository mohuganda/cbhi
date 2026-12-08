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

func TestStartEncounterCopayment(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		payment string
		status  int
	}{
		{"collected", `,"copayment_amount":1500.25,"copayment_method":" cash ","copayment_receipt_number":" 000123 "`, http.StatusCreated},
		{"missing receipt", `,"copayment_amount":1500,"copayment_method":"CASH"`, http.StatusBadRequest},
		{"blank receipt", `,"copayment_amount":1500,"copayment_method":"CASH","copayment_receipt_number":"   "`, http.StatusBadRequest},
		{"receipt without payment", `,"copayment_receipt_number":"000123"`, http.StatusBadRequest},
		{"long receipt", `,"copayment_amount":1500,"copayment_method":"CASH","copayment_receipt_number":"` + strings.Repeat("A", 65) + `"`, http.StatusBadRequest},
		{"missing method", `,"copayment_amount":1500`, http.StatusBadRequest},
		{"missing amount", `,"copayment_method":"CASH"`, http.StatusBadRequest},
		{"zero amount", `,"copayment_amount":0,"copayment_method":"CASH"`, http.StatusBadRequest},
		{"fractional cent", `,"copayment_amount":1.001,"copayment_method":"CASH"`, http.StatusBadRequest},
		{"unknown method", `,"copayment_amount":1500,"copayment_method":"OTHER"`, http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := &encounterStarterStub{item: &model.ServiceEncounter{}}
			h := handler.NewWithEncounterStarter(stub)
			body := `{"member_number":"CBHI-001","policy_id":4,"encounter_type":"OUTPATIENT"` + test.payment + "}"
			request := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", strings.NewReader(body))
			response := httptest.NewRecorder()
			serveAs("admin", h.StartEncounter, response, request)
			if response.Code != test.status {
				t.Fatalf("got %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			if test.status == http.StatusCreated {
				if stub.input == nil || stub.input.CopaymentAmount == nil || *stub.input.CopaymentAmount != 1500.25 ||
					stub.input.CopaymentMethod == nil || *stub.input.CopaymentMethod != "CASH" ||
					stub.input.CopaymentReceiptNumber == nil || *stub.input.CopaymentReceiptNumber != "000123" {
					t.Fatalf("unexpected recorded payment: %#v", stub.input)
				}
			} else if stub.input != nil {
				t.Fatal("invalid payment reached the encounter repository")
			}
		})
	}
}
