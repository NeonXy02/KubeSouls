// Package trophy decides which achievements a moment of the game earns. Names
// and descriptions live in the translation files of the frontend.
package trophy

import (
	"time"

	"kubesouls/internal/loot"
	"kubesouls/internal/shop"
	"kubesouls/internal/store"
)

type Trophy struct {
	ID     string `json:"id"`
	Secret bool   `json:"secret"` // the page shows no name until it is earned
}

// Facts is what happened: a solved mission, or a purchase or a start of the
// server when Mission is "".
type Facts struct {
	Mission     string
	Boss        bool
	Hints       int
	Seconds     int
	Estimated   int // seconds
	BudgetPct   int // left at the end of a boss
	Respawned   bool
	Failures    int  // earlier defeats against this boss
	Shift       int  // the difficulty of a shift, 0 for the campaign
	Daily       bool // the shift of the day
	Recreated   bool // an object of the mission was deleted or replaced
	LatestTag   bool // a pod runs an image with the tag :latest
	PlayerClock time.Time

	Profile  store.Profile    // after the event
	Campaign map[int][]string // missions of each world
}

// boss looks at the saved results, so that a game that began before the
// achievements existed gets what it deserves.
func boss(id string) func(Facts) bool {
	return func(f Facts) bool {
		_, ok := f.Profile.Results[id]
		return ok
	}
}

func (f Facts) solved() bool { return f.Mission != "" }

// noHints counts the missions that were solved without hints.
func (f Facts) noHints() int {
	n := 0
	for _, r := range f.Profile.Results {
		if r.Stars&store.StarNoHints != 0 {
			n++
		}
	}
	return n
}

func (f Facts) allStars(missions []string) bool {
	for _, id := range missions {
		if f.Profile.Results[id].Stars.Count() < 3 {
			return false
		}
	}
	return len(missions) > 0
}

var rules = []struct {
	Trophy
	earned func(Facts) bool
}{
	{Trophy{"hello-world", false}, func(f Facts) bool { return len(f.Profile.Results) > 0 }},
	{Trophy{"hydra", false}, boss("w1-boss-imagepull-hydra")},
	{Trophy{"baron", false}, boss("w2-boss-baron-von-latest")},
	{Trophy{"it-was-dns", false}, boss("w3-boss-it-was-dns")},
	{Trophy{"lich", false}, boss("w4-boss-stateful-lich")},
	{Trophy{"reaper", false}, boss("w5-boss-oom-reaper")},
	{Trophy{"chaos", false}, boss("w6-boss-chaos-finale")},
	{Trophy{"no-force", false}, func(f Facts) bool { return f.Boss && !f.Recreated }},
	{Trophy{"no-hints", false}, func(f Facts) bool { return f.noHints() >= 10 }},
	{Trophy{"five-nines", false}, func(f Facts) bool { return f.Boss && f.BudgetPct >= 80 }},
	{Trophy{"sub-minute", false}, func(f Facts) bool { return f.solved() && !f.Boss && f.Seconds < 60 }},
	{Trophy{"world-class", false}, func(f Facts) bool {
		for _, ids := range f.Campaign {
			if f.allStars(ids) {
				return true
			}
		}
		return false
	}},
	{Trophy{"perfectionist", false}, func(f Facts) bool {
		for _, ids := range f.Campaign {
			if !f.allStars(ids) {
				return false
			}
		}
		return len(f.Campaign) > 0
	}},
	{Trophy{"first-purchase", false}, func(f Facts) bool { return len(f.Profile.Upgrades) >= 1 }},
	{Trophy{"platform-team", false}, func(f Facts) bool { return len(f.Profile.Upgrades) >= 5 }},
	{Trophy{"capex", false}, func(f Facts) bool { return len(f.Profile.Upgrades) >= len(shop.Catalog) }},
	{Trophy{"one-core", false}, func(f Facts) bool { return f.Profile.Millicores >= 1000 }},
	{Trophy{"on-call", false}, func(f Facts) bool { return f.Shift > 0 }},
	{Trophy{"daily-standup", false}, func(f Facts) bool { return f.Daily }},
	{Trophy{"root-cause", false}, func(f Facts) bool { return f.Shift == 5 && f.Hints == 0 }},
	{Trophy{"pager-duty", false}, func(f Facts) bool { return f.Profile.Shifts >= 10 }},
	{Trophy{"first-pull", false}, func(f Facts) bool { return len(f.Profile.Collection) > 0 }},
	{Trophy{"full-registry", false}, func(f Facts) bool { return len(f.Profile.Collection) >= len(loot.Catalog) }},
	{Trophy{"friday-deployer", true}, func(f Facts) bool {
		return f.solved() && f.PlayerClock.Weekday() == time.Friday && f.PlayerClock.Hour() >= 17
	}},
	{Trophy{"night-shift", true}, func(f Facts) bool { return f.solved() && f.PlayerClock.Hour() < 5 }},
	{Trophy{"works-on-latest", true}, func(f Facts) bool { return f.solved() && f.LatestTag }},
	{Trophy{"one-percent", true}, func(f Facts) bool { return f.Boss && f.BudgetPct <= 10 }},
	{Trophy{"second-life", true}, func(f Facts) bool { return f.Boss && f.Respawned }},
	{Trophy{"blameless", true}, func(f Facts) bool { return f.Boss && f.Failures > 0 }},
	{Trophy{"overtime", true}, func(f Facts) bool { return f.solved() && f.Seconds > 3*f.Estimated }},
}

// List is the whole collection, in the order of the page.
func List() []Trophy {
	out := make([]Trophy, len(rules))
	for i, r := range rules {
		out[i] = r.Trophy
	}
	return out
}

// Earned lists the achievements that the facts deserve, old ones included.
func Earned(f Facts) []string {
	var out []string
	for _, r := range rules {
		if r.earned(f) {
			out = append(out, r.ID)
		}
	}
	return out
}
