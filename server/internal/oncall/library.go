// Package oncall generates missions by breaking healthy applications with the
// faults of a library. The same code always gives the same mission.
package oncall

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	jsonpatch "gopkg.in/evanphx/json-patch.v4"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	"kubesouls/internal/mission"
)

//go:embed fault.schema.json
var SchemaJSON []byte

type Conflict struct {
	With    string       `json:"with"`
	Because mission.Text `json:"because"`
}

// Fault is one way to break an application, with its repair.
type Fault struct {
	APIVersion     string        `json:"apiVersion"`
	Kind           string        `json:"kind"`
	ID             string        `json:"id"`
	Stage          string        `json:"stage"`
	Area           string        `json:"area"`
	Role           string        `json:"role"`
	Requires       string        `json:"requires,omitempty"`
	Database       bool          `json:"database,omitempty"`
	Conflicts      []Conflict    `json:"conflicts,omitempty"`
	Alone          *mission.Text `json:"alone,omitempty"`
	SimReplacesApp bool          `json:"simReplacesApp,omitempty"`
	Inject         struct {
		Deployment []patch `json:"deployment,omitempty"`
		Service    []patch `json:"service,omitempty"`
		Database   []patch `json:"database,omitempty"`
		Objects    string  `json:"objects,omitempty"`
	} `json:"inject"`
	Checks    []mission.Check `json:"checks,omitempty"`
	SimChecks []mission.Check `json:"simChecks,omitempty"`
	Solve     string          `json:"solve"`
	Duo       *Duo            `json:"duo,omitempty"`
	Hints     []mission.Text  `json:"hints"`
	Debrief   mission.Debrief `json:"debrief"`
	Docs      string          `json:"docs"`
}

// Duo is the repair of a fault that needs both roles of the co-op mode, or
// other steps than those of who has every permission.
type Duo struct {
	Solve string        `json:"solve"`
	Then  string        `json:"then,omitempty"` // by the other role
	Hint  *mission.Text `json:"hint,omitempty"`
}

type patch struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

// MarshalJSON writes the value of every operation that has one, even if empty.
func (p patch) MarshalJSON() ([]byte, error) {
	m := map[string]any{"op": p.Op, "path": p.Path}
	if p.Op != "remove" {
		m["value"] = p.Value
	}
	return json.Marshal(m)
}

// Library is the healthy application and the faults, in the order of their IDs.
type Library struct {
	Faults []*Fault
	app    string
	db     string
	vars   mission.Vars
	print  string // the first part of every code
	duo    string // the same, of the codes for two
}

// Load reads app.yaml, db.yaml and faults/*.yaml.
func Load(dir string, vars mission.Vars) (*Library, error) {
	l := &Library{vars: vars}
	for name, to := range map[string]*string{"app.yaml": &l.app, "db.yaml": &l.db} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		*to = string(b)
	}
	files, err := filepath.Glob(filepath.Join(dir, "faults", "*.yaml")) // sorted
	if err != nil {
		return nil, err
	}
	schema, err := compile()
	if err != nil {
		return nil, err
	}
	for _, name := range files {
		f, err := read(name, schema)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
		if f.ID+".yaml" != filepath.Base(name) {
			return nil, fmt.Errorf("%s: the file must have the name of the fault, %s", filepath.Base(name), f.ID)
		}
		l.Faults = append(l.Faults, f)
	}
	for _, f := range l.Faults {
		for _, c := range f.Conflicts {
			if l.find(c.With) == nil {
				return nil, fmt.Errorf("%s: conflict with the unknown fault %s", f.ID, c.With)
			}
		}
		// Break an application now, so that a bad patch is not found in play.
		if _, err := l.build("test", []*Fault{f}); err != nil {
			return nil, fmt.Errorf("%s: %w", f.ID, err)
		}
	}
	if len(l.Faults) < 2*len(levels) {
		return nil, fmt.Errorf("%d faults are too few for the hardest shift", len(l.Faults))
	}
	l.print, l.duo = l.fingerprint(), l.fingerprintDuo()
	return l, nil
}

func compile() (*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	const base = "https://kubesouls.invalid/schema/"
	for name, raw := range map[string][]byte{"mission.schema.json": mission.SchemaJSON, "fault.schema.json": SchemaJSON} {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		if err := c.AddResource(base+name, doc); err != nil {
			return nil, err
		}
	}
	return c.Compile(base + "fault.schema.json")
}

func read(name string, schema *jsonschema.Schema) (*Fault, error) {
	raw, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	j, err := yaml.YAMLToJSONStrict(raw)
	if err != nil {
		return nil, err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(j))
	if err != nil {
		return nil, err
	}
	if err := schema.Validate(inst); err != nil {
		return nil, err
	}
	f := &Fault{}
	if err := yaml.UnmarshalStrict(raw, f); err != nil {
		return nil, err
	}
	if (f.Requires != "") != (len(f.SimChecks) > 0) {
		return nil, errors.New("requires and simChecks go together")
	}
	return f, nil
}

