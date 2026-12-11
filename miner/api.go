package miner

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

// Inventory is the parsed state of the account's drops.
type Inventory struct {
	Campaigns []Campaign
	// RewardImages maps the name of a reward the account was granted to that
	// reward's own image. Nothing stores it: a claim row joins it as it reads.
	RewardImages map[string]string
	// SkippedDetails counts campaigns whose detail query Twitch refused.
	SkippedDetails int
}

// FetchInventory loads the in-progress campaigns, the available campaigns, and
// the details of each campaign.
func (c *Client) FetchInventory(ctx context.Context) (Inventory, error) {
	inventoryData, err := c.GQLOne(ctx, opInventory)
	if err != nil {
		return Inventory{}, err
	}

	dashboardData, err := c.GQLOne(ctx, opCampaigns)
	if err != nil {
		return Inventory{}, err
	}

	details, skipped, err := c.fetchCampaignDetails(ctx, dashboardData, inventoryData)
	if err != nil {
		return Inventory{}, err
	}

	campaigns, rewardImages, err := parseInventory(inventoryData, dashboardData, details)
	if err != nil {
		return Inventory{}, err
	}

	return Inventory{Campaigns: campaigns, RewardImages: rewardImages, SkippedDetails: skipped}, nil
}

// ParseInventoryResponses is the pure half of FetchInventory, exported for
// tests. The reward images are left out, because only a claim row reads them.
func ParseInventoryResponses(inventory, dashboard map[string]any, details []map[string]any) ([]Campaign, error) {
	campaigns, _, err := parseInventory(inventory, dashboard, details)

	return campaigns, err
}

// fetchCampaignDetails requests the detail object of every active or upcoming
// campaign, twenty per request, and sends those requests scanWorkers at a time:
// one batch after another cost a large account sixteen round trips of about half
// a second for a single refresh. Each batch writes its own slot, so the details
// are joined in the order the batches were cut, never in the order the answers
// arrive, and one inventory names its campaigns in the same order every run.
func (c *Client) fetchCampaignDetails(ctx context.Context, dashboard, inventory map[string]any) (details []map[string]any, skipped int, err error) {
	userID := c.identity.UserID

	ids := []string{}
	seen := map[string]bool{}

	collect := func(campaigns []map[string]any) {
		for _, campaign := range campaigns {
			id, _ := campaign["id"].(string)
			if id == "" || seen[id] {
				continue
			}

			seen[id] = true
			ids = append(ids, id)
		}
	}

	collect(nestedList(inventory, "currentUser", "inventory", "dropCampaignsInProgress"))

	for _, campaign := range nestedList(dashboard, "currentUser", "dropCampaigns") {
		status, _ := campaign["status"].(string)
		if status == "ACTIVE" || status == "UPCOMING" {
			collect([]map[string]any{campaign})
		}
	}

	type batch struct {
		details []map[string]any
		skipped int
		err     error
	}

	batches := make([]batch, 0, len(ids)/gqlBatchSize+1)
	jobs := make([]func(), 0, len(ids)/gqlBatchSize+1)

	for start := 0; start < len(ids); start += gqlBatchSize {
		end := min(start+gqlBatchSize, len(ids))

		ops := make([]gqlOperation, 0, end-start)
		for _, id := range ids[start:end] {
			ops = append(ops, opCampaignDetails(userID, id))
		}

		slot := len(batches)
		batches = append(batches, batch{})

		jobs = append(jobs, func() {
			data, failures, err := c.GQLPartial(ctx, ops...)

			batches[slot] = batch{details: data, skipped: len(failures), err: err}
		})
	}

	runScanJobs(ctx, jobs)

	details = make([]map[string]any, 0, len(ids))
	for _, answer := range batches {
		details = append(details, answer.details...)
		skipped += answer.skipped

		if answer.err != nil && err == nil {
			err = answer.err
		}
	}

	if err != nil {
		return nil, skipped, err
	}

	return details, skipped, nil
}

// GameDirectory returns live channels that play the given game slug.
func (c *Client) GameDirectory(ctx context.Context, slug string, limit int) ([]Channel, error) {
	if limit <= 0 {
		limit = 30
	}

	data, err := c.GQLOne(ctx, opGameDirectory(slug, limit))
	if err != nil {
		return nil, err
	}

	game, ok := data["game"].(map[string]any)
	if !ok || game == nil {
		return nil, nil
	}

	streams, _ := nestedMap(game, "streams")
	channels := []Channel{}

	for _, edge := range listOf(streams["edges"]) {
		node, ok := edge["node"].(map[string]any)
		if !ok {
			continue
		}

		broadcaster, ok := node["broadcaster"].(map[string]any)
		if !ok || broadcaster == nil {
			continue
		}

		channels = append(channels, Channel{
			ID:          stringOr(broadcaster["id"]),
			Login:       stringOr(broadcaster["login"]),
			DisplayName: stringOr(broadcaster["displayName"]),
			Game:        parseGame(node["game"]),
			Viewers:     intOf(node["viewersCount"]),
			Online:      true,
		})
	}

	return channels, nil
}

