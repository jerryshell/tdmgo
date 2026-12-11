package miner

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultClientID is the Twitch Android application's client ID. The web client
// ID fails the integrity check for drop operations.
const DefaultClientID = "kd1unb4b3q4t58fwlpcbzcbnm76a8fp"

// AndroidUserAgent is the user agent the Android client sends.
const AndroidUserAgent = "Dalvik/2.1.0 (Linux; U; Android 16; SM-S911B Build/TP1A.220624.014) tv.twitch.android.app/31.8.0/3108006"

// gqlOperation is one entry of a Twitch GraphQL request body.
type gqlOperation map[string]any

// persistedQuery builds a GraphQL operation that names a server-side query by
// its SHA-256 hash.
func persistedQuery(name, sha256 string, variables map[string]any) gqlOperation {
	op := gqlOperation{
		"operationName": name,
		"extensions": map[string]any{
			"persistedQuery": map[string]any{
				"version":    1,
				"sha256Hash": sha256,
			},
		},
	}

	if variables != nil {
		op["variables"] = variables
	}

	return op
}

// Persisted query hashes.
const (
	shaInventory           = "8337eb8541b314040b0edde0c09c5c7a2783ba1960aa9edfbf3bac16d0fec404"
	shaCampaigns           = "c16bb890cc8ce7647a96ee69cd313d423a378a3dedadf630a1017cde18975feb"
	shaCampaignDetails     = "039277bf98f3130929262cc7c6efd9c141ca3749cb6dca442fc8ead9a53f77c1"
	shaClaimDrop           = "a455deea71bdc9015b78eb49f4acfbce8baa7ccbedd28e549bb025bd0f751930"
	shaPlaybackAccessToken = "ed230aa1e33e07eebb8928504583da78a5173989fadfb1ac94be06a04f3cdbe9"
	shaGameDirectory       = "86bcceb4e8b1a51256ff8eed8bd8aae4acacf80d737efe904f84f3aeadf8cafd"
	shaStreamInfo          = "198492e0857f6aedead9665c81c5a06d67b25b58034649687124083ff288597d"
	shaAvailableDrops      = "782dad0f032942260171d2d80a654f88bdd0c5a9dddc392e9bc92218a0f42d20"
	shaCurrentDrop         = "4d06b702d25d652afb9ef835d2a550031f1cf762b193523a92166f40ea3d142b"
	shaNotificationsDelete = "13d463c831f28ffe17dccf55b3148ed8b3edbbd0ebadd56352f1ff0160616816"
)

var (
	opInventory = persistedQuery("Inventory", shaInventory, map[string]any{
		"fetchRewardCampaigns": false,
	})
	opCampaigns = persistedQuery("ViewerDropsDashboard", shaCampaigns, map[string]any{
		"fetchRewardCampaigns": false,
	})
)

func opCampaignDetails(userID, campaignID string) gqlOperation {
	return persistedQuery("DropCampaignDetails", shaCampaignDetails, map[string]any{
		"channelLogin": userID,
		"dropID":       campaignID,
	})
}

func opClaimDrop(claimID string) gqlOperation {
	return persistedQuery("DropsPage_ClaimDropRewards", shaClaimDrop, map[string]any{
		"input": map[string]any{"dropInstanceID": claimID},
	})
}

func opNotificationsDelete(id string) gqlOperation {
	return persistedQuery("OnsiteNotifications_DeleteNotification", shaNotificationsDelete, map[string]any{
		"input": map[string]any{"id": id},
	})
}

func opPlaybackToken(login string) gqlOperation {
	return persistedQuery("PlaybackAccessToken", shaPlaybackAccessToken, map[string]any{
		"isLive":     true,
		"isVod":      false,
		"login":      login,
		"platform":   "web",
		"playerType": "site",
		"vodID":      "",
	})
}

func opStreamInfo(login string) gqlOperation {
	return persistedQuery("VideoPlayerStreamInfoOverlayChannel", shaStreamInfo, map[string]any{
		"channel": login,
	})
}

// opAvailableDrops asks which campaigns a channel can pay out.
func opAvailableDrops(channelID string) gqlOperation {
	return persistedQuery("DropsHighlightService_AvailableDrops", shaAvailableDrops, map[string]any{
		"channelID": channelID,
	})
}

func opCurrentDrop(channelID string) gqlOperation {
	return persistedQuery("DropCurrentSessionContext", shaCurrentDrop, map[string]any{
		"channelID":    channelID,
		"channelLogin": "",
	})
}

func opGameDirectory(slug string, limit int) gqlOperation {
	// No includeCostreaming: upstream sends none and takes the server's answer,
	// which is what the directory the person browses shows. A co-stream carries
	// the same category, and an event like The Game Awards is watched mostly
	// through co-streams: asking the server to leave them out answered "nobody
	// streams this" for a category with hundreds of live channels.
	return persistedQuery("DirectoryPage_Game", shaGameDirectory, map[string]any{
		"limit":             limit,
		"slug":              slug,
		"imageWidth":        50,
		"sortTypeIsRecency": false,
		"options": map[string]any{
			"broadcasterLanguages": []string{},
			"freeformTags":         nil,
			"includeRestricted":    []string{"SUB_ONLY_LIVE"},
			"recommendationsContext": map[string]any{
				"platform": "web",
			},
			"sort":          "RELEVANCE",
			"systemFilters": []string{"DROPS_ENABLED"},
			"tags":          []string{},
			"requestID":     "JIRA-VXP-2397",
		},
	})
}

func dir(path string) string { return filepath.Dir(path) }

func ensureDir(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return fmt.Errorf("create dir %s: %w", path, err)
	}

	return nil
}
