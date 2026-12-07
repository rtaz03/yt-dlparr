package httpapi

import (
	"log/slog"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const noncePlaceholder = "CSP_NONCE"

const (
	refusedHost        = "host"
	refusedCrossOrigin = "cross-origin"
)

func cspWithStyles(styleSrc string) string {
	return "default-src 'none'; script-src 'self'; style-src " + styleSrc + "; img-src 'self' data:; font-src 'self'; " +
		"connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"
}

var contentSecurityPolicy = cspWithStyles("'self'")

func pagePolicy(nonce string) string {
	return cspWithStyles("'self' 'nonce-" + nonce + "'")
}

var securityHeaders = [][2]string{
	{"Content-Security-Policy", contentSecurityPolicy},
	{"X-Content-Type-Options", "nosniff"},
	{"Referrer-Policy", "no-referrer"},
	{"X-Frame-Options", "DENY"},
	{"Cross-Origin-Opener-Policy", "same-origin"},
	{"Cross-Origin-Resource-Policy", "same-origin"},
	{"Permissions-Policy", "accelerometer=(), browsing-topics=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), " +
		"hid=(), magnetometer=(), microphone=(), midi=(), payment=(), serial=(), usb=()"},
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for _, kv := range securityHeaders {
			h.Set(kv[0], kv[1])
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func crossOrigin(next http.Handler, log *slog.Logger) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.WarnContext(r.Context(), "request refused", slog.String(logattr.Reason, refusedCrossOrigin))
		writeProblem(w, r, http.StatusForbidden, errCrossOrigin)
	}))
	return cop.Handler(next)
}

const maxLoggedHostBytes = 255

func capHost(host string) string {
	if len(host) <= maxLoggedHostBytes {
		return host
	}
	cut := maxLoggedHostBytes
	for cut > 0 && !utf8.RuneStart(host[cut]) {
		cut--
	}
	return host[:cut]
}

func policyFor(pattern string) api.Policy {
	if p, ok := api.Policies[pattern]; ok {
		return p
	}
	return api.DefaultPolicy
}

func policyMiddleware(mux *http.ServeMux, allowedHosts []string, ready ReadyChecks, retryAfter time.Duration, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		p := policyFor(pattern)

		if !p.Probe && !hostAllowed(r.Host, allowedHosts) {
			log.WarnContext(r.Context(), "request refused", slog.String(logattr.Reason, refusedHost), slog.String(logattr.Host, capHost(r.Host)))
			writeProblem(w, r, http.StatusForbidden, errHostNotAllowed)
			return
		}
		if len(p.ContentTypes) > 0 && !contentTypeAllowed(r.Header.Get("Content-Type"), p.ContentTypes) {
			writeProblem(w, r, http.StatusUnsupportedMediaType, errContentType)
			return
		}
		if r.ContentLength > p.MaxBodyBytes {
			writeProblem(w, r, http.StatusRequestEntityTooLarge, errTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, p.MaxBodyBytes)
		if p.RequiresReady {
			if _, ok := ready.run(r.Context()); !ok {
				writeUnavailable(w, r, retryAfter, errNotReady)
				return
			}
		}
		if p.Streaming {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		}
		mux.ServeHTTP(w, r)
	})
}

func contentTypeAllowed(header string, allowed []string) bool {
	mt, _, err := mime.ParseMediaType(header)
	return err == nil && slices.Contains(allowed, mt)
}

const anyHost = "*"

func hostAllowed(host string, allowed []string) bool {
	if slices.Contains(allowed, anyHost) {
		return true
	}
	host = strings.ToLower(host)
	bare := hostOnly(host)
	for _, a := range allowed {
		if a == host || (!hasPort(a) && hostOnly(a) == bare) {
			return true
		}
	}
	return false
}

func hasPort(h string) bool {
	if strings.HasPrefix(h, "[") {
		return strings.Contains(h, "]:")
	}
	return strings.Contains(h, ":")
}

func hostOnly(h string) string {
	if hasPort(h) {
		if host, _, err := net.SplitHostPort(h); err == nil {
			return host
		}
	}
	return strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
}
