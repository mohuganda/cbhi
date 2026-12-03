package handler

import "net/http"

func (h *Handler) Status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"application": "CBHF API",
		"status":      "running",
	})
}
