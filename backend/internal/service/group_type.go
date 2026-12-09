package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrInvalidGroupType = errors.New("invalid group type")

type GroupTypeRepository interface {
	Create(context.Context, *model.GroupType) (*model.GroupType, error)
	List(context.Context) ([]model.GroupType, error)
	Search(context.Context, model.GroupTypeSearchFilters) ([]model.GroupType, error)
}

type GroupTypeService struct {
	groupTypes GroupTypeRepository
}

func NewGroupTypeService(groupTypes GroupTypeRepository) *GroupTypeService {
	return &GroupTypeService{groupTypes: groupTypes}
}

func (s *GroupTypeService) Create(ctx context.Context, groupType *model.GroupType) (*model.GroupType, error) {
	if groupType == nil {
		return nil, invalidGroupType("group type is required")
	}
	groupType.TypeCode = strings.TrimSpace(groupType.TypeCode)
	groupType.TypeName = strings.TrimSpace(groupType.TypeName)
	groupType.Status = strings.TrimSpace(groupType.Status)
	groupType.CreatedBy = strings.TrimSpace(groupType.CreatedBy)

	switch {
	case groupType.TypeCode == "":
		return nil, invalidGroupType("type_code is required")
	case groupType.TypeName == "":
		return nil, invalidGroupType("type_name is required")
	case retiredGroupType(groupType.TypeCode), retiredGroupType(groupType.TypeName):
		return nil, invalidGroupType("Family and Household are no longer group types")
	case groupType.Status == "":
		return nil, invalidGroupType("status is required")
	case groupType.CreatedBy == "":
		return nil, invalidGroupType("created_by is required")
	}

	created, err := s.groupTypes.Create(ctx, groupType)
	if err != nil {
		return nil, fmt.Errorf("create group type: %w", err)
	}
	return created, nil
}

func (s *GroupTypeService) List(ctx context.Context) ([]model.GroupType, error) {
	return s.Search(ctx, model.GroupTypeSearchFilters{})
}

func (s *GroupTypeService) Search(ctx context.Context, filters model.GroupTypeSearchFilters) ([]model.GroupType, error) {
	groupTypes, err := s.groupTypes.Search(ctx, filters)
	if err != nil {
		return nil, fmt.Errorf("search group types: %w", err)
	}
	return groupTypes, nil
}

func invalidGroupType(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidGroupType, message)
}

func retiredGroupType(value string) bool {
	switch strings.ToLower(value) {
	case "family", "family group", "family_group", "family-group",
		"household", "household group", "household_group", "household-group":
		return true
	default:
		return false
	}
}
