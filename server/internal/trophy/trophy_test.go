package trophy

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"kubesouls/internal/store"
)

func results(ids ...string) map[string]store.Result {
	out := map[string]store.Result{}
	for _, id := range ids {
		out[id] = store.Result{Stars: store.StarCompleted | store.StarNoHints | store.StarInTime}
	}
	return out
}

func TestEarned(t *testing.T) {
	noon := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) // a Monday
	friday := time.Date(2026, 12, 25, 17, 59, 0, 0, time.UTC)
	campaign := map[int][]string{1: {"a", "b"}, 2: {"c"}}
	won := store.Profile{Results: results("a")}
	for name, c := range map[string]struct {
		facts Facts
		want  []string
		not   []string
	}{
		"nothing yet":     {Facts{PlayerClock: friday, Campaign: campaign}, nil, []string{"hello-world", "friday-deployer", "world-class"}},
		"an older save":   {Facts{Profile: store.Profile{Results: results("w1-boss-imagepull-hydra")}, PlayerClock: friday}, []string{"hello-world", "hydra"}, []string{"baron", "friday-deployer", "no-force"}},
		"a quick mission": {Facts{Mission: "a", Seconds: 30, Estimated: 300, PlayerClock: noon, Profile: won, Campaign: campaign}, []string{"sub-minute"}, []string{"world-class", "overtime", "night-shift", "no-force"}},
		"a slow Friday":   {Facts{Mission: "a", Seconds: 901, Estimated: 300, PlayerClock: friday, Profile: won}, []string{"friday-deployer", "overtime"}, []string{"sub-minute"}},
		"a whole world":   {Facts{Profile: store.Profile{Results: results("c")}, PlayerClock: noon, Campaign: campaign}, []string{"world-class"}, []string{"perfectionist"}},
		"everything":      {Facts{Profile: store.Profile{Results: results("a", "b", "c")}, PlayerClock: noon, Campaign: campaign}, []string{"world-class", "perfectionist"}, nil},
		"a close fight":   {Facts{Mission: "a", Boss: true, BudgetPct: 4, Respawned: true, Failures: 1, Recreated: true, PlayerClock: noon, Profile: won}, []string{"one-percent", "second-life", "blameless"}, []string{"five-nines", "no-force"}},
		"a clean fight":   {Facts{Mission: "a", Boss: true, BudgetPct: 80, PlayerClock: noon, Profile: won}, []string{"five-nines", "no-force"}, []string{"one-percent", "blameless"}},
	} {
		got := Earned(c.facts)
		for _, id := range c.want {
			if !slices.Contains(got, id) {
				t.Errorf("%s: %q is missing from %v", name, id, got)
			}
		}
		for _, id := range c.not {
			if slices.Contains(got, id) {
				t.Errorf("%s: %q should not be in %v", name, id, got)
			}
		}
	}
}

// At least 20 achievements, some of them secret, each with a name and a text in
// both languages.
func TestCollection(t *testing.T) {
	secrets := 0
	for _, x := range List() {
		if x.Secret {
			secrets++
		}
	}
	if len(List()) < 20 || secrets == 0 {
		t.Errorf("%d achievements, %d secret", len(List()), secrets)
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
		for _, x := range List() {
			if texts["trophy."+x.ID+".name"] == "" || texts["trophy."+x.ID+".text"] == "" {
				t.Errorf("%s: %s has no translation", lang, x.ID)
			}
		}
	}
}
