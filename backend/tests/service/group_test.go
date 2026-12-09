package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type groupRepositoryStub struct {
	called bool
}

func (s *groupRepositoryStub) Register(_ context.Context, registration *model.GroupRegistration) (*model.Group, error) {
	s.called = true
	return &registration.Group, nil
}

func TestGroupServiceRegisterValidatesDates(t *testing.T) {
	t.Parallel()

	repository := &groupRepositoryStub{}
	groupService := service.NewGroupService(repository)
	start := time.Now()
	end := start.Add(-time.Hour)
	_, err := groupService.Register(context.Background(), &model.GroupRegistration{
		GroupType: "Community Group",
		Group: model.Group{
			GroupNumber: "GRP-001", GroupName: "Bukoto Traders",
			Status: "active", CreatedBy: "admin",
		},
		Address: model.GroupAddress{
			Status: "active", EffectiveStartDate: start, EffectiveEndDate: &end,
		},
	})

	if !errors.Is(err, service.ErrInvalidGroupRegistration) {
		t.Fatalf("expected ErrInvalidGroupRegistration, got %v", err)
	}
	if repository.called {
		t.Fatal("repository should not be called for invalid registration")
	}
}

func (s *groupRepositoryStub) Update(_ context.Context, _ int64, group *model.Group, _ string) (*model.Group, error) {
	s.called = true
	return group, nil
}

func TestGroupMembershipCounts(t *testing.T) {
	count := func(n int64) *int64 { return &n }
	for _, tc := range []struct {
		name                string
		total, male, female *int64
		valid               bool
	}{
		{"legacy", nil, nil, nil, true},
		{"total only", count(20), nil, nil, true},
		{"zero total", count(0), nil, nil, true},
		{"balanced", count(20), count(8), count(12), true},
		{"mismatched", count(20), count(8), count(10), true},
		{"male only", count(20), count(8), nil, true},
		{"female only", count(20), nil, count(8), true},
		{"negative female", count(20), nil, count(-1), false},
		{"missing total", nil, count(8), count(12), true},
		{"negative", count(-1), nil, nil, false},
		{"overflow", count(2147483648), nil, nil, false},
	} {
		for _, operation := range []string{"register", "update"} {
			t.Run(tc.name+"/"+operation, func(t *testing.T) {
				repo := &groupRepositoryStub{}
				svc := service.NewGroupService(repo)
				group := model.Group{ID: 1, GroupName: "Community", Status: "active", CreatedBy: "admin", TotalMembers: tc.total, MaleMembers: tc.male, FemaleMembers: tc.female}
				var err error
				if operation == "register" {
					_, err = svc.Register(context.Background(), &model.GroupRegistration{Group: group, GroupType: "Community", Address: model.GroupAddress{Status: "active", EffectiveStartDate: time.Now()}})
				} else {
					_, err = svc.Update(context.Background(), 7, &group, "Community")
				}
				if tc.valid && err != nil {
					t.Fatal(err)
				}
				if !tc.valid && !errors.Is(err, service.ErrInvalidGroupRegistration) {
					t.Fatalf("expected validation error, got %v", err)
				}
				if repo.called != tc.valid {
					t.Fatalf("repository called=%v want %v", repo.called, tc.valid)
				}
			})
		}
	}
}
