package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"app/miner"
)

// The views below are what the JSON API sends, and their shape is a fact the
// interface reads: a field added here is sent on every poll, and a field dropped
// here is one the page cannot draw. The tests state the fields that were
// trimmed on purpose, so putting them back is a failing test and not a slow
// page.

// TestTheChannelViewCarriesTheFieldsTheRowReads checks the game a tracked
// channel carries. The row prints the name and the hint links to the slug; the
// game's id and box art are two more fields on each of two hundred channels,
// sent every five seconds.
func TestTheChannelViewCarriesTheFieldsTheRowReads(t *testing.T) {
	t.Parallel()

	channels := []miner.Channel{{
		ID:          "channel-1",
		Login:       "login",
		DisplayName: "Display",
		Game: miner.Game{
			ID:   "game-1",
			Name: "Game",
			Slug: "game-slug",
			Box:  "https://example.test/box.jpg",
		},
		Viewers: 12,
		Online:  true,
	}}

	views := channelViews(channels, &channels[0])

	if len(views) != 1 || !views[0].Watching {
		t.Fatalf("views = %+v, want the channel marked as watched", views)
	}

	if views[0].Game.Name != "Game" || views[0].Game.Slug != "game-slug" {
		t.Fatalf("game = %+v, want the name and the slug", views[0].Game)
	}

	if views[0].Game.ID != "" || views[0].Game.Box != "" {
		t.Fatalf("game = %+v, want no id and no box art", views[0].Game)
	}

	// The caller's slice keeps its own copy: the view is not a window on it.
	if channels[0].Game.ID != "game-1" {
		t.Fatalf("the engine's channel lost its game id: %+v", channels[0].Game)
	}
}

// TestTheCampaignViewNamesItsAllowedChannels checks the allow list: the page
// prints the names as one line, so the payload carries names and not hundreds of
// channel objects.
func TestTheCampaignViewNamesItsAllowedChannels(t *testing.T) {
	t.Parallel()

	names := allowedChannelNames([]miner.Channel{
		{ID: "1", Login: "login-only"},
		{ID: "2", Login: "login", DisplayName: "Display"},
		{ID: "3"},
	})

	if len(names) != 2 || names[0] != "login-only" || names[1] != "Display" {
		t.Fatalf("names = %v, want the display name or else the login, and nothing empty", names)
	}
}

// TestTheCampaignViewSendsNoChannelObjects checks the bytes a poll carries. A
// campaign can name hundreds of channels, and the page prints them as one line:
// the answer must carry the names and none of the channel objects, which are
// heavy because each one nests its game.
func TestTheCampaignViewSendsNoChannelObjects(t *testing.T) {
	t.Parallel()

	now := time.Now()

	campaign := miner.Campaign{
		ID:       "campaign-1",
		Name:     "Campaign",
		Game:     miner.Game{Name: "Game", Slug: "game"},
		Status:   "ACTIVE",
		Linked:   true,
		StartsAt: now.Add(-time.Hour),
		EndsAt:   now.Add(time.Hour),
		AllowChannels: []miner.Channel{
			{ID: "channel-1", Login: "login", DisplayName: "Display", Game: miner.Game{Name: "Game"}},
		},
		Drops: []miner.Drop{{
			ID:              "drop-1",
			StartsAt:        now.Add(-time.Hour),
			EndsAt:          now.Add(time.Hour),
			RequiredMinutes: 60,
		}},
	}

	view := campaignView(campaign, miner.DefaultSettings(), now)

	encoded, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	if len(view.AllowedChannels) != 1 || view.AllowedChannels[0] != "Display" {
		t.Fatalf("allowed channels = %v, want the display name", view.AllowedChannels)
	}

	if strings.Contains(string(encoded), `"allow_channels":[`) {
		t.Fatalf("the answer still carries channel objects: %s", encoded)
	}

	// The engine's campaign keeps its own allow list: the view emptied a copy.
	if len(campaign.AllowChannels) != 1 {
		t.Fatalf("the caller's campaign lost its allow list: %+v", campaign.AllowChannels)
	}
}
