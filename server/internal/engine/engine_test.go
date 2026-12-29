package engine

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"kubesouls/internal/cluster"
	"kubesouls/internal/mission"
	"kubesouls/internal/shop"
	"kubesouls/internal/store"
)

type fakeArena struct {
	fixed, failApply       atomic.Bool
	down                   atomic.Bool // httpGet checks fail
	objects                atomic.Pointer[[]*unstructured.Unstructured]
	resets, applies, tests atomic.Int32
}

func (f *fakeArena) Reset(context.Context) error { f.resets.Add(1); f.fixed.Store(false); return nil }
func (f *fakeArena) Apply(_ context.Context, objs []*unstructured.Unstructured) ([]*unstructured.Unstructured, error) {
	f.applies.Add(1)
	if f.failApply.Load() {
		return nil, errors.New("boom")
	}
	return objs, nil
}
func (f *fakeArena) Objects(context.Context) ([]*unstructured.Unstructured, error) {
	if p := f.objects.Load(); p != nil {
		return *p, nil
	}
	return nil, nil
}

// Check passes when the arena is fixed; httpGet only looks at down.
func (f *fakeArena) Check(_ context.Context, c mission.Check) bool {
	f.tests.Add(1)
	if c.Type == "httpGet" {
		return !f.down.Load()
	}
	return f.fixed.Load()
}
func (f *fakeArena) QuickPreflight(context.Context) cluster.Preflight {
	return cluster.Preflight{StorageClass: cluster.Yes, MetricsServer: cluster.No, NetworkPolicy: cluster.Unknown}
}
func (f *fakeArena) ProbeNetworkPolicy(context.Context) cluster.Feature { return cluster.Yes }

func testMission(id string, requires ...string) *mission.Mission {
	return &mission.Mission{
		Metadata: mission.Metadata{ID: id, World: 1},
		Spec: mission.Spec{Difficulty: 1, EstimatedMinutes: 5, Requires: requires,
			Hints: []mission.Text{{IT: "a", EN: "a"}, {IT: "b", EN: "b"}}},
		Waves: []mission.Wave{{Checks: []mission.Check{{Type: "podsReady"}}, Objects: []*unstructured.Unstructured{pod("a", "bad")}}},
	}
}

func pod(name, image string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": name},
		"spec": map[string]any{"nodeName": image, "containers": []any{map[string]any{"image": image}}},
	}}
}

func testBoss(budget int) *mission.Mission {
	m := testMission("boss")
	m.Spec.Boss = &mission.Boss{ErrorBudgetSeconds: budget}
	m.Waves = append(m.Waves, mission.Wave{Checks: []mission.Check{{Type: "httpGet"}}, Objects: []*unstructured.Unstructured{pod("b", "bad")}})
	return m
}

func boot(t *testing.T, a *fakeArena, path string, idle time.Duration, missions ...*mission.Mission) (*Engine, context.CancelFunc) {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(missions) == 0 {
		missions = []*mission.Mission{testMission("m"), testMission("next")}
	}
	e := New(a, s, missions, testLibrary, idle, func() {})
	e.tick = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()
	stop := func() { cancel(); <-done; s.Close() }
	return e, stop
}

func waitPhase(t *testing.T, e *Engine, phase string) State {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s, _ := e.State(); s.Phase == phase {
			return s
		}
		time.Sleep(2 * time.Millisecond)
	}
	s, _ := e.State()
	t.Fatalf("phase is %q, want %q", s.Phase, phase)
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestMissionFromStartToReward(t *testing.T) {
	a := &fakeArena{}
	e, stop := boot(t, a, filepath.Join(t.TempDir(), "k.db"), time.Hour)
	defer stop()
	waitPhase(t, e, PhaseIdle)
	if err := e.Start("nope"); !errors.Is(err, ErrUnknown) {
		t.Error(err)
	}
	if err := e.Start("next"); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	must(t, e.Start("m"))
	if err := e.Start("m"); !errors.Is(err, ErrBusy) {
		t.Error(err)
	}
	waitPhase(t, e, PhaseActive)
	must(t, e.Hint())
	a.fixed.Store(true)
	s := waitPhase(t, e, PhaseCompleted)
	if s.Earned.Millicores != 140 || s.Earned.NoHints || !s.Earned.InTime {
		t.Errorf("earned %+v", s.Earned)
	}
	must(t, e.Stop())
	waitPhase(t, e, PhaseIdle)
	must(t, e.Start("next"))
}

