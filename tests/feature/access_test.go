package feature_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/internal/access"
	"app/miner"
	"app/models"
	"app/services"
	"app/tests"
)

// TestAccessIsOpenUntilATokenExists checks the first-run contract: with no
// token stored, the miner answers everyone, which is what a local install
// expects.
func TestAccessIsOpenUntilATokenExists(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/status").AssertOK()
	client.Get("/").AssertOK()
}

// TestTheFirstTokenIsAdminAndSignsIn checks the bootstrap: the token that
// closes the miner has to be an admin token, and it keeps the browser that
// created it inside.
func TestTheFirstTokenIsAdminAndSignsIn(t *testing.T) {
	client := tests.New(t)

	// The first token may only come from the machine: an open miner on a public
	// address would otherwise hand the admin role to the first visitor.
	response := client.WithIP("127.0.0.1").
		PostJSON("/api/tokens", map[string]string{"name": "first", "role": models.RoleGuest})
	response.AssertCreated().AssertJSONPath("token.role", models.RoleAdmin)

	text, _ := response.JSON[map[string]any]()["text"].(string)
	if !strings.HasPrefix(text, "tdmgo_admin_") {
		t.Fatalf("token text = %q, want an admin token", text)
	}

	// The response carried the session cookie, so the next call is signed in.
	client.GetJSON("/api/tokens").AssertOK().AssertJSONCount("tokens", 1)
}

// TestAGuestReadsAndCannotWrite checks the role split at the boundary: reading
// is allowed, any change is refused.
func TestAGuestReadsAndCannotWrite(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, plain, err := access.Issue(ctx, "guest", models.RoleGuest)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	guest := client.WithToken(plain)

	guest.GetJSON("/api/status").AssertOK()
	guest.PostJSON("/api/miner/pause", map[string]any{}).AssertForbidden()
	guest.PostJSON("/api/accounts", map[string]string{"name": "blocked"}).AssertForbidden()
	guest.PostJSON("/api/tokens/1/regenerate", map[string]any{}).AssertForbidden()

	// Settings are a write too, which is why the interface keeps its controls
	// A token's text is a credential: the list is what an admin reads it from,
	// so a guest who could read it would sign in as an admin.
	guest.GetJSON("/api/tokens").AssertForbidden()

	// still for a guest instead of letting them fail.
	guest.PutJSON("/api/settings", map[string]string{"priority_mode": "ending_soonest"}).AssertForbidden()
}

// TestAnAdminTokenOperates checks the other half: an admin token may change
// things, including issuing more tokens.
func TestAnAdminTokenOperates(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, plain, err := access.Issue(ctx, "admin", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	admin := client.WithToken(plain)

	admin.PostJSON("/api/miner/stop", map[string]any{}).AssertOK()
	admin.PostJSON("/api/tokens", map[string]string{"name": "second", "role": models.RoleGuest}).AssertCreated()
}

// TestSigningOutForgetsTheCookie checks that the call answers, and that the
// page's cookie is cleared while the token itself keeps working.
func TestSigningOutForgetsTheCookie(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, plain, err := access.Issue(ctx, "admin", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	signed := client.WithToken(plain)

	signed.PostJSON("/access/logout", map[string]any{}).AssertOK().AssertJSONPath("ok", true)

	// The token itself survives; only the browser's copy of it is gone.
	signed.GetJSON("/api/status").AssertOK()
}

// TestAGuestCanSignOut checks that leaving is not a write: a guest holds a
// token that only reads, and signing out must still clear it.
func TestAGuestCanSignOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, plain, err := access.Issue(ctx, "guest", models.RoleGuest)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	// Leaving is not a write: a guest reaches it, while a guest's writes stay
	// refused.
	client.WithToken(plain).PostJSON("/access/logout", map[string]any{}).AssertOK()
	client.WithToken(plain).PostJSON("/api/miner/pause", map[string]any{}).AssertForbidden()
}

// TestASharedLinkFillsTheField checks that a link hands its token to the page.
// The address keeps it too, so a reload or a language switch leaves the field
// filled instead of empty.
func TestASharedLinkFillsTheField(t *testing.T) {
	client := tests.New(t)

	client.Get("/access?token=tdmgo_guest_example").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("token", "tdmgo_guest_example")
		})
}

