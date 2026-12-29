// Package engine runs one mission at a time: it breaks the arena, watches the
// player repair it, and pays the reward.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"kubesouls/internal/cluster"
	"kubesouls/internal/loot"
	"kubesouls/internal/mission"
	"kubesouls/internal/oncall"
	"kubesouls/internal/shop"
	"kubesouls/internal/store"
	"kubesouls/internal/trophy"
)

const (
	PhaseBooting   = "booting"   // preflight in progress
	PhaseIdle      = "idle"      // empty arena
	PhaseStarting  = "starting"  // setup in progress
	PhaseActive    = "active"    // the player is working
	PhaseCompleted = "completed" // solved, the arena stays up for the debrief
	PhaseFailed    = "failed"    // the error budget is used up
	PhaseStopping  = "stopping"  // reset in progress
)

const (
	shieldTime    = 20 * time.Second
	overdriveTime = 60 * time.Second
	respawnShare  = 30 // percent of the error budget
)

// Notices explain a phase change that the player did not ask for.
const (
	NoticeInactive    = "inactive"
	NoticeSetupFailed = "setupFailed"
	NoticeResetFailed = "resetFailed"
)

var (
	ErrBusy    = errors.New("busy")
	ErrUnknown = errors.New("unknown mission")
	ErrNoHint  = errors.New("no more hints")
	ErrLocked  = errors.New("finish the previous mission first")
	ErrPower   = errors.New("this upgrade cannot be used now")
)

// Arena is the part of the cluster that the engine needs.
type Arena interface {
	Reset(context.Context) error
	Apply(context.Context, []*unstructured.Unstructured) ([]*unstructured.Unstructured, error)
	Objects(context.Context) ([]*unstructured.Unstructured, error)
	Check(context.Context, mission.Check) bool
	QuickPreflight(context.Context) cluster.Preflight
	ProbeNetworkPolicy(context.Context) cluster.Feature
}

type State struct {
	Phase     string          `json:"phase"`
	Notice    string          `json:"notice,omitempty"`
	MissionID string          `json:"missionId,omitempty"`
	StartedAt int64           `json:"startedAt,omitempty"` // unix milliseconds
	Hints     []mission.Text  `json:"hints"`
	Goals     []mission.Check `json:"goals"`               // of the waves so far
	Checks    []bool          `json:"checks"`              // one for each goal
	Hidden    int             `json:"hidden"`              // goals of the waves to come
	Budget    *int            `json:"budget,omitempty"`    // error budget left, in percent; bosses and shifts only
	Powers    []Power         `json:"powers"`              // upgrades that work in a boss fight
	Simulated string          `json:"simulated,omitempty"` // the feature that the cluster lacks
	Earned    *store.Earned   `json:"earned,omitempty"`
	Coop      *CoopState      `json:"coop,omitempty"`
}

// Power is an owned upgrade that works once in each boss fight or shift.
type Power struct {
	ID    string `json:"id"`
	Used  bool   `json:"used"`
	Until int64  `json:"until,omitempty"` // unix milliseconds, while it works
	Auto  bool   `json:"auto"`            // it needs no button
}

type Engine struct {
	arena    Arena
	store    *store.Store
	missions []*mission.Mission
	library  *oncall.Library // nil without the On-Call Mode
	notify   func()

	// Coop are the missions for two. Set them before Run.
	Coop []*mission.Mission

	idle time.Duration
	tick time.Duration

	mu        sync.Mutex
	ctx       context.Context // life of the server
	state     State
	preflight cluster.Preflight
	probed    bool         // the NetworkPolicy probe needs an empty arena, and runs once
	active    store.Active // what a restart needs
	baseline  snapshot
	cancel    context.CancelFunc // stops the check loop
	loopDone  chan struct{}
	activity  time.Time
	upgrades  store.Profile // as the mission began: the shop is closed until its end
	clock     *time.Location
	held      bool      // a co-op game waits for the guest
	stable    time.Time // since when all the checks pass

	shift atomic.Pointer[mission.Mission] // the last one that find generated

	// Unlocked opens every mission from the start. Set it before Run.
	Unlocked bool
}

