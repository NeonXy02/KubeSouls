package api

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"kubesouls/internal/engine"
	"kubesouls/internal/mission"
	"kubesouls/internal/store"
)

// The guest is paid once for each game, however often the host says how it ended.
func TestCoopRewardIsPaidOnce(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := engine.New(nil, st, nil, nil, time.Hour, func() {})
	e.Coop = []*mission.Mission{{Metadata: mission.Metadata{ID: "coop-x", World: 2}, Spec: mission.Spec{Difficulty: 2, Coop: &mission.Coop{}}}}
	s := &Server{Engine: e, Store: st, Hub: NewHub()}
	end := func(game, id, phase string) {
		raw, _ := json.Marshal(map[string]any{"mission": map[string]any{"phase": phase, "missionId": id, "coop": map[string]any{"game": game},
			"earned": map[string]any{"noHints": true, "inTime": true, "seconds": 60}}})
		s.CoopReward(raw)
	}
	xp := func() int {
		p, err := st.Profile(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return p.XP
	}
	end("1", "coop-x", engine.PhaseFailed)
	end("1", "unknown", engine.PhaseCompleted)
	if xp() != 0 {
		t.Fatal("paid for a game that was not won")
	}
	end("1", "coop-x", engine.PhaseCompleted)
	first := xp()
	end("1", "coop-x", engine.PhaseCompleted)
	end("2", "coop-x", engine.PhaseCompleted) // the same stars pay nothing again
	if first == 0 || xp() != first {
		t.Fatalf("first %d, then %d", first, xp())
	}
	p, _ := st.Profile(t.Context())
	if p.Coop["coop-x"].Stars != store.StarCompleted|store.StarNoHints|store.StarInTime {
		t.Errorf("%+v", p.Coop)
	}
}
