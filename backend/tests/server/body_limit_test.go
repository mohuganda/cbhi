package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func TestServerRejectsOversizedRequestBodies(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	app := server.New(":0", nil, tokens, []string{"UGANDA"}, config.RateLimits{})
	body := `{"identifier":"` + strings.Repeat("a", server.MaxRequestBodyBytes) + `","password":"x"}`
	res := httptest.NewRecorder()
	app.Handler.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body)))
	if res.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", res.Code, res.Body.String())
	}
}