func New(a Arena, s *store.Store, missions []*mission.Mission, library *oncall.Library, idle time.Duration, notify func()) *Engine {
	return &Engine{
		arena: a, store: s, missions: missions, library: library, notify: notify, idle: idle, tick: time.Second,
		state:     State{Phase: PhaseBooting},
		preflight: cluster.Preflight{StorageClass: cluster.Unknown, MetricsServer: cluster.Unknown, NetworkPolicy: cluster.Unknown},
		activity:  time.Now(),
		clock:     time.UTC,
	}
}

func (e *Engine) Missions() []*mission.Mission { return e.missions }

func (e *Engine) find(id string) *mission.Mission {
	for _, m := range e.missions {
		if m.Metadata.ID == id {
			return m
		}
	}
	for _, m := range e.Coop {
		if m.Metadata.ID == id {
			return m
		}
	}
	if e.library == nil {
		return nil
	}
	if m := e.shift.Load(); m != nil && m.Metadata.ID == id {
		return m
	}
	generate := e.library.Generate
	code, ok := strings.CutPrefix(id, oncall.Prefix)
	if !ok {
		generate = e.library.GenerateDuo
		if code, ok = strings.CutPrefix(id, oncall.DuoPrefix); !ok {
			return nil
		}
	}
	m, err := generate(code)
	if err != nil {
		return nil
	}
	e.shift.Store(m)
	return m
}

// Library is what generates the shifts, or nil.
func (e *Engine) Library() *oncall.Library { return e.library }

// Shift returns the mission in play if it is not one of the campaign, or nil:
// a shift, or a mission for two.
func (e *Engine) Shift() *mission.Mission {
	e.mu.Lock()
	defer e.mu.Unlock()
	if m := e.find(e.state.MissionID); m != nil && (m.Shift != nil || m.Spec.Coop != nil) {
		return m
	}
	return nil
}

// firstWorld is the world that opens the On-Call Mode.
const firstWorld = 3

// OnCallOpen tells if the player has reached the world that opens the shifts.
func (e *Engine) OnCallOpen(p store.Profile) bool {
	if e.library == nil {
		return false
	}
	for _, m := range e.missions {
		if _, done := p.Results[m.Metadata.ID]; m.Metadata.World < firstWorld && !done && !e.Unlocked {
			return false
		}
	}
	return true
}

// State returns a copy that is safe to encode.
func (e *Engine) State() (State, cluster.Preflight) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.state
	s.Hints = append([]mission.Text{}, s.Hints...)
	s.Goals = append([]mission.Check{}, s.Goals...)
	s.Checks = append([]bool{}, s.Checks...)
	s.Powers = append([]Power{}, s.Powers...)
	s.Coop = e.coopState(s)
	return s, e.preflight
}

// Owns tells if the player had an upgrade when the mission began.
func (e *Engine) Owns(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.upgrades.Owns(id)
}

// Touch records that the player is present.
func (e *Engine) Touch() {
	e.mu.Lock()
	e.activity = time.Now()
	e.mu.Unlock()
}

// Run boots the engine, then closes idle missions until ctx ends. A mission
// that was active when the server stopped carries on where it was.
func (e *Engine) Run(ctx context.Context) {
	e.mu.Lock()
	e.ctx = ctx
	e.mu.Unlock()
	pre := e.arena.QuickPreflight(ctx)
	e.award(ctx, trophy.Facts{}) // for the saves of older versions
	active, err := e.store.LoadActive(ctx)
	if err != nil {
		slog.Error("cannot read the active mission", "error", err)
	}
	profile, err := e.store.Profile(ctx)
	if err != nil {
		slog.Error("cannot read the profile", "error", err)
	}
	if active != nil && e.find(active.MissionID) != nil {
		e.mu.Lock()
		e.upgrades = profile
		e.preflight = pre
		m := e.find(active.MissionID)
		if m.Spec.Coop == nil {
			active.Hints = min(active.Hints, len(m.Spec.Hints))
		}
		active.Wave = min(max(active.Wave, 1), len(m.Waves))
		if m.Timed() && active.Budget <= 0 {
			active.Budget = time.Second
		}
		baseline := snapshot{}
		if err := json.Unmarshal(active.Baseline, &baseline); err != nil {
			slog.Warn("no baseline for the Diff Lens", "error", err)
		}
		e.begin(m, *active, baseline)
		e.mu.Unlock()
		slog.Info("mission resumed", "mission", active.MissionID)
	} else {
		notice := ""
		e.mu.Lock()
		e.preflight = pre
		e.mu.Unlock()
		if err := e.clean(ctx); err != nil {
			notice = NoticeResetFailed
		}
		e.mu.Lock()
		e.state = State{Phase: PhaseIdle, Notice: notice}
		e.mu.Unlock()
	}
	e.notify()

	t := time.NewTicker(max(e.idle/60, 10*time.Millisecond))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.mu.Lock()
			expired := time.Since(e.activity) > e.idle
			e.mu.Unlock()
			if expired {
				_ = e.stop(NoticeInactive) // ErrBusy only means there is nothing to stop
			}
		}
	}
}