func (l *Library) find(id string) *Fault {
	for _, f := range l.Faults {
		if f.ID == id {
			return f
		}
	}
	return nil
}

// fingerprint covers what decides the outcome of a seed. A code from another
// library is refused, instead of giving a different mission. Corrections to
// the texts keep the codes valid.
func (l *Library) fingerprint() string {
	h := sha256.New()
	for _, f := range l.Faults {
		fmt.Fprintln(h, f.ID, f.Stage, f.Requires, f.Alone != nil)
		for _, c := range f.Conflicts {
			fmt.Fprintln(h, c.With)
		}
	}
	fmt.Fprintln(h, names, levels, titles, reports)
	sum := h.Sum(nil)
	return encode(uint32(sum[0])<<8|uint32(sum[1]), 2)
}

// fingerprintDuo also covers who repairs what. The codes for two are apart
// from the others, which have been around since before the roles.
func (l *Library) fingerprintDuo() string {
	h := sha256.New()
	fmt.Fprintln(h, l.fingerprint(), duoLevels)
	for _, f := range l.Faults {
		fmt.Fprintln(h, f.Role)
	}
	sum := h.Sum(nil)
	return encode(uint32(sum[0])<<8|uint32(sum[1]), 2)
}

// Reasons why two faults cannot meet.
var (
	sameFault   = mission.Text{IT: "È lo stesso guasto.", EN: "It is the same fault."}
	sameStage   = mission.Text{IT: "Fermano l'applicazione nello stesso punto: uno nasconde l'altro.", EN: "They stop the application at the same point: one hides the other."}
	twoFeatures = mission.Text{IT: "Entrambi dipendono da una funzione che il cluster potrebbe non avere, e una missione ne può simulare una sola.", EN: "Both depend on a feature that the cluster may lack, and a mission can simulate only one."}
)

// SameApp is the compatibility matrix: it returns nil when two faults can hit
// the same application, otherwise the reason why they cannot.
func SameApp(a, b *Fault) *mission.Text {
	if why := SameShift(a, b); why != nil {
		return why
	}
	for _, f := range []*Fault{a, b} {
		if f.Alone != nil {
			return f.Alone
		}
	}
	for _, pair := range [][2]*Fault{{a, b}, {b, a}} {
		for i, c := range pair[0].Conflicts {
			if c.With == pair[1].ID {
				return &pair[0].Conflicts[i].Because
			}
		}
	}
	if a.Stage == b.Stage {
		return &sameStage
	}
	return nil
}

// SameShift is the same for two different applications of a shift.
func SameShift(a, b *Fault) *mission.Text {
	if a.ID == b.ID {
		return &sameFault
	}
	if a.Requires != "" && b.Requires != "" {
		return &twoFeatures
	}
	return nil
}

func (l *Library) render(app, text string) string {
	return l.vars.Render(strings.ReplaceAll(text, "${APP}", app))
}

// build returns the objects of an application with all its faults.
func (l *Library) build(app string, faults []*Fault) ([]*unstructured.Unstructured, error) {
	objs, err := mission.Decode(l.render(app, l.app))
	if err != nil {
		return nil, err
	}
	var extra, db []*unstructured.Unstructured
	for _, f := range faults {
		if f.Database && db == nil {
			if db, err = mission.Decode(l.render(app, l.db)); err != nil {
				return nil, err
			}
		}
		if f.Inject.Objects != "" {
			o, err := mission.Decode(l.render(app, f.Inject.Objects))
			if err != nil {
				return nil, err
			}
			extra = append(extra, o...)
		}
		for _, x := range []struct {
			in    []*unstructured.Unstructured
			kind  string
			patch []patch
		}{{objs, "Deployment", f.Inject.Deployment}, {objs, "Service", f.Inject.Service}, {db, "Deployment", f.Inject.Database}} {
			if err := l.apply(app, x.in, x.kind, x.patch); err != nil {
				return nil, fmt.Errorf("%s: %w", x.kind, err)
			}
		}
	}
	// What the pods need comes first, so that they fail only for the fault.
	return slices.Concat(extra, db, objs), nil
}

func (l *Library) apply(app string, in []*unstructured.Unstructured, kind string, ops []patch) error {
	if len(ops) == 0 {
		return nil
	}
	i := slices.IndexFunc(in, func(o *unstructured.Unstructured) bool { return o.GetKind() == kind })
	if i < 0 {
		return errors.New("nothing to patch")
	}
	raw, err := json.Marshal(ops)
	if err != nil {
		return err
	}
	p, err := jsonpatch.DecodePatch([]byte(l.render(app, string(raw))))
	if err != nil {
		return err
	}
	doc, err := in[i].MarshalJSON()
	if err != nil {
		return err
	}
	if doc, err = p.Apply(doc); err != nil {
		return err
	}
	return in[i].UnmarshalJSON(doc) // it reads whole numbers as int64
}
