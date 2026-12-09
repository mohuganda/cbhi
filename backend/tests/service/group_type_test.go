package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type groupTypeRepositoryStub struct {
	created *model.GroupType
}

func (s *groupTypeRepositoryStub) Create(_ context.Context, groupType *model.GroupType) (*model.GroupType, error) {
	s.created = groupType
	return groupType, nil
}
func (*groupTypeRepositoryStub) List(context.Context) ([]model.GroupType, error) {
	return []model.GroupType{}, nil
}
func (*groupTypeRepositoryStub) Search(context.Context, model.GroupTypeSearchFilters) ([]model.GroupType, error) {
	return []model.GroupType{}, nil
}

func TestGroupTypeServiceCreateNormalizesFields(t *testing.T) {
	t.Parallel()

	repository := &groupTypeRepositoryStub{}
	groupTypeService := service.NewGroupTypeService(repository)
	created, err := groupTypeService.Create(context.Background(), &model.GroupType{
		TypeCode: " COMMUNITY ", TypeName: " Community Group ", Status: " active ", CreatedBy: " admin ",
	})
	if err != nil {
		t.Fatalf("create group type: %v", err)
	}
	if created.TypeCode != "COMMUNITY" || created.TypeName != "Community Group" || created.CreatedBy != "admin" {
		t.Fatalf("group type was not normalized: %#v", created)
	}
}

func TestGroupTypeServiceCreateValidatesRequiredFields(t *testing.T) {
	t.Parallel()

	groupTypeService := service.NewGroupTypeService(&groupTypeRepositoryStub{})
	_, err := groupTypeService.Create(context.Background(), &model.GroupType{})
	if !errors.Is(err, service.ErrInvalidGroupType) {
		t.Fatalf("expected ErrInvalidGroupType, got %v", err)
	}
}

func TestGroupTypeServiceRejectsRetiredTypes(t *testing.T) {
	t.Parallel()

	for _, groupType := range []model.GroupType{
		{TypeCode: " HH ", TypeName: " household ", Status: "active", CreatedBy: "admin"},
		{TypeCode: " Household ", TypeName: "Community Group", Status: "active", CreatedBy: "admin"},
		{TypeCode: " FAM ", TypeName: " Family Group ", Status: "active", CreatedBy: "admin"},
		{TypeCode: " FAMILY ", TypeName: "Community Group", Status: "active", CreatedBy: "admin"},
	} {
		repository := &groupTypeRepositoryStub{}
		_, err := service.NewGroupTypeService(repository).Create(context.Background(), &groupType)
		if !errors.Is(err, service.ErrInvalidGroupType) || repository.created != nil {
			t.Fatalf("expected %s / %s to be rejected before persisting, got %v", groupType.TypeCode, groupType.TypeName, err)
		}
	}
}
