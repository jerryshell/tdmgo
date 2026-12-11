package miner

import (
	"math"
	"strings"
	"time"
)

// Game is the Twitch game a campaign belongs to.
type Game struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	Box  string `json:"box_art_url"`
}

// specialGameIDs are the games whose drops can be earned in any channel, not
// only in a channel streaming that game. Upstream calls these special games.
var specialGameIDs = map[string]bool{
	"509663": true,
	"509672": true,
}

// IsSpecial reports whether the game's drops can be earned in any channel.
func (g Game) IsSpecial() bool {
	return specialGameIDs[g.ID]
}

// Benefit is one in-game reward of a drop.
type Benefit struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	ImageURL string `json:"image_url"`
}

// Benefit types Twitch delivers.
const (
	BenefitBadge = "BADGE"
	BenefitEmote = "EMOTE"
)

// IsBadgeOrEmote reports whether the benefit is a badge or an emote.
func (b Benefit) IsBadgeOrEmote() bool {
	return b.Type == BenefitBadge || b.Type == BenefitEmote
}

// claimWindow is how long Twitch keeps a finished drop claimable after the
// campaign ends.
const claimWindow = 24 * time.Hour

// MaxExtraMinutes caps how far past its required minutes a drop may run before
// the engine gives up on it. Past the limit Twitch is not counting the channel,
// so the minutes never arrive.
const MaxExtraMinutes = 15

// Drop is one timed reward inside a campaign.
type Drop struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	CampaignID      string    `json:"campaign_id"`
	Game            string    `json:"game"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	RequiredMinutes int       `json:"required_minutes"`
	CurrentMinutes  int       `json:"current_minutes"`
	ClaimID         string    `json:"-"`
	Claimed         bool      `json:"claimed"`
	Benefits        []Benefit `json:"benefits"`
	PreconditionIDs []string  `json:"-"`
	// OverrunMinutes counts the heartbeats that ran past RequiredMinutes
	// without Twitch confirming the drop.
	OverrunMinutes int `json:"-"`
}

// RewardSeparator joins the names of one drop's rewards into the line a claim
// row stores, and splits that line again when a row looks up the image of the
// reward it names.
const RewardSeparator = ", "

// Rewards joins the benefit names for display.
func (d Drop) Rewards() string {
	names := make([]string, 0, len(d.Benefits))
	for _, benefit := range d.Benefits {
		names = append(names, benefit.Name)
	}

	return joinComma(names)
}

// RemainingMinutes returns how much watching the drop still needs.
func (d Drop) RemainingMinutes() int {
	remaining := d.RequiredMinutes - d.CurrentMinutes
	if remaining < 0 {
		return 0
	}

	return remaining
}

// Progress returns the completion ratio from 0 to 1.
func (d Drop) Progress() float64 {
	if d.Claimed && d.RequiredMinutes > 0 {
		return 1
	}

	if d.CurrentMinutes <= 0 || d.RequiredMinutes <= 0 {
		return 0
	}

	if d.CurrentMinutes >= d.RequiredMinutes {
		return 1
	}

	return float64(d.CurrentMinutes) / float64(d.RequiredMinutes)
}

// CanClaim reports whether Twitch has the drop ready to claim. The claim window
// outlasts the campaign, so a drop finished at the last minute can still be
// collected.
func (d Drop) CanClaim(now time.Time) bool {
	if d.ClaimID == "" || d.Claimed || d.CurrentMinutes < d.RequiredMinutes {
		return false
	}

	return now.Before(d.EndsAt.Add(claimWindow))
}

// Earnable reports whether the drop can still gain minutes.
func (d Drop) Earnable() bool {
	if d.Claimed || d.RequiredMinutes <= 0 {
		return false
	}

	return d.OverrunMinutes < MaxExtraMinutes
}

// Campaign is a drops campaign.
type Campaign struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Game            Game      `json:"game"`
	Status          string    `json:"status"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	Linked          bool      `json:"linked"`
	LinkURL         string    `json:"link_url"`
	AllowChannels   []Channel `json:"allow_channels"`
	HasBadgeOrEmote bool      `json:"has_badge_or_emote"`
	Drops           []Drop    `json:"drops"`
}

// Active reports whether the campaign runs now.
func (c Campaign) Active(now time.Time) bool {
	return c.Status != "EXPIRED" && !now.Before(c.StartsAt) && now.Before(c.EndsAt)
}

// Upcoming reports whether the campaign has not started yet.
func (c Campaign) Upcoming(now time.Time) bool {
	return c.Status != "EXPIRED" && now.Before(c.StartsAt)
}