// ChannelStream checks whether a channel is live and which game it plays.
func (c *Client) ChannelStream(ctx context.Context, login string) (Channel, error) {
	data, err := c.GQLOne(ctx, opStreamInfo(login))
	if err != nil {
		return Channel{}, err
	}

	user, ok := data["user"].(map[string]any)
	if !ok || user == nil {
		return Channel{}, errors.New("channel not found")
	}

	return channelFromUser(user), nil
}

// channelFromUser reads one VideoPlayerStreamInfoOverlayChannel answer.
func channelFromUser(user map[string]any) Channel {
	channel := Channel{
		ID:          stringOr(user["id"]),
		Login:       stringOr(user["login"]),
		DisplayName: stringOr(user["displayName"]),
		Online:      false,
	}

	if stream, ok := user["stream"].(map[string]any); ok && stream != nil {
		channel.Online = true
		channel.Viewers = intOf(stream["viewersCount"])
		channel.Game = parseGame(stream["game"])
	}

	return channel
}

// playbackToken reads the stream playback access token for a channel.
func (c *Client) playbackToken(ctx context.Context, login string) (value, signature string, err error) {
	data, err := c.GQLOne(ctx, opPlaybackToken(login))
	if err != nil {
		return "", "", err
	}

	token, ok := data["streamPlaybackAccessToken"].(map[string]any)
	if !ok || token == nil {
		return "", "", fmt.Errorf("no playback token for %s", login)
	}

	return stringOr(token["value"]), stringOr(token["signature"]), nil
}

// PlaylistURL returns the master playlist URL of a live channel, and the
// lowest quality variant URL inside it.
func (c *Client) PlaylistURL(ctx context.Context, login string) (master, variant string, err error) {
	value, signature, err := c.playbackToken(ctx, login)
	if err != nil {
		return "", "", err
	}

	master = c.usherURL + login + ".m3u8?sig=" +
		url.QueryEscape(signature) + "&token=" + url.QueryEscape(value)

	body, status, err := c.do(ctx, "GET", master, map[string]string{"Connection": "close"})
	if err != nil {
		return "", "", err
	}

	if status >= 400 {
		return "", "", fmt.Errorf("playlist request: status %d", status)
	}

	played := string(body)
	if strings.HasPrefix(strings.TrimSpace(played), "{") {
		return "", "", fmt.Errorf("playlist error: %s", truncate(body, 200))
	}

	lines := strings.Split(played, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "http") {
			return master, line, nil
		}
	}

	return master, "", errors.New("playlist has no variant")
}

// SendWatch performs the watch heartbeat for a channel: it reads the variant
// playlist and sends a HEAD request for each listed segment.
func (c *Client) SendWatch(ctx context.Context, login string) error {
	_, variant, err := c.PlaylistURL(ctx, login)
	if err != nil {
		return err
	}

	body, status, err := c.do(ctx, "GET", variant, map[string]string{"Connection": "close"})
	if err != nil {
		return err
	}

	if status >= 400 {
		return fmt.Errorf("variant request: status %d", status)
	}

	segments := 0
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "http") {
			continue
		}

		if _, status, err := c.do(ctx, "HEAD", line, nil); err != nil || status != 200 {
			if err != nil {
				return err
			}

			return fmt.Errorf("segment request: status %d", status)
		}

		segments++
	}

	if segments == 0 {
		return errors.New("variant playlist has no segments")
	}

	return nil
}

// gqlBatchSize is how many operations one GraphQL request carries. Twitch
// answers an array of operations in one POST, and twenty is the size upstream's
// own miner sends.
const gqlBatchSize = 20

