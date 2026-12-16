package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func loopbackRequest(method, target string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.RemoteAddr = "127.0.0.1:54321"
	r.Host = "127.0.0.1:8080"
	return r
}

func TestHealthHandlerReturnsServiceStatus(t *testing.T) {
	request := loopbackRequest(http.MethodGet, "/api/v1/health")
	response := httptest.NewRecorder()

	NewRouter(nil).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("unexpected content type %q", got)
	}

	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected status body %q, got %q", "ok", body["status"])
	}
}

func TestHealthHandlerRejectsNonGetMethods(t *testing.T) {
	request := loopbackRequest(http.MethodPost, "/api/v1/health")
	response := httptest.NewRecorder()

	NewRouter(nil).ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("unexpected content type %q", got)
	}
	if got := response.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("expected Allow header %q, got %q", http.MethodGet, got)
	}
	var body apiErrorResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Status != "error" || body.Error.Code != "method_not_allowed" || body.Error.Message != "only GET is supported" {
		t.Fatalf("unexpected error response: %+v", body)
	}
}