func (e *Engine) reset(ctx context.Context) error {
	err := e.arena.Reset(ctx)
	if err != nil {
		slog.Error("arena reset failed", "error", err)
	}
	return err
}

// clean empties the arena, then runs the NetworkPolicy probe if this server
// has not done it yet, as happens when it resumed a mission.
func (e *Engine) clean(ctx context.Context) error {
	err := e.reset(ctx)
	e.mu.Lock()
	skip := err != nil || e.probed
	e.probed = e.probed || err == nil
	e.mu.Unlock()
	if skip {
		return err
	}
	f := e.arena.ProbeNetworkPolicy(ctx)
	e.mu.Lock()
	e.preflight.NetworkPolicy = f
	slog.Info("preflight", "result", e.preflight)
	e.mu.Unlock()
	return e.reset(ctx)
}

// Locked tells if the mission before this one is still to be finished.
func (e *Engine) Locked(id string, p store.Profile) bool {
	if strings.HasPrefix(id, oncall.Prefix) {
		return !e.OnCallOpen(p)
	}
	for i, m := range e.missions {
		if m.Metadata.ID == id && i > 0 && !e.Unlocked {
			_, done := p.Results[e.missions[i-1].Metadata.ID]
			return !done
		}
	}
	return false
}

// SetClock tells the engine the time zone of the player, as minutes east of
// UTC. Only the achievements look at it.
func (e *Engine) SetClock(minutes int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.clock = time.FixedZone("player", min(max(minutes, -14*60), 14*60)*60)
}

// Start breaks the arena for a mission. It returns at once; the state says
// when the mission is ready. The hints seen and the time spent in an earlier,
// unfinished attempt still count, unless the player owns the Time Machine.
func (e *Engine) Start(id string) error {
	m := e.find(id)
	if m == nil || m.Spec.Coop != nil {
		return ErrUnknown
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Phase != PhaseIdle && e.state.Phase != PhaseCompleted && e.state.Phase != PhaseFailed {
		return ErrBusy
	}
	p, err := e.store.Profile(e.ctx)
	if err != nil {
		return err
	}
	if e.Locked(id, p) {
		return ErrLocked
	}
	old, err := e.store.LoadAttempt(e.ctx, id)
	if err != nil {
		return err
	}
	e.launch(m, p, old, store.Coop{})
	return nil
}

// Restart breaks the arena again, for a player who made a mess of it.
func (e *Engine) Restart() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Phase != PhaseActive {
		return ErrBusy
	}
	p, err := e.store.Profile(e.ctx)
	if err != nil {
		return err
	}
	a, err := e.store.LoadAttempt(e.ctx, e.active.MissionID)
	if err != nil {
		return err
	}
	a.Hints, a.Spent = e.active.Hints, time.Since(e.active.StartedAt)
	if err := e.store.SaveAttempt(e.ctx, e.active.MissionID, a); err != nil {
		return err
	}
	e.launch(e.find(e.active.MissionID), p, a, e.active.Coop)
	return nil
}

// launch leaves the current mission, if any, and sets up m. It needs e.mu.
func (e *Engine) launch(m *mission.Mission, p store.Profile, old store.Attempt, coop store.Coop) {
	if p.Owns(shop.TimeMachine) && m.Spec.Coop == nil {
		old.Hints, old.Spent = 0, 0
	}
	done := e.loopDone
	if e.cancel != nil {
		e.cancel()
	}
	e.activity = time.Now()
	e.upgrades = p
	e.state = State{Phase: PhaseStarting, MissionID: m.Metadata.ID}
	go func(ctx context.Context) {
		if done != nil {
			<-done
		}
		e.setup(ctx, m, old, coop)
	}(e.ctx)
	go e.notify()
}

