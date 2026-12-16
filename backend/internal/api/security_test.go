package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityMiddlewareAcceptsLoopbackAuthorities(t *testing.T) {
	for _, host := range []string{"localhost", "LOCALHOST:8080", "localhost.:8080", "127.0.0.1", "127.0.0.1:8080", "[::1]", "[::1]:8080"} {
		t.Run(host, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://example.test/api/v1/health", nil)
			r.Host = host
			r.RemoteAddr = "[::1]:1234"
			w := httptest.NewRecorder()
			SecurityMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
			if w.Code != 204 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

func TestSecurityMiddlewareRejectsBadHostAndPeerBeforeHandler(t *testing.T) {
	for _, tc := range []struct{ name, host, peer string }{
		{"public hostname", "attacker.example", "127.0.0.1:1"},
		{"DNS rebinding hostname", "127.0.0.1.attacker.example", "127.0.0.1:1"},
		{"invalid port", "localhost:65536", "127.0.0.1:1"},
		{"zero port", "localhost:0", "127.0.0.1:1"},
		{"non-numeric port", "localhost:http", "127.0.0.1:1"},
		{"unbracketed IPv6", "::1", "127.0.0.1:1"},
		{"authority injection", "localhost@attacker.test", "127.0.0.1:1"},
		{"bracketed IPv4", "[127.0.0.1]", "127.0.0.1:1"},
		{"remote peer", "localhost:8080", "192.0.2.4:443"},
		{"forwarded remote ignored", "localhost:8080", "192.0.2.4:443"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			r := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
			r.Host, r.RemoteAddr = tc.host, tc.peer
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			w := httptest.NewRecorder()
			SecurityMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(w, r)
			if called || (w.Code != http.StatusBadRequest && w.Code != http.StatusForbidden) {
				t.Fatalf("called=%t status=%d", called, w.Code)
			}
		})
	}
}

func TestSecurityMiddlewareValidatesSameOriginAuthorities(t *testing.T) {
	for _, tc := range []struct {
		host, origin string
		want         int
	}{
		{"localhost:8080", "http://localhost:8080", 204},
		{"localhost:80", "http://localhost", 204},
		{"localhost", "http://localhost:80", 204},
		{"127.0.0.1:8080", "http://127.0.0.1:8080", 204},
		{"127.0.0.1:8080", "http://127.0.0.1", 403},
		{"[::1]:8080", "http://[::1]:8080", 204},
		{"[::1]", "http://[::1]:80", 204},
		{"localhost", "http://localhost:80", 204},
		{"localhost:8080", "http://localhost", 403},
		{"localhost:8080", "https://localhost:8080", 403},
		{"localhost:8080", "http://attacker.example", 403},
		{"localhost:8080", "http://localhost:8080/path", 403},
		{"localhost:8080", "http://user@localhost:8080", 403},
		{"localhost:8080", "null", 403},
		{"localhost:8080", "http://localhost:99999", 403},
		{"localhost:8080", "http://localhost:", 403},
		{"localhost:8080", "http://[::1", 403},
		{"localhost:8080", "http://localhost?x=1", 403},
		{"localhost:8080", "http://localhost#fragment", 403},
		{"localhost:8080", "http://localhost#", 403},
		{"localhost:8080", "file://localhost", 403},
	} {
		t.Run(tc.host+" "+tc.origin, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
			r.Host, r.RemoteAddr = tc.host, "127.0.0.1:1234"
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			SecurityMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestSecurityMiddlewareRejectsMultipleOriginHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	r.Host = "localhost:8080"
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Add("Origin", "http://localhost:8080")
	r.Header.Add("Origin", "http://attacker.example")
	w := httptest.NewRecorder()
	SecurityMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestRouterRejectsNonLoopbackPeerOnHealthAndMetrics(t *testing.T) {
	for _, path := range []string{"/api/v1/health", "/api/v1/metrics"} {
		t.Run(path, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.Host = "localhost:8080"
			r.RemoteAddr = "192.0.2.9:4321"
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			w := httptest.NewRecorder()
			NewRouter(nil).ServeHTTP(w, r)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			var body apiErrorResponse
			if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
				t.Fatalf("decode error: %v", err)
			}
			if body.Error.Code != "remote_peer_not_allowed" {
				t.Fatalf("unexpected error body: %+v", body)
			}
		})
	}
}
