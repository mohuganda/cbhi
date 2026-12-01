package middleware_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

func TestLimitRequestBody(t *testing.T) {
	var readErr error
	var read int
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		read, readErr = len(body), err
		w.WriteHeader(http.StatusNoContent)
	})
	h := middleware.LimitRequestBody(10)(next)

	t.Run("within limit", func(t *testing.T) {
		res := httptest.NewRecorder()
		h.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("0123456789")))
		if res.Code != http.StatusNoContent || readErr != nil || read != 10 {
			t.Fatalf("status %d, read %d, err %v", res.Code, read, readErr)
		}
	})

	t.Run("declared length over limit is refused before the handler", func(t *testing.T) {
		readErr, read = nil, -1
		res := httptest.NewRecorder()
		h.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("01234567890")))
		if res.Code != http.StatusRequestEntityTooLarge || read != -1 {
			t.Fatalf("status %d, handler read %d", res.Code, read)
		}
	})

	t.Run("undeclared length is cut off while reading", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", io.NopCloser(strings.NewReader(strings.Repeat("x", 100))))
		req.ContentLength = -1 // chunked: size unknown up front
		h.ServeHTTP(httptest.NewRecorder(), req)
		var tooLarge *http.MaxBytesError
		if !errors.As(readErr, &tooLarge) || read > 10 {
			t.Fatalf("read %d bytes, err %v; want MaxBytesError after at most 10", read, readErr)
		}
	})

	t.Run("requests without a body pass", func(t *testing.T) {
		res := httptest.NewRecorder()
		h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
		if res.Code != http.StatusNoContent {
			t.Fatalf("status %d", res.Code)
		}
	})
}
