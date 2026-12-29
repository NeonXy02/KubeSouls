package engine

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"kubesouls/internal/mission"
	"kubesouls/internal/store"
)

// testCoop is a game for two with two phases. With the fake arena the checks
// of the first pass once it is fixed, and the ones of the last unless it is down.
func testCoop(budget int) *mission.Mission {
	m := testMission("coop-x")
	phase := func(name, check string) mission.Phase {
		task := func(role string) mission.Task {
			return mission.Task{ID: name + "-" + role, Role: role, Checks: []mission.Check{{Type: check}}, Hints: []mission.Text{{IT: "a", EN: "a"}}}
		}
		return mission.Phase{Title: mission.Text{IT: name, EN: name}, Tasks: []mission.Task{task(mission.RoleDev), task(mission.RolePlatform)}}
	}
	one, two := phase("one", "podsReady"), phase("two", "httpGet")
	m.Spec.Coop = &mission.Coop{ErrorBudgetSeconds: budget, Phases: []mission.Phase{one, two},
		Goal: mission.Goal{Checks: []mission.Check{{Type: "httpGet"}}}}
	objects := []*unstructured.Unstructured{pod("a", "bad")}
	m.Waves = []mission.Wave{
		{Checks: []mission.Check{one.Tasks[0].Checks[0], one.Tasks[1].Checks[0]}, Tasks: one.Tasks, Objects: objects},
		{Checks: []mission.Check{two.Tasks[0].Checks[0], two.Tasks[1].Checks[0], m.Spec.Coop.Goal.Checks[0]}, Tasks: two.Tasks, Objects: objects},
	}
	return m
}

func startCoop(t *testing.T, a *fakeArena, budget int) *Engine {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	must(t, err)
	e := New(a, s, []*mission.Mission{testMission("m")}, testLibrary, time.Hour, func() {})
	e.Coop = []*mission.Mission{testCoop(budget)}
	e.tick = 5 * time.Millisecond
	done := make(chan struct{})
	ctx := t.Context()
	go func() { e.Run(ctx); close(done) }()
	t.Cleanup(func() { <-done; s.Close() })
	waitPhase(t, e, PhaseIdle)
	if err := e.Start("coop-x"); err == nil {
		t.Fatal("a game for two started like a mission")
	}
	must(t, e.StartCoop("coop-x"))
	waitPhase(t, e, PhaseActive)
	return e
}

func waitState(t *testing.T, e *Engine, what string, ok func(State) bool) State {
	t.Helper()
	for range 2500 {
		if s, _ := e.State(); ok(s) {
			return s
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("never: " + what)
	return State{}
}

func TestCoopGame(t *testing.T) {
	a := &fakeArena{}
	a.down.Store(true)
	e := startCoop(t, a, 3600)
	s, _ := e.State()
	if c := s.Coop; c.Phase != 1 || c.Total != 2 || len(c.Phases) != 1 || len(c.Tasks) != 2 || len(c.Goal.Checks) != 0 || c.Tasks[0].Done {
		t.Fatalf("first phase: %+v", c)
	}
	// A hint belongs to who has the task.
	if err := e.TaskHint("one-dev", mission.RolePlatform); !errors.Is(err, ErrUnknown) {
		t.Error("hint for the other role:", err)
	}
	must(t, e.TaskHint("one-dev", mission.RoleDev))
	if err := e.TaskHint("one-dev", mission.RoleDev); !errors.Is(err, ErrNoHint) {
		t.Error("one hint too many:", err)
	}
	a.fixed.Store(true)
	s = waitState(t, e, "second phase", func(s State) bool { return s.Coop != nil && s.Coop.Phase == 2 })
	if c := s.Coop; len(c.Phases) != 2 || c.Tasks[0].ID != "two-dev" || len(c.Goal.Goals) != 1 || c.Hints != 1 {
		t.Fatalf("second phase: %+v", c)
	}
	a.down.Store(false)
	s = waitPhase(t, e, PhaseCompleted)
	if s.Earned == nil || s.Earned.NoHints || s.Earned.XP == 0 {
		t.Fatalf("reward of the host: %+v", s.Earned)
	}
	p, err := e.store.Profile(t.Context())
	must(t, err)
	if len(p.Coop) != 1 || len(p.Results) != 0 {
		t.Errorf("a game for two is not a mission of the campaign: %+v %+v", p.Coop, p.Results)
	}
	// The guest has another save, and is paid in full there.
	other, stop := boot(t, &fakeArena{}, filepath.Join(t.TempDir(), "guest.db"), time.Hour)
	defer stop()
	waitPhase(t, other, PhaseIdle)
	earned, err := other.Reward(t.Context(), testCoop(1), store.StarCompleted|store.StarInTime, 60)
	if err != nil || earned.XP != s.Earned.XP || earned.Millicores != s.Earned.Millicores {
		t.Errorf("reward of the guest: %+v, of the host: %+v, %v", earned, s.Earned, err)
	}
}

func TestCoopWaitsForTheGuest(t *testing.T) {
	a := &fakeArena{}
	a.down.Store(true)
	e := startCoop(t, a, 1)
	a.fixed.Store(true) // the setup empties the arena
	waitState(t, e, "last phase", func(s State) bool { return s.Coop != nil && s.Coop.Phase == 2 })
	e.Hold(true)
	time.Sleep(1300 * time.Millisecond) // more than the whole budget
	if s, _ := e.State(); s.Phase != PhaseActive || !s.Coop.Held {
		t.Fatalf("the budget did not wait: %+v", s)
	}
	e.Hold(false)
	waitPhase(t, e, PhaseFailed)
}
