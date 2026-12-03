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

type groupTypeManagerStub struct {
	created *model.GroupType
	filters model.GroupTypeSearchFilters
	items   []model.GroupType
}

func (s *groupTypeManagerStub) Create(_ context.Context, groupType *model.GroupType) (*model.GroupType, error) {
	s.created = groupType
	groupType.ID = 1
	return groupType, nil
}

func (s *groupTypeManagerStub) Search(_ context.Context, filters model.GroupTypeSearchFilters) ([]model.GroupType, error) {
	s.filters = filters
	return s.items, nil
}

func TestCreateGroupType(t *testing.T) {
	t.Parallel()

	manager := &groupTypeManagerStub{}
	h := handler.NewWithGroupTypeManager(manager)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/group-types", strings.NewReader(`{
		"type_code":"FAMILY",
		"type_name":"Family Group",
		"description":"Household members",
		"status":"active",
		"created_by":"forged"
	}`))
	response := httptest.NewRecorder()
	serveAs("admin", h.CreateGroupType, response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	if manager.created == nil || manager.created.TypeCode != "FAMILY" {
		t.Fatal("group type was not passed to service")
	}
	if manager.created.CreatedBy != "admin" {
		t.Fatalf("created_by = %q, want authenticated admin", manager.created.CreatedBy)
	}
}

func TestSearchGroupTypes(t *testing.T) {
	t.Parallel()

	manager := &groupTypeManagerStub{items: []model.GroupType{}}
	h := handler.NewWithGroupTypeManager(manager)
	response := httptest.NewRecorder()
	h.ListGroupTypes(response, httptest.NewRequest(http.MethodGet, "/api/v1/group-types?search=family&status=active", nil))

	if response.Code != http.StatusOK || response.Body.String() != "[]\n" {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
	}
	if manager.filters.Search == nil || *manager.filters.Search != "family" ||
		manager.filters.Status == nil || *manager.filters.Status != "active" {
		t.Fatalf("unexpected filters: %#v", manager.filters)
	}
}
