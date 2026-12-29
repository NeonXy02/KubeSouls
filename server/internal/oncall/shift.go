package oncall

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"kubesouls/internal/mission"
)

// Prefix marks the mission IDs of the shifts. The rest is the code.
const Prefix = "oncall-"

// DailyDifficulty is the level of the challenge of the day.
const DailyDifficulty = 3

// ErrCode means that a code is mistyped, or comes from a game with other faults.
var ErrCode = errors.New("unknown shift code")

// Level says what a difficulty means.
type Level struct {
	Difficulty int `json:"difficulty"`
	Faults     int `json:"faults"`
	Services   int `json:"services"` // applications, healthy ones included
	Liars      int `json:"liars"`    // hints about faults that are not there
	Minutes    int `json:"minutes"`  // the error budget
	Target     int `json:"target"`   // minutes, for the star
	stacked    int // applications with two faults
}

var levels = []Level{
	{1, 1, 1, 0, 8, 4, 0},
	{2, 2, 2, 0, 12, 7, 0},
	{3, 2, 3, 1, 14, 8, 0},
	{4, 3, 3, 1, 18, 11, 1},
	{5, 4, 4, 2, 20, 13, 1},
}

func Levels() []Level { return levels }

var names = []string{
	"arcade", "bakery", "brewery", "cinema", "circus", "dentist", "embassy", "ferry", "florist", "garage", "harbor", "karaoke",
	"laundry", "library", "museum", "opera", "pharmacy", "pizzeria", "planetarium", "radio", "sauna", "school", "theater", "zoo",
}

var titles = []mission.Text{
	{IT: "Pager delle 3:07", EN: "The 3:07 Pager"},
	{IT: "Deploy del venerdì", EN: "The Friday Deploy"},
	{IT: "Era solo una modifica allo YAML", EN: "It Was Just a YAML Change"},
	{IT: "Nessuno ha toccato niente", EN: "Nobody Touched Anything"},
	{IT: "Il collega è in ferie", EN: "The Colleague Is on Holiday"},
	{IT: "In staging funzionava", EN: "It Worked in Staging"},
	{IT: "Migrazione a costo zero", EN: "The Zero-Cost Migration"},
	{IT: "Riunione alle 9, spiegazioni comprese", EN: "Meeting at Nine, Bring Answers"},
}

// reports open the briefing. They say nothing about the causes.
var reports = []mission.Text{
	{IT: "Il pager suona, e la nota del turno precedente dice solo: \"da me funziona\".", EN: "The pager rings, and the note from the last shift just says: \"works for me\"."},
	{IT: "Qualcuno ha fatto ordine nei manifest prima di andare a casa.", EN: "Someone tidied up the manifests before going home."},
	{IT: "I grafici sono tutti verdi, tranne quelli che contano.", EN: "All the charts are green, except the ones that matter."},
	{IT: "Il canale degli incidenti ha già 84 messaggi, e sono tutti emoji.", EN: "The incident channel has 84 messages already, and they are all emoji."},
	{IT: "Un cliente ha scritto \"tutto ok?\", e non è mai un buon segno.", EN: "A customer wrote \"everything ok?\", which is never a good sign."},
}

// The alphabet of Crockford's base 32 has no I, L, O or U, easy to misread.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

const (
	seedChars = 6
	seedMask  = 1<<(5*seedChars) - 1
)

func encode(n uint32, chars int) string {
	out := make([]byte, chars)
	for i := chars - 1; i >= 0; i-- {
		out[i] = alphabet[n&31]
		n >>= 5
	}
	return string(out)
}

// Code writes the shareable code of a shift, such as 7K3-0QX4MB: two
// characters for the library, the difficulty, and the seed.
func (l *Library) Code(difficulty int, seed uint32) string {
	return fmt.Sprintf("%s%d-%s", l.print, difficulty, encode(seed&seedMask, seedChars))
}

func (l *Library) parse(code string) (level Level, seed uint32, err error) {
	return parse(clean(code), l.print, levels)
}

