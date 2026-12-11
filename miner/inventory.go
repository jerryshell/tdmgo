package miner

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed testdata
var fixtures embed.FS

var dimensionsPattern = regexp.MustCompile(`(?i)-\d+x\d+(\.(?:jpg|png|gif))$`)

// parseInventory turns the Inventory and ViewerDropsDashboard responses, plus
// one DropCampaignDetails response per campaign, into campaigns, and returns the
// images of the rewards they have already granted.
//
// The inventory response carries the progress of in-progress campaigns while
// the dashboard response lists the campaign shells; details fill in the rest.
func parseInventory(
	inventory map[string]any,
	dashboard map[string]any,
	details []map[string]any,
) ([]Campaign, map[string]string, error) {
	claimed, rewardImages := claimedBenefits(inventory)

	merged := map[string]map[string]any{}

	for _, campaign := range nestedList(inventory, "currentUser", "inventory", "dropCampaignsInProgress") {
		if id, ok := campaign["id"].(string); ok {
			merged[id] = campaign
		}
	}

	for _, campaign := range nestedList(dashboard, "currentUser", "dropCampaigns") {
		id, _ := campaign["id"].(string)
		status, _ := campaign["status"].(string)
		if status != "ACTIVE" && status != "UPCOMING" {
			continue
		}

		merged[id] = mergeMaps(merged[id], campaign)
	}

	for _, detail := range details {
		campaign, ok := nestedMap(detail, "user", "dropCampaign")
		if !ok {
			continue
		}

		id, _ := campaign["id"].(string)
		merged[id] = mergeMaps(merged[id], campaign)
	}

	campaigns := make([]Campaign, 0, len(merged))
	for _, raw := range merged {
		if game, ok := raw["game"].(map[string]any); !ok || game == nil {
			continue
		}

		campaign, err := parseCampaign(raw, claimed)
		if err != nil {
			return nil, nil, err
		}

		campaigns = append(campaigns, campaign)
	}

	return orderCampaigns(campaigns, time.Now()), rewardImages, nil
}

// orderCampaigns puts the inventory in the order the pages and the previews
// read: the campaigns that run now first, then the one that ends first.
//
// Ties are real, not theoretical: Twitch ends many campaigns at the same minute,
// and this list is built from a map, whose iteration order is the runtime's. A
// tie broken by nothing would move those rows between two polls, and the
// dashboard's preview of three would name a different three. The campaign ID
// breaks it, as it does in the ranking, which makes the order total and the
// answer the same for the same inventory.
func orderCampaigns(campaigns []Campaign, now time.Time) []Campaign {
	sort.Slice(campaigns, func(i, j int) bool {
		left, right := campaigns[i], campaigns[j]

		if left.Active(now) != right.Active(now) {
			return left.Active(now)
		}

		if !left.EndsAt.Equal(right.EndsAt) {
			return left.EndsAt.Before(right.EndsAt)
		}

		return left.ID < right.ID
	})

	return campaigns
}

// claimedBenefits reads the rewards the account has been granted twice in one
// pass: the benefit IDs mapped to the time they were awarded, which decides
// whether a drop is claimed, and the reward names mapped to their own image,
// which a claim row joins at read time.
func claimedBenefits(inventory map[string]any) (map[string]time.Time, map[string]string) {
	claimed := map[string]time.Time{}
	images := map[string]string{}

	for _, benefit := range nestedList(inventory, "currentUser", "inventory", "gameEventDrops") {
		id, _ := benefit["id"].(string)

		// A reward held but not yet awarded has no time, so it says nothing about
		// a drop; its image is still the one its claim row will wear.
		if name, image := stringOr(benefit["name"]), stringOr(benefit["imageURL"]); name != "" && image != "" {
			images[name] = image
		}

		awarded, _ := benefit["lastAwardedAt"].(string)

		stamp, err := parseTimestamp(awarded)
		if err != nil {
			continue
		}

		claimed[id] = stamp
	}

	return claimed, images
}

