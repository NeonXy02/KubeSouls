package oncall

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"kubesouls/internal/mission"
)

// DuoPrefix marks the mission IDs of the shifts for two. The rest is the code.
const DuoPrefix = mission.CoopPrefix + "call-"

// both makes a briefing speak to two people.
var both = strings.NewReplacer("Di turno ci sei tu,", "Di turno ci siete voi due,", "Fai tornare", "Fate tornare", "You are on call", "The two of you are on call")

// duoMark ends the codes for two, so that nobody tries them alone.
const duoMark = "-2P"

// Both roles always have something to do, so there are no shifts with one
// fault. Nobody lies here either: two players already have enough opinions.
var duoLevels = []Level{
	{1, 2, 2, 0, 8, 5, 0},
	{2, 3, 3, 0, 11, 7, 0},
	{3, 4, 4, 0, 14, 9, 0},
	{4, 5, 4, 0, 17, 11, 1},
	{5, 6, 4, 0, 20, 13, 2},
}

func DuoLevels() []Level { return duoLevels }

// CodeDuo writes the shareable code of a shift for two, such as 7K3-0QX4MB-2P.
func (l *Library) CodeDuo(difficulty int, seed uint32) string {
	return fmt.Sprintf("%s%d-%s%s", l.duo, difficulty, encode(seed&seedMask, seedChars), duoMark)
}

// RandomDuo returns the code of a new shift for two.
func (l *Library) RandomDuo(difficulty int) (string, error) {
	if difficulty < 1 || difficulty > len(duoLevels) {
		return "", ErrCode
	}
	return l.CodeDuo(difficulty, rand.Uint32()), nil
}

func other(role string) string {
	if role == mission.RoleDev {
		return mission.RolePlatform
	}
	return mission.RoleDev
}

// GenerateDuo builds the shift for two of a code: a co-op mission with one
// phase, and one task for each role.
func (l *Library) GenerateDuo(code string) (*mission.Mission, error) {
	plain, ok := strings.CutSuffix(clean(code), duoMark)
	if !ok {
		return nil, ErrCode
	}
	level, seed, err := parse(plain, l.duo, duoLevels)
	if err != nil {
		return nil, err
	}
	d := dice(1<<40 | uint64(level.Difficulty)<<32 | uint64(seed))
	first := []string{mission.RoleDev, mission.RolePlatform}[d.roll(2)]
	apps, err := l.plan(level, &d, first, other(first))
	if err != nil {
		return nil, err
	}
	m, err := l.assemble(l.CodeDuo(level.Difficulty, seed), level, apps, &d)
	if err != nil {
		return nil, err
	}
	m.Metadata.ID = DuoPrefix + m.Shift.Code
	m.Spec.Boss, m.Spec.Hints = nil, nil
	m.Spec.Briefing = mission.Text{IT: both.Replace(m.Spec.Briefing.IT), EN: both.Replace(m.Spec.Briefing.EN)}
	w := &m.Waves[0]
	w.Tasks = []mission.Task{l.task(mission.RoleDev, apps), l.task(mission.RolePlatform, apps)}

	goal := mission.Goal{StableForSeconds: 10, Title: mission.Text{
		IT: "Tutti i servizi rispondono insieme per 10 secondi", EN: "All the services answer together for 10 seconds"}}
	var sim []mission.Check
	for _, a := range apps {
		c := mission.Check{Type: "httpGet", Service: a.name, Port: 80, ExpectStatus: 200}
		goal.Checks = append(goal.Checks, c)
		if !slices.ContainsFunc(a.faults, func(f *Fault) bool { return f.SimReplacesApp }) {
			sim = append(sim, c)
		}
	}
	w.Checks, w.SimChecks = nil, nil
	for _, t := range w.Tasks {
		w.Checks = append(w.Checks, t.Checks...)
		w.SimChecks = append(w.SimChecks, t.SimChecks...)
	}
	w.Checks, w.SimChecks = append(w.Checks, goal.Checks...), append(w.SimChecks, sim...)
	if len(m.Spec.Requires) == 0 {
		w.SimChecks = nil
	}
	m.Spec.Coop = &mission.Coop{ErrorBudgetSeconds: level.Minutes * 60, Goal: goal,
		Phases: []mission.Phase{{Title: mission.Text{IT: "Un turno, due pager", EN: "One Shift, Two Pagers"}, Tasks: w.Tasks}}}

	m.Shift.Solution = ""
	for _, stage := range stages {
		for _, a := range apps {
			for _, f := range a.faults {
				if f.Stage != stage {
					continue
				}
				solve, then := f.Solve, ""
				if f.Duo != nil {
					solve, then = f.Duo.Solve, f.Duo.Then
				}
				m.Shift.Steps = append(m.Shift.Steps, mission.Step{Role: f.Role, Script: l.render(a.name, solve)})
				if then != "" {
					m.Shift.Steps = append(m.Shift.Steps, mission.Step{Role: other(f.Role), Script: l.render(a.name, then)})
				}
			}
		}
	}
	return m, nil
}

// task collects what a role has to repair. An application with a fault for
// each role is in both tasks: they get it back together.
func (l *Library) task(role string, apps []app) mission.Task {
	t := mission.Task{ID: role, Role: role}
	var second, extra []mission.Text
	var services []string
	for _, a := range apps {
		answers := mission.Check{Type: "httpGet", Service: a.name, Port: 80, ExpectStatus: 200}
		var checks, sim []mission.Check
		alone := false
		text := func(x mission.Text) mission.Text {
			return mission.Text{IT: l.render(a.name, x.IT), EN: l.render(a.name, x.EN)}
		}
		mine := false
		for _, f := range a.faults {
			if f.Role != role {
				continue
			}
			mine = true
			own := l.checks(a.name, f.Checks)
			checks = append(checks, own...)
			if f.Requires != "" {
				own, alone = l.checks(a.name, f.SimChecks), f.SimReplacesApp
			}
			sim = append(sim, own...)
			t.Hints = append(t.Hints, text(f.Hints[0]))
			second = append(second, text(f.Hints[1]))
			if f.Duo != nil && f.Duo.Hint != nil {
				extra = append(extra, text(*f.Duo.Hint))
			}
		}
		if !mine {
			continue
		}
		services = append(services, "`"+a.name+"`")
		t.Checks = append(append(t.Checks, answers), checks...)
		if !alone {
			t.SimChecks = append(t.SimChecks, answers)
		}
		t.SimChecks = append(t.SimChecks, sim...)
	}
	t.Hints = append(append(t.Hints, second...), extra...)
	list := strings.Join(services, ", ")
	t.Title = mission.Text{IT: "Rimetti in piedi " + list + ": pod, release e configurazione", EN: "Get " + list + " back on its feet: pods, releases and configuration"}
	if role == mission.RolePlatform {
		t.Title = mission.Text{IT: "Riapri la strada a " + list + ": rete, permessi e archivi", EN: "Reopen the road to " + list + ": network, permissions and storage"}
	}
	return t
}
