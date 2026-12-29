package shop

import (
	"testing"

	"kubesouls/internal/store"
)

// The campaign has 5 missions in each of 6 worlds. Its base rewards must buy
// about 70% of the catalog, and the first upgrade after 2 missions.
func TestEconomyIsBalanced(t *testing.T) {
	campaign, catalog, cheapest := 0, 0, 1<<30
	for world := 1; world <= 6; world++ {
		campaign += 5 * store.BaseReward * world
	}
	for _, u := range Catalog {
		catalog += u.Price
		cheapest = min(cheapest, u.Price)
	}
	if share := float64(campaign) / float64(catalog); share < 0.65 || share > 0.75 {
		t.Errorf("the campaign pays %dm and the catalog costs %dm: %.0f%%, want about 70%%", campaign, catalog, share*100)
	}
	if cheapest > 2*store.BaseReward {
		t.Errorf("the cheapest upgrade costs %dm, more than 2 missions pay", cheapest)
	}
}
