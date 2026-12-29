// Package loot holds the collectibles and decides what a pack contains. Names
// and descriptions live in the translation files of the frontend.
package loot

import "slices"

const (
	Common    = "common"
	Rare      = "rare"
	Legendary = "legendary"
)

const (
	Relic = "relic"
	Hero  = "hero" // clothes for the hero of the map
	Pet   = "pet"  // clothes for Bit, the companion
)

type Item struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Rarity string `json:"rarity"`
}

const (
	// PackSize is how many cards a pack has.
	PackSize = 3
	// CopyPay is what a card that the player already has is worth, in
	// millicores. It is small on purpose: packs are not a way to earn.
	CopyPay = 10
)

var weights = map[string]int{Common: 60, Rare: 30, Legendary: 10}

// Catalog is the whole collection, in the order of the page.
var Catalog = []Item{
	{"floppy", Relic, Common},
	{"mug", Relic, Common},
	{"cable", Relic, Common},
	{"sticky", Relic, Common},
	{"pizza", Relic, Common},
	{"tab", Relic, Common},
	{"plant", Relic, Common},
	{"usb", Relic, Common},
	{"badge", Relic, Common},
	{"pager", Relic, Common},
	{"alarm", Relic, Rare},
	{"runbook", Relic, Rare},
	{"compass", Relic, Rare},
	{"crystal", Relic, Rare},
	{"lava-lamp", Relic, Rare},
	{"server", Relic, Rare},
	{"gold-nine", Relic, Legendary},
	{"bonfire", Relic, Legendary},
	{"sword", Relic, Legendary},
	{"gold-yaml", Relic, Legendary},

	{"hero-hoodie", Hero, Common},
	{"hero-hiviz", Hero, Common},
	{"hero-santa", Hero, Common},
	{"hero-wizard", Hero, Rare},
	{"hero-ninja", Hero, Rare},
	{"hero-astronaut", Hero, Rare},
	{"hero-viking", Hero, Rare},
	{"hero-robot", Hero, Legendary},
	{"hero-knight", Hero, Legendary},

	{"pet-bat-blue", Pet, Common},
	{"pet-slime", Pet, Common},
	{"pet-ghost", Pet, Common},
	{"pet-duck", Pet, Rare},
	{"pet-crab", Pet, Rare},
	{"pet-cloud", Pet, Rare},
	{"pet-bee", Pet, Rare},
	{"pet-mimic", Pet, Legendary},
	{"pet-dragon", Pet, Legendary},
}

// Draw picks the cards of a pack. The first is always new while something is
// missing, so every pack brings the end of the collection closer. The cards of
// a pack are all different. intn returns a random number from 0 to n-1.
func Draw(owned map[string]int, intn func(int) int) []string {
	out := make([]string, 0, PackSize)
	for len(out) < PackSize {
		var pool []Item
		for _, x := range Catalog {
			if !slices.Contains(out, x.ID) && (len(out) > 0 || owned[x.ID] == 0) {
				pool = append(pool, x)
			}
		}
		if len(pool) == 0 {
			pool = Catalog // the collection is complete
		}
		out = append(out, pick(pool, intn))
	}
	return out
}

// pick chooses a rarity among those of the pool, then an item of that rarity.
func pick(pool []Item, intn func(int) int) string {
	groups, total := map[string][]Item{}, 0
	for _, x := range pool {
		if groups[x.Rarity] == nil {
			total += weights[x.Rarity]
		}
		groups[x.Rarity] = append(groups[x.Rarity], x)
	}
	n := intn(total)
	for _, r := range []string{Common, Rare, Legendary} {
		if groups[r] == nil {
			continue
		}
		if n < weights[r] {
			return groups[r][intn(len(groups[r]))].ID
		}
		n -= weights[r]
	}
	panic("unreachable: n is less than the total")
}
