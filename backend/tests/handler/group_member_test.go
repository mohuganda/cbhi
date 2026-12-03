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

type groupMemberAssignerStub struct {
	assignment *model.GroupMemberAssignment
	err        error
}

func (s *groupMemberAssignerStub) Assign(_ context.Context, assignment *model.GroupMemberAssignment) (*model.GroupMember, error) {
	s.assignment = assignment
	if s.err != nil {
		return nil, s.err
	}
	assignment.GroupMember.ID = 1
	return &assignment.GroupMember, nil
}

func TestAssignGroupMember(t *testing.T) {
	t.Parallel()

	assigner := &groupMemberAssignerStub{}
	h := handler.NewWithGroupMemberAssigner(assigner)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/group-members", strings.NewReader(`{
		"group_number":"GRP-001",
		"member_number":"MEM-001",
		"member_role":"Chairperson",
		"membership_number":"GM-001",
		"join_date":"2026-08-14",
		"created_by":"forged"
	}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.AssignGroupMember, response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	if assigner.assignment == nil || assigner.assignment.GroupNumber != "GRP-001" || assigner.assignment.MemberNumber != "MEM-001" {
		t.Fatal("assignment was not passed to service")
	}
	if !assigner.assignment.GroupMember.IsCurrent {
		t.Fatal("expected is_current to default to true")
	}
	if assigner.assignment.GroupMember.CreatedBy != "admin" {
		t.Fatalf("created_by = %q, want authenticated admin", assigner.assignment.GroupMember.CreatedBy)
	}
}

func TestAssignGroupMemberRejectsInactiveGroupOrMember(t *testing.T) {
	for _, tc := range []struct {
		err     error
		want    int
		message string
	}{
		{repository.ErrGroupInactive, http.StatusUnprocessableEntity, "group is not active"},
		{repository.ErrGroupMemberInactive, http.StatusUnprocessableEntity, "member is not active"},
		{repository.ErrGroupMemberDeceased, http.StatusUnprocessableEntity, "member is deceased"},
		{repository.ErrGroupNotFound, http.StatusBadRequest, "group not found"},
		{repository.ErrGroupMemberNotFound, http.StatusBadRequest, "member not found"},
		{repository.ErrAlreadyInGroup, http.StatusConflict, "already in this group"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			h := handler.NewWithGroupMemberAssigner(&groupMemberAssignerStub{err: tc.err})
			request := httptest.NewRequest(http.MethodPost, "/api/v1/group-members", strings.NewReader(`{"group_number":"GRP-001","member_number":"MEM-001","join_date":"2026-08-14","created_by":"admin"}`))
			response := httptest.NewRecorder()
			serveAs("admin", h.AssignGroupMember, response, request)
			if response.Code != tc.want || !strings.Contains(response.Body.String(), tc.message) {
				t.Fatalf("got %d %s, want %d %q", response.Code, response.Body.String(), tc.want, tc.message)
			}
		})
	}
}

func TestAssignGroupMemberCurrentFlagAndExitDate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		extra   string
		want    int
		message string
	}{
		{"omitted is_current defaults to current", ``, http.StatusCreated, ""},
		{"explicit true is accepted", `,"is_current":true`, http.StatusCreated, ""},
		{"false is rejected", `,"is_current":false`, http.StatusBadRequest, "is_current cannot be false"},
		{"future exit date is accepted", `,"exit_date":"2099-12-31"`, http.StatusCreated, ""},
		{"past exit date is rejected", `,"exit_date":"2000-01-02"`, http.StatusBadRequest, "exit_date cannot be in the past"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assigner := &groupMemberAssignerStub{}
			h := handler.NewWithGroupMemberAssigner(assigner)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/group-members", strings.NewReader(`{"group_number":"GRP-001","member_number":"MEM-001","join_date":"2000-01-01","created_by":"admin"`+tc.extra+`}`))
			response := httptest.NewRecorder()
			serveAs("admin", h.AssignGroupMember, response, request)
			if response.Code != tc.want || !strings.Contains(response.Body.String(), tc.message) {
				t.Fatalf("got %d %s, want %d %q", response.Code, response.Body.String(), tc.want, tc.message)
			}
			if tc.want == http.StatusCreated && !assigner.assignment.GroupMember.IsCurrent {
				t.Fatal("a new membership must be current")
			}
			if tc.want != http.StatusCreated && assigner.assignment != nil {
				t.Fatal("a rejected request must not reach the repository")
			}
		})
	}
}

// Registrations use the same parser, so the same rules apply.
func TestRegistrationMembershipsRejectNonCurrentOrPastExit(t *testing.T) {
	for _, member := range []string{`"is_current":false`, `"exit_date":"2000-01-02"`} {
		groupRegistrar := &groupRegistrarStub{}
		response := httptest.NewRecorder()
		serveAs("admin", handler.NewWithGroupRegistrar(groupRegistrar).RegisterGroup, response, httptest.NewRequest(http.MethodPost, "/api/v1/groups", strings.NewReader(`{
			"group_number":"GRP-001","group_name":"Bukoto Traders","group_type":"Community Group","registration_date":"2026-08-14",
			"status":"active","created_by":"admin",
			"address":{"country":"Uganda","status":"active","effective_start_date":"2026-08-14T10:00:00+03:00"},
			"members":[{"member_number":"MEM-001","join_date":"2000-01-01",`+member+`}]}`)))
		if response.Code != http.StatusBadRequest || groupRegistrar.registration != nil {
			t.Fatalf("group registration with %s: got %d %s", member, response.Code, response.Body.String())
		}

		memberRegistrar := &memberRegistrarStub{}
		response = httptest.NewRecorder()
		serveAs("admin", handler.NewWithMemberRegistrar(memberRegistrar).RegisterMember, response, httptest.NewRequest(http.MethodPost, "/api/v1/members", strings.NewReader(`{
			"first_name":"Jane","last_name":"Doe","date_of_birth":"1995-04-20","status":"active","created_by":"admin",
			"address":{"address_type_code":"HOME","status":"active","effective_start_date":"2026-08-13T10:00:00+03:00"},
			"group_assignment":{"group_number":"GRP-001","join_date":"2000-01-01",`+member+`}}`)))
		if response.Code != http.StatusBadRequest || memberRegistrar.registration != nil {
			t.Fatalf("member registration with %s: got %d %s", member, response.Code, response.Body.String())
		}
	}
}