func TestMissingFeature(t *testing.T) {
	a := &fakeArena{}
	m := testMission("m", "metricsServer")
	m.Waves[0].SimChecks = []mission.Check{{Type: "httpGet"}}
	path := filepath.Join(t.TempDir(), "k.db")
	e, stop := boot(t, a, path, time.Hour, m)
	a.down.Store(true)
	waitPhase(t, e, PhaseIdle)
	must(t, e.Start("m"))
	if s := waitPhase(t, e, PhaseActive); s.Simulated != "metricsServer" || s.Goals[0].Type != "httpGet" {
		t.Errorf("the simulated variant did not start: %+v", s)
	}
	stop()
	e, stop = boot(t, a, path, time.Hour, m)
	defer stop()
	if s := waitPhase(t, e, PhaseActive); s.Simulated != "metricsServer" {
		t.Errorf("the restart forgot the simulated variant: %+v", s)
	}
}

func TestBossGrowsAnotherHead(t *testing.T) {
	a := &fakeArena{}
	a.down.Store(true)
	path := filepath.Join(t.TempDir(), "k.db")
	e, stop := boot(t, a, path, time.Hour, testBoss(3600))
	waitPhase(t, e, PhaseIdle)
	must(t, e.Start("boss"))
	if s := waitPhase(t, e, PhaseActive); len(s.Goals) != 1 || s.Hidden != 1 || *s.Budget != 100 {
		t.Fatalf("first wave: %+v", s)
	}
	a.fixed.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for s, _ := e.State(); len(s.Goals) != 2; s, _ = e.State() {
		if time.Now().After(deadline) {
			t.Fatal("the second wave never came")
		}
		time.Sleep(time.Millisecond)
	}
	stop()

	// The second wave survives a restart, and only its fall ends the mission.
	e, stop = boot(t, a, path, time.Hour, testBoss(3600))
	defer stop()
	if s := waitPhase(t, e, PhaseActive); len(s.Goals) != 2 || s.Hidden != 0 {
		t.Fatalf("resumed as %+v", s)
	}
	a.down.Store(false)
	waitPhase(t, e, PhaseCompleted)
	if a.applies.Load() != 2 {
		t.Errorf("%d waves were created, want 2", a.applies.Load())
	}
}

func TestErrorBudgetRunsOutWithoutLosses(t *testing.T) {
	a := &fakeArena{}
	a.down.Store(true)
	a.fixed.Store(true)
	m := testBoss(1)
	e, stop := boot(t, a, filepath.Join(t.TempDir(), "k.db"), time.Hour, m)
	defer stop()
	waitPhase(t, e, PhaseIdle)
	must(t, e.Start("boss"))
	waitPhase(t, e, PhaseActive)
	a.fixed.Store(true)
	if s := waitPhase(t, e, PhaseFailed); *s.Budget != 0 || s.Earned != nil {
		t.Errorf("failed as %+v", s)
	}
	must(t, e.Start("boss")) // try again at once
	if s := waitPhase(t, e, PhaseActive); *s.Budget != 100 {
		t.Errorf("the second attempt has %d%% of the budget", *s.Budget)
	}
}

