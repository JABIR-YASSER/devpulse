package api

import "net/http"

// NewRouter builds the HTTP routes available in the foundation milestone.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", HealthHandler)

	return mux
}
