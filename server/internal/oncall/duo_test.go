package oncall

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"kubesouls/internal/mission"
)

// The codes that players have shared since 0.7.0 give the same shifts, word
// for word. Change it only when an old code may stop working.
func TestOldCodesGiveTheSameShifts(t *testing.T) {
	const want = "343-27FA3P 74a8681130d332fd6b584a078ffc4973de095dbd76366e6ff883207b91c32f76"
	l := library(t)
	h := sha256.New()
	for d := 1; d <= 5; d++ {
		for s := range uint32(100) {
			m, err := l.Generate(l.Code(d, s*104729))
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal([]any{m.Metadata, m.Spec.Title, m.Spec.Briefing, m.Spec.Hints, m.Spec.Boss, m.Spec.Skills, m.Spec.Requires, m.Shift.Code, m.Shift.Services,
				m.Shift.Areas, m.Shift.Liars, m.Shift.Lessons, m.Shift.Solution, m.Waves[0].Checks, m.Waves[0].SimChecks, m.Waves[0].Objects})
			if err != nil {
				t.Fatal(err)
			}
			h.Write(b)
		}
	}
	if got := fmt.Sprintf("%s %x", l.Daily(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)), h.Sum(nil)); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestShiftsForTwo(t *testing.T) {
	l, q := library(t), quota(t)
	came := map[string]int{}
	for seed := range uint32(200) {
		for _, level := range duoLevels {
			code := l.CodeDuo(level.Difficulty, seed*7919)
			m, err := l.GenerateDuo(code)
			if err != nil {
				t.Fatalf("%s: %v", code, err)
			}
			if m.Metadata.ID != DuoPrefix+code || !m.Timed() || len(m.Shift.Lessons) != level.Faults || len(m.Shift.Services) != level.Services {
				t.Errorf("%s: %s with %d faults", code, m.Metadata.ID, len(m.Shift.Lessons))
			}
			tasks := m.Waves[0].Tasks
			if len(tasks) != 2 {
				t.Fatalf("%s: %d tasks", code, len(tasks))
			}
			checks := len(m.Spec.Coop.Goal.Checks)
			for _, x := range tasks {
				checks += len(x.Checks)
				if len(x.Checks) == 0 || len(x.Hints) < 2 || strings.Contains(x.Title.IT+x.Title.EN, "${") {
					t.Errorf("%s: task %+v", code, x)
				}
				if !slices.ContainsFunc(m.Shift.Steps, func(s mission.Step) bool { return s.Role == x.Role }) {
					t.Errorf("%s: nothing to do for %s", code, x.Role)
				}
			}
			if checks != len(m.Waves[0].Checks) {
				t.Errorf("%s: %d checks in the tasks, %d in the wave", code, checks, len(m.Waves[0].Checks))
			}
			if (len(m.Spec.Requires) > 0) != (len(m.Waves[0].SimChecks) > 0) {
				t.Errorf("%s: requires %v without simulated checks, or the opposite", code, m.Spec.Requires)
			}
			var fits []*unstructured.Unstructured
			for _, o := range m.Waves[0].Objects {
				fits = append(fits, o)
			}
			hog := false
			for _, x := range m.Shift.Lessons {
				came[x.Fault]++
				hog = hog || x.Fault == "quota-hog" // the quota refuses its pods until the repair
			}
			cpu, mem, err := mission.Usage(fits)
			if err != nil {
				t.Fatal(err)
			}
			if !hog && (cpu.Cmp(q[corev1.ResourceLimitsCPU]) > 0 || mem.Cmp(q[corev1.ResourceLimitsMemory]) > 0) {
				t.Errorf("%s needs %s and %s, more than the quota", code, cpu.String(), mem.String())
			}
			if _, err := l.Generate(code); err == nil {
				t.Errorf("%s was accepted as a shift for one", code)
			}
		}
	}
	for _, f := range l.Faults {
		if came[f.ID] == 0 {
			t.Errorf("%s never comes up", f.ID)
		}
	}
	good := l.CodeDuo(2, 7)
	if _, err := l.GenerateDuo(" " + strings.ToLower(good) + "\n"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", good[:10], l.Code(2, 7), l.Code(2, 7) + "-2P", good + "-2P"} {
		if _, err := l.GenerateDuo(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
