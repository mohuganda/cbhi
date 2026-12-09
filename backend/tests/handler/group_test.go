package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type groupRegistrarStub struct {
	registration *model.GroupRegistration
}

func (s *groupRegistrarStub) Register(_ context.Context, registration *model.GroupRegistration) (*model.Group, error) {
	s.registration = registration
	registration.Group.ID = 1
	return &registration.Group, nil
}

func TestRegisterGroup(t *testing.T) {
	t.Parallel()

	registrar := &groupRegistrarStub{}
	h := handler.NewWithGroupRegistrar(registrar)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/groups", strings.NewReader(`{
		"group_number":"ignored-client-value",
		"group_name":"Bukoto Traders",
        "total_members":20,"male_members":8,"female_members":12,
		"group_type":"Community Group",
		"registration_date":"2026-08-14",
		"registration_number":"REG-001",
		"phone_number":"+256700123456",
		"email":"group@example.com",
		"status":"active",
		"created_by":"forged",
		"address":{
			"country":"Uganda",
			"district":"Kampala",
			"village":"Bukoto",
			"status":"active",
			"effective_start_date":"2026-08-14T10:00:00+03:00"
		},
		"members":[{
			"member_number":"MEM-001",
			"member_role":"Chairperson",
			"membership_number":"GM-001",
			"join_date":"2026-08-14",
			"created_by":"forged"
		}]
	}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.RegisterGroup, response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	if registrar.registration == nil || registrar.registration.GroupType != "Community Group" || registrar.registration.UserID != 7 {
		t.Fatal("group registration and authenticated user ID were not passed to the service")
	}
	counts := registrar.registration.Group
	if counts.GroupNumber != "" {
		t.Fatalf("submitted group number reached registration: %q", counts.GroupNumber)
	}
	if counts.TotalMembers == nil || *counts.TotalMembers != 20 || counts.MaleMembers == nil || *counts.MaleMembers != 8 || counts.FemaleMembers == nil || *counts.FemaleMembers != 12 {
		t.Fatalf("missing counts: %+v", counts)
	}
	if !registrar.registration.Group.IsCurrent || !registrar.registration.Address.IsPrimary {
		t.Fatal("expected current and primary values to default to true")
	}
	if len(registrar.registration.Members) != 1 ||
		registrar.registration.Members[0].GroupNumber != "" ||
		registrar.registration.Members[0].MemberNumber != "MEM-001" ||
		registrar.registration.Members[0].GroupMember.CreatedBy != "admin" {
		t.Fatalf("unexpected member assignments: %#v", registrar.registration.Members)
	}
	// Submitted created_by values are ignored in favour of the authenticated user.
	if registrar.registration.Group.CreatedBy != "admin" {
		t.Fatalf("group created_by = %q, want authenticated admin", registrar.registration.Group.CreatedBy)
	}
}
