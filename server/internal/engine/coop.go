package engine

import (
	"context"
	"maps"
	"strconv"
	"time"

	"kubesouls/internal/mission"
	"kubesouls/internal/store"
	"kubesouls/internal/trophy"
)

// CoopState is what a mission for two shows more than the others.
type CoopState struct {
	Game        string         `json:"game"`   // different for each game
	Phase       int            `json:"phase"`  // from 1
	Phases      []mission.Text `json:"phases"` // titles of the phases that have opened
	Total       int            `json:"total"`  // how many phases there are
	Tasks       []TaskState    `json:"tasks"`  // of the current phase
	Goal        GoalState      `json:"goal"`
	StableSince int64          `json:"stableSince,omitempty"` // unix milliseconds, while everything passes
	StableFor   int            `json:"stableFor"`             // seconds
	Held        bool           `json:"held"`                  // time and error budget stand still
	Hints       int            `json:"hints"`                 // seen by the team
}

type TaskState struct {
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	Title     mission.Text    `json:"title"`
	Goals     []mission.Check `json:"goals"`
	Checks    []bool          `json:"checks"`
	Done      bool            `json:"done"`
	Hints     []mission.Text  `json:"hints"`
	HintCount int             `json:"hintCount"`
}

// GoalState has checks only in the last phase.
type GoalState struct {
	Title  mission.Text    `json:"title"`
	Goals  []mission.Check `json:"goals"`
	Checks []bool          `json:"checks"`
}

// coopState splits the checks of the phase between its tasks. It needs e.mu.
func (e *Engine) coopState(s State) *CoopState {
	m := e.find(s.MissionID)
	if m == nil || m.Spec.Coop == nil {
		return nil
	}
	out := &CoopState{Game: e.active.Coop.Game, Total: len(m.Waves), Phases: []mission.Text{}, Tasks: []TaskState{}, Held: e.held,
		Goal: GoalState{Title: m.Spec.Coop.Goal.Title, Goals: []mission.Check{}, Checks: []bool{}}}
	if s.Phase != PhaseActive && s.Phase != PhaseCompleted && s.Phase != PhaseFailed {
		return out
	}
	out.Phase, out.Hints = e.active.Wave, e.active.Hints
	out.StableFor = int(m.Stable(e.active.Wave) / time.Second)
	if !e.stable.IsZero() {
		out.StableSince = e.stable.UnixMilli()
	}
	for _, p := range m.Spec.Coop.Phases[:e.active.Wave] {
		out.Phases = append(out.Phases, p.Title)
	}
	at := 0
	for _, t := range m.Waves[e.active.Wave-1].Tasks {
		n := at + len(t.Checks)
		if e.active.Sim && len(t.SimChecks) > 0 {
			n = at + len(t.SimChecks)
		}
		x := TaskState{ID: t.ID, Role: t.Role, Title: t.Title, Goals: s.Goals[at:n], Checks: s.Checks[at:n], Done: true, HintCount: len(t.Hints)}
		for _, ok := range x.Checks {
			x.Done = x.Done && ok
		}
		x.Hints = append([]mission.Text{}, t.Hints[:min(e.active.Coop.Hints[t.ID], len(t.Hints))]...)
		out.Tasks = append(out.Tasks, x)
		at = n
	}
	out.Goal.Goals, out.Goal.Checks = s.Goals[at:], s.Checks[at:]
	return out
}

// StartCoop breaks the arena for a mission for two. Nothing carries over from
// an earlier game: the two may have been others.
func (e *Engine) StartCoop(id string) error {
	m := e.find(id)
	if m == nil || m.Spec.Coop == nil {
		return ErrUnknown
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Phase != PhaseIdle {
		return ErrBusy
	}
	p, err := e.store.Profile(e.ctx)
	if err != nil {
		return err
	}
	e.held = false
	e.launch(m, p, store.Attempt{}, store.Coop{Game: strconv.FormatInt(time.Now().UnixNano(), 36)})
	return nil
}

// Hold stops the clock and the error budget while the guest is away.
func (e *Engine) Hold(on bool) {
	e.mu.Lock()
	changed := e.held != on
	e.held = on
	e.mu.Unlock()
	if changed {
		go e.notify()
	}
}

// TaskHint reveals the next hint of a task of the current phase. role is ""
// for who plays both.
func (e *Engine) TaskHint(task, role string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	m := e.find(e.state.MissionID)
	if e.state.Phase != PhaseActive || m == nil || m.Spec.Coop == nil {
		return ErrBusy
	}
	for _, t := range m.Waves[e.active.Wave-1].Tasks {
		if t.ID != task || (role != "" && t.Role != role) {
			continue
		}
		next := e.active
		next.Coop.Hints = maps.Clone(next.Coop.Hints)
		if next.Coop.Hints == nil {
			next.Coop.Hints = map[string]int{}
		}
		if next.Coop.Hints[task] >= len(t.Hints) {
			return ErrNoHint
		}
		next.Coop.Hints[task]++
		next.Hints++
		if err := e.store.SaveActive(e.ctx, next); err != nil {
			return err
		}
		e.activity = time.Now()
		e.active = next
		go e.notify()
		return nil
	}
	return ErrUnknown
}

// Find returns a mission by its ID, of the campaign, for two or generated.
func (e *Engine) Find(id string) *mission.Mission { return e.find(id) }

// Reward pays a guest, in the guest's own save, for a game that was played on
// the cluster of the host.
func (e *Engine) Reward(ctx context.Context, m *mission.Mission, stars store.Stars, seconds int) (store.Earned, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	earned, err := e.store.Complete(ctx, m.Metadata.ID, m.Metadata.World, m.Spec.Difficulty, stars, seconds)
	if err != nil {
		return earned, err
	}
	e.award(ctx, trophy.Facts{})
	go e.notify()
	return earned, nil
}
