package miner

import "testing"

// TestParseAuthTokenAcceptsWhatASignInLeaves checks the two other shapes a
// person can paste after signing in through the browser: the token itself, and
// the address Twitch redirects to.
func TestParseAuthTokenAcceptsWhatASignInLeaves(t *testing.T) {
	t.Parallel()

	const token = "d5k3rdrlqb4daftv8vo9d31ovustfk"

	for _, raw := range []string{
		token,
		"  " + token + "\n",
		"https://www.twitch.tv/#access_token=" + token + "&scope=chat%3Aread&state=abc",
	} {
		got, err := ParseAuthToken([]byte(raw))
		if err != nil {
			t.Fatalf("ParseAuthToken(%q) error = %v", raw, err)
		}

		if got != token {
			t.Fatalf("ParseAuthToken(%q) = %q, want the token", raw, got)
		}
	}

	for _, raw := range []string{"not-a-token", "{not json}", "https://example.com/#access_token=short"} {
		if _, err := ParseAuthToken([]byte(raw)); err == nil {
			t.Fatalf("ParseAuthToken(%q) accepted something that is not a token", raw)
		}
	}
}