func TestUpgrades(t *testing.T) {
	ctx := context.Background()
	a := &fakeArena{}
	e, stop := boot(t, a, filepath.Join(t.TempDir(), "k.db"), time.Hour)
	defer stop()
	waitPhase(t, e, PhaseIdle)
	if err := e.Buy(ctx, shop.Sidecar); !errors.Is(err, store.ErrPoor) {
		t.Error(err)
	}
	if err := e.Buy(ctx, "no-such-thing"); !errors.Is(err, ErrUnknown) {
		t.Errorf("an unknown upgrade is on sale: %v", err)
	}
	if _, err := e.store.Complete(ctx, "gift", 10, 1, store.StarCompleted, 1); err != nil {
		t.Fatal(err)
	}
	must(t, e.Buy(ctx, shop.Sidecar))
	must(t, e.Buy(ctx, shop.DiffLens))

	must(t, e.Start("m"))
	waitPhase(t, e, PhaseActive)
	if err := e.Buy(ctx, shop.Codex); !errors.Is(err, ErrBusy) {
		t.Errorf("the shop is open during a mission: %v", err)
	}
	now := []*unstructured.Unstructured{pod("a", "good"), pod("extra", "x")}
	a.objects.Store(&now)
	d, err := e.Diff(ctx)
	must(t, err)
	want := []Change{
		{Object: "Pod/a", Kind: "changed", Path: "spec.containers[0].image", From: "bad", To: "good"},
		{Object: "Pod/extra", Kind: "added"},
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("diff is %+v", d)
	}

	must(t, e.Hint())
	a.fixed.Store(true)
	if s := waitPhase(t, e, PhaseCompleted); !s.Earned.NoHints {
		t.Error("Bit did not save the star")
	}
}

// rich returns an engine whose player owns the given upgrades.
func rich(t *testing.T, a *fakeArena, upgrades []string, missions ...*mission.Mission) *Engine {
	t.Helper()
	e, stop := boot(t, a, filepath.Join(t.TempDir(), "k.db"), time.Hour, missions...)
	t.Cleanup(stop)
	waitPhase(t, e, PhaseIdle)
	if _, err := e.store.Complete(context.Background(), "gift", 100, 1, store.StarCompleted, 1); err != nil {
		t.Fatal(err)
	}
	for _, u := range upgrades {
		must(t, e.Buy(context.Background(), u))
	}
	return e
}

