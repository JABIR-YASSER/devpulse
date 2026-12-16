package api

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// SecurityMiddleware limits browser and direct API access to loopback peers
// and loopback/local Host authorities. Forwarded headers are never trusted.
func SecurityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackPeer(r.RemoteAddr) {
			writeAPIError(w, http.StatusForbidden, "remote_peer_not_allowed", "API access is limited to loopback clients")
			return
		}
		host, ok := normalizedLocalHost(r.Host)
		if !ok {
			writeAPIError(w, http.StatusBadRequest, "invalid_host", "request host is not allowed")
			return
		}
		origins := r.Header.Values("Origin")
		if len(origins) > 1 || (len(origins) == 1 && !validSameOrigin(origins[0], host)) {
			writeAPIError(w, http.StatusForbidden, "invalid_origin", "cross-origin requests are not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackPeer(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func validSameOrigin(origin, normalizedRequestHost string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(origin, "#") || strings.ToLower(u.Scheme) != "http" || u.Opaque != "" {
		return false
	}
	originHost, originPort, ok := splitLocalAuthority(u.Host)
	if !ok {
		return false
	}
	if originPort == "" {
		originPort = "80"
	}
	requestHost, requestPort, ok := splitLocalAuthority(normalizedRequestHost)
	if !ok {
		return false
	}
	if requestPort == "" {
		requestPort = "80"
	}
	return originHost == requestHost && originPort == requestPort
}

func normalizedLocalHost(raw string) (string, bool) {
	host, port, ok := splitLocalAuthority(raw)
	if !ok {
		return "", false
	}
	if port != "" {
		return net.JoinHostPort(host, port), true
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]", true
	}
	return host, true
}

// splitLocalAuthority validates a Host-style authority and returns its
// canonical loopback/local hostname and optional port. Brackets are required
// around IPv6 literals, including when no port is present.
func splitLocalAuthority(raw string) (string, string, bool) {
	if raw == "" || strings.ContainsAny(raw, "\\/\x00\r\n\t @") {
		return "", "", false
	}
	host, port, err := net.SplitHostPort(raw)
	bracketed := false
	if err != nil {
		if strings.HasPrefix(raw, "[") {
			if !strings.HasSuffix(raw, "]") {
				return "", "", false
			}
			bracketed = true
			host = raw[1 : len(raw)-1]
		} else if strings.Count(raw, ":") > 0 {
			return "", "", false
		} else {
			host = raw
		}
		port = ""
	} else {
		p, parseErr := strconv.Atoi(port)
		if parseErr != nil || p < 1 || p > 65535 || strconv.Itoa(p) != port {
			return "", "", false
		}
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() || (bracketed && ip.To4() != nil) {
			return "", "", false
		}
		host = ip.String()
	} else if bracketed {
		return "", "", false
	}
	return host, port, true
}
