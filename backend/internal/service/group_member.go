package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrInvalidGroupMember = errors.New("invalid group member assignment")

type GroupMemberRepository interface {
	Assign(context.Context, *model.GroupMemberAssignment) (*model.GroupMember, error)
}

type GroupMemberService struct {
	groupMembers GroupMemberRepository
}

func NewGroupMemberService(groupMembers GroupMemberRepository) *GroupMemberService {
	return &GroupMemberService{groupMembers: groupMembers}
}

func (s *GroupMemberService) Assign(ctx context.Context, assignment *model.GroupMemberAssignment) (*model.GroupMember, error) {
	if err := normalizeAndValidateGroupMember(assignment, true); err != nil {
		return nil, err
	}

	created, err := s.groupMembers.Assign(ctx, assignment)
	if err != nil {
		return nil, fmt.Errorf("assign member to group: %w", err)
	}
	return created, nil
}

func normalizeAndValidateGroupMember(assignment *model.GroupMemberAssignment, requireGroupNumber bool) error {
	if assignment == nil {
		return invalidGroupMember("assignment is required")
	}
	assignment.GroupNumber = strings.TrimSpace(assignment.GroupNumber)
	assignment.MemberNumber = strings.TrimSpace(assignment.MemberNumber)
	assignment.GroupMember.CreatedBy = strings.TrimSpace(assignment.GroupMember.CreatedBy)
	if assignment.GroupMember.MemberRole != nil {
		value := strings.TrimSpace(*assignment.GroupMember.MemberRole)
		assignment.GroupMember.MemberRole = &value
	}

	switch {
	case requireGroupNumber && assignment.GroupNumber == "":
		return invalidGroupMember("group_number is required")
	case assignment.MemberID <= 0 && assignment.MemberNumber == "":
		return invalidGroupMember("member_id or member_number is required")
	case assignment.GroupMember.JoinDate.IsZero():
		return invalidGroupMember("join_date is required")
	case assignment.GroupMember.CreatedBy == "":
		return invalidGroupMember("created_by is required")
	case assignment.GroupMember.ExitDate != nil && assignment.GroupMember.ExitDate.Before(assignment.GroupMember.JoinDate):
		return invalidGroupMember("exit_date cannot precede join_date")
	}
	return nil
}

func invalidGroupMember(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidGroupMember, message)
}
