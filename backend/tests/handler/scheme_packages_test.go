package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

const schemeBody = `"scheme_code":"SCH-1","name":"Scheme","scheme_type":"COMMUNITY","organisation_unit_id":42`
const validPackage = `{"policy_code":"PKG-1","name":"Basic","effective_date":"2026-12-01","services":[{"service_id":3}],"premiums":[{"premium_amount":50000,"payment_frequency":"ANNUALLY"}]}`

func postScheme(t *testing.T, schemes *schemeManagerStub, method, path, body string, serve func(*handler.Handler) http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	h := handler.NewWithSchemeManager(schemes)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test")
	req.SetPathValue("id", "5")
	res := httptest.NewRecorder()
	middleware.Authenticate(schemeTokenStub{})(serve(h)).ServeHTTP(res, req)
	return res
}

func TestCreateSchemeWithPackages(t *testing.T) {
	schemes := &schemeManagerStub{access: &schemeAccessStub{allowed: true}}
	res := postScheme(t, schemes, http.MethodPost, "/api/v1/schemes", `{`+schemeBody+`,"packages":[`+validPackage+`]}`, func(h *handler.Handler) http.HandlerFunc { return h.CreateScheme })
	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", res.Code, res.Body.String())
	}
	if len(schemes.item.Packages) != 1 {
		t.Fatalf("packages passed on = %d, want 1", len(schemes.item.Packages))
	}
	pkg := schemes.item.Packages[0]
	if pkg.PolicyCode != "PKG-1" || pkg.CreatedBy != "scheme-admin" || pkg.Status != "ACTIVE" || pkg.Premiums[0].Status != "ACTIVE" || *pkg.Services[0].CoveragePercentage != 100 {
		t.Fatalf("package not prepared like a standalone package: %+v", pkg)
	}
}

func TestCreateSchemeRejectsInvalidPackages(t *testing.T) {
	for name, pkg := range map[string]string{
		"no services":      `{"policy_code":"PKG-1","name":"Basic","effective_date":"2026-12-01","services":[],"premiums":[{"premium_amount":1,"payment_frequency":"ANNUALLY"}]}`,
		"no name":          `{"policy_code":"PKG-1","name":" ","effective_date":"2026-12-01","services":[{"service_id":3}],"premiums":[{"premium_amount":1,"payment_frequency":"ANNUALLY"}]}`,
		"expiry too early": `{"policy_code":"PKG-1","name":"Basic","effective_date":"2026-12-01","expiry_date":"2026-01-01","services":[{"service_id":3}],"premiums":[{"premium_amount":1,"payment_frequency":"ANNUALLY"}]}`,
		"scheme_id given":  `{"policy_code":"PKG-1","name":"Basic","scheme_id":9,"effective_date":"2026-12-01","services":[{"service_id":3}],"premiums":[{"premium_amount":1,"payment_frequency":"ANNUALLY"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			schemes := &schemeManagerStub{access: &schemeAccessStub{allowed: true}}
			res := postScheme(t, schemes, http.MethodPost, "/api/v1/schemes", `{`+schemeBody+`,"packages":[`+validPackage+`,`+pkg+`]}`, func(h *handler.Handler) http.HandlerFunc { return h.CreateScheme })
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "package 2") {
				t.Fatalf("status = %d, body %s; want 400 naming package 2", res.Code, res.Body.String())
			}
			if schemes.created {
				t.Fatal("scheme must not be saved when a package is invalid")
			}
		})
	}
}

func TestUpdateSchemeRejectsPackages(t *testing.T) {
	schemes := &schemeManagerStub{access: &schemeAccessStub{allowed: true}}
	res := postScheme(t, schemes, http.MethodPut, "/api/v1/schemes/5", `{`+schemeBody+`,"status":"ACTIVE","packages":[`+validPackage+`]}`, func(h *handler.Handler) http.HandlerFunc { return h.UpdateScheme })
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d: %s", res.Code, res.Body.String())
	}
}
