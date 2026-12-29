package mission

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"
)

const chart = "../../../charts/kubesouls"

var vars = Vars{WorkloadImage: "r/w:1", WorkloadRepo: "r/w", WorkloadTag: "1"}

func quotas(t *testing.T) map[string]corev1.ResourceList {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(chart, "files/quotas.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var q map[string]corev1.ResourceList
	if err := yaml.UnmarshalStrict(b, &q); err != nil {
		t.Fatal(err)
	}
	return q
}

// The whole game never exceeds 2 CPU and 2 GiB.
func TestQuotasAddUpToTheHardLimit(t *testing.T) {
	q := quotas(t)
	for name, max := range map[corev1.ResourceName]string{
		"limits.cpu": "2", "limits.memory": "2Gi", "requests.cpu": "500m", "requests.memory": "768Mi",
	} {
		sum := q["system"][name].DeepCopy()
		sum.Add(q["arena"][name])
		if sum.Cmp(resource.MustParse(max)) > 0 {
			t.Errorf("%s adds up to %s, more than %s", name, sum.String(), max)
		}
	}
}

func TestShippedMissionsAreValidAndWithinQuota(t *testing.T) {
	ms, err := LoadAll(filepath.Join(chart, "missions"), vars, quotas(t)["arena"])
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if _, err := os.Stat(filepath.Join(chart, "missions", m.Metadata.ID, m.Spec.Solution)); err != nil {
			t.Errorf("%s: %v (the directory must have the name of the mission)", m.Metadata.ID, err)
		}
		if len(m.Objects()) == 0 {
			t.Errorf("%s creates nothing", m.Metadata.ID)
		}
	}
}

func TestLoadRejectsBadMissions(t *testing.T) {
	src := filepath.Join(chart, "missions/w1-m1-wrong-tag")
	good, err := os.ReadFile(filepath.Join(src, "mission.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(src, "manifests/lanterns.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ file, old, new, want string }{
		"over the quota":       {"mission.yaml", "cpu: 200m", "cpu: 1300m", "exceeds the arena quota"},
		"manifest over budget": {"mission.yaml", "cpu: 200m", "cpu: 150m", "more than the declared budget"},
		"unknown field":        {"mission.yaml", "  mode: live", "  mode: live\n  cheat: true", "cheat"},
		"wrong world":          {"mission.yaml", "world: 1", "world: 2", "does not match world"},
		"bad check":            {"mission.yaml", "type: httpGet", "type: guess", "checks"},
		"forbidden kind":       {"manifests/lanterns.yaml", "kind: Service", "kind: Node", "not allowed"},
		"boss without id":      {"mission.yaml", "  stableForSeconds: 3", "  boss: {errorBudgetSeconds: 60, waves: [{setup: [manifests/lanterns.yaml], checks: [{type: podsReady, selector: a, min: 1}]}]}\n  stableForSeconds: 3", "boss id"},
		"needless overcommit":  {"mission.yaml", "    limits: { cpu: 200m", "    overcommit: true\n    limits: { cpu: 200m", "overcommit"},
		"requires without sim": {"mission.yaml", "  mode: live", "  mode: live\n  requires: [networkPolicy]", "go together"},
		"other namespace":      {"manifests/lanterns.yaml", "name: lantern-1", "name: lantern-1\n  namespace: default", "namespace is forbidden"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{"mission.yaml": string(good), "manifests/lanterns.yaml": string(manifest)}
			if !strings.Contains(files[c.file], c.old) {
				t.Fatalf("%q not found in %s", c.old, c.file)
			}
			files[c.file] = strings.Replace(files[c.file], c.old, c.new, 1)
			if err := os.Mkdir(filepath.Join(dir, "manifests"), 0o755); err != nil {
				t.Fatal(err)
			}
			for f, s := range files {
				if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, err := Load(dir, vars, quotas(t)["arena"])
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}
