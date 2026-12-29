// Package mission loads and validates mission files. Missions are data: adding
// one never requires a new build of the server.
package mission

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"
)

//go:embed mission.schema.json
var SchemaJSON []byte

// Text is a string in every supported language.
type Text struct {
	IT string `json:"it"`
	EN string `json:"en"`
}

type Check struct {
	Type         string `json:"type"`
	Selector     string `json:"selector,omitempty"`
	Service      string `json:"service,omitempty"`
	Port         int32  `json:"port,omitempty"`
	Path         string `json:"path,omitempty"`
	ExpectStatus int    `json:"expectStatus,omitempty"`
	Min          int    `json:"min,omitempty"`

	Deployment     string `json:"deployment,omitempty"`
	Claim          string `json:"claim,omitempty"`
	PDB            string `json:"pdb,omitempty"`
	ServiceAccount string `json:"serviceAccount,omitempty"`
	Verb           string `json:"verb,omitempty"`
	Resource       string `json:"resource,omitempty"`
	TargetPort     int32  `json:"targetPort,omitempty"`
	Allowed        bool   `json:"allowed,omitempty"`
	From           string `json:"from,omitempty"` // selectors, for policyAllows
	To             string `json:"to,omitempty"`
}

// Wave is one round of a boss.
type Wave struct {
	Setup  []string `json:"setup"`
	Checks []Check  `json:"checks"`
	// SimChecks replace the checks on a cluster that lacks a required feature.
	SimChecks []Check `json:"simChecks,omitempty"`

	// Tasks split the checks between the roles, in a co-op mission only.
	Tasks []Task `json:"-"`

	// Objects are the setup manifests, already rendered and in order.
	Objects []*unstructured.Unstructured `json:"-"`
}

type Boss struct {
	ErrorBudgetSeconds int    `json:"errorBudgetSeconds"`
	Waves              []Wave `json:"waves"`
}

// The two roles of the co-op mode.
const (
	RoleDev      = "dev"
	RolePlatform = "platform"
)

// Task is what one of the two players has to do in a phase.
type Task struct {
	ID       string  `json:"id"`
	Role     string  `json:"role"`
	Title    Text    `json:"title"`
	Checks   []Check `json:"checks"`
	Hints    []Text  `json:"hints"`
	Solution string  `json:"solution"` // for the tests

	SimChecks []Check `json:"-"` // only in a shift
}

// Phase opens when the tasks of the one before are done.
type Phase struct {
	Title Text     `json:"title"`
	Setup []string `json:"setup"`
	Tasks []Task   `json:"tasks"`
}

// Goal belongs to both players. It ends the last phase.
type Goal struct {
	Title            Text    `json:"title"`
	Checks           []Check `json:"checks"`
	StableForSeconds int     `json:"stableForSeconds"`
}

// Coop is a mission for two.
type Coop struct {
	ErrorBudgetSeconds int     `json:"errorBudgetSeconds"` // only the last phase uses it
	Phases             []Phase `json:"phases"`
	Goal               Goal    `json:"goal"`
}

type Debrief struct {
	Cause   Text   `json:"cause"`
	Fix     Text   `json:"fix"`
	Command string `json:"command"`
}

type Metadata struct {
	ID    string `json:"id"`
	World int    `json:"world"`
}

type Budget struct {
	Limits struct {
		CPU    string `json:"cpu"`
		Memory string `json:"memory"`
	} `json:"limits"`
	// Overcommit says that the manifests ask for more than the budget on
	// purpose, so that the quota stops them. The repaired mission must fit.
	Overcommit bool `json:"overcommit,omitempty"`
}

