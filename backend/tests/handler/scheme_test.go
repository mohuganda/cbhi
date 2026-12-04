package handler_test

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type schemeAccessStub struct {
	handler.OrganisationAccess
	allowed        bool
	err            error
	userID, unitID int64
}

func (s *schemeAccessStub) CanAccessUnit(_ context.Context, userID, unitID int64) (bool, error) {
	s.userID, s.unitID = userID, unitID
	return s.allowed, s.err
}

type schemeManagerStub struct {
	handler.SchemeManager
	created bool
	item    *model.Scheme
	access  *schemeAccessStub
}

func (s *schemeManagerStub) Create(_ context.Context, item *model.Scheme) (*model.Scheme, error) {
	s.created = true
	s.item = item
	return item, nil
}

type schemeTokenStub struct{}

func (schemeTokenStub) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 7, Username: "scheme-admin"}, nil
}

func TestCreateSchemeOrganisationAccess(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		authenticated, allowed bool
		err                    error
		status                 int
	}{
		{"unauthenticated", false, false, nil, http.StatusUnauthorized},
		{"outside user scope", true, false, nil, http.StatusForbidden},
		{"access lookup fails", true, false, errors.New("database unavailable"), http.StatusInternalServerError},
		{"accessible organisation", true, true, nil, http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			access := &schemeAccessStub{allowed: tc.allowed, err: tc.err}
			schemes := &schemeManagerStub{access: access}
			h := handler.NewWithSchemeManager(schemes)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/schemes", strings.NewReader(`{"scheme_code":"SCH-1","name":"Scheme","scheme_type":"COMMUNITY","organisation_unit_id":42,"created_by":999}`))
			response := httptest.NewRecorder()
			if tc.authenticated {
				req.Header.Set("Authorization", "Bearer test")
				middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.CreateScheme)).ServeHTTP(response, req)
			} else {
				h.CreateScheme(response, req)
			}
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			if schemes.created != (tc.status == http.StatusCreated) {
				t.Fatal("scheme must only be created when access is allowed")
			}
			if tc.authenticated && (access.userID != 7 || access.unitID != 42) {
				t.Fatalf("access checked for user %d, organisation %d", access.userID, access.unitID)
			}
		})
	}
}

