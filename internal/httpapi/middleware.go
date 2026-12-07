package httpapi

import (
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
)

func crossOrigin(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusForbidden, errCrossOrigin)
	}))
	return cop.Handler(next)
}

func policyFor(pattern string) api.Policy {
	if p, ok := api.Policies[pattern]; ok {
		return p
	}
	return api.DefaultPolicy
}

func policyMiddleware(mux *http.ServeMux, allowedHosts []string, ready ReadyChecks, retryAfter time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, pattern := mux.Handler(r)
		p := policyFor(pattern)

		if !p.Probe && !hostAllowed(r.Host, allowedHosts) {
			writeProblem(w, http.StatusForbidden, errHostNotAllowed)
			return
		}
		if len(p.ContentTypes) > 0 && !contentTypeAllowed(r.Header.Get("Content-Type"), p.ContentTypes) {
			writeProblem(w, http.StatusUnsupportedMediaType, errContentType)
			return
		}
		if r.ContentLength > p.MaxBodyBytes {
			writeProblem(w, http.StatusRequestEntityTooLarge, errTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, p.MaxBodyBytes)
		if p.RequiresReady {
			if _, ok := ready.run(r.Context()); !ok {
				writeUnavailable(w, retryAfter, errNotReady)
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
