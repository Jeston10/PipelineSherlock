package http

import (
	"net/http"
	"strings"
)

// Security-header values. These harden API responses: nosniff stops MIME
// sniffing, DENY/frame-ancestors block framing (clickjacking), a locked-down
// CSP suits a JSON API that renders no HTML of its own, and no-referrer avoids
// leaking URLs. HSTS is advertised only when explicitly enabled, since it must
// not be sent over plain HTTP; TLS terminates at the ingress (see
// docs/architecture.md), so the deployment opts in once it is served over HTTPS.
const (
	hstsValue           = "max-age=63072000; includeSubDomains"
	cspValue            = "default-src 'none'; frame-ancestors 'none'"
	referrerPolicyValue = "no-referrer"
	corsMaxAgeSeconds   = "600"
	corsAllowMethods    = "GET, POST, OPTIONS"
	corsAllowHeaders    = "Authorization, Content-Type, X-Request-ID"
)

// securityHeadersMiddleware sets hardening headers on every response. hsts
// controls whether Strict-Transport-Security is advertised (enable only when
// the service is reached over HTTPS).
func securityHeadersMiddleware(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", referrerPolicyValue)
			h.Set("Content-Security-Policy", cspValue)
			if hsts {
				h.Set("Strict-Transport-Security", hstsValue)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// corsMiddleware applies a strict, origin-allow-list CORS policy for browser
// clients (the dashboard). A request whose Origin is on the allow-list receives
// the matching Access-Control-* headers, and a cross-origin preflight (OPTIONS
// with Access-Control-Request-Method) is answered here before auth or routing.
// Requests with no Origin (same-origin or non-browser) and cross-origin requests
// from disallowed origins pass through without CORS headers, so the browser
// blocks the disallowed ones. Vary: Origin is always set so a shared cache never
// serves an allowed-origin response to a different origin.
func corsMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if o = strings.TrimSpace(o); o != "" {
			allowed[o] = true
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")
			if origin != "" && allowed[origin] {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Allow-Methods", corsAllowMethods)
				h.Set("Access-Control-Allow-Headers", corsAllowHeaders)
				h.Set("Access-Control-Max-Age", corsMaxAgeSeconds)
			}
			// Answer a preflight here, before auth/routing. A preflight from a
			// disallowed origin still gets 204 but without the allow headers, so the
			// browser denies the real request.
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
