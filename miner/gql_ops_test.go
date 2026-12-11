package miner

import "testing"

// TestTheDirectoryAsksForEveryChannelTheSiteShows guards the request the scan
// makes for a game. Twitch's own directory shows an event's category full of
// co-streams, and a request that asks for them to be left out answers "nobody
// streams this" for a category with hundreds of live channels. The persisted
// query declares the variable required, so it is always sent, and always true.
func TestTheDirectoryAsksForEveryChannelTheSiteShows(t *testing.T) {
	t.Parallel()

	operation := opGameDirectory("the-game-awards", 20)

	variables, ok := operation["variables"].(map[string]any)
	if !ok {
		t.Fatalf("variables = %v, want a map", operation["variables"])
	}

	// The persisted query declares this required: leaving it out fails every
	// directory call, which is what a deploy taught once.
	value, sent := variables["includeCostreaming"]
	if !sent || value != true {
		t.Fatalf("includeCostreaming = %v (sent: %v), want true on every call", value, sent)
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