// Done reports whether nothing is left to earn on the drop: Twitch granted it,
// or Twitch listed it with no minutes to watch and an id, which is how a grant
// of a zero-minute reward arrives. Every count and every sum of what is left
// asks this one question, so the drop list and the numbers beside it cannot
// disagree about a zero-minute reward.
func (d Drop) Done() bool {
	return d.Claimed || (d.RequiredMinutes <= 0 && d.ID != "")
}

// ClaimedDrops counts the claimed drops.
func (c Campaign) ClaimedDrops() int {
	count := 0
	for _, drop := range c.Drops {
		if drop.Done() {
			count++
		}
	}

	return count
}

// RemainingMinutes returns the minutes still needed to finish the campaign: the
// drop that is closest to done, plus the drops it waits behind. A drop that is
// already done costs nothing here, which is what makes a campaign whose only
// drops are done answer zero.
func (c Campaign) RemainingMinutes() int {
	_, total, ok := c.cheapestDrop()
	if !ok {
		return 0
	}

	return total
}

// cheapestDrop returns the drop that costs the fewest minutes to earn, counting
// the drops it waits behind, and that sum. It is the drop a campaign stands on,
// so the numbers a page or a log line puts beside a campaign are this one's.
func (c Campaign) cheapestDrop() (Drop, int, bool) {
	var best Drop

	bestTotal := math.MaxInt
	found := false

	for _, drop := range c.Drops {
		if drop.Done() {
			continue
		}

		if total := c.totalRemaining(drop); total < bestTotal {
			best, bestTotal, found = drop, total, true
		}
	}

	return best, bestTotal, found
}

func (c Campaign) totalRemaining(drop Drop) int {
	total := drop.RemainingMinutes()
	for _, id := range drop.PreconditionIDs {
		if pre, ok := c.Drop(id); ok && !pre.Done() {
			total += c.totalRemaining(pre)
		}
	}

	return total
}

// Progress returns the mean completion ratio of the campaign's drops.
func (c Campaign) Progress() float64 {
	if len(c.Drops) == 0 {
		return 0
	}

	sum := 0.0
	for _, drop := range c.Drops {
		sum += drop.Progress()
	}

	return sum / float64(len(c.Drops))
}

// Availability returns the tightest schedule among the campaign's drops: for
// each drop still to earn, the minutes until its own window closes against the
// minutes it needs, preconditions included, and the smallest of those. A small
// number means a drop is hard to finish in time.
//
// Two facts make it read drop by drop instead of once for the campaign. Twitch
// closes a drop's own window, so a campaign that runs for a week can still lose
// a drop to a half-hour window; read from the campaign's end, that drop looked
// ten days loose and the miner worked somewhere else until it was gone. And a
// campaign with a short drop and a long one needs the long one's minutes:
// dividing the time left by the cheapest drop ranked ten hours of watching as
// if it were ten minutes.
func (c Campaign) Availability(now time.Time) float64 {
	tightest := math.Inf(1)

	for _, drop := range c.Drops {
		// A drop that is done needs nothing, and one whose window has closed can
		// no longer be earned: neither says anything about the campaign's
		// schedule.
		if drop.Done() || !now.Before(drop.EndsAt) {
			continue
		}

		remaining := c.totalRemaining(drop)
		if remaining <= 0 {
			continue
		}

		if availability := drop.EndsAt.Sub(now).Minutes() / float64(remaining); availability < tightest {
			tightest = availability
		}
	}

	return tightest
}

// Eligible reports whether the campaign can pay out for this account.
//
// A campaign whose drops are badges or emotes is only mined when the setting is
// on, because those rewards are tied to a subscription or a community event
// rather than to a linked game account. Every other campaign pays out once the
// account is linked to the game.
func (c Campaign) Eligible(allowBadgesEmotes bool) bool {
	if c.HasBadgeOrEmote {
		return allowBadgesEmotes
	}

	return c.Linked
}

// PreconditionsMet reports whether every drop this one depends on is claimed.
func (c Campaign) PreconditionsMet(drop Drop) bool {
	for _, id := range drop.PreconditionIDs {
		pre, ok := c.Drop(id)
		if !ok || !pre.Claimed {
			return false
		}
	}

	return true
}

// Drop returns the drop with the given ID.
func (c Campaign) Drop(id string) (Drop, bool) {
	for _, drop := range c.Drops {
		if drop.ID == id {
			return drop, true
		}
	}

	return Drop{}, false
}

