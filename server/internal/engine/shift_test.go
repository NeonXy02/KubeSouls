package engine

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"kubesouls/internal/mission"
	"kubesouls/internal/oncall"
)

var testLibrary = func() *oncall.Library {
	l, err := oncall.Load("../../../charts/kubesouls/oncall", mission.Vars{WorkloadImage: "r/w:1", WorkloadRepo: "r/w", WorkloadTag: "1"})
	if err != nil {
		panic(err)
	}
	return l
}()

// A shift opens after the second world, pays like a mission of its
// difficulty, and only once for each code.
func TestShift(t *testing.T) {
	a := &fakeArena{}
	path := filepath.Join(t.TempDir(), "k.db")
	e, stop := boot(t, a, path, time.Hour, testMission("m"))
	waitPhase(t, e, PhaseIdle)
	id := oncall.Prefix + testLibrary.Code(4, 42)
	if err := e.Start(id); !errors.Is(err, ErrLocked) {
		t.Fatalf("a new player starts a shift: %v", err)
	}
	if err := e.Start(oncall.Prefix + "nonsense"); !errors.Is(err, ErrUnknown) {
		t.Error(err)
	}
	must(t, e.Start("m"))
	waitPhase(t, e, PhaseActive)
	a.fixed.Store(true)
	waitPhase(t, e, PhaseCompleted)

	a.down.Store(true)
	must(t, e.Start(id))
	s := waitPhase(t, e, PhaseActive)
	if s.Budget == nil || e.Shift() == nil || s.Hidden != 0 {
		t.Errorf("state %+v", s)
	}
	stop()

	// A restarted server generates the same shift again.
	e, stop = boot(t, a, path, time.Hour, testMission("m"))
	defer stop()
	if s := waitPhase(t, e, PhaseActive); s.MissionID != id {
		t.Fatalf("resumed %q", s.MissionID)
	}
	m := e.Shift()
	m.Spec.StableForSeconds = 0
	a.fixed.Store(true)
	a.down.Store(false)
	s = waitPhase(t, e, PhaseCompleted)
	if s.Earned.Millicores != 640 {
		t.Errorf("earned %+v", s.Earned)
	}
	p, err := e.store.Profile(t.Context())
	must(t, err)
	if p.Shifts != 1 || len(p.Results) != 1 {
		t.Errorf("profile %+v", p)
	}
	if !slices.Contains(p.Achievements, "on-call") {
		t.Errorf("no achievement for the first shift in %v", p.Achievements)
	}
	if slices.Contains(p.Achievements, "no-force") {
		t.Error("a shift counts as a boss")
	}
}