func (e *Engine) setup(ctx context.Context, m *mission.Mission, old store.Attempt, coop store.Coop) {
	defer e.notify()
	err := e.reset(ctx)
	var made []*unstructured.Unstructured
	if err == nil {
		made, err = e.arena.Apply(ctx, m.Waves[0].Objects)
	}
	baseline := snapshot{}
	baseline.add(made)
	a := store.Active{MissionID: m.Metadata.ID, StartedAt: time.Now().Add(-old.Spent), Wave: 1, Hints: min(old.Hints, len(m.Spec.Hints)), Coop: coop}
	if m.Spec.Coop != nil {
		a.Hints = old.Hints // of all the tasks together
	}
	e.mu.Lock()
	a.Sim = e.preflight.Missing(m.Spec.Requires) != ""
	e.mu.Unlock()
	if m.Timed() {
		a.Budget = m.ErrorBudget()
	}
	if err == nil {
		a.Baseline, err = json.Marshal(baseline)
	}
	if err == nil {
		err = e.store.SaveActive(ctx, a)
	}
	if err != nil {
		slog.Error("mission setup failed", "mission", m.Metadata.ID, "error", err)
		_ = e.reset(ctx)
		e.mu.Lock()
		e.state = State{Phase: PhaseIdle, Notice: NoticeSetupFailed}
		e.mu.Unlock()
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.begin(m, a, baseline)
	slog.Info("mission started", "mission", m.Metadata.ID)
}

// begin shows a mission as active and starts its checks. It needs e.mu.
func (e *Engine) begin(m *mission.Mission, a store.Active, baseline snapshot) {
	e.active, e.baseline = a, baseline
	e.state = State{Phase: PhaseActive, MissionID: a.MissionID, StartedAt: a.StartedAt.UnixMilli()}
	if m.Spec.Coop == nil {
		e.state.Hints = m.Spec.Hints[:a.Hints]
	}
	e.stable = time.Time{}
	if a.Sim {
		// After a restart the probe has not run again, so name the feature
		// that is missing, or the first that the mission asks for.
		if e.state.Simulated = e.preflight.Missing(m.Spec.Requires); e.state.Simulated == "" {
			e.state.Simulated = m.Spec.Requires[0]
		}
	}
	e.showWaves(m)
	e.showBudget(m)
	e.showPowers(m)
	ctx, cancel := context.WithCancel(e.ctx)
	e.cancel = cancel
	e.loopDone = make(chan struct{})
	go e.loop(ctx, m, e.loopDone)
}

// showWaves reveals the goals of the waves that have arrived. It needs e.mu.
func (e *Engine) showWaves(m *mission.Mission) {
	old := e.state.Checks
	e.state.Goals = m.Checks(e.active.Wave, e.active.Sim)
	e.state.Checks = make([]bool, len(e.state.Goals))
	if m.Spec.Coop != nil {
		e.state.Hidden = len(m.Waves) - e.active.Wave // phases, and not one of them is a repeat
		return
	}
	copy(e.state.Checks, old)
	e.state.Hidden = len(m.Checks(len(m.Waves), e.active.Sim)) - len(e.state.Goals)
}

// showPowers tells if anything changed. It needs e.mu.
func (e *Engine) showPowers(m *mission.Mission) bool {
	if !m.Timed() || m.Spec.Coop != nil {
		return false
	}
	now := time.Now().UnixMilli()
	timed := func(id string, until int64) Power {
		p := Power{ID: id, Used: until != 0}
		if until > now {
			p.Until = until
		}
		return p
	}
	var out []Power
	for _, p := range []Power{
		timed(shop.ReadinessShield, e.active.Powers.ShieldUntil),
		timed(shop.HPAOverdrive, e.active.Powers.OverdriveUntil),
		{ID: shop.LivenessRespawn, Used: e.active.Powers.Respawned, Auto: true},
	} {
		if e.upgrades.Owns(p.ID) {
			out = append(out, p)
		}
	}
	changed := !slices.Equal(out, e.state.Powers)
	e.state.Powers = out
	return changed
}

// Use switches on an upgrade in a boss fight.
func (e *Engine) Use(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	m := e.find(e.state.MissionID)
	if e.state.Phase != PhaseActive || !m.Timed() || m.Spec.Coop != nil || !e.upgrades.Owns(id) {
		return ErrPower
	}
	next := e.active
	switch {
	case id == shop.ReadinessShield && next.Powers.ShieldUntil == 0:
		next.Powers.ShieldUntil = time.Now().Add(shieldTime).UnixMilli()
	case id == shop.HPAOverdrive && next.Powers.OverdriveUntil == 0:
		next.Powers.OverdriveUntil = time.Now().Add(overdriveTime).UnixMilli()
	default:
		return ErrPower
	}
	if err := e.store.SaveActive(e.ctx, next); err != nil {
		return err
	}
	e.activity = time.Now()
	e.active = next
	e.showPowers(m)
	go e.notify()
	return nil
}

// drain takes the time that passed off the error budget. It needs e.mu.
func (e *Engine) drain(m *mission.Mission, now time.Time, passed time.Duration) {
	switch ms := now.UnixMilli(); {
	case ms < e.active.Powers.ShieldUntil:
		return
	case ms < e.active.Powers.OverdriveUntil:
		passed /= 2
	}
	e.active.Budget -= passed
	if e.active.Budget <= 0 && m.Spec.Coop == nil && e.upgrades.Owns(shop.LivenessRespawn) && !e.active.Powers.Respawned {
		e.active.Powers.Respawned = true
		e.active.Budget = m.ErrorBudget() * respawnShare / 100
	}
}

// showBudget tells if the visible percentage changed. It needs e.mu.
func (e *Engine) showBudget(m *mission.Mission) bool {
	if !m.Burns(e.active.Wave) {
		return false
	}
	total := m.ErrorBudget()
	pct := int(math.Ceil(100 * float64(max(e.active.Budget, 0)) / float64(total)))
	changed := e.state.Budget == nil || *e.state.Budget != pct
	e.state.Budget = &pct
	return changed
}

// loop repeats the checks until all of them hold for the time that the
// mission asks for.
func (e *Engine) loop(ctx context.Context, m *mission.Mission, done chan struct{}) {
	defer close(done)
	t := time.NewTicker(e.tick)
	defer t.Stop()
	var since, saved time.Time
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		e.mu.Lock()
		goals := e.state.Goals
		e.mu.Unlock()
		results := make([]bool, len(goals))
		all := true
		for i, c := range goals {
			results[i] = e.arena.Check(ctx, c)
			all = all && results[i]
		}
		e.mu.Lock()
		if ctx.Err() != nil { // under the lock: the state may already be of another mission
			e.mu.Unlock()
			return
		}
		changed := false
		for i := range results {
			changed = changed || results[i] != e.state.Checks[i]
		}
		e.state.Checks = results
		now := time.Now()
		if e.held { // the clock of the players stands still
			e.active.StartedAt = e.active.StartedAt.Add(now.Sub(last))
			e.state.StartedAt = e.active.StartedAt.UnixMilli()
			changed = true
		}
		if all != !e.stable.IsZero() {
			changed = true
			e.stable = time.Time{}
			if all {
				e.stable = now
			}
		}
		if m.Timed() {
			if !all && !e.held && m.Burns(e.active.Wave) {
				e.drain(m, now, now.Sub(last))
			}
			changed = e.showBudget(m) || changed
			changed = e.showPowers(m) || changed
			if e.active.Budget <= 0 {
				e.state.Phase = PhaseFailed
				e.recordDefeat(ctx)
				e.mu.Unlock()
				slog.Info("error budget used up", "mission", m.Metadata.ID)
				e.notify()
				return
			}
			if !all && now.Sub(saved) > 5*time.Second {
				saved = now
				if err := e.store.SaveActive(ctx, e.active); err != nil {
					slog.Error("cannot save the error budget", "error", err)
				}
			}
		}
		last = now
		e.mu.Unlock()
		if changed {
			e.notify()
		}
		if !all {
			since = time.Time{}
			continue
		}
		if since.IsZero() {
			since = time.Now()
		}
		e.mu.Lock()
		wait := m.Stable(e.active.Wave)
		e.mu.Unlock()
		if time.Since(since) < wait {
			continue
		}
		e.mu.Lock()
		more := e.state.Hidden > 0
		e.mu.Unlock()
		if more {
			if e.nextWave(ctx, m) {
				since = time.Time{}
			}
			last = time.Now() // creating the wave costs no budget
			continue
		}
		if e.complete(ctx, m, since) {
			return
		}
	}
}