// TestATokenCanBeRenamed checks the one field a token lets a person change: the
// label. The text and the role stay, so nothing signed in is disturbed.
func TestATokenCanBeRenamed(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	token, plain, err := access.Issue(ctx, "phone", models.RoleGuest)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	_, adminPlain, err := access.Issue(ctx, "laptop", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	admin := client.WithToken(adminPlain)
	path := "/api/tokens/" + strconv.FormatInt(token.ID, 10)

	admin.PutJSON(path, map[string]string{"name": "tablet"}).AssertOK().AssertJSONPath("name", "tablet")

	// The token itself is untouched: the text still reads, with its old role.
	client.WithToken(plain).GetJSON("/api/status").AssertOK()
}

// TestAStoredTokenCanBeReadAgain checks the reason the text is kept: an
// administrator can hand the same token out twice without minting a new one.
// The column holds ciphertext, so the database alone still signs nobody in.
func TestAStoredTokenCanBeReadAgain(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, plain, err := access.Issue(ctx, "phone", models.RoleGuest)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	_, adminPlain, err := access.Issue(ctx, "laptop", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	var listed struct {
		Tokens []struct {
			Name string `json:"name"`
			Text string `json:"text"`
		} `json:"tokens"`
	}

	body := client.WithToken(adminPlain).GetJSON("/api/tokens").AssertOK().JSON[map[string]any]()
	encoded, _ := json.Marshal(body)
	if err := json.Unmarshal(encoded, &listed); err != nil {
		t.Fatalf("decode tokens: %v", err)
	}

	found := false
	for _, token := range listed.Tokens {
		if token.Name == "phone" && token.Text == plain {
			found = true
		}
	}

	if !found {
		t.Fatal("the issued token did not come back from the list")
	}
}

// TestUnreadableTokensAreRevoked checks the rule the project chose over a
// compatibility path: a token whose text this key cannot read is dropped at
// boot, not carried along.
func TestUnreadableTokensAreRevoked(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, plain, err := access.Issue(ctx, "phone", models.RoleGuest)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	// A row with no text is what an older version left behind.
	_, err = db.Exec(ctx, "insert into access_tokens (name, role, token_hash, created_at, updated_at) values (?, ?, ?, ?, ?)",
		"old", models.RoleGuest, access.Hash("tdmgo_guest_old"), time.Now().UTC(), time.Now().UTC())
	if err != nil {
		t.Fatalf("insert old row: %v", err)
	}

	revoked, ok := access.PurgeUnreadable(ctx)
	if !ok || revoked != 2 {
		t.Fatalf("PurgeUnreadable() = %d, %v; want 2, true", revoked, ok)
	}

	// Nothing left, so the token that worked a moment ago is gone too.
	client.WithToken(plain).GetJSON("/api/status")
	if access.Any(ctx) {
		t.Fatal("tokens survived the purge")
	}
}

// TestTheSignInPageKeepsItsOwnLanguage checks the one setting a caller without
// a token can change: the language the page is drawn in. It travels in a cookie
// of its own, because a page without an identity cannot save a setting.
func TestTheSignInPageKeepsItsOwnLanguage(t *testing.T) {
	client := tests.New(t)

	client.WithCookie("tdmgo_lang", "zh-CN").Get("/access").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("language", "zh-CN")
		})

	// A code the interface does not have falls back to the shared language.
	client.WithCookie("tdmgo_lang", "klingon").Get("/access").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("language", "en")
		})
}

// TestARefusedSignInIsCounted checks the second door: a wrong token typed on
// the sign-in page writes the same line the guard writes, and a run of them is
// answered with the same block.
func TestARefusedSignInIsCounted(t *testing.T) {
	client := tests.New(t)

	if _, _, err := access.Issue(client.Context(), "admin", models.RoleAdmin); err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	// Its own address, so the block this test earns cannot outlive it and fail
	// the next one.
	attacker := client.WithIP("192.0.2.9")

	refused := 0
	blocked := false
	for attempt := 0; attempt < 8; attempt++ {
		response := attacker.PostJSON("/access", map[string]string{"token": "tdmgo_guest_wrong" + strconv.Itoa(attempt)})
		switch response.Status {
		case http.StatusUnauthorized:
			refused++
		case http.StatusTooManyRequests:
			blocked = true
		}
	}

	if refused == 0 || !blocked {
		t.Fatalf("refused = %d, blocked = %v; want both", refused, blocked)
	}

	found := false
	for _, entry := range services.From(client.Context()).Miner.SystemLog().Entries(0, 200) {
		if entry.Level == miner.LevelWarn && strings.Contains(entry.Message, "access denied ip=") && strings.Contains(entry.Message, "/access") {
			found = true
		}
	}

	if !found {
		t.Fatal("a refused sign-in left no line for fail2ban")
	}
}

