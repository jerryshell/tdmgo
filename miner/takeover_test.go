package miner

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// takeoverCampaign is one campaign of the fake Twitch the takeover tests read:
// a dashboard shell and the detail object that carries its drop.
type takeoverCampaign struct {
	id       string
	name     string
	gameID   string
	gameName string
	slug     string
	ends     time.Time
	dropID   string
	dropName string
	watched  int
}

func (c takeoverCampaign) stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// shell returns the campaign as the dashboard and the inventory list it.
func (c takeoverCampaign) shell() string {
	return `{"id": "` + c.id + `", "name": "` + c.name + `", "status": "ACTIVE",
		"startAt": "` + c.stamp(time.Now().Add(-time.Hour)) + `", "endAt": "` + c.stamp(c.ends) + `",
		"game": {"id": "` + c.gameID + `", "displayName": "` + c.gameName + `", "slug": "` + c.slug + `"}}`
}

// detail returns the campaign as its detail query answers it, with the drop
// progress the account already earned.
func (c takeoverCampaign) detail() string {
	return `{"user": {"dropCampaign": {
		"id": "` + c.id + `", "name": "` + c.name + `", "status": "ACTIVE",
		"startAt": "` + c.stamp(time.Now().Add(-time.Hour)) + `", "endAt": "` + c.stamp(c.ends) + `",
		"game": {"id": "` + c.gameID + `", "displayName": "` + c.gameName + `", "slug": "` + c.slug + `"},
		"self": {"isAccountConnected": true},
		"timeBasedDrops": [{"id": "` + c.dropID + `", "name": "` + c.dropName + `",
			"startAt": "` + c.stamp(time.Now().Add(-time.Hour)) + `", "endAt": "` + c.stamp(c.ends) + `",
			"requiredMinutesWatched": 120,
			"self": {"currentMinutesWatched": ` + strconv.Itoa(c.watched) + `}}]
	}}}`
}

// TestARefreshKeepsTheChannelThatStillEarns reproduces a refresh on a busy
// account: the campaign being mined cannot stay at the top of the ranking, so a
// campaign whose game has no live channel would take it over and throw away the
// minutes already watched.
func TestARefreshKeepsTheChannelThatStillEarns(t *testing.T) {
	t.Parallel()

	now := time.Now()

	// EVE ends sooner, so the ending-soonest ranking puts it first.
	eve := takeoverCampaign{
		id: "eve", name: "Winter Nexus Drop 1", gameID: "200", gameName: "EVE Online",
		slug: "eve-online", ends: now.Add(3 * time.Hour),
		dropID: "eve-drop", dropName: "Winter Nexus Drop 1", watched: 0,
	}
	// BDO is the campaign being mined, at 107 of its 120 minutes.
	bdo := takeoverCampaign{
		id: "bdo", name: "2026 BDO Drops (Dec 9)", gameID: "100", gameName: "Black Desert",
		slug: "black-desert", ends: now.Add(8 * time.Hour),
		dropID: "bdo-drop", dropName: "2 Hour (Dec 9)", watched: 107,
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		switch text := string(body); {
		case strings.Contains(text, "Inventory"):
			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"inventory": {"dropCampaignsInProgress": [` +
				bdo.shell() + `]}}}}]`))
		case strings.Contains(text, "ViewerDropsDashboard"):
			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"dropCampaigns": [` +
				bdo.shell() + `, ` + eve.shell() + `]}}}]`))
		case strings.Contains(text, "DropCampaignDetails"):
			// One batch, in the order the inventory and the dashboard name them.
			_, _ = w.Write([]byte(`[{"data": ` + bdo.detail() + `}, {"data": ` + eve.detail() + `}]`))
		case strings.Contains(text, "DirectoryPage_Game"):
			// Only the campaign being mined has a live channel; EVE has none.
			if strings.Contains(text, "black-desert") {
				_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
					{"node": {
						"broadcaster": {"id": "1", "login": "zethiann", "displayName": "Zethiann"},
						"game": {"id": "100", "displayName": "Black Desert", "slug": "black-desert"},
						"viewersCount": 50
					}}
				]}}}}]`))

				return
			}

			_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": []}}}}]`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	held := testCampaign(bdo.id, bdo.gameName, 8*time.Hour, 120, bdo.watched)
	held.Drops[0].ID = bdo.dropID
	heldDrop := held.Drops[0]

	watched := Channel{
		ID: "1", Login: "zethiann", DisplayName: "Zethiann", Online: true, Viewers: 50,
		Game: Game{ID: bdo.gameID, Name: bdo.gameName, Slug: bdo.slug},
	}

	engine.campaign = &held
	engine.drop = &heldDrop
	engine.channel = &watched
	engine.channels = map[string]Channel{watched.ID: watched}

	if err := engine.refresh(context.Background(), client); err != nil {
		t.Fatalf("refresh() error = %v", err)
	}

	// The scenario really is the one that broke: EVE tops the ranking.
	if len(engine.ranked) == 0 || engine.ranked[0].ID != eve.id {
		t.Fatalf("ranked = %v, want %q at the top of this refresh", engine.ranked, eve.id)
	}

	campaign, drop := engine.activeCampaign()
	if campaign == nil || campaign.ID != bdo.id {
		t.Fatalf("campaign = %v, want the campaign that still has a channel", campaign)
	}

	if channel := engine.watchingChannel(); channel == nil || channel.ID != watched.ID {
		t.Fatalf("channel = %v, want the channel already being watched", channel)
	}

	if drop == nil || drop.ID != bdo.dropID || drop.CurrentMinutes != 107 {
		t.Fatalf("drop = %v, want the drop at 107 of 120 minutes", drop)
	}
}

// TestAChannelSwitchNamesTheChannelItLeaves checks the log line that explains
// a switch, so a report can tell where the minutes were going.
func TestAChannelSwitchNamesTheChannelItLeaves(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	previous := Channel{
		ID: "1", Login: "old", DisplayName: "Old Channel", Online: true,
		Game: Game{Name: "Old Game", Slug: "old-game"},
	}
	engine.channel = &previous

	next := testCampaign("next", "Next Game", time.Hour, 120, 0)
	channel := Channel{ID: "2", Login: "new", DisplayName: "New Channel", Online: true, Game: next.Game}

	engine.switchChannel(channel, next, nil)

	var named, watching bool

	for _, entry := range engine.Log().Entries(0, 0) {
		if strings.Contains(entry.Message, previous.DisplayName) && strings.Contains(entry.Message, channel.DisplayName) {
			named = true
		}

		if strings.Contains(entry.Message, "watching "+channel.DisplayName) {
			watching = true
		}
	}

	if !named {
		t.Fatalf("no log line names both %q and %q: %v", previous.DisplayName, channel.DisplayName, engine.Log().Entries(0, 0))
	}

	if !watching {
		t.Fatalf("the switch lost the line that names the channel being watched: %v", engine.Log().Entries(0, 0))
	}
}
