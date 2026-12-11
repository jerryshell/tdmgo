package miner

import "testing"

// TestTheDirectoryAsksForEveryChannelTheSiteShows guards the request the scan
// makes for a game. Twitch's own directory shows an event's category full of
// co-streams, and a request that asks for them to be left out answers "nobody
// streams this" for a category with hundreds of live channels. Upstream sends no
// such option, so this request does not either.
func TestTheDirectoryAsksForEveryChannelTheSiteShows(t *testing.T) {
	t.Parallel()

	operation := opGameDirectory("the-game-awards", 20)

	variables, ok := operation["variables"].(map[string]any)
	if !ok {
		t.Fatalf("variables = %v, want a map", operation["variables"])
	}

	if value, sent := variables["includeCostreaming"]; sent {
		t.Fatalf("the directory request sends includeCostreaming=%v, want the server's own answer", value)
	}

	options, ok := variables["options"].(map[string]any)
	if !ok {
		t.Fatalf("options = %v, want a map", variables["options"])
	}

	filters, _ := options["systemFilters"].([]string)
	if len(filters) != 1 || filters[0] != "DROPS_ENABLED" {
		t.Fatalf("systemFilters = %v, want the drops filter the site's own directory uses", options["systemFilters"])
	}
}
