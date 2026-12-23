package access

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/internal/logsafe"
	"app/miner"
	"app/models"
	"app/services"
)

// Identity is who a request is, once the guard has decided.
type Identity struct {
	// Role is admin, guest, or open when access control is off.
	Role string
	// Name is the token's label, empty in the open state.
	Name string
	// TokenID lets a handler revoke the token it was called with.
	TokenID int64
}

// Open is the identity of a request that needed no token.
var Open = Identity{Role: "open"}

// RoleAdmin and RoleGuest mirror the model constants for callers that only
// import this package.
const (
	RoleAdmin = models.RoleAdmin
	RoleGuest = models.RoleGuest
)

// loginPath is where a browser without a valid token is sent.
const loginPath = "/access"

// bypass lists the paths that need no identity: the login page, the sign-out
// that clears its cookie, the health probe, and the built assets the login page
// needs. Signing out is not an operation on the miner, so a guest must reach it
// too, and a caller with no token is already signed out.
func bypass(path string) bool {
	switch path {
	case loginPath, loginPath + "/logout", "/up", "/favicon.ico", "/pickaxe.png":
		return true
	}

	return strings.HasPrefix(path, "/build/")
}

type identityKey struct{}

// SessionCookie keeps a verified token in a cookie named after its digest, so
// the plain text is never stored anywhere but the person's own copy.
func SessionCookie(r *web.Request, hash string) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    hash,
		Path:     "/",
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   r.IsSecure() || strings.HasPrefix(config.From(r).App.URL, "https://"),
		SameSite: http.SameSiteLaxMode,
	}
}

// NoteRejectedLogin counts a refused sign-in and reports whether the address
// has earned a block. The sign-in page is the other door into the miner, so it
// answers the same way the guard does: one line per refusal, a block after too
// many, and forgiveness once the same address signs in.
func NoteRejectedLogin(r *web.Request) bool {
	ip := ClientIP(r)

	if count := recordFailure(clientNetwork(r)); count > maxFailures {
		if count == maxFailures+1 {
			logLine(r, "access blocked ip=%s failures=%d", ip, count)
		}

		return true
	}

	logLine(r, "access denied ip=%s reason=invalid path=%s", ip, r.URL.Path)

	return false
}

// ForgiveLogin clears an address's count after a sign-in that worked.
func ForgiveLogin(r *web.Request) {
	forgive(clientNetwork(r))
}

// Shared is what every page knows about the caller: the role, the token's
// name, and whether access control is on at all.
func Shared(r *web.Request) map[string]any {
	who := IdentityOf(r)

	return map[string]any{
		"role":    who.Role,
		"name":    who.Name,
		"enabled": Any(r),
	}
}

// IdentityOf returns the identity the guard resolved for the request.
func IdentityOf(r *web.Request) Identity {
	if id, ok := r.Context().Value(identityKey{}).(Identity); ok {
		return id
	}

	return Open
}

// CanWrite reports whether the identity may change anything.
func CanWrite(id Identity) bool {
	return id.Role == RoleAdmin || id.Role == "open"
}

// Middleware guards every route. It resolves the caller, refuses a guest's
// writes, and sends a browser without a token to the login page. Every refusal
// writes one line to the system stream, shaped so fail2ban can read it:
//
//	access denied ip=203.0.113.7 reason=invalid path=/api/status
type Middleware struct{}

// Handle resolves the identity and decides.
func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	path := r.URL.Path
	if bypass(path) || !Any(r) {
		return next(r)
	}

	ip := ClientIP(r)

	identity, ok := resolve(r)
	if ok {
		Touch(r, identity.token)
		forgive(clientNetwork(r))

		who := Identity{Role: identity.token.Role, Name: identity.token.Name, TokenID: identity.token.ID}
		if !CanWrite(who) && !safeMethod(r.Method) {
			logLine(r, "access forbidden ip=%s reason=guest-write path=%s", ip, path)

			return refuse(r, http.StatusForbidden)
		}

		return next(withIdentity(r, who))
	}

	count := recordFailure(clientNetwork(r))
	if count > maxFailures {
		if count == maxFailures+1 {
			logLine(r, "access blocked ip=%s failures=%d", ip, count)
		}

		return refuse(r, http.StatusTooManyRequests)
	}

	reason := "missing"
	if bearer(r) != "" || r.CookieValue(CookieName) != "" {
		reason = "invalid"
	}

	logLine(r, "access denied ip=%s reason=%s path=%s", ip, reason, path)

	return refuse(r, http.StatusUnauthorized)
}

// withIdentity carries the identity down the chain in the request's context.
func withIdentity(r *web.Request, id Identity) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), identityKey{}, id))
}

func resolve(r *web.Request) (resolved, bool) {
	if token := bearer(r); token != "" {
		if found, ok := Identify(r, Hash(token)); ok {
			return resolved{token: found}, true
		}

		return resolved{}, false
	}

	if digest := r.CookieValue(CookieName); digest != "" {
		if found, ok := Identify(r, digest); ok {
			return resolved{token: found}, true
		}
	}

	return resolved{}, false
}

type resolved struct {
	token models.AccessToken
}

// bearer reads the token a script sends instead of a cookie.
func bearer(r *web.Request) string {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}

	return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
}

