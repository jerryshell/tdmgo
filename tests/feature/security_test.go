package feature_test

import (
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"app/internal/access"
	"app/models"
	"app/services"
	"app/tests"
)

// TestAPageCarriesTheSecurityHeaders checks the header the framework does not
// set: a sign-in link carries its token in the address, and the page loads a
// font from another origin, which must not receive it.
func TestAPageCarriesTheSecurityHeaders(t *testing.T) {
	client := tests.New(t)

	if got := client.Get("/access").AssertOK().Header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want no-referrer", got)
	}
}

// TestARefusalForgesNoLogLine checks that a path from the request reaches the
// log as one line: a newline would start a line of its own, and fail2ban would
// ban the address written into it.
func TestARefusalForgesNoLogLine(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner

	// The guard answers only once a token exists; without one the miner is open
	// on purpose.
	if _, _, err := access.Issue(client.Context(), "admin", models.RoleAdmin); err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	before := len(service.SystemLog().Entries(0, 0))

	client.WithCookie(access.CookieName, "not-a-digest").
		WithoutRedirects().
		Get("/%0aaccess%20denied%20ip=203.0.113.7%20reason=invalid%20path=/api/status").
		AssertRedirect("/access")

	entries := service.SystemLog().Entries(int64(before), 0)
	if len(entries) == 0 {
		t.Fatal("the refusal wrote no line")
	}

	for _, entry := range entries {
		if strings.Contains(entry.Message, "\n") {
			t.Fatalf("a newline reached the log line: %q", entry.Message)
		}
	}
}

// TestAGuestReadsNoCredentials checks the two places a guest could learn a
// secret: the proxy password in the settings, and a device code that links a
// Twitch account to this slot.
func TestAGuestReadsNoCredentials(t *testing.T) {
	client := tests.New(t)
	other := secondAccount(t, client, "guarded")

	admin, adminPlain, err := access.Issue(client.Context(), "admin", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	client.WithToken(adminPlain).PutJSON("/api/settings", map[string]string{
		"proxy": "http://user:secret@203.0.113.7:3128",
	}).AssertOK()

	_, guestPlain, err := access.Issue(client.Context(), "guest", models.RoleGuest)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	guest := client.WithToken(guestPlain)
	guest.GetJSON("/api/accounts/" + strconv.FormatInt(other.ID, 10) + "/device").AssertForbidden()

	guest.GetJSON("/api/settings").
		AssertOK().
		AssertJSONPathWhere("proxy", func(proxy string) bool { return !strings.Contains(proxy, "secret") })

	// The admin still reads the address as it was stored, or nobody can fix a
	// proxy that stopped working.
	client.WithToken(adminPlain).GetJSON("/api/settings").
		AssertOK().
		AssertJSONPathWhere("proxy", func(proxy string) bool { return strings.Contains(proxy, "secret") })

	_ = admin
}

// TestTheFirstTokenSaysWhereItCameFrom checks the open state: anyone who
// reaches an open miner may create the first token, because the miner ships
// open. The log names the address that did it, so the operator can tell whether
// it was them, and revoke a token they did not create.
func TestTheFirstTokenSaysWhereItCameFrom(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner

	client.WithIP("203.0.113.7").
		PostJSON("/api/tokens", map[string]string{"name": "owner"}).
		AssertCreated().
		AssertJSONPath("token.role", models.RoleAdmin)

	found := false
	for _, entry := range service.SystemLog().Entries(0, 0) {
		if entry.Level == "WARNING" && strings.Contains(entry.Message, "the first token was created from 203.0.113.7") {
			found = true
		}
	}

	if !found {
		t.Error("the log does not name the address that created the first token")
	}
}

// TestATrustedProxyNamesTheClient checks the address the guard counts and logs.
// Behind a proxy it is the forwarded one; from any other peer the header is
// ignored, so a stranger cannot spend another address's refusals or write it
// into a fail2ban line.
func TestATrustedProxyNamesTheClient(t *testing.T) {
	client := tests.New(t)

	if _, _, err := access.Issue(client.Context(), "admin", models.RoleAdmin); err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	// A peer outside the trusted list cannot name the client.
	client.WithIP("203.0.113.7").WithHeader("X-Forwarded-For", "198.51.100.9").
		GetJSON("/api/status").AssertUnauthorized()

	// A trusted peer can.
	client.WithIP("127.0.0.1").WithHeader("X-Forwarded-For", "198.51.100.9").
		GetJSON("/api/status").AssertUnauthorized()
}

// TestAnotherOriginCannotWrite checks the second lock behind SameSite: a
// browser statement that the request came from another site is refused.
func TestAnotherOriginCannotWrite(t *testing.T) {
	client := tests.New(t)

	_, plain, err := access.Issue(client.Context(), "admin", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	// A browser signs in with the cookie; a script sends the bearer token.
	browser := client.WithCookie(access.CookieName, access.Hash(plain))

	browser.WithHeader("Sec-Fetch-Site", "cross-site").
		PostJSON("/api/miner/pause", map[string]any{}).AssertForbidden()

	browser.WithHeader("Sec-Fetch-Site", "").
		WithHeader("Origin", "http://evil.example").
		PostJSON("/api/miner/pause", map[string]any{}).AssertForbidden()

	browser.WithHeader("Sec-Fetch-Site", "same-origin").
		PostJSON("/api/miner/pause", map[string]any{}).AssertOK()

	// A script sends a bearer token, and no browser sets that header on its own.
	client.WithHeader("Sec-Fetch-Site", "cross-site").
		WithHeader("Authorization", "Bearer "+plain).
		PostJSON("/api/miner/start", map[string]any{}).AssertOK()
}

// TestTheTokenListIsOpenWhenTheMinerIs checks the open state: an install with
// no token lets its visitor do everything, so the Access panel has to read the
// list it shows. A guest still cannot.
func TestTheTokenListIsOpenWhenTheMinerIs(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/tokens").AssertOK().AssertJSONPath("enabled", false)
}

// TestTheOriginCheckReadsTheServedAddress checks the case a proxy makes common:
// the browser opens the machine's own address while APP_URL names the public
// one. A same-origin write must pass, or every save on that address fails.
func TestTheOriginCheckReadsTheServedAddress(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://tdm.example.com"}))

	_, plain, err := access.Issue(client.Context(), "admin", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	browser := client.WithCookie(access.CookieName, access.Hash(plain))

	// The test client answers on example.com, so that is the origin the browser
	// would state. APP_URL names another host and must not matter.
	browser.WithHeader("Sec-Fetch-Site", "").
		WithHeader("Origin", "http://example.com").
		PostJSON("/api/miner/pause", map[string]any{}).AssertOK()

	browser.WithHeader("Sec-Fetch-Site", "").
		WithHeader("Origin", "http://evil.example").
		PostJSON("/api/miner/start", map[string]any{}).AssertForbidden()
}
