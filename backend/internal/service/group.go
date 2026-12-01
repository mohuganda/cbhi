package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrInvalidGroupRegistration = errors.New("invalid group registration")

type GroupRegistrar interface {
	Register(context.Context, *model.GroupRegistration) (*model.Group, error)
}

type GroupLister interface {
	List(context.Context, int64) ([]model.Group, error)
}

type GroupUpdater interface {
	Update(context.Context, int64, *model.Group, string) (*model.Group, error)
}

// List returns groups visible to userID through the organisation hierarchy.
func (s *GroupService) List(ctx context.Context, userID int64) ([]model.Group, error) {
	lister, ok := s.groups.(GroupLister)
	if !ok {
		return nil, errors.New("list groups: repository does not support listing")
	}
	groups, err := lister.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	return groups, nil
}

// Update changes a group visible to userID through the organisation hierarchy.
func (s *GroupService) Update(ctx context.Context, userID int64, group *model.Group, groupType string) (*model.Group, error) {
	if group == nil {
		return nil, invalidGroupRegistration("group is required")
	}
	group.GroupNumber = strings.TrimSpace(group.GroupNumber)
	group.GroupName = strings.TrimSpace(group.GroupName)
	group.Status = strings.TrimSpace(group.Status)
	groupType = strings.TrimSpace(groupType)
	if group.ID <= 0 || group.GroupNumber == "" || group.GroupName == "" || group.Status == "" || groupType == "" {
		return nil, invalidGroupRegistration("group id, number, name, type and status are required")
	}
	if err := validateGroupCounts(group); err != nil {
		return nil, err
	}
	if group.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*group.Email))
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email {
			return nil, invalidGroupRegistration("email is invalid")
		}
		group.Email = &email
	}
	updater, ok := s.groups.(GroupUpdater)
	if !ok {
		return nil, errors.New("update group: repository does not support updates")
	}
	updated, err := updater.Update(ctx, userID, group, groupType)
	if err != nil {
		return nil, fmt.Errorf("update group: %w", err)
	}
	return updated, nil
}

type GroupService struct {
	groups GroupRegistrar
}

func NewGroupService(groups GroupRegistrar) *GroupService {
	return &GroupService{groups: groups}
}

func (s *GroupService) Register(ctx context.Context, registration *model.GroupRegistration) (*model.Group, error) {
	if registration == nil {
		return nil, invalidGroupRegistration("registration is required")
	}
	g := &registration.Group
	a := &registration.Address
	g.GroupNumber = strings.TrimSpace(g.GroupNumber)
	g.GroupName = strings.TrimSpace(g.GroupName)
	g.Status = strings.TrimSpace(g.Status)
	g.CreatedBy = strings.TrimSpace(g.CreatedBy)
	registration.GroupType = strings.TrimSpace(registration.GroupType)
	a.Status = strings.TrimSpace(a.Status)

	switch {
	case g.GroupNumber == "":
		return nil, invalidGroupRegistration("group_number is required")
	case g.GroupName == "":
		return nil, invalidGroupRegistration("group_name is required")
	case registration.GroupType == "":
		return nil, invalidGroupRegistration("group_type is required")
	case g.Status == "":
		return nil, invalidGroupRegistration("status is required")
	case g.CreatedBy == "":
		return nil, invalidGroupRegistration("created_by is required")
	case a.Status == "":
		return nil, invalidGroupRegistration("address status is required")
	case a.EffectiveStartDate.IsZero():
		return nil, invalidGroupRegistration("address effective_start_date is required")
	case a.EffectiveEndDate != nil && a.EffectiveEndDate.Before(a.EffectiveStartDate):
		return nil, invalidGroupRegistration("address effective_end_date cannot precede effective_start_date")
	}
	if err := validateGroupCounts(g); err != nil {
		return nil, err
	}
	if g.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*g.Email))
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email {
			return nil, invalidGroupRegistration("email is invalid")
		}
		g.Email = &email
	}
	for i := range registration.Members {
		assignment := &registration.Members[i]
		assignment.GroupNumber = g.GroupNumber
		if assignment.GroupMember.CreatedBy == "" {
			assignment.GroupMember.CreatedBy = g.CreatedBy
		}
		if err := normalizeAndValidateGroupMember(assignment); err != nil {
			return nil, err
		}
	}

	created, err := s.groups.Register(ctx, registration)
	if err != nil {
		return nil, fmt.Errorf("register group: %w", err)
	}
	return created, nil
}

func invalidGroupRegistration(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidGroupRegistration, message)
}

// Gender counts may both be unspecified; older registrations may omit all counts.
func validateGroupCounts(g *model.Group) error {
	if g.TotalMembers == nil && g.MaleMembers == nil && g.FemaleMembers == nil {
		return nil
	}
	if g.TotalMembers == nil {
		return invalidGroupRegistration("total_members is required when gender counts are supplied")
	}
	if (g.MaleMembers == nil) != (g.FemaleMembers == nil) {
		return invalidGroupRegistration("supply both male_members and female_members, or leave both unspecified")
	}
	for _, count := range []*int64{g.TotalMembers, g.MaleMembers, g.FemaleMembers} {
		if count != nil && (*count < 0 || *count > 2147483647) {
			return invalidGroupRegistration("member counts must be whole numbers between 0 and 2147483647")
		}
	}
	if g.MaleMembers != nil && *g.TotalMembers != *g.MaleMembers+*g.FemaleMembers {
		return invalidGroupRegistration("gender counts must add up to total group members")
	}
	return nil
}
