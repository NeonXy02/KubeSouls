package oncall

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	"kubesouls/internal/mission"
)

const chart = "../../../charts/kubesouls"

func library(t *testing.T) *Library {
	t.Helper()
	l, err := Load(filepath.Join(chart, "oncall"), mission.Vars{WorkloadImage: "r/w:1", WorkloadRepo: "r/w", WorkloadTag: "1"})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func quota(t *testing.T) corev1.ResourceList {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(chart, "files/quotas.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var q map[string]corev1.ResourceList
	if err := yaml.UnmarshalStrict(b, &q); err != nil {
		t.Fatal(err)
	}
	return q["arena"]
}

// Every combination that 200 seeds give is valid, at every difficulty: the
// matrix allows it, the repaired applications fit in the quota, and the
// player gets checks, hints and lessons that match.
func TestTwoHundredSeeds(t *testing.T) {
	l, q := library(t), quota(t)
	came := map[string]int{}
	for seed := range uint32(200) {
		for _, level := range levels {
			code := l.Code(level.Difficulty, seed*7919)
			d := dice(uint64(level.Difficulty)<<32 | uint64(seed*7919))
			apps, err := l.plan(level, &d)
			if err != nil {
				t.Fatalf("%s: %v", code, err)
			}
			var all []*Fault
			var objs []*unstructured.Unstructured
			for _, a := range apps {
				for i, x := range a.faults {
					for _, y := range a.faults[:i] {
						if why := SameApp(x, y); why != nil {
							t.Errorf("%s: %s and %s share %s: %s", code, x.ID, y.ID, a.name, why.EN)
						}
					}
					for _, y := range all {
						if why := SameShift(x, y); why != nil {
							t.Errorf("%s: %s and %s meet: %s", code, x.ID, y.ID, why.EN)
						}
					}
				}
				for _, f := range a.faults {
					came[f.ID]++
				}
				all = append(all, a.faults...)
				// The quota refuses the pods of this fault until the repair.
				fits := slices.DeleteFunc(slices.Clone(a.faults), func(f *Fault) bool { return f.ID == "quota-hog" })
				o, err := l.build(a.name, fits)
				if err != nil {
					t.Fatal(err)
				}
				objs = append(objs, o...)
			}
			if len(apps) != level.Services || len(all) != level.Faults {
				t.Errorf("%s: %d faults in %d applications, want %+v", code, len(all), len(apps), level)
			}
			cpu, mem, err := mission.Usage(objs)
			if err != nil {
				t.Fatal(err)
			}
			if cpu.Cmp(q[corev1.ResourceLimitsCPU]) > 0 || mem.Cmp(q[corev1.ResourceLimitsMemory]) > 0 {
				t.Errorf("%s needs %s and %s, more than the quota", code, cpu.String(), mem.String())
			}

			m, err := l.Generate(code)
			if err != nil {
				t.Fatal(err)
			}
			if m.Shift.Code != code || len(m.Shift.Lessons) != level.Faults || len(m.Spec.Hints) != 2*level.Faults+level.Liars {
				t.Errorf("%s: %d lessons and %d hints", m.Shift.Code, len(m.Shift.Lessons), len(m.Spec.Hints))
			}
			if n := len(m.Waves[0].Checks); n < level.Services {
				t.Errorf("%s has only %d checks", code, n)
			}
			if (len(m.Spec.Requires) > 0) != (len(m.Waves[0].SimChecks) > 0) {
				t.Errorf("%s: requires %v without simulated checks, or the opposite", code, m.Spec.Requires)
			}
			for _, text := range append(slices.Clone(m.Spec.Hints), m.Spec.Briefing) {
				if strings.Contains(text.IT+text.EN, "${") {
					t.Errorf("%s: placeholder left in %q", code, text.EN)
				}
			}
		}
	}
	for _, f := range l.Faults {
		if came[f.ID] == 0 {
			t.Errorf("%s never comes up", f.ID)
		}
	}
	if len(l.Faults) < 15 {
		t.Errorf("only %d faults", len(l.Faults))
	}
}

func TestSameCodeSameShift(t *testing.T) {
	a, b := library(t), library(t)
	for difficulty := 1; difficulty <= len(levels); difficulty++ {
		code := a.Code(difficulty, 123456)
		x, err := a.Generate(code)
		if err != nil {
			t.Fatal(err)
		}
		y, err := b.Generate(" " + strings.ToLower(code) + "\n")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(x, y) {
			t.Errorf("%s gave two different shifts", code)
		}
	}
	good := a.Code(3, 1)
	for name, code := range map[string]string{
		"empty": "", "too short": good[:8], "too long": good + "0", "no dash": strings.Replace(good, "-", "", 1), "bad character": good[:9] + "U",
		"level 0": good[:2] + "0" + good[3:], "level 9": good[:2] + "9" + good[3:], "another library": "ZZ" + good[2:],
	} {
		if _, err := a.Generate(code); err == nil {
			t.Errorf("%s: %q was accepted", name, code)
		}
	}
	if _, err := a.Random(0); err == nil {
		t.Error("difficulty 0 was accepted")
	}
}

func TestDaily(t *testing.T) {
	l := library(t)
	day := time.Date(2026, 12, 28, 23, 30, 0, 0, time.UTC)
	rome := time.FixedZone("CET", 3600)
	if l.Daily(day) != l.Daily(day.In(rome)) {
		t.Error("the challenge depends on the time zone")
	}
	seen := map[string]bool{}
	for i := range 365 {
		seen[l.Daily(day.AddDate(0, 0, i))] = true
	}
	if len(seen) != 365 {
		t.Errorf("%d different challenges in a year", len(seen))
	}
	if _, err := l.Generate(l.Daily(day)); err != nil {
		t.Error(err)
	}
}

func TestMatrixIsSymmetric(t *testing.T) {
	l := library(t)
	for _, a := range l.Faults {
		if SameApp(a, a) == nil {
			t.Errorf("%s meets itself", a.ID)
		}
		for _, b := range l.Faults {
			if (SameApp(a, b) == nil) != (SameApp(b, a) == nil) {
				t.Errorf("%s and %s: the order matters", a.ID, b.ID)
			}
		}
	}
}

func TestLoadRejectsBadFaults(t *testing.T) {
	for name, c := range map[string]struct{ old, new, want string }{
		"unknown field":    {"stage: crash", "stage: crash\ncheat: true", "cheat"},
		"unknown stage":    {"stage: crash", "stage: lunch", "stage"},
		"wrong file name":  {"id: wrong-command", "id: other", "name of the fault"},
		"broken patch":     {"/spec/template/spec/containers/0/args", "/spec/nowhere/args", "Deployment"},
		"unknown conflict": {"stage: crash", "stage: crash\nconflicts: [{with: ghost, because: {it: a, en: b}}]", "ghost"},
		"no simulation":    {"stage: crash", "stage: crash\nrequires: networkPolicy", "go together"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(filepath.Join(chart, "oncall"))); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "faults/wrong-command.yaml")
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), c.old) {
				t.Fatalf("%q not found", c.old)
			}
			if err := os.WriteFile(file, []byte(strings.Replace(string(b), c.old, c.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir, mission.Vars{}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}