// recordDefeat closes the mission and keeps the hints seen. The clock of the
// next attempt starts from zero. It needs e.mu.
func (e *Engine) recordDefeat(ctx context.Context) {
	a, err := e.store.LoadAttempt(ctx, e.active.MissionID)
	if err == nil {
		err = e.store.SaveAttempt(ctx, e.active.MissionID, store.Attempt{Hints: e.active.Hints, Failures: a.Failures + 1})
	}
	if err == nil {
		err = e.store.ClearActive(ctx)
	}
	if err != nil {
		slog.Error("cannot record the defeat", "error", err)
	}
}

// nextWave makes the boss grow another head. On failure the loop tries again.
func (e *Engine) nextWave(ctx context.Context, m *mission.Mission) bool {
	e.mu.Lock()
	n := e.active.Wave
	e.mu.Unlock()
	made, err := e.arena.Apply(ctx, m.Waves[n].Objects)
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	if err == nil {
		e.baseline.add(made)
		e.active.Wave = n + 1
		if e.active.Baseline, err = json.Marshal(e.baseline); err == nil {
			err = e.store.SaveActive(ctx, e.active)
		}
		e.showWaves(m)
		e.showBudget(m)
		e.stable = time.Time{}
		go e.notify()
	}
	if err != nil {
		slog.Error("cannot start the next wave", "mission", m.Metadata.ID, "error", err)
	}
	return e.active.Wave > n
}