func parseCampaign(raw map[string]any, claimed map[string]time.Time) (Campaign, error) {
	id, _ := raw["id"].(string)
	name, _ := raw["name"].(string)

	game := parseGame(raw["game"])

	startsAt, err := parseTimestamp(stringOr(raw["startAt"]))
	if err != nil {
		return Campaign{}, fmt.Errorf("campaign %s startAt: %w", id, err)
	}

	endsAt, err := parseTimestamp(stringOr(raw["endAt"]))
	if err != nil {
		return Campaign{}, fmt.Errorf("campaign %s endAt: %w", id, err)
	}

	self, _ := raw["self"].(map[string]any)
	linked, _ := self["isAccountConnected"].(bool)

	campaign := Campaign{
		ID:            id,
		Name:          name,
		Game:          game,
		Status:        stringOr(raw["status"]),
		StartsAt:      startsAt,
		EndsAt:        endsAt,
		Linked:        linked,
		LinkURL:       stringOr(raw["accountLinkURL"]),
		AllowChannels: parseAllowChannels(raw["allow"]),
	}

	for _, rawDrop := range listOf(raw["timeBasedDrops"]) {
		drop, err := parseDrop(campaign, rawDrop, claimed)
		if err != nil {
			return Campaign{}, err
		}

		campaign.Drops = append(campaign.Drops, drop)

		for _, benefit := range drop.Benefits {
			if benefit.Type == "BADGE" || benefit.Type == "EMOTE" {
				campaign.HasBadgeOrEmote = true
			}
		}
	}

	orderDrops(campaign.Drops)

	return campaign, nil
}

// orderDrops lists a campaign's drops by the minutes they need, so the card, the
// inventory list and the API read one order whatever order the merge of the
// inventory and the details produced.
//
// Twitch sends them unsorted: a captured answer lists 120, 150, 180, 210, 240,
// 270, 300, 30, 60, 90 minutes, which reads arbitrary beside the minutes it
// prints. The drop ID breaks a tie, so the same inventory always names its drops
// in one order, as the ranking breaks its own ties by campaign ID. Nothing reads
// the position: the earnable drop is the one with the fewest minutes left, and a
// precondition is named by its ID.
func orderDrops(drops []Drop) {
	sort.Slice(drops, func(i, j int) bool {
		if drops[i].RequiredMinutes != drops[j].RequiredMinutes {
			return drops[i].RequiredMinutes < drops[j].RequiredMinutes
		}

		return drops[i].ID < drops[j].ID
	})
}

func parseDrop(campaign Campaign, raw map[string]any, claimed map[string]time.Time) (Drop, error) {
	id, _ := raw["id"].(string)
	name, _ := raw["name"].(string)

	startsAt, err := parseTimestamp(stringOr(raw["startAt"]))
	if err != nil {
		return Drop{}, fmt.Errorf("drop %s startAt: %w", id, err)
	}

	endsAt, err := parseTimestamp(stringOr(raw["endAt"]))
	if err != nil {
		return Drop{}, fmt.Errorf("drop %s endAt: %w", id, err)
	}

	drop := Drop{
		ID:              id,
		Name:            name,
		CampaignID:      campaign.ID,
		Game:            campaign.Game.Name,
		StartsAt:        startsAt,
		EndsAt:          endsAt,
		RequiredMinutes: intOf(raw["requiredMinutesWatched"]),
		Benefits:        parseBenefits(raw["benefitEdges"]),
	}

	if self, ok := raw["self"].(map[string]any); ok {
		drop.ClaimID = stringOr(self["dropInstanceID"])
		drop.Claimed, _ = self["isClaimed"].(bool)
		drop.CurrentMinutes = intOf(self["currentMinutesWatched"])
	} else if awardedWithin(drop, claimed) {
		// Without a self edge, a benefit awarded while the drop was active
		// means the drop is claimed.
		drop.Claimed = true
	}

	if drop.Claimed {
		drop.CurrentMinutes = drop.RequiredMinutes
	}

	for _, pre := range listOf(raw["preconditionDrops"]) {
		if preID, ok := pre["id"].(string); ok {
			drop.PreconditionIDs = append(drop.PreconditionIDs, preID)
		}
	}

	return drop, nil
}

