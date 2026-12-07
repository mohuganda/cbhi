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

type organisationStub struct {
	moved   bool
	created *model.Organisation
	err     error
}

func (s *organisationStub) ListPage(context.Context, int64, int, int) ([]model.Organisation, int64, error) {
	return nil, 0, nil
}
func (s *organisationStub) Create(_ context.Context, item *model.Organisation) (*model.Organisation, error) {
	s.created = item
	return item, nil
}
func (s *organisationStub) ListTypes(context.Context) ([]model.OrganisationType, error) {
	return nil, nil
}
func (s *organisationStub) SetUnit(context.Context, int64, int64, int64, string) error {
	s.moved = s.err == nil
	return s.err
}

func TestOrganisationOwningUnit(t *testing.T) {
	for _, tc := range []struct {
		name, method, body string
		stub               *organisationStub
		serve              func(*handler.Handler) http.HandlerFunc
		want               int
	}{
		{"move inside scope", http.MethodPut, `{"organisation_unit_id":4}`, &organisationStub{}, func(h *handler.Handler) http.HandlerFunc { return h.SetOrganisationUnit }, http.StatusOK},
		{"move to a unit outside scope", http.MethodPut, `{"organisation_unit_id":9}`, &organisationStub{}, func(h *handler.Handler) http.HandlerFunc { return h.SetOrganisationUnit }, http.StatusForbidden},
		{"organisation outside scope", http.MethodPut, `{"organisation_unit_id":4}`, &organisationStub{err: repository.ErrOrganisationNotFound}, func(h *handler.Handler) http.HandlerFunc { return h.SetOrganisationUnit }, http.StatusNotFound},
		{"unit required", http.MethodPut, `{}`, &organisationStub{}, func(h *handler.Handler) http.HandlerFunc { return h.SetOrganisationUnit }, http.StatusBadRequest},
		{"create at a unit outside scope", http.MethodPost, `{"code":"X","name":"X","type_id":2,"organisation_unit_id":9}`, &organisationStub{}, func(h *handler.Handler) http.HandlerFunc { return h.CreateOrganisation }, http.StatusForbidden},
		{"create at a unit inside scope", http.MethodPost, `{"code":"X","name":"X","type_id":2,"organisation_unit_id":4}`, &organisationStub{}, func(h *handler.Handler) http.HandlerFunc { return h.CreateOrganisation }, http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handler.NewWithOrganisations(tc.stub, unitsStub{4: true})
			req := httptest.NewRequest(tc.method, "/api/v1/organisations/5/organisation-unit", strings.NewReader(tc.body))
			req.SetPathValue("id", "5")
			res := httptest.NewRecorder()
			serveAs("admin", tc.serve(h), res, req)
			if res.Code != tc.want {
				t.Fatalf("got %d %s, want %d", res.Code, res.Body.String(), tc.want)
			}
			if tc.want == http.StatusCreated && (tc.stub.created == nil || tc.stub.created.OrganisationUnitID == nil || *tc.stub.created.OrganisationUnitID != 4) {
				t.Fatalf("created %+v", tc.stub.created)
			}
		})
	}
}