// TestARefusedSignInCountsAnIPv6NetworkTogether checks the key the refusal
// counter uses: an IPv6 /64 network shares one count, so an address rotating
// inside its own allocation cannot spend a fresh allowance per address. The
// block line still names the exact address, so fail2ban bans one host.
func TestARefusedSignInCountsAnIPv6NetworkTogether(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	if _, _, err := access.Issue(ctx, "admin", models.RoleAdmin); err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	// Six refusals from one address fill the allowance.
	attacker := client.WithIP("2001:db8:1:2::1")
	for attempt := 0; attempt < 6; attempt++ {
		attacker.PostJSON("/access", map[string]string{"token": "tdmgo_guest_wrong" + strconv.Itoa(attempt)}).
			AssertStatus(http.StatusUnauthorized)
	}

	// Another address in the same /64 meets the block.
	attacker.WithIP("2001:db8:1:2:abcd::9").
		PostJSON("/access", map[string]string{"token": "tdmgo_guest_wrong"}).
		AssertStatus(http.StatusTooManyRequests)

	found := false
	for _, entry := range services.From(ctx).Miner.SystemLog().Entries(0, 200) {
		if entry.Level == miner.LevelWarn && strings.Contains(entry.Message, "access blocked ip=2001:db8:1:2:abcd::9 ") {
			found = true
		}
	}

	if !found {
		t.Fatal("the block line does not name the exact address fail2ban must ban")
	}

	// Another /64 keeps its own count.
	client.WithIP("2001:db8:1:3::1").
		PostJSON("/access", map[string]string{"token": "tdmgo_guest_wrong"}).
		AssertStatus(http.StatusUnauthorized)
}

// TestARejectedTokenIsRefusedAndLogged checks that a wrong token answers 401
// and leaves one line in the system stream, which is what fail2ban reads.
func TestARejectedTokenIsRefusedAndLogged(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	if _, _, err := access.Issue(ctx, "admin", models.RoleAdmin); err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	client.WithToken("tdmgo_guest_wrong").GetJSON("/api/status").AssertStatus(401)

	found := false
	for _, entry := range services.From(ctx).Miner.SystemLog().Entries(0, 100) {
		if entry.Level == miner.LevelWarn && strings.Contains(entry.Message, "access denied ip=") {
			found = true
		}
	}

	if !found {
		t.Fatal("the refusal left no access denied line in the system stream")
	}
}

