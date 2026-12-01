package middleware

import (
	"net/http"
)

// LimitRequestBody caps every request body at maxBytes. Requests that declare
// a larger Content-Length are refused with 413 before the handler runs; for
// the rest, the body is wrapped in http.MaxBytesReader so a handler reading
// past the limit gets an *http.MaxBytesError (and the connection is closed)
// instead of buffering an unbounded body. Handlers may apply stricter limits.
func LimitRequestBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > maxBytes {
				writeAuthError(w, http.StatusRequestEntityTooLarge, "request body is too large")
				return
			}
			if r.Body != nil && r.Body != http.NoBody {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}