func TestBossUpgrades(t *testing.T) {
	a := &fakeArena{}
	m := testBoss(100)
	e := rich(t, a, []string{shop.ReadinessShield, shop.HPAOverdrive, shop.LivenessRespawn}, m)
	if err := e.Use(shop.ReadinessShield); !errors.Is(err, ErrPower) {
		t.Errorf("the shield works outside a boss fight: %v", err)
	}
	must(t, e.Start("boss"))
	if s := waitPhase(t, e, PhaseActive); len(s.Powers) != 3 || s.Powers[0].Used {
		t.Fatalf("powers are %+v", s.Powers)
	}
	must(t, e.Use(shop.ReadinessShield))
	if err := e.Use(shop.ReadinessShield); !errors.Is(err, ErrPower) {
		t.Errorf("the shield works twice: %v", err)
	}
	must(t, e.Use(shop.HPAOverdrive))
	if err := e.Use(shop.LivenessRespawn); !errors.Is(err, ErrPower) {
		t.Errorf("the second life has a button: %v", err)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	e.active.Budget = 50 * time.Second
	e.drain(m, now, 10*time.Second)
	if e.active.Budget != 50*time.Second {
		t.Errorf("the shield let the budget drop to %v", e.active.Budget)
	}
	now = now.Add(30 * time.Second) // the shield is over, the overdrive is not
	e.drain(m, now, 10*time.Second)
	if e.active.Budget != 45*time.Second {
		t.Errorf("with the overdrive the budget is %v, want 45s", e.active.Budget)
	}
	now = now.Add(time.Minute)
	e.drain(m, now, time.Minute)
	if e.active.Budget != 30*time.Second || !e.active.Powers.Respawned {
		t.Errorf("the second life starts with %v, want 30s", e.active.Budget)
	}
	e.drain(m, now, time.Minute)
	if e.active.Budget > 0 {
		t.Error("there is a third life")
	}
}

func TestRestartKeepsHintsWithoutTheTimeMachine(t *testing.T) {
	for _, owned := range []bool{false, true} {
		a := &fakeArena{}
		var up []string
		want := 1
		if owned {
			up, want = []string{shop.TimeMachine}, 0
		}
		e := rich(t, a, up, testMission("m"))
		must(t, e.Start("m"))
		waitPhase(t, e, PhaseActive)
		must(t, e.Hint())
		before := a.applies.Load()
		must(t, e.Restart())
		if s := waitPhase(t, e, PhaseActive); len(s.Hints) != want || a.applies.Load() != before+1 {
			t.Errorf("time machine %v: %d hints after a restart, want %d", owned, len(s.Hints), want)
		}
		must(t, e.Hint())
		must(t, e.Stop())
		waitPhase(t, e, PhaseIdle)
		must(t, e.Start("m"))
		if s := waitPhase(t, e, PhaseActive); (len(s.Hints) == 0) != owned {
			t.Errorf("time machine %v: %d hints after leaving and coming back", owned, len(s.Hints))
		}
	}
}

func TestAchievements(t *testing.T) {
	a := &fakeArena{}
	m := testBoss(1)
	e := rich(t, a, nil, m)
	must(t, e.Start("boss"))
	waitPhase(t, e, PhaseFailed)
	must(t, e.Start("boss"))
	waitPhase(t, e, PhaseActive)
	objs := []*unstructured.Unstructured{pod("a", "r/w:latest"), pod("b", "x")}
	a.objects.Store(&objs)
	a.fixed.Store(true)
	waitPhase(t, e, PhaseCompleted)
	p, err := e.store.Profile(context.Background())
	must(t, err)
	for _, id := range []string{"hello-world", "no-force", "blameless", "works-on-latest", "one-core"} {
		if !slices.Contains(p.Achievements, id) {
			t.Errorf("%s is missing from %v", id, p.Achievements)
		}
	}
	for _, id := range []string{"it-was-dns", "second-life", "capex", "overtime"} {
		if slices.Contains(p.Achievements, id) {
			t.Errorf("%s came for free", id)
		}
	}
}

func TestFailedSetupLeavesAnEmptyArena(t *testing.T) {
	a := &fakeArena{}
	e, stop := boot(t, a, filepath.Join(t.TempDir(), "k.db"), time.Hour)
	defer stop()
	waitPhase(t, e, PhaseIdle)
	a.failApply.Store(true)
	before := a.resets.Load()
	must(t, e.Start("m"))
	if s := waitPhase(t, e, PhaseIdle); s.Notice != NoticeSetupFailed {
		t.Errorf("notice is %q", s.Notice)
	}
	if n := a.resets.Load() - before; n != 2 {
		t.Errorf("%d resets, want one before and one after", n)
	}
}

func TestActiveMissionSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	a := &fakeArena{}
	e, stop := boot(t, a, path, time.Hour)
	waitPhase(t, e, PhaseIdle)
	must(t, e.Start("m"))
	first := waitPhase(t, e, PhaseActive)
	must(t, e.Hint())
	stop()

	resets := a.resets.Load()
	e, stop = boot(t, a, path, time.Hour)
	defer stop()
	s := waitPhase(t, e, PhaseActive)
	if len(s.Hints) != 1 || s.StartedAt/1000 != first.StartedAt/1000 {
		t.Errorf("resumed as %+v", s)
	}
	if a.resets.Load() != resets {
		t.Error("the restart emptied the arena of an active mission")
	}
	if _, p := e.State(); p.NetworkPolicy != cluster.Unknown {
		t.Error("the probe ran next to an active mission")
	}
	must(t, e.Stop())
	waitPhase(t, e, PhaseIdle)
	if _, p := e.State(); p.NetworkPolicy != cluster.Yes {
		t.Errorf("after the mission the probe says %q", p.NetworkPolicy)
	}
}

func TestIdleMissionIsClosed(t *testing.T) {
	a := &fakeArena{}
	e, stop := boot(t, a, filepath.Join(t.TempDir(), "k.db"), 200*time.Millisecond)
	defer stop()
	waitPhase(t, e, PhaseIdle)
	must(t, e.Start("m"))
	waitPhase(t, e, PhaseActive)
	if s := waitPhase(t, e, PhaseIdle); s.Notice != NoticeInactive {
		t.Errorf("notice is %q", s.Notice)
	}
}