func clean(code string) string {
	return strings.NewReplacer("O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(strings.TrimSpace(code)))
}

func parse(code, print string, levels []Level) (level Level, seed uint32, err error) {
	head, tail, ok := strings.Cut(code, "-")
	if !ok || len(head) != 3 || len(tail) != seedChars || head[:2] != print {
		return level, 0, ErrCode
	}
	d := int(head[2] - '0')
	if d < 1 || d > len(levels) {
		return level, 0, ErrCode
	}
	for i := range len(tail) {
		n := strings.IndexByte(alphabet, tail[i])
		if n < 0 {
			return level, 0, ErrCode
		}
		seed = seed<<5 | uint32(n)
	}
	return levels[d-1], seed, nil
}

// Random returns the code of a new shift.
func (l *Library) Random(difficulty int) (string, error) {
	if difficulty < 1 || difficulty > len(levels) {
		return "", ErrCode
	}
	return l.Code(difficulty, rand.Uint32()), nil
}

// Daily is the code of the day. It is the same for everyone, so the day is
// the one in UTC.
func (l *Library) Daily(now time.Time) string {
	sum := sha256.Sum256([]byte("kubesouls daily " + now.UTC().Format(time.DateOnly)))
	return l.Code(DailyDifficulty, binary.BigEndian.Uint32(sum[:]))
}

// dice is splitmix64. It is written here because a seed must give the same
// shift in every version of Go.
type dice uint64

func (d *dice) roll(n int) int {
	*d += 0x9e3779b97f4a7c15
	z := uint64(*d)
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return int((z ^ z>>31) % uint64(n))
}

func shuffled[T any](d *dice, in []T) []T {
	out := slices.Clone(in)
	for i := len(out) - 1; i > 0; i-- {
		j := d.roll(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

type app struct {
	name   string
	faults []*Fault
}

// plan spreads the faults over the applications, as the matrix allows. With
// roles, the first fault is for the first role, and so on in turn.
func (l *Library) plan(level Level, d *dice, roles ...string) ([]app, error) {
	apps := make([]app, level.Services)
	for i, name := range shuffled(d, names)[:level.Services] {
		apps[i].name = name
	}
	pool := shuffled(d, l.Faults)
	var used []*Fault
	broken := level.Faults - level.stacked
	for i := range level.Faults {
		at := &apps[i%broken] // the last ones go on top of the first
		pick := slices.IndexFunc(pool, func(f *Fault) bool {
			return (len(roles) == 0 || f.Role == roles[i%len(roles)]) && !slices.ContainsFunc(used, func(o *Fault) bool { return SameShift(f, o) != nil }) &&
				!slices.ContainsFunc(at.faults, func(o *Fault) bool { return SameApp(f, o) != nil }) &&
				// Leave room for a second fault where one has to come.
				!(i < level.stacked && f.Alone != nil)
		})
		if pick < 0 {
			return nil, errors.New("no compatible fault is left")
		}
		at.faults = append(at.faults, pool[pick])
		used = append(used, pool[pick])
		pool = slices.Delete(pool, pick, pick+1)
	}
	return shuffled(d, apps), nil
}

// Generate builds the mission of a code.
func (l *Library) Generate(code string) (*mission.Mission, error) {
	level, seed, err := l.parse(code)
	if err != nil {
		return nil, err
	}
	d := dice(uint64(level.Difficulty)<<32 | uint64(seed))
	apps, err := l.plan(level, &d)
	if err != nil {
		return nil, err
	}
	return l.assemble(l.Code(level.Difficulty, seed), level, apps, &d)
}

// assemble writes the mission of a shift. The dice go on from the plan.
func (l *Library) assemble(code string, level Level, apps []app, dice *dice) (*mission.Mission, error) {
	d := *dice
	defer func() { *dice = d }()
	shift := &mission.Shift{Code: code, Difficulty: level.Difficulty, Liars: level.Liars}
	m := &mission.Mission{APIVersion: "kubesouls/v1", Kind: "Mission", Shift: shift}
	m.Metadata = mission.Metadata{ID: Prefix + code, World: level.Difficulty} // the reward grows with the difficulty
	m.Spec = mission.Spec{
		Mode: "live", Difficulty: level.Difficulty, EstimatedMinutes: level.Target, StableForSeconds: 3,
		Boss:  &mission.Boss{ErrorBudgetSeconds: level.Minutes * 60},
		Title: titles[d.roll(len(titles))],
	}

	var wave mission.Wave
	var present []*Fault
	var first, second []mission.Text
	text := func(a string, t mission.Text) mission.Text {
		return mission.Text{IT: l.render(a, t.IT), EN: l.render(a, t.EN)}
	}
	for _, a := range apps {
		objs, err := l.build(a.name, a.faults)
		if err != nil {
			return nil, err
		}
		wave.Objects = append(wave.Objects, objs...)
		shift.Services = append(shift.Services, a.name)
		answers := mission.Check{Type: "httpGet", Service: a.name, Port: 80, ExpectStatus: 200}
		checks, sim := []mission.Check{answers}, []mission.Check{answers}
		for _, f := range a.faults {
			present = append(present, f)
			own := l.checks(a.name, f.Checks)
			checks = append(checks, own...)
			if f.Requires == "" {
				sim = append(sim, own...)
			} else {
				m.Spec.Requires = []string{f.Requires}
				if f.SimReplacesApp {
					sim = nil // it is alone in its application
				}
				sim = append(sim, l.checks(a.name, f.SimChecks)...)
			}
			first = append(first, text(a.name, f.Hints[0]))
			second = append(second, text(a.name, f.Hints[1]))
			debrief := f.Debrief
			debrief.Cause, debrief.Fix = text(a.name, debrief.Cause), text(a.name, debrief.Fix)
			shift.Lessons = append(shift.Lessons, mission.Lesson{Service: a.name, Fault: f.ID, Debrief: debrief, Docs: f.Docs})
			if !slices.Contains(m.Spec.Skills, f.Area) {
				m.Spec.Skills = append(m.Spec.Skills, f.Area)
			}
		}
		wave.Checks = append(wave.Checks, checks...)
		wave.SimChecks = append(wave.SimChecks, sim...)
	}
	if len(m.Spec.Requires) == 0 {
		wave.SimChecks = nil
	}
	m.Waves = []mission.Wave{wave}
	shift.Areas = shuffled(&d, m.Spec.Skills) // not in the order of the services

	// A false hint is the true one of a fault that is not there. It never comes
	// first: Bit gives the first hint away.
	absent := slices.DeleteFunc(shuffled(&d, l.Faults), func(f *Fault) bool { return slices.Contains(present, f) })
	for i := range level.Liars {
		lie := text(apps[d.roll(len(apps))].name, absent[i].Hints[0])
		first = slices.Insert(first, 1+d.roll(len(first)), lie)
	}
	m.Spec.Hints = append(first, second...)
	m.Spec.Briefing = briefing(reports[d.roll(len(reports))], shift.Services)

	// Follow the life of an application: a pod has to exist before it can crash.
	shift.Solution = "#!/bin/sh\nset -eu\n"
	for _, stage := range stages {
		for _, a := range apps {
			for _, f := range a.faults {
				if f.Stage == stage {
					shift.Solution += "# " + a.name + ": " + f.ID + "\n" + l.render(a.name, f.Solve)
				}
			}
		}
	}
	return m, nil
}

var stages = []string{"create", "schedule", "start", "crash", "ready", "network", "access", "disruption"}

func (l *Library) checks(app string, in []mission.Check) []mission.Check {
	var out []mission.Check
	for _, c := range in {
		for _, s := range []*string{&c.Selector, &c.Service, &c.Deployment, &c.Claim, &c.PDB, &c.ServiceAccount, &c.From, &c.To} {
			*s = l.render(app, *s)
		}
		out = append(out, c)
	}
	return out
}

func briefing(report mission.Text, services []string) mission.Text {
	quoted := make([]string, len(services))
	for i, s := range services {
		quoted[i] = "`" + s + "`"
	}
	list := func(and string) string {
		n := len(quoted)
		if n == 1 {
			return quoted[0]
		}
		return strings.Join(quoted[:n-1], ", ") + and + quoted[n-1]
	}
	if len(services) == 1 {
		return mission.Text{
			IT: report.IT + " Di turno ci sei tu, con " + list(" e ") + ". Fai tornare tutto verde prima che finisca l'error budget.",
			EN: report.EN + " You are on call, with " + list(" and ") + ". Turn everything green before the error budget runs out.",
		}
	}
	return mission.Text{
		IT: report.IT + " Di turno ci sei tu, con " + list(" e ") + ": non è detto che siano tutti guasti. Fai tornare tutto verde prima che finisca l'error budget.",
		EN: report.EN + " You are on call, with " + list(" and ") + ": not all of them have to be broken. Turn everything green before the error budget runs out.",
	}
}