// NextDrop returns the drop a page should show for a campaign that has nothing
// left to earn: the most recently finished one, or failing that the first the
// campaign carries. It answers nil for a campaign with no drops at all, so a
// caller draws nothing rather than an empty bar.
func (c Campaign) NextDrop(now time.Time) *Drop {
	var best *Drop

	for index := range c.Drops {
		drop := &c.Drops[index]

		if drop.Done() && (best == nil || drop.EndsAt.After(best.EndsAt)) {
			best = drop
		}
	}

	if best != nil {
		return best
	}

	if len(c.Drops) == 0 {
		return nil
	}

	return &c.Drops[0]
}

// finishable reports whether the drop still fits inside its own window: the
// minutes of its whole chain are not more than the minutes left before that
// window closes, and every drop it waits behind passes the same test against its
// own window, because Twitch closes each drop's window itself.
func (c Campaign) finishable(now time.Time, drop Drop) bool {
	if drop.Done() {
		return true
	}

	if !now.Before(drop.EndsAt) {
		return false
	}

	if time.Duration(c.totalRemaining(drop))*time.Minute > drop.EndsAt.Sub(now) {
		return false
	}

	for _, id := range drop.PreconditionIDs {
		if pre, ok := c.Drop(id); ok && !c.finishable(now, pre) {
			return false
		}
	}

	return true
}

// Finishable reports whether the campaign can still pay out what it has left
// before the windows of its drops close. A campaign with nothing left to earn is
// finishable: there is nothing it can miss.
func (c Campaign) Finishable(now time.Time) bool {
	left := false

	for _, drop := range c.Drops {
		if drop.Done() {
			continue
		}

		left = true

		if c.finishable(now, drop) {
			return true
		}
	}

	return !left
}

// EarnableDrop returns the unclaimed drop with the fewest remaining minutes
// that can still be earned at the given time.
func (c Campaign) EarnableDrop(now time.Time) (Drop, bool) {
	var best Drop
	found := false

	for _, drop := range c.Drops {
		if !drop.Earnable() {
			continue
		}

		// Twitch unlocks chained drops in order: mining a drop before its
		// preconditions are claimed does not count.
		if !c.PreconditionsMet(drop) {
			continue
		}

		if now.Before(drop.StartsAt) || !now.Before(drop.EndsAt) {
			continue
		}

		// A drop that cannot fit its chain before its window closes is never
		// mined: the minutes would be spent and the reward would not arrive. Every
		// caller of this method asks the same question, so the check lives here and
		// nowhere else.
		if !c.finishable(now, drop) {
			continue
		}

		if found && drop.RemainingMinutes() >= best.RemainingMinutes() {
			continue
		}

		best, found = drop, true
	}

	return best, found
}

// CanEarn reports whether any drop of the campaign can be progressed now.
func (c Campaign) CanEarn(now time.Time) bool {
	if !c.Active(now) {
		return false
	}

	_, ok := c.EarnableDrop(now)

	return ok
}

// scanWindow is how far ahead a refresh looks for a campaign worth scanning for
// a channel. A scan costs a directory walk per game, so a campaign that cannot
// pass a minute inside this window is not worth one.
const scanWindow = time.Hour

// CanProgressWithin reports whether the campaign can pass a minute of watch
// between now and the deadline, which is the question a scan asks before it
// spends a directory walk on a game.
//
// It is a question about the scan's scope, not about whether the miner should
// work on the campaign: the ranking and the campaign pick answer that, and a
// campaign kept out of the scan can still be ranked, listed and mined from the
// channel already being watched.
func (c Campaign) CanProgressWithin(now, deadline time.Time) bool {
	if c.Status == "EXPIRED" || !now.Before(c.EndsAt) || !c.StartsAt.Before(deadline) {
		return false
	}

	for _, drop := range c.Drops {
		// Twitch counts a drop only inside its own window, so a drop that runs
		// past the deadline cannot be the reason for a scan either.
		if drop.Claimed || !now.Before(drop.EndsAt) || !drop.StartsAt.Before(deadline) {
			continue
		}

		return true
	}

	return false
}

// Channel is a Twitch channel, either allowed by a campaign or live in a game.
type Channel struct {
	ID          string `json:"id"`
	Login       string `json:"login"`
	DisplayName string `json:"display_name"`
	Game        Game   `json:"game"`
	Viewers     int    `json:"viewers"`
	Online      bool   `json:"online"`
	ACL         bool   `json:"acl"`
}

func joinComma(values []string) string {
	return strings.Join(values, RewardSeparator)
}