// Diff lists what changed in the arena since the mission began.
func (e *Engine) Diff(ctx context.Context) ([]Change, error) {
	p, err := e.store.Profile(ctx)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	ready := e.state.Phase == PhaseActive || e.state.Phase == PhaseCompleted || e.state.Phase == PhaseFailed
	e.mu.Unlock()
	if !ready || !p.Owns(shop.DiffLens) {
		return nil, ErrBusy
	}
	objs, err := e.arena.Objects(ctx)
	if err != nil {
		return nil, err
	}
	now := snapshot{}
	now.add(objs)
	e.mu.Lock()
	defer e.mu.Unlock()
	return diff(e.baseline, now), nil
}

// Buy pays for an upgrade. The shop is closed during a mission, so that an
// upgrade cannot change the rules halfway.
func (e *Engine) Buy(ctx context.Context, id string) error {
	u, ok := shop.Find(id)
	if !ok {
		return ErrUnknown
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Phase != PhaseIdle {
		return ErrBusy
	}
	if err := e.store.Buy(ctx, u.ID, u.Price); err != nil {
		return err
	}
	e.activity = time.Now()
	e.award(ctx, trophy.Facts{})
	go e.notify()
	return nil
}

// OpenPack opens a pack that a mission with all its stars gave. Collectibles
// change nothing in a mission, so any moment is good.
func (e *Engine) OpenPack(ctx context.Context) ([]store.Card, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	cards, err := e.store.OpenPack(ctx, func(owned map[string]int) []string { return loot.Draw(owned, rand.IntN) }, loot.CopyPay)
	if err != nil {
		return nil, err
	}
	e.activity = time.Now()
	e.award(ctx, trophy.Facts{})
	go e.notify()
	return cards, nil
}

// award adds the achievements that the facts deserve. A failure costs nothing
// else, and the next mission tries again. It needs e.mu.
func (e *Engine) award(ctx context.Context, f trophy.Facts) {
	var err error
	if f.Profile, err = e.store.Profile(ctx); err == nil {
		f.Campaign = map[int][]string{}
		for _, m := range e.missions {
			f.Campaign[m.Metadata.World] = append(f.Campaign[m.Metadata.World], m.Metadata.ID)
		}
		f.PlayerClock = time.Now().In(e.clock)
		err = e.store.Award(ctx, trophy.Earned(f))
	}
	if err != nil {
		slog.Error("cannot save the achievements", "error", err)
	}
}

// usesLatest looks for pods, or templates of pods, with an image tagged
// :latest.
func usesLatest(s snapshot) bool {
	for _, leaves := range s {
		for path, v := range leaves {
			if strings.HasSuffix(path, "].image") && strings.HasSuffix(v, ":latest") {
				return true
			}
		}
	}
	return false
}

// complete pays the reward. solved is when the checks started to pass, so the
// stability wait does not count against the player.
func (e *Engine) complete(ctx context.Context, m *mission.Mission, solved time.Time) bool {
	facts := trophy.Facts{Mission: m.Metadata.ID, Boss: m.Timed() && m.Shift == nil, Recreated: true, Estimated: m.Spec.EstimatedMinutes * 60}
	objs, objsErr := e.arena.Objects(ctx)
	now := snapshot{}
	now.add(objs)
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		return true // stopped in the meantime
	}
	p, err := e.store.Profile(ctx)
	if err != nil {
		slog.Error("cannot read the profile, will retry", "error", err)
		return false
	}
	free := 0
	if p.Owns(shop.Sidecar) && m.Spec.Coop == nil {
		free = 1 // Bit gives the first hint away
	}
	took := solved.Sub(e.active.StartedAt)
	if objsErr != nil {
		slog.Warn("no list of the objects for the achievements", "error", objsErr)
	} else {
		facts.Recreated, facts.LatestTag = recreated(e.baseline, now), usesLatest(now)
	}
	if e.state.Budget != nil {
		facts.BudgetPct = *e.state.Budget
	}
	facts.Hints, facts.Seconds, facts.Respawned = e.active.Hints, int(took.Seconds()), e.active.Powers.Respawned
	if m.Shift != nil {
		facts.Shift = m.Shift.Difficulty
		facts.Daily = m.Shift.Code == e.library.Daily(e.active.StartedAt) || m.Shift.Code == e.library.Daily(time.Now())
	}
	if a, err := e.store.LoadAttempt(ctx, m.Metadata.ID); err == nil {
		facts.Failures = a.Failures
	}
	if m.Spec.Coop != nil {
		facts = trophy.Facts{} // the achievements of the campaign are for who plays alone
	}
	stars := store.StarCompleted
	if e.active.Hints <= free {
		stars |= store.StarNoHints
	}
	if took <= time.Duration(m.Spec.EstimatedMinutes)*time.Minute {
		stars |= store.StarInTime
	}
	earned, err := e.store.Complete(ctx, m.Metadata.ID, m.Metadata.World, m.Spec.Difficulty, stars, int(took.Seconds()))
	if err != nil {
		slog.Error("cannot save the result, will retry", "error", err)
		return false
	}
	e.award(ctx, facts)
	e.state.Phase = PhaseCompleted
	e.state.Earned = &earned
	slog.Info("mission completed", "mission", m.Metadata.ID, "stars", earned.Stars, "seconds", earned.Seconds)
	go e.notify()
	return true
}

