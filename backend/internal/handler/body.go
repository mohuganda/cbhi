package handler

import (
	"errors"
	"net/http"
)

// writeBodyError reports a failure to read a JSON request body. A body over
// the size limit (see middleware.LimitRequestBody) is 413 Request Entity Too
// Large; anything else is 400 with the handler's own message.
func writeBodyError(w http.ResponseWriter, err error, message string) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large"})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
}