type Spec struct {
	Mode             string   `json:"mode"`
	Requires         []string `json:"requires,omitempty"`
	Difficulty       int      `json:"difficulty"`
	Skills           []string `json:"skills"`
	EstimatedMinutes int      `json:"estimatedMinutes"`
	Budget           Budget   `json:"budget"`
	Title            Text     `json:"title"`
	Briefing         Text     `json:"briefing"`
	Setup            []string `json:"setup,omitempty"`
	Checks           []Check  `json:"checks,omitempty"`
	SimChecks        []Check  `json:"simChecks,omitempty"`
	Boss             *Boss    `json:"boss,omitempty"`
	Coop             *Coop    `json:"coop,omitempty"`
	StableForSeconds int      `json:"stableForSeconds"`
	Hints            []Text   `json:"hints,omitempty"`
	Debrief          Debrief  `json:"debrief"`
	Solution         string   `json:"solution,omitempty"`
	Docs             string   `json:"docs"`
}

type Mission struct {
	APIVersion string   `json:"apiVersion"`
	Kind       string   `json:"kind"`
	Metadata   Metadata `json:"metadata"`
	Spec       Spec     `json:"spec"`

	// Waves holds the setup and the checks of the spec, then those of the
	// boss. A normal mission has one wave.
	Waves []Wave `json:"-"`

	// Shift is there only for a mission of the On-Call Mode.
	Shift *Shift `json:"-"`
}

// Shift is what a generated mission has more than a written one.
type Shift struct {
	Code       string
	Difficulty int
	Services   []string // the applications, broken or not
	Areas      []string // where the faults are, for a player who chooses
	Liars      int      // hints that are false
	Lessons    []Lesson // one for each fault
	Solution   string   // for the tests
	Steps      []Step   // the same, of a shift for two
}

// Step is what one of the two roles does to repair a shift.
type Step struct {
	Role   string `json:"role"`
	Script string `json:"script"`
}

// Lesson explains one fault of a shift.
type Lesson struct {
	Service string  `json:"service"`
	Fault   string  `json:"fault"`
	Debrief Debrief `json:"debrief"`
	Docs    string  `json:"docs"`
}

// Timed tells if the mission has an error budget: bosses, shifts and co-op
// missions do.
func (m *Mission) Timed() bool { return m.Spec.Boss != nil || m.Spec.Coop != nil }

// ErrorBudget is how long the checks of a timed mission may fail.
func (m *Mission) ErrorBudget() time.Duration {
	s := 0
	switch {
	case m.Spec.Coop != nil:
		s = m.Spec.Coop.ErrorBudgetSeconds
	case m.Spec.Boss != nil:
		s = m.Spec.Boss.ErrorBudgetSeconds
	}
	return time.Duration(s) * time.Second
}

// Burns tells if a wave uses the error budget. In a co-op mission only the
// last one does: before it, the two players are learning the place.
func (m *Mission) Burns(wave int) bool {
	return m.Timed() && (m.Spec.Coop == nil || wave == len(m.Waves))
}

// Stable is how long the checks of a wave have to hold.
func (m *Mission) Stable(wave int) time.Duration {
	s := m.Spec.StableForSeconds
	if m.Spec.Coop != nil && wave == len(m.Waves) {
		s = m.Spec.Coop.Goal.StableForSeconds
	}
	return time.Duration(s) * time.Second
}

// Checks returns the checks of the first n waves. sim asks for the variant
// that stands in for a feature that the cluster lacks. A co-op mission looks
// only at the current phase: the next one may break again what works.
func (m *Mission) Checks(n int, sim bool) []Check {
	var out []Check
	waves := m.Waves[:n]
	if m.Spec.Coop != nil {
		waves = m.Waves[n-1 : n]
	}
	for _, w := range waves {
		if sim && len(w.SimChecks) > 0 {
			out = append(out, w.SimChecks...)
		} else {
			out = append(out, w.Checks...)
		}
	}
	return out
}

// Objects returns the objects of all the waves.
func (m *Mission) Objects() []*unstructured.Unstructured {
	var out []*unstructured.Unstructured
	for _, w := range m.Waves {
		out = append(out, w.Objects...)
	}
	return out
}

// Vars are the placeholders that manifests may use.
type Vars struct {
	WorkloadImage string // full reference of the healthy workload image
	WorkloadRepo  string // the same reference without tag or digest
	WorkloadTag   string
}