func awardedWithin(drop Drop, claimed map[string]time.Time) bool {
	if len(drop.Benefits) == 0 {
		return false
	}

	awarded := false
	for _, benefit := range drop.Benefits {
		stamp, ok := claimed[benefit.ID]
		if !ok {
			return false
		}

		if stamp.Before(drop.StartsAt) || !stamp.Before(drop.EndsAt) {
			return false
		}

		awarded = true
	}

	return awarded
}

func parseBenefits(raw any) []Benefit {
	benefits := []Benefit{}

	for _, edge := range listOf(raw) {
		benefit, ok := edge["benefit"].(map[string]any)
		if !ok {
			continue
		}

		benefits = append(benefits, Benefit{
			ID:       stringOr(benefit["id"]),
			Name:     stringOr(benefit["name"]),
			Type:     stringOr(benefit["distributionType"]),
			ImageURL: stringOr(benefit["imageAssetURL"]),
		})
	}

	return benefits
}

func parseGame(raw any) Game {
	data, ok := raw.(map[string]any)
	if !ok {
		return Game{}
	}

	return Game{
		ID:   stringOr(data["id"]),
		Name: stringOr(data["displayName"]),
		Slug: stringOr(data["slug"]),
		Box:  removeDimensions(stringOr(data["boxArtURL"])),
	}
}

func parseAllowChannels(raw any) []Channel {
	allow, ok := raw.(map[string]any)
	if !ok {
		return nil
	}

	if enabled, ok := allow["isEnabled"].(bool); ok && !enabled {
		return nil
	}

	channels := []Channel{}

	for _, data := range listOf(allow["channels"]) {
		// Two queries describe an allow list and they name a channel
		// differently: the campaign details answer carries displayName and
		// name, the inventory answer carries name and url. Reading one spelling
		// left every channel of the second kind blank.
		login := stringOr(data["name"])
		if login == "" {
			login = stringOr(data["login"])
		}

		if login == "" {
			continue
		}

		display := stringOr(data["displayName"])
		if display == "" {
			display = login
		}

		channels = append(channels, Channel{
			ID:          stringOr(data["id"]),
			Login:       login,
			DisplayName: display,
			ACL:         true,
		})
	}

	return channels
}

func removeDimensions(url string) string {
	return dimensionsPattern.ReplaceAllString(url, "$1")
}

func parseTimestamp(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}

	stamp, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse %q: %w", value, err)
	}

	return stamp.UTC(), nil
}

// mergeMaps returns base with every value of extra filled in, recursively for
// nested objects. Base values win, as in the Python implementation.
func mergeMaps(base, extra map[string]any) map[string]any {
	if base == nil {
		return extra
	}

	for key, value := range extra {
		existing, ok := base[key]
		if !ok {
			base[key] = value
			continue
		}

		baseMap, baseOK := existing.(map[string]any)
		extraMap, extraOK := value.(map[string]any)
		if baseOK && extraOK {
			base[key] = mergeMaps(baseMap, extraMap)
		}
	}

	return base
}

func nestedMap(raw map[string]any, path ...string) (map[string]any, bool) {
	current := raw

	for _, key := range path {
		next, ok := current[key].(map[string]any)
		if !ok {
			return nil, false
		}

		current = next
	}

	return current, true
}

func nestedList(raw map[string]any, path ...string) []map[string]any {
	parent, ok := nestedMap(raw, path[:len(path)-1]...)
	if !ok {
		return nil
	}

	return listOf(parent[path[len(path)-1]])
}

func listOf(raw any) []map[string]any {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}

	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if object, ok := item.(map[string]any); ok {
			out = append(out, object)
		}
	}

	return out
}

func stringOr(raw any) string {
	switch value := raw.(type) {
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case json.Number:
		return value.String()
	default:
		return ""
	}
}

func intOf(raw any) int {
	switch value := raw.(type) {
	case float64:
		return int(value)
	case json.Number:
		number, _ := value.Int64()
		return int(number)
	case int:
		return value
	case string:
		number, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return 0
		}

		return number
	default:
		return 0
	}
}
