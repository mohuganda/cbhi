package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestValidatePolicyBenefits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*[]model.PolicyService, *[]model.PolicyPremium)
		invalid bool
	}{
		{"defaults", func(s *[]model.PolicyService, p *[]model.PolicyPremium) {}, false},
		{"missing services", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { *s = nil }, true},
		{"multiple premiums", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { *p = append(*p, (*p)[0]) }, true},
		{"missing premiums", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { *p = nil }, true},
		{"duplicate service", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { *s = append(*s, (*s)[0]) }, true},
		{"coverage above 100", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := 100.01; (*s)[0].CoveragePercentage = &n }, true},
		{"zero coverage", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := 0.0; (*s)[0].CoveragePercentage = &n }, false},
		{"negative unit price", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := -1.0; (*s)[0].UnitPrice = &n }, true},
		{"fractional unit price cents", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := 1.001; (*s)[0].UnitPrice = &n }, true},
		{"valid unit price", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := 2500.50; (*s)[0].UnitPrice = &n }, false},
		{"zero unit price", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := 0.0; (*s)[0].UnitPrice = &n }, false},
		{"negative copayment", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { (*s)[0].CopaymentAmount = -1 }, true},
		{"zero quantity", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := int32(0); (*s)[0].QuantityLimit = &n }, true},
		{"negative amount limit", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := -1.0; (*s)[0].AmountLimit = &n }, true},
		{"negative waiting period", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { (*s)[0].WaitingPeriodDays = -1 }, true},
		{"missing amount", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { (*p)[0].PremiumAmount = nil }, true},
		{"fractional cents", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { n := 1.001; (*p)[0].PremiumAmount = &n }, true},
		{"unsupported frequency", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { (*p)[0].PaymentFrequency = "WEEKLY" }, true},
		{"negative dependants", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { (*p)[0].MaxDependants = -1 }, true},
		{"client effective date is ignored", func(s *[]model.PolicyService, p *[]model.PolicyPremium) { (*p)[0].EffectiveDate = "2026-02-30" }, false},
		{"client expiry date is ignored", func(s *[]model.PolicyService, p *[]model.PolicyPremium) {
			end := "2025-01-01"
			(*p)[0].ExpiryDate = &end
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			amount := 0.0
			services := []model.PolicyService{{ServiceID: 1}}
			premiums := []model.PolicyPremium{{PremiumAmount: &amount, PaymentFrequency: " annually ", EffectiveDate: "2026-01-01"}}
			tc.change(&services, &premiums)
			manager := &policyManagerStub{}
			h := handler.NewWithPolicyManager(manager)
			body, err := json.Marshal(map[string]any{"policy_code": "PKG-1", "name": "Package", "scheme_id": 1, "created_by": "tester", "effective_date": "2026-01-01", "services": services, "premiums": premiums})
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			serveAs("tester", h.CreatePolicy, response, httptest.NewRequest(http.MethodPost, "/api/v1/policies", bytes.NewReader(body)))
			want := http.StatusCreated
			if tc.invalid {
				want = http.StatusBadRequest
			}
			if response.Code != want {
				t.Fatalf("status = %d, want %d: %s", response.Code, want, response.Body.String())
			}
			if tc.invalid && manager.created != nil {
				t.Fatal("invalid benefits reached persistence")
			}
			if !tc.invalid {
				services, premiums = manager.created.Services, manager.created.Premiums
				today := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
				if premiums[0].EffectiveDate != today || premiums[0].ExpiryDate != nil {
					t.Fatal("premium dates must be managed automatically")
				}
			}
			if !tc.invalid && (services[0].CoveragePercentage == nil || services[0].Status != "ACTIVE" || premiums[0].PaymentFrequency != "ANNUALLY") {
				t.Fatal("defaults or normalization missing")
			}
		})
	}
}

type policyManagerStub struct {
	handler.PolicyManager
	created *model.Policy
}

func (s *policyManagerStub) Create(_ context.Context, item *model.Policy) (*model.Policy, error) {
	s.created = item
	return item, nil
}