// Render fills the placeholders of a manifest.
func (v Vars) Render(s string) string {
	return strings.NewReplacer(
		"${WORKLOAD_IMAGE}", v.WorkloadImage,
		"${WORKLOAD_REPO}", v.WorkloadRepo,
		"${WORKLOAD_TAG}", v.WorkloadTag,
	).Replace(s)
}

// AllowedKinds is what a manifest may create. It must match the server's Role.
var AllowedKinds = map[string]string{
	"v1/Pod":                                   "pods",
	"v1/Service":                               "services",
	"v1/ConfigMap":                             "configmaps",
	"v1/Secret":                                "secrets",
	"v1/PersistentVolumeClaim":                 "persistentvolumeclaims",
	"v1/ServiceAccount":                        "serviceaccounts",
	"apps/v1/Deployment":                       "deployments",
	"apps/v1/StatefulSet":                      "statefulsets",
	"batch/v1/Job":                             "jobs",
	"batch/v1/CronJob":                         "cronjobs",
	"autoscaling/v2/HorizontalPodAutoscaler":   "horizontalpodautoscalers",
	"policy/v1/PodDisruptionBudget":            "poddisruptionbudgets",
	"networking.k8s.io/v1/NetworkPolicy":       "networkpolicies",
	"rbac.authorization.k8s.io/v1/Role":        "roles",
	"rbac.authorization.k8s.io/v1/RoleBinding": "rolebindings",
}

// LoadAll reads every <dir>/<mission>/mission.yaml. Broken missions are
// reported in the error, and the valid ones are still returned.
func LoadAll(dir string, vars Vars, max corev1.ResourceList) ([]*Mission, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*", "mission.yaml"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no missions found in %s", dir)
	}
	var out []*Mission
	var errs []error
	seen := map[string]bool{}
	for _, f := range files {
		m, err := Load(filepath.Dir(f), vars, max)
		if err == nil && seen[m.Metadata.ID] {
			err = errors.New("duplicate id")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f, err))
			continue
		}
		seen[m.Metadata.ID] = true
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return order(out[i]) < order(out[j]) })
	return out, errors.Join(errs...)
}

// order puts the boss after the numbered missions of its world.
func order(m *Mission) string {
	return strings.Replace(m.Metadata.ID, "-boss-", "-z-", 1)
}

// Load reads and validates one mission directory. max is the arena quota.
func Load(dir string, vars Vars, max corev1.ResourceList) (*Mission, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "mission.yaml"))
	if err != nil {
		return nil, err
	}
	if err := validateSchema(raw); err != nil {
		return nil, err
	}
	m := &Mission{}
	if err := yaml.UnmarshalStrict(raw, m); err != nil {
		return nil, err
	}
	if strings.HasPrefix(m.Metadata.ID, CoopPrefix) != (m.Spec.Coop != nil) {
		return nil, errors.New("a co-op mission needs both a coop id and a coop section")
	}
	if m.Spec.Coop == nil && !strings.HasPrefix(m.Metadata.ID, fmt.Sprintf("w%d-", m.Metadata.World)) {
		return nil, fmt.Errorf("id %q does not match world %d", m.Metadata.ID, m.Metadata.World)
	}
	if strings.Contains(m.Metadata.ID, "-boss-") != (m.Spec.Boss != nil) {
		return nil, errors.New("a boss needs both a boss id and a boss section")
	}
	m.Waves = []Wave{{Setup: m.Spec.Setup, Checks: m.Spec.Checks, SimChecks: m.Spec.SimChecks}}
	if m.Spec.Boss != nil {
		m.Waves = append(m.Waves, m.Spec.Boss.Waves...)
	}
	if m.Spec.Coop != nil {
		if m.Waves, err = m.Spec.Coop.waves(); err != nil {
			return nil, err
		}
	}
	simulated := false
	for _, w := range m.Waves {
		simulated = simulated || len(w.SimChecks) > 0
		for _, c := range append(append([]Check{}, w.Checks...), w.SimChecks...) {
			for _, s := range []string{c.Selector, c.From, c.To} {
				if _, err := labels.Parse(s); err != nil {
					return nil, fmt.Errorf("check selector: %w", err)
				}
			}
		}
	}
	if simulated != (len(m.Spec.Requires) > 0) {
		return nil, errors.New("requires and simChecks go together")
	}
	names := map[string]string{} // object to the file that defines it
	for i := range m.Waves {
		for _, name := range m.Waves[i].Setup {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			objs, err := Decode(vars.Render(string(b)))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			for _, o := range objs {
				key := o.GetKind() + "/" + o.GetName()
				// A later file may hold the next release of a Deployment, which
				// gives it a real rollout history.
				// The next phase of a co-op mission may break a Service or anything else again.
				if first := names[key]; first != "" && (first == name || (o.GetKind() != "Deployment" && m.Spec.Coop == nil)) {
					return nil, fmt.Errorf("%s: %s is defined twice", name, key)
				}
				names[key] = name
			}
			m.Waves[i].Objects = append(m.Waves[i].Objects, objs...)
		}
	}
	return m, checkBudget(m, max)
}

