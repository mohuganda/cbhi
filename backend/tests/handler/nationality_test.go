package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
)

func TestNationalitiesServesConfiguredList(t *testing.T) {
	t.Parallel()
	configured := []string{"UGANDA", "KENYA"}
	serve := handler.Nationalities(configured)
	configured[1] = "CHANGED"

	response := httptest.NewRecorder()
	serve(response, httptest.NewRequest(http.MethodGet, "/api/v1/nationalities", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
	if body := response.Body.String(); body != "[\"UGANDA\",\"KENYA\"]\n" {
		t.Fatalf("unexpected nationalities body %q", body)
	}
}
