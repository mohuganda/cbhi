package server_test

import (
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func TestServerSetsConnectionTimeouts(t *testing.T) {
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	app := server.New(":0", nil, tokens, []string{"UGANDA"}, config.RateLimits{})
	for name, got := range map[string]time.Duration{
		"ReadHeaderTimeout": app.ReadHeaderTimeout,
		"ReadTimeout":       app.ReadTimeout,
		"WriteTimeout":      app.WriteTimeout,
		"IdleTimeout":       app.IdleTimeout,
	} {
		// A zero value means "no timeout" in net/http: a stalled client could
		// hold the connection and its goroutine forever.
		if got <= 0 {
			t.Errorf("%s is %v; every connection timeout must be set", name, got)
		}
	}
	if app.ReadHeaderTimeout > app.ReadTimeout {
		t.Errorf("ReadHeaderTimeout %v exceeds ReadTimeout %v", app.ReadHeaderTimeout, app.ReadTimeout)
	}
	// The frontend nginx gives up after proxy_read_timeout 60s; finishing
	// later only wastes work on a response nobody receives.
	if app.WriteTimeout > 60*time.Second {
		t.Errorf("WriteTimeout %v exceeds the nginx proxy_read_timeout of 60s", app.WriteTimeout)
	}
}