// CoopPrefix marks the IDs of the co-op missions.
const CoopPrefix = "coop-"

// waves turns the phases into waves: the checks of all the tasks, in order,
// and those of the shared goal at the end of the last one.
func (c *Coop) waves() ([]Wave, error) {
	var out []Wave
	seen := map[string]bool{}
	for i, p := range c.Phases {
		w := Wave{Setup: p.Setup, Tasks: p.Tasks}
		roles := map[string]bool{}
		for _, t := range p.Tasks {
			if seen[t.ID] {
				return nil, fmt.Errorf("task %s is defined twice", t.ID)
			}
			seen[t.ID], roles[t.Role] = true, true
			w.Checks = append(w.Checks, t.Checks...)
		}
		if !roles[RoleDev] || !roles[RolePlatform] {
			return nil, fmt.Errorf("phase %d has nothing to do for one of the roles", i+1)
		}
		if i == len(c.Phases)-1 {
			w.Checks = append(w.Checks, c.Goal.Checks...)
		}
		out = append(out, w)
	}
	return out, nil
}

func validateSchema(raw []byte) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(SchemaJSON))
	if err != nil {
		return err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("mission.schema.json", doc); err != nil {
		return err
	}
	schema, err := c.Compile("mission.schema.json")
	if err != nil {
		return err
	}
	j, err := yaml.YAMLToJSONStrict(raw)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(j))
	if err != nil {
		return err
	}
	return schema.Validate(inst)
}

// Decode reads manifests, and refuses the kinds that missions may not create.
func Decode(s string) ([]*unstructured.Unstructured, error) {
	var out []*unstructured.Unstructured
	for _, part := range strings.Split("\n"+s, "\n---") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		u := &unstructured.Unstructured{}
		if err := yaml.Unmarshal([]byte(part), &u.Object); err != nil {
			return nil, err
		}
		if u.Object == nil { // comments only
			continue
		}
		key := u.GetAPIVersion() + "/" + u.GetKind()
		if AllowedKinds[key] == "" {
			return nil, fmt.Errorf("kind %s is not allowed in missions", key)
		}
		if u.GetName() == "" || u.GetNamespace() != "" {
			return nil, fmt.Errorf("%s: a name is required and a namespace is forbidden", key)
		}
		u.Object = normalize(u.Object)
		out = append(out, u)
	}
	return out, nil
}

// The LimitRange of the arena gives these limits to containers without any.
var (
	defaultCPU    = resource.MustParse("100m")
	defaultMemory = resource.MustParse("64Mi")
)

