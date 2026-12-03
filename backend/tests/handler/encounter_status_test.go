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

type encounterStatusStub struct {
	handler.EncounterUtilizationManager
	called    bool
	status    string
	updatedBy string
}

func (s *encounterStatusStub) SetStatus(_ context.Context, _ int64, status, updatedBy string) (*model.EncounterDetails, error) {
	s.called, s.status, s.updatedBy = true, status, updatedBy
	return &model.EncounterDetails{}, nil
}

func TestUpdateEncounterStatusDecoding(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want int
	}{
		{"valid", `{"status":"completed","updated_by":"admin"}`, http.StatusOK},
		{"unknown field", `{"status":"COMPLETED","updated_by":"admin","encounter_id":99}`, http.StatusBadRequest},
		{"trailing object", `{"status":"COMPLETED","updated_by":"admin"}{"status":"CANCELLED"}`, http.StatusBadRequest},
		{"trailing garbage", `{"status":"COMPLETED","updated_by":"admin"} x`, http.StatusBadRequest},
		{"malformed", `{"status":`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &encounterStatusStub{}
			h := handler.NewWithEncounterUtilizationManager(stub)
			req := httptest.NewRequest(http.MethodPatch, "/api/v1/encounters/5/status", strings.NewReader(tc.body))
			req.SetPathValue("id", "5")
			res := httptest.NewRecorder()
			serveAs("admin", h.UpdateEncounterStatus, res, req)
			if res.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", res.Code, tc.want, res.Body.String())
			}
			if stub.called != (tc.want == http.StatusOK) {
				t.Fatalf("SetStatus called = %v for a %d response", stub.called, res.Code)
			}
			if tc.want == http.StatusOK && stub.status != "COMPLETED" {
				t.Fatalf("status passed = %q, want COMPLETED", stub.status)
			}
		})
	}
}