// refuse answers JSON for an API call and a redirect for a page.
func refuse(r *web.Request, status int) *web.Response {
	if strings.HasPrefix(r.URL.Path, "/api/") || wantsJSON(r) {
		return web.JSON(map[string]any{"message": http.StatusText(status)}).WithStatus(status)
	}

	if status == http.StatusUnauthorized {
		return web.Redirect(loginPath)
	}

	return web.Abortf(status, "%s", http.StatusText(status))
}

// safeMethod reports whether a method only reads.
func safeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func wantsJSON(r *web.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json") ||
		r.Header.Get("X-Requested-With") == "XMLHttpRequest"
}

// TrustedProxies is the list of peers whose forwarded headers are believed.
// TRUSTED_PROXIES overrides it with a comma-separated list of addresses or
// networks; the default trusts loopback and the private ranges, which covers a
// proxy on the same machine or in a container beside the miner.
//
// A peer outside the list cannot name the client: its headers are ignored, so
// it cannot write another address into the log or the refusal counter.
func TrustedProxies() []string {
	configured := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if configured != "" {
		parts := strings.Split(configured, ",")
		trusted := make([]string, 0, len(parts))
		for _, part := range parts {
			if part = strings.TrimSpace(part); part != "" {
				trusted = append(trusted, part)
			}
		}

		return trusted
	}

	return []string{"127.0.0.0/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}
}

// ClientIP returns the address to name in a log line. Behind a trusted
// reverse proxy the peer is the proxy, so the forwarded address wins.
func ClientIP(r *web.Request) string {
	peer := hostOnly(r.RemoteAddr)

	if !trustedPeer(peer) {
		return peer
	}

	// Cloudflare names the client in its own header and leaves
	// X-Forwarded-For to the proxy behind it, so it is read first. The order
	// matters: X-Real-IP holds the edge address, never the person's.
	for _, header := range []string{"CF-Connecting-IP", "X-Forwarded-For", "X-Real-IP"} {
		value := r.Header.Get(header)
		if value == "" {
			continue
		}

		first := hostOnly(strings.TrimSpace(strings.Split(value, ",")[0]))
		if net.ParseIP(first) != nil {
			return first
		}
	}

	return peer
}

// clientNetwork returns the key refusals are counted against: the address for
// IPv4, and the /64 network for IPv6, so a block covers an address rotating
// inside its own network. Log lines keep ClientIP, the exact address.
func clientNetwork(r *web.Request) string {
	ip := ClientIP(r)

	address, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}

	address = address.Unmap()
	if address.Is4() {
		return address.String()
	}

	return netip.PrefixFrom(address, 64).Masked().String()
}

func hostOnly(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}

	return host
}

// trustedPeer reports whether the peer may name the client. The framework
// parses the same list to strip the forwarded headers, so both read one
// configuration.
func trustedPeer(host string) bool {
	address, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}

	for _, entry := range TrustedProxies() {
		if entry == "*" {
			return true
		}

		if network, err := netip.ParsePrefix(entry); err == nil && network.Contains(address) {
			return true
		}

		if single, err := netip.ParseAddr(entry); err == nil && single == address {
			return true
		}
	}

	return false
}

// failures counts refusals per address or IPv6 /64 network. A burst is a
// person guessing, so the guard stops answering and leaves a line fail2ban
// can act on.
const (
	window      = 10 * time.Minute
	maxFailures = 6
)

var throttle = struct {
	sync.Mutex
	seen map[string]*attempts
}{seen: map[string]*attempts{}}

// forgive clears an address's count once it presents a valid token, so one
// mistyped paste does not count against a person who then gets it right.
func forgive(ip string) {
	throttle.Lock()
	defer throttle.Unlock()

	delete(throttle.seen, ip)
}

// forgetExpired drops the addresses whose window has passed. It runs under the
// lock recordFailure holds, so the map cannot grow with addresses that came
// once and never returned.
func forgetExpired(now time.Time) {
	if len(throttle.seen) < 1024 {
		return
	}

	for ip, entry := range throttle.seen {
		if now.Sub(entry.first) > window {
			delete(throttle.seen, ip)
		}
	}
}

type attempts struct {
	count int
	first time.Time
	last  time.Time
}

func recordFailure(ip string) int {
	throttle.Lock()
	defer throttle.Unlock()

	now := time.Now()
	forgetExpired(now)
	entry, ok := throttle.seen[ip]
	if !ok || now.Sub(entry.first) > window {
		entry = &attempts{first: now}
		throttle.seen[ip] = entry
	}

	entry.count++
	entry.last = now

	return entry.count
}

// Logger is the system stream, or nil before the miner is up.
func Logger(r *web.Request) *miner.LogBuffer {
	return services.From(r).Miner.SystemLog()
}

// logLine writes one line to the system stream. fail2ban reads these lines, so
// the shape stays stable: a verb, then key=value pairs.
func logLine(r *web.Request, format string, args ...any) {
	log := services.From(r).Miner.SystemLog()
	if log == nil {
		return
	}

	// One line per event: a newline in a path from the request would start a
	// line of its own, and fail2ban would ban the address it names.
	clean := make([]any, len(args))
	for i, arg := range args {
		if text, ok := arg.(string); ok {
			clean[i] = logsafe.Line(text)

			continue
		}

		clean[i] = arg
	}

	log.Warn(format, clean...)
}