func TestCreateSchemeType(t *testing.T) {
	for _, tc := range []struct {
		schemeType string
		status     int
	}{
		{"FACILITY", http.StatusCreated},
		{"COMMUNITY", http.StatusCreated},
		{"OTHER", http.StatusBadRequest},
		{"", http.StatusBadRequest},
	} {
		t.Run(tc.schemeType, func(t *testing.T) {
			schemes := &schemeManagerStub{access: &schemeAccessStub{allowed: true}}
			h := handler.NewWithSchemeManager(schemes)
			body := `{"scheme_code":"SCH-1","name":"Scheme","scheme_type":"` + tc.schemeType + `","organisation_unit_id":42}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/schemes", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer test")
			response := httptest.NewRecorder()
			middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.CreateScheme)).ServeHTTP(response, req)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			if tc.status == http.StatusCreated {
				if schemes.item == nil || schemes.item.SchemeType != tc.schemeType {
					t.Fatalf("expected to save scheme type %q, got %+v", tc.schemeType, schemes.item)
				}
			} else if schemes.created {
				t.Fatal("invalid scheme type was saved")
			}
		})
	}
}

type schemeListStub struct {
	handler.SchemeManager
	userID         int64
	page, pageSize int
	err            error
}

func (s *schemeListStub) ListPage(_ context.Context, userID int64, page, pageSize int) ([]model.Scheme, int64, error) {
	s.userID, s.page, s.pageSize = userID, page, pageSize
	return []model.Scheme{}, 0, s.err
}
func TestListSchemesUserScope(t *testing.T) {
	for _, tc := range []struct {
		name          string
		authenticated bool
		err           error
		status        int
	}{
		{"authentication required", false, nil, http.StatusUnauthorized},
		{"empty accessible list", true, nil, http.StatusOK},
		{"lookup failure", true, errors.New("database unavailable"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schemes := &schemeListStub{err: tc.err}
			h := handler.NewWithSchemeManager(schemes)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/schemes?page=2&page_size=10&user_id=999", nil)
			response := httptest.NewRecorder()
			if tc.authenticated {
				req.Header.Set("Authorization", "Bearer test")
				middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.ListSchemes)).ServeHTTP(response, req)
			} else {
				h.ListSchemes(response, req)
			}
			if response.Code != tc.status {
				t.Fatalf("status = %d: %s", response.Code, response.Body.String())
			}
			if tc.authenticated && (schemes.userID != 7 || schemes.page != 2 || schemes.pageSize != 10) {
				t.Fatalf("wrong scope/pagination: %+v", schemes)
			}
			if !tc.authenticated && schemes.userID != 0 {
				t.Fatal("unauthenticated request queried schemes")
			}
			if tc.status == http.StatusOK && !strings.Contains(response.Body.String(), `"items":[]`) {
				t.Fatal("empty scope must return an empty list")
			}
		})
	}
}

func (s *schemeManagerStub) CanAccessOrganisation(ctx context.Context, userID, unitID int64) (bool, error) {
	return s.access.CanAccessUnit(ctx, userID, unitID)
}

type schemeUpdateStub struct {
	handler.SchemeManager
	allowed bool
	updated *model.Scheme
	err     error
	userID  int64
}

func (s *schemeUpdateStub) CanAccessOrganisation(context.Context, int64, int64) (bool, error) {
	return s.allowed, nil
}
func (s *schemeUpdateStub) Update(_ context.Context, userID int64, item *model.Scheme) (*model.Scheme, error) {
	s.userID = userID
	s.updated = item
	return item, s.err
}
func TestUpdateScheme(t *testing.T) {
	const valid = `{"scheme_code":" SCH-2 ","name":" Updated scheme ","scheme_type":"COMMUNITY","organisation_unit_id":42,"status":"INACTIVE","is_active":false,"start_date":"2026-01-01","end_date":"2026-12-31"}`
	for _, tc := range []struct {
		name, id, body         string
		authenticated, allowed bool
		err                    error
		status                 int
		writes                 bool
	}{
		{"requires authentication", "5", valid, false, true, nil, 401, false},
		{"invalid id", "bad", valid, true, true, nil, 400, false},
		{"invalid fields", "5", `{}`, true, true, nil, 400, false},
		{"invalid dates", "5", strings.Replace(valid, "2026-12-31", "2025-01-01", 1), true, true, nil, 400, false},
		{"target outside scope", "5", valid, true, false, nil, 403, false},
		{"missing or inaccessible scheme", "5", valid, true, true, pgx.ErrNoRows, 404, true},
		{"database error", "5", valid, true, true, errors.New("unavailable"), 500, true},
		{"success", "5", valid, true, true, nil, 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schemes := &schemeUpdateStub{allowed: tc.allowed, err: tc.err}
			h := handler.NewWithSchemeManager(schemes)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/schemes/"+tc.id, strings.NewReader(tc.body))
			req.SetPathValue("id", tc.id)
			res := httptest.NewRecorder()
			if tc.authenticated {
				req.Header.Set("Authorization", "Bearer test")
				middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.UpdateScheme)).ServeHTTP(res, req)
			} else {
				h.UpdateScheme(res, req)
			}
			if res.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", res.Code, tc.status, res.Body.String())
			}
			if (schemes.updated != nil) != tc.writes {
				t.Fatal("unexpected update invocation")
			}
			if tc.writes && (schemes.userID != 7 || schemes.updated.ID != 5) {
				t.Fatal("incorrect authenticated scope or scheme id")
			}
			if tc.status == 200 && (schemes.updated.Name != "Updated scheme" || schemes.updated.SchemeCode != "SCH-2" || schemes.updated.IsActive || schemes.updated.Status != "INACTIVE") {
				t.Fatalf("incorrect saved fields: %+v", schemes.updated)
			}
		})
	}
}

func TestCreateSchemeUsesCurrentDate(t *testing.T) {
	for _, dateField := range []string{"", `,"start_date":"2000-01-01"`} {
		schemes := &schemeManagerStub{access: &schemeAccessStub{allowed: true}}
		h := handler.NewWithSchemeManager(schemes)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/schemes", strings.NewReader(`{"scheme_code":"SCH-1","name":"Scheme","scheme_type":"COMMUNITY","organisation_unit_id":42`+dateField+`}`))
		req.Header.Set("Authorization", "Bearer test")
		res := httptest.NewRecorder()
		before := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
		middleware.Authenticate(schemeTokenStub{})(http.HandlerFunc(h.CreateScheme)).ServeHTTP(res, req)
		after := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
		if res.Code != http.StatusCreated {
			t.Fatalf("status = %d: %s", res.Code, res.Body.String())
		}
		if schemes.item.StartDate == nil {
			t.Fatal("start date is required")
		}
		got := schemes.item.StartDate.Format("2006-01-02")
		if got != before && got != after {
			t.Fatalf("start date = %s, want today's date", got)
		}
	}
}
