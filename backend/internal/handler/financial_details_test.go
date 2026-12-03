package handler

import (
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"testing"
)

func TestFinancialDetailsValidation(t *testing.T) {
	amount := 12.34
	valid := func() *model.FinancialDetails {
		return &model.FinancialDetails{SchemeID: "S1", SchemeName: "Scheme", District: "District", Region: "Region", FacilityName: "Facility", PeriodDate: "2026-01-31", OnboardDate: "2025-01-01", CostType: "Airtime", HRCost: &amount, Revenues: []model.FinancialRevenue{{Type: "Premiums", Category: "Financial", Source: "GoU", Amount: &amount}}}
	}
	for _, tc := range []struct {
		name      string
		change    func(*model.FinancialDetails)
		wantError bool
	}{
		{"valid", func(d *model.FinancialDetails) {}, false},
		{"clients type removed", func(d *model.FinancialDetails) { d.Revenues[0].Type = "Clients" }, true},
		{"copayments removed", func(d *model.FinancialDetails) { d.Revenues[0].Type = "Copayments" }, true},
		{"clients source removed", func(d *model.FinancialDetails) { d.Revenues[0].Source = "Clients" }, true},
		{"multiple costs", func(d *model.FinancialDetails) {
			d.CostType = ""
			d.Costs = []model.FinancialCost{{Type: "Airtime", Amount: &amount}, {Type: "Transport", Amount: &amount}}
		}, false},
		{"empty costs", func(d *model.FinancialDetails) { d.Costs = []model.FinancialCost{} }, true},
		{"other needs description", func(d *model.FinancialDetails) { d.Costs = []model.FinancialCost{{Type: "Other", Amount: &amount}} }, true},
		{"other with description", func(d *model.FinancialDetails) {
			d.Costs = []model.FinancialCost{{Type: "Other", Description: "Office supplies", Amount: &amount}}
		}, false},
		{"missing entry amount", func(d *model.FinancialDetails) { d.Costs = []model.FinancialCost{{Type: "Airtime"}} }, true},
		{"transport", func(d *model.FinancialDetails) { d.CostType = "Transport" }, false},
		{"mobilization", func(d *model.FinancialDetails) { d.CostType = "Mobilization" }, false},
		{"missing cost type", func(d *model.FinancialDetails) { d.CostType = "" }, true},
		{"invalid cost type", func(d *model.FinancialDetails) { d.CostType = "Other" }, true},
		{"other needs entity", func(d *model.FinancialDetails) { d.Revenues[0].Source = "Other" }, true},
		{"in kind needs description", func(d *model.FinancialDetails) { d.Revenues[0].Category = "In kind" }, true},
		{"in kind with description", func(d *model.FinancialDetails) {
			d.Revenues[0].Category = "In kind"
			d.Revenues[0].Description = "Medicines"
		}, false},
		{"missing costs", func(d *model.FinancialDetails) { d.HRCost = nil }, true},
		{"period date omitted", func(d *model.FinancialDetails) { d.PeriodDate = "" }, false},
		{"negative record ID", func(d *model.FinancialDetails) { d.RecordID = -1 }, true},
		{"registry fields omitted", func(d *model.FinancialDetails) {
			d.SchemeID = ""
			d.SchemeName = ""
			d.FacilityName = ""
			d.District = ""
			d.Region = ""
			d.OnboardDate = ""
		}, false},
		{"invalid revenue type", func(d *model.FinancialDetails) { d.Revenues[0].Type = "Unknown" }, true},
		{"omitted revenues", func(d *model.FinancialDetails) { d.Revenues = nil }, false},
		{"empty revenues with administrative costs", func(d *model.FinancialDetails) {
			d.Costs = []model.FinancialCost{{Type: "Airtime", Amount: &amount}}
			d.Revenues = []model.FinancialRevenue{}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := valid()
			tc.change(d)
			err := validateFinancialDetails(d, "2026-01")
			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected validation: %v", err)
			}
		})
	}
}