// AvailableDropsMany returns the campaign IDs Twitch lists for each channel,
// which is what the available drops check matches a campaign against.
//
// It asks twenty channels per request, because the check ran once per channel
// and that was most of a refresh, and it sends those requests scanWorkers at a
// time, through the same limiter as every other call. The answer is keyed by the
// channel ID Twitch echoes back: a batch carries no order, so a channel is found
// by its own ID and never by its position.
//
// A channel Twitch refuses, or answers without an ID, is left out of the map
// instead of failing the batch, so one broken channel cannot empty a scan. A
// request that fails costs only the channels it carried: the batches beside it
// still answer, and the failed request is returned as the error. A channel
// missing from the map is not read as one that pays out nothing: the caller
// keeps it and names it in one warning line, which the engine does.
func (c *Client) AvailableDropsMany(ctx context.Context, channelIDs []string) (map[string][]string, error) {
	ids := uniqueIDs(channelIDs)
	out := make(map[string][]string, len(ids))

	var (
		mu       sync.Mutex
		failures []error
	)

	jobs := make([]func(), 0, len(ids)/gqlBatchSize+1)

	for start := 0; start < len(ids); start += gqlBatchSize {
		end := min(start+gqlBatchSize, len(ids))

		ops := make([]gqlOperation, 0, end-start)
		for _, id := range ids[start:end] {
			ops = append(ops, opAvailableDrops(id))
		}

		jobs = append(jobs, func() {
			data, _, err := c.GQLPartial(ctx, ops...)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				failures = append(failures, err)

				return
			}

			for _, entry := range data {
				channel, ok := nestedMap(entry, "channel")
				if !ok || channel == nil {
					continue
				}

				id := stringOr(channel["id"])
				if id == "" {
					continue
				}

				campaigns := []string{}
				for _, campaign := range listOf(channel["viewerDropCampaigns"]) {
					if campaignID := stringOr(campaign["id"]); campaignID != "" {
						campaigns = append(campaigns, campaignID)
					}
				}

				out[id] = campaigns
			}
		})
	}

	runScanJobs(ctx, jobs)

	return out, errors.Join(failures...)
}

// StreamsMany returns the channels behind the given logins, keyed by the login
// Twitch answers with in lowercase, so a caller matches on
// strings.ToLower(login). It asks twenty logins per request for the same reason
// AvailableDropsMany batches.
//
// A login Twitch answers with a null user is a channel that does not exist or
// one Twitch has nothing to say about, so it is left out. The channel still
// carries its Online flag, which is false while the channel is not streaming.
func (c *Client) StreamsMany(ctx context.Context, logins []string) (map[string]Channel, error) {
	wanted := uniqueIDs(logins)
	out := make(map[string]Channel, len(wanted))

	for start := 0; start < len(wanted); start += gqlBatchSize {
		end := min(start+gqlBatchSize, len(wanted))

		ops := make([]gqlOperation, 0, end-start)
		for _, login := range wanted[start:end] {
			ops = append(ops, opStreamInfo(login))
		}

		data, _, err := c.GQLPartial(ctx, ops...)
		if err != nil {
			return nil, err
		}

		for _, entry := range data {
			user, ok := nestedMap(entry, "user")
			if !ok || user == nil {
				continue
			}

			login := strings.ToLower(stringOr(user["login"]))
			if login == "" {
				continue
			}

			out[login] = channelFromUser(user)
		}
	}

	return out, nil
}

// uniqueIDs drops the empty and repeated entries of a channel or login list, so
// a batch asks Twitch about one thing once.
func uniqueIDs(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}

		seen[value] = true
		out = append(out, value)
	}

	return out
}

// CurrentDrop returns the drop Twitch is counting progress for on a channel.
// It reports ok=false when no drop is in progress.
func (c *Client) CurrentDrop(ctx context.Context, channelID string) (dropID string, minutes int, ok bool, err error) {
	data, err := c.GQLOne(ctx, opCurrentDrop(channelID))
	if err != nil {
		return "", 0, false, err
	}

	session, isMap := nestedMap(data, "currentUser", "dropCurrentSession")
	if !isMap || session == nil {
		return "", 0, false, nil
	}

	dropID = stringOr(session["dropID"])
	if dropID == "" {
		return "", 0, false, nil
	}

	return dropID, intOf(session["currentMinutesWatched"]), true, nil
}

// DeleteNotification removes an on-site notification, so Twitch stops
// reminding about a reward that was already collected.
func (c *Client) DeleteNotification(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}

	_, err := c.GQLOne(ctx, opNotificationsDelete(id))

	return err
}

// ClaimDrop claims a finished drop. It reports whether the claim succeeded.
func (c *Client) ClaimDrop(ctx context.Context, claimID string) (bool, error) {
	data, err := c.GQLOne(ctx, opClaimDrop(claimID))
	if err != nil {
		var gqlErr *GQLError
		if errors.As(err, &gqlErr) {
			// Twitch still counted the claim when it reports it already happened.
			for _, message := range gqlErr.Messages {
				if strings.Contains(message, "ALREADY_CLAIMED") {
					return true, nil
				}
			}
		}

		return false, err
	}

	claim, ok := data["claimDropRewards"].(map[string]any)
	if !ok || claim == nil {
		return false, nil
	}

	switch stringOr(claim["status"]) {
	case "ELIGIBLE_FOR_ALL", "DROP_INSTANCE_ALREADY_CLAIMED":
		return true, nil
	default:
		return false, nil
	}
}
