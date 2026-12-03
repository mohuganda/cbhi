package handler

import "net/http"

// Nationalities serves the configured member Nationality options. The list
// comes from the NATIONALITIES setting, validated when the API starts.
func Nationalities(nationalities []string) http.HandlerFunc {
	options := append([]string{}, nationalities...)
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, options)
	}
}