// Hint reveals the next hint of the active mission.
func (e *Engine) Hint() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Phase != PhaseActive {
		return ErrBusy
	}
	m := e.find(e.state.MissionID)
	next := e.active
	next.Hints++
	n := next.Hints
	if n > len(m.Spec.Hints) || m.Spec.Coop != nil {
		return ErrNoHint
	}
	if err := e.store.SaveActive(e.ctx, next); err != nil {
		return err
	}
	e.activity = time.Now()
	e.active = next
	e.state.Hints = m.Spec.Hints[:n]
	go e.notify()
	return nil
}

// Stop leaves the mission, solved or not, and empties the arena.
func (e *Engine) Stop() error { return e.stop("") }

func (e *Engine) stop(notice string) error {
	e.mu.Lock()
	if e.state.Phase != PhaseActive && e.state.Phase != PhaseCompleted && e.state.Phase != PhaseFailed {
		e.mu.Unlock()
		return ErrBusy
	}
	e.cancel()
	done, ctx := e.loopDone, e.ctx
	if m := e.find(e.active.MissionID); e.state.Phase == PhaseActive && m != nil && m.Spec.Coop == nil {
		// The time without the player, before a mission closes by itself, is free.
		until := time.Now()
		if notice == NoticeInactive {
			until = e.activity
		}
		a, err := e.store.LoadAttempt(ctx, e.active.MissionID)
		if err == nil {
			a.Hints, a.Spent = e.active.Hints, max(until.Sub(e.active.StartedAt), 0)
			err = e.store.SaveAttempt(ctx, e.active.MissionID, a)
		}
		if err != nil {
			slog.Error("cannot save the attempt", "error", err)
		}
	}
	e.activity = time.Now()
	e.held = false
	e.state = State{Phase: PhaseStopping, MissionID: e.state.MissionID}
	e.mu.Unlock()
	e.notify()

	go func() {
		<-done
		if err := e.store.ClearActive(ctx); err != nil {
			slog.Error("cannot clear the active mission", "error", err)
		}
		if err := e.clean(ctx); err != nil {
			notice = NoticeResetFailed
		}
		e.mu.Lock()
		e.state = State{Phase: PhaseIdle, Notice: notice}
		e.mu.Unlock()
		e.notify()
	}()
	return nil
}