// TestTheResetCommandOpensTheMinerAgain guards the way back in when every
// copy of a token's text is lost. Deleting the tokens opens the miner to
// anyone who can reach it, the command says how many it deleted, and the guard
// reads the table on each request, so no restart stands between the command
// and the open miner.
func TestTheResetCommandOpensTheMinerAgain(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, plain, err := access.Issue(ctx, "lost", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	client.WithToken(plain).GetJSON("/api/status").AssertOK()
	client.GetJSON("/api/status").AssertUnauthorized()

	output := client.Command("access:reset").AssertSuccessful().Stdout

	if !strings.Contains(output, "Deleted 1 access token") {
		t.Errorf("the command does not report the count it deleted:\n%s", output)
	}

	if !strings.Contains(output, "open") {
		t.Errorf("the command does not say the miner is open again:\n%s", output)
	}

	// No restart: the next request reads the empty table and is let in.
	client.GetJSON("/api/status").AssertOK()
	client.Get("/").AssertOK()
}

// TestTwoTokensCreatedAtOnceMakeOneFirst guards the bootstrap. A creation
// decided "this is the first token" from a read of its own, so two creations on
// an open miner were both the first: both were forced to admin, both were told
// they had closed an open miner, and the caller that asked for a guest token
// was handed an admin one.
func TestTwoTokensCreatedAtOnceMakeOneFirst(t *testing.T) {
	client := tests.New(t)

	for round := range 15 {
		firsts := make([]bool, 2)
		texts := make([]string, 2)

		var wg sync.WaitGroup

		wg.Add(2)

		for index := range 2 {
			go func() {
				defer wg.Done()

				_, texts[index], firsts[index], _ = access.IssueFirst(
					db.Concurrent(client.Context()), "at once", models.RoleGuest)
			}()
		}

		wg.Wait()

		bootstraps := 0

		for _, first := range firsts {
			if first {
				bootstraps++
			}
		}

		if bootstraps != 1 {
			t.Fatalf("round %d: %d of 2 creations were answered as the first token, want 1", round, bootstraps)
		}

		// The one that was not first gets the role it asked for, not admin.
		for index, first := range firsts {
			if !first && !strings.HasPrefix(texts[index], "tdmgo_guest_") {
				t.Fatalf("round %d: creation %d asked for a guest token and got %q", round, index, texts[index])
			}
		}

		for _, token := range accessTokens(t, client) {
			if err := access.Revoke(client.Context(), token); err != nil {
				t.Fatalf("round %d: Revoke(%d) error = %v", round, token, err)
			}
		}
	}
}

// TestATokenCanBeRegenerated checks what regenerating a token is for: a copy of
// the text went somewhere it should not work any more, and the row a person
// named keeps its name, its role and its ID.
func TestATokenCanBeRegenerated(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	token, plain, err := access.Issue(ctx, "phone", models.RoleGuest)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	_, adminPlain, err := access.Issue(ctx, "laptop", models.RoleAdmin)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	client.WithToken(plain).GetJSON("/api/status").AssertOK()

	path := "/api/tokens/" + strconv.FormatInt(token.ID, 10) + "/regenerate"
	body := client.WithToken(adminPlain).PostJSON(path, map[string]any{}).AssertOK().JSON[map[string]any]()

	fresh, _ := body["text"].(string)
	if fresh == "" || fresh == plain {
		t.Fatalf("text = %q, want a new one", fresh)
	}

	if !strings.HasPrefix(fresh, "tdmgo_guest_") {
		t.Fatalf("text = %q, want the role the row already had", fresh)
	}

	row, _ := body["token"].(map[string]any)
	if row["name"] != "phone" || row["role"] != models.RoleGuest {
		t.Fatalf("token = %v, want the name and role it had", row)
	}

	if id, _ := row["id"].(float64); int64(id) != token.ID {
		t.Fatalf("token id = %v, want %d", row["id"], token.ID)
	}

	// The old text is a dead credential from the moment the write lands.
	client.WithToken(plain).GetJSON("/api/status").AssertUnauthorized()
	client.WithToken(fresh).GetJSON("/api/status").AssertOK()

	// One row, the same one: a rotation replaces a text, it does not mint a
	// token beside the old one.
	stored, err := access.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(stored) != 2 {
		t.Fatalf("List() holds %d tokens, want 2", len(stored))
	}

	for _, kept := range stored {
		if kept.ID == token.ID && (kept.Name != "phone" || kept.Role != models.RoleGuest) {
			t.Fatalf("the row came back as %q with role %s", kept.Name, kept.Role)
		}
	}
}

// TestRotatingYourOwnTokenKeepsYouSignedIn checks the browser that replaced the
// text of the token it is signed in with. Its cookie holds the digest the write
// replaced, so without the new one the next click would land on the sign-in
// page.
func TestRotatingYourOwnTokenKeepsYouSignedIn(t *testing.T) {
	client := tests.New(t)

	// The first token signs its creator in, so this browser holds the cookie of
	// the token it is about to replace.
	created := client.WithIP("127.0.0.1").
		PostJSON("/api/tokens", map[string]string{"name": "laptop", "role": models.RoleAdmin})
	created.AssertCreated()

	row, _ := created.JSON[map[string]any]()["token"].(map[string]any)
	id, _ := row["id"].(float64)

	client.PostJSON("/api/tokens/"+strconv.FormatInt(int64(id), 10)+"/regenerate", map[string]any{}).AssertOK()

	client.GetJSON("/api/status").AssertOK()
	client.GetJSON("/api/tokens").AssertOK().AssertJSONCount("tokens", 1)
}

// accessTokens returns the stored token IDs, so a round starts from an open
// miner again.
func accessTokens(t *testing.T, client *laraveltest.Client) []int64 {
	t.Helper()

	tokens, err := access.List(client.Context())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	ids := make([]int64, 0, len(tokens))

	for _, token := range tokens {
		ids = append(ids, token.ID)
	}

	return ids
}
