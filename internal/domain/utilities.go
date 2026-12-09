package domain

import "time"

// توفر الخدمات (Hajj season): power and water reach the holy sites on set
// dates, water by point and provider. A فرضية that needs a service can't be
// run before it is available: the contractor can't be judged on what isn't
// there yet.

const (
	UtilityPower = "power"
	UtilityWater = "water"
)

// WaterPointOrder: the water points the providers serve.
var WaterPointOrder = []string{"mist", "drinking", "coolers", "tents", "towers", "other"}

// UtilityRule is one row of the availability settings. SiteID nil means
// every site; WaterPoint "" every point. From nil means "date not set yet".
type UtilityRule struct {
	ID         int64
	Utility    string
	SiteID     *int64
	WaterPoint string
	Provider   string
	From       *time.Time
}

// UtilityNeed is what a scenario needs to be run.
type UtilityNeed struct {
	Power, Water bool
	WaterPoint   string // "" = any
}

// UtilityBlock is a service a run is waiting for. Unset: the date isn't
// known yet (a warning, not a block).
type UtilityBlock struct {
	Utility, Provider string
	From              *time.Time
	Unset             bool
}

// ruleFor picks the most specific rule for a utility at a site and point:
// site and point both matching beats site only, beats point only, beats
// the general row. ok is false when no row applies.
func ruleFor(rules []UtilityRule, utility string, siteID int64, point string) (UtilityRule, bool) {
	best, bestScore := UtilityRule{}, -1
	for _, r := range rules {
		if r.Utility != utility || (r.SiteID != nil && *r.SiteID != siteID) {
			continue
		}
		score := 0
		if r.SiteID != nil {
			score += 2
		}
		if utility == UtilityWater && r.WaterPoint != "" {
			if r.WaterPoint != point {
				continue
			}
			score++
		}
		if score > bestScore {
			best, bestScore = r, score
		}
	}
	return best, bestScore >= 0
}

// UtilityBlocks returns what keeps a run of a scenario at a site from going
// ahead on a day: blocks (the service comes later) and warnings (no date
// set). A need with no matching rule is not blocked.
func UtilityBlocks(need UtilityNeed, siteID int64, day time.Time, rules []UtilityRule) (blocks, warnings []UtilityBlock) {
	check := func(utility, point string) {
		r, ok := ruleFor(rules, utility, siteID, point)
		if !ok {
			return
		}
		b := UtilityBlock{Utility: utility, Provider: r.Provider, From: r.From}
		switch {
		case r.From == nil:
			b.Unset = true
			warnings = append(warnings, b)
		case dayOf(day).Before(dayOf(*r.From)):
			blocks = append(blocks, b)
		}
	}
	if need.Power {
		check(UtilityPower, "")
	}
	if need.Water {
		check(UtilityWater, need.WaterPoint)
	}
	return blocks, warnings
}

// ServicesOn is the drill's «الخدمات المتوفرة» answer for a site on a day,
// from the settings: both, power, water or none. "" when nothing is known.
func ServicesOn(siteID int64, day time.Time, rules []UtilityRule) string {
	has := func(utility string) (bool, bool) {
		r, ok := ruleFor(rules, utility, siteID, "")
		if !ok || r.From == nil {
			return false, false
		}
		return !dayOf(day).Before(dayOf(*r.From)), true
	}
	p, pk := has(UtilityPower)
	w, wk := has(UtilityWater)
	switch {
	case !pk && !wk:
		return ""
	case p && w:
		return "both"
	case p:
		return "power"
	case w:
		return "water"
	}
	return "none"
}

func dayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
