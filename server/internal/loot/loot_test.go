package loot

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
)

func TestDraw(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	most := 0
	for range 200 {
		owned, packs := map[string]int{}, 0
		for len(owned) < len(Catalog) {
			cards := Draw(owned, r.IntN)
			if len(cards) != PackSize || cards[0] == cards[1] || cards[1] == cards[2] || cards[0] == cards[2] {
				t.Fatalf("pack %v", cards)
			}
			if owned[cards[0]] > 0 {
				t.Fatalf("nothing new in %v", cards)
			}
			for _, id := range cards {
				owned[id]++
			}
			packs++
		}
		most = max(most, packs)
		if len(Draw(owned, r.IntN)) != PackSize {
			t.Fatal("no pack after the end of the collection")
		}
	}
	// 30 missions and a few shifts have to be enough.
	if most > len(Catalog) || most > 36 {
		t.Errorf("the collection takes up to %d packs", most)
	}
}

func TestRarity(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	rarity, n := map[string]string{}, map[string]int{}
	for _, x := range Catalog {
		rarity[x.ID] = x.Rarity
	}
	for range 3000 {
		n[rarity[Draw(nil, r.IntN)[0]]]++
	}
	if n[Common] < 1650 || n[Rare] < 780 || n[Legendary] < 220 || n[Legendary] > 380 {
		t.Errorf("first cards by rarity: %v", n)
	}
}

// Every collectible has a drawing, and a name and a text in both languages.
func TestCatalog(t *testing.T) {
	art, err := os.ReadFile("../../../web/src/collectibles.ts")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, x := range Catalog {
		if seen[x.ID] || weights[x.Rarity] == 0 {
			t.Errorf("bad item %+v", x)
		}
		seen[x.ID] = true
		if (x.Kind != Relic) != strings.HasPrefix(x.ID, x.Kind+"-") {
			t.Errorf("%s is a %s", x.ID, x.Kind)
		}
		if !strings.Contains(string(art), `"`+x.ID+`"`) {
			t.Errorf("%s has no drawing", x.ID)
		}
	}
	for _, lang := range []string{"it", "en"} {
		raw, err := os.ReadFile("../../../web/src/i18n/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		texts := map[string]string{}
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatal(err)
		}
		for _, x := range Catalog {
			if texts["item."+x.ID+".name"] == "" || texts["item."+x.ID+".text"] == "" {
				t.Errorf("%s: %s has no translation", lang, x.ID)
			}
		}
	}
}
