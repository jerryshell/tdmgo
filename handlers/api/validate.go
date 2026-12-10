package api

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/miner"
)

// Rules validates the settings form.
func (f *settingsInput) Rules() validation.Rules {
	return validation.For(f,
		// A value an older version stored, or a script that still sends one, is
		// read as the scope and the strategy it named rather than refused.
		rule.Field(&f.PriorityMode, rule.In(
			miner.PriorityEndingSoonest, miner.PriorityLowAvailability, miner.LegacyPriorityOnly)),
		rule.Field(&f.RefreshInterval, rule.Integer, rule.Min(15), rule.Max(3600)),
		rule.Field(&f.ConnectionQuality, rule.Integer, rule.Min(1), rule.Max(6)),
		rule.Field(&f.Proxy, rule.URLSchemes("http", "https", "socks5", "socks5h")),
		rule.Field(&f.Language, rule.In("en", "zh-CN")),
	)
}

// Rules validates a manual channel switch.
func (f *watchChannelInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ID, rule.Required))
}

// Rules validates the account form.
func (f *accountInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(255)))
}

// accountInput is the validated body of an account create or rename.
type accountInput struct {
	Name string `json:"name"`
}
