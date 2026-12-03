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