// checkBudget verifies manifests <= declared budget <= arena quota.
func checkBudget(m *Mission, max corev1.ResourceList) error {
	cpu, err := resource.ParseQuantity(m.Spec.Budget.Limits.CPU)
	if err != nil {
		return fmt.Errorf("budget cpu: %w", err)
	}
	mem, err := resource.ParseQuantity(m.Spec.Budget.Limits.Memory)
	if err != nil {
		return fmt.Errorf("budget memory: %w", err)
	}
	if q := max[corev1.ResourceLimitsCPU]; cpu.Cmp(q) > 0 {
		return fmt.Errorf("budget cpu %s exceeds the arena quota %s", cpu.String(), q.String())
	}
	if q := max[corev1.ResourceLimitsMemory]; mem.Cmp(q) > 0 {
		return fmt.Errorf("budget memory %s exceeds the arena quota %s", mem.String(), q.String())
	}
	usedCPU, usedMem, err := Usage(m.Objects())
	if err != nil {
		return err
	}
	if over := usedCPU.Cmp(cpu) > 0 || usedMem.Cmp(mem) > 0; over != m.Spec.Budget.Overcommit {
		if !over {
			return errors.New("overcommit is set, but the manifests fit in the budget")
		}
		return fmt.Errorf("manifests need %s cpu and %s memory, more than the declared budget", usedCPU.String(), usedMem.String())
	}
	return nil
}

// podSpecs says where each kind keeps its pod spec.
var podSpecs = map[string][]string{
	"Pod":         {"spec"},
	"Deployment":  {"spec", "template", "spec"},
	"StatefulSet": {"spec", "template", "spec"},
	"Job":         {"spec", "template", "spec"},
	"CronJob":     {"spec", "jobTemplate", "spec", "template", "spec"},
}

// Usage adds up the limits of all the pods. A Deployment counts the extra pods
// of a rolling update, and two releases of it count as the larger one.
func Usage(objs []*unstructured.Unstructured) (cpu, mem resource.Quantity, err error) {
	type pair struct{ cpu, mem resource.Quantity }
	used := map[string]pair{}
	for _, o := range objs {
		path, ok := podSpecs[o.GetKind()]
		if !ok {
			continue
		}
		replicas := int64(1)
		if o.GetKind() == "Deployment" || o.GetKind() == "StatefulSet" {
			if n, ok, _ := unstructured.NestedInt64(o.Object, "spec", "replicas"); ok {
				replicas = n
			}
		}
		if s, _, _ := unstructured.NestedString(o.Object, "spec", "strategy", "type"); o.GetKind() == "Deployment" && s != "Recreate" {
			replicas += (replicas + 3) / 4 // maxSurge is 25% by default
		}
		raw, _, err := unstructured.NestedMap(o.Object, path...)
		if err != nil {
			return cpu, mem, err
		}
		var spec corev1.PodSpec
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(raw, &spec); err != nil {
			return cpu, mem, fmt.Errorf("%s: %w", o.GetName(), err)
		}
		if len(spec.InitContainers) > 0 {
			return cpu, mem, fmt.Errorf("%s: init containers are not supported by the budget check", o.GetName())
		}
		var p pair
		for _, c := range spec.Containers {
			cc, cm := defaultCPU, defaultMemory
			if q, ok := c.Resources.Limits[corev1.ResourceCPU]; ok {
				cc = q
			}
			if q, ok := c.Resources.Limits[corev1.ResourceMemory]; ok {
				cm = q
			}
			for range replicas {
				p.cpu.Add(cc)
				p.mem.Add(cm)
			}
		}
		key := o.GetKind() + "/" + o.GetName()
		if old, ok := used[key]; ok {
			if old.cpu.Cmp(p.cpu) > 0 {
				p.cpu = old.cpu
			}
			if old.mem.Cmp(p.mem) > 0 {
				p.mem = old.mem
			}
		}
		used[key] = p
	}
	for _, p := range used {
		cpu.Add(p.cpu)
		mem.Add(p.mem)
	}
	return cpu, mem, nil
}

// normalize turns YAML float64 numbers into int64, which the converter expects.
func normalize(in map[string]any) map[string]any {
	return normalizeValue(in).(map[string]any)
}

func normalizeValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = normalizeValue(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = normalizeValue(x)
		}
		return out
	case float64:
		if t == float64(int64(t)) {
			return int64(t)
		}
	}
	return v
}
