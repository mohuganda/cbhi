package handler_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

func TestOversizedJSONBodyIsRequestEntityTooLarge(t *testing.T) {
	h := handler.NewWithEncounterStarter(&encounterStarterStub{})
	limited := middleware.LimitRequestBody(64)(http.HandlerFunc(h.StartEncounter))
	for _, tc := range []struct {
		name string
		body string
		want int
	}{
		// The first JSON value itself is cut off by the limit.
		{"oversized object", `{"member_number":"` + strings.Repeat("A", 200) + `","policy_id":4}`, http.StatusRequestEntityTooLarge},
		// A small object followed by a large tail trips the trailing-content check.
		{"oversized trailing content", `{"member_number":"A"} ` + strings.Repeat(" ", 200) + `x`, http.StatusRequestEntityTooLarge},
		{"malformed but small", `{"member_number":`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/encounters", io.NopCloser(strings.NewReader(tc.body)))
			req.ContentLength = -1 // force the streaming path, not the Content-Length precheck
			res := httptest.NewRecorder()
			limited.ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", res.Code, tc.want, res.Body.String())
			}
		})
	}
}
