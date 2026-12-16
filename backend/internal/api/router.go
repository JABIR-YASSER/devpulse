package api

import "net/http"

// NewRouter builds the local API routes around the latest snapshot source.
func NewRouter(source SnapshotSource) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", HealthHandler)
	mux.Handle("/api/v1/metrics", MetricsHandler(source))

	return SecurityMiddleware(mux)
}
