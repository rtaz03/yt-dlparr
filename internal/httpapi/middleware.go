package httpapi

import (
	"context"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rtaz03/yt-dlparr/internal/httpapi/api"
	"github.com/rtaz03/yt-dlparr/internal/jobs"
	"github.com/rtaz03/yt-dlparr/internal/logattr"
)

const noncePlaceholder = "CSP_NONCE"

const (
	refusedHost        = "host"
	refusedCrossOrigin = "cross-origin"
	refusedUser        = "user"
)

const (
	userUntrustedPeer = "untrusted_peer"
	userMissing       = "missing"
	userMultiple      = "multiple"
	userInvalid       = "invalid"
)

const (
	maxUserBytes = 256
	staticRoute  = "/"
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

type identity struct {
	header  string
	proxies *TrustedProxies
}

func (id identity) on() bool { return id.header != "" }

func exempt(p api.Policy, pattern string) bool {
	return p.Probe || pattern == staticRoute
}

func (id identity) user(r *http.Request) (user, refusal string) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !id.proxies.Contains(peer.Addr().Unmap()) {
		return "", userUntrustedPeer
	}
	var values []string
	for name, vs := range r.Header {
		if strings.EqualFold(name, id.header) {
			values = append(values, vs...)
		}
	}
	switch {
	case len(values) == 0 || len(values) == 1 && values[0] == "":
		return "", userMissing
	case len(values) > 1 || strings.Contains(values[0], ","):
		return "", userMultiple
	case !validUser(values[0]):
		return "", userInvalid
	}
	return values[0], ""
}

func validUser(v string) bool {
	if len(v) > maxUserBytes || !utf8.ValidString(v) || strings.HasPrefix(v, " ") || strings.HasSuffix(v, " ") {
		return false
	}
	for _, c := range v {
		if !unicode.IsPrint(c) {
			return false
		}
	}
	return true
}

func peerIP(remoteAddr string) string {
	if ap, err := netip.ParseAddrPort(remoteAddr); err == nil {
		return ap.Addr().Unmap().String()
	}
	return capHost(remoteAddr)
}

func (id identity) admit(w http.ResponseWriter, r *http.Request, p api.Policy, pattern string, log *slog.Logger) (v jobs.Viewer, known, ok bool) {
	if !id.on() {
		return jobs.Anyone, true, true
	}
	if exempt(p, pattern) {
		return jobs.Viewer{}, false, true
	}
	user, refusal := id.user(r)
	if refusal != "" {
		log.WarnContext(r.Context(), "request refused", slog.String(logattr.Reason, refusedUser),
			slog.String(logattr.Peer, peerIP(r.RemoteAddr)), slog.String(logattr.Detail, refusal))
		writeProblem(w, r, http.StatusForbidden, errSignInRequired)
		return jobs.Viewer{}, false, false
	}
	if holder := userHolderFrom(r.Context()); holder != nil {
		holder.user = user
	}
	return jobs.Viewer{User: user}, true, true
}

type viewerKey struct{}

func viewerFrom(ctx context.Context) (jobs.Viewer, error) {
	v, ok := ctx.Value(viewerKey{}).(jobs.Viewer)
	if !ok {
		return jobs.Viewer{}, errNoViewer
	}
	return v, nil
}

func policyMiddleware(mux *http.ServeMux, allowedHosts []string, id identity, ready ReadyChecks, retryAfter time.Duration, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		p := policyFor(pattern)

		if !p.Probe && !hostAllowed(r.Host, allowedHosts) {
			log.WarnContext(r.Context(), "request refused", slog.String(logattr.Reason, refusedHost), slog.String(logattr.Host, capHost(r.Host)))
			writeProblem(w, r, http.StatusForbidden, errHostNotAllowed)
			return
		}
		v, known, ok := id.admit(w, r, p, pattern, log)
		if !ok {
			return
		}
		if known {
			r = r.WithContext(context.WithValue(r.Context(), viewerKey{}, v))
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
