package engine

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Change is one line of the Diff Lens. From and To are empty for an object
// that the player created or deleted.
type Change struct {
	Object string `json:"object"` // for example pod/lantern-2
	Kind   string `json:"kind"`   // added, removed or changed
	Path   string `json:"path,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
}

const maxChanges = 50

// uidField tells a recreated object from an edited one. It is not a change
// that the Diff Lens shows.
const uidField = "uid"

// snapshot maps an object to the fields that a person can change, one entry
// for each leaf.
type snapshot map[string]map[string]string

func (s snapshot) add(objs []*unstructured.Unstructured) {
	for _, o := range objs {
		leaves := map[string]string{}
		for _, field := range []string{"spec", "data", "rules", "roleRef", "subjects"} {
			if v, ok := o.Object[field]; ok {
				flatten(field, v, leaves)
			}
		}
		if o.GetKind() == "Secret" {
			for k, v := range leaves {
				leaves[k] = fmt.Sprintf("sha256:%.4x", sha256.Sum256([]byte(v)))
			}
		}
		leaves[uidField] = string(o.GetUID())
		for k, v := range o.GetLabels() {
			leaves["labels."+k] = v
		}
		// The scheduler writes it, not the player.
		delete(leaves, "spec.nodeName")
		s[o.GetKind()+"/"+o.GetName()] = leaves
	}
}

func flatten(path string, v any, out map[string]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			flatten(path+"."+k, x, out)
		}
	case []any:
		for i, x := range t {
			flatten(fmt.Sprintf("%s[%d]", path, i), x, out)
		}
	case string:
		out[path] = t
	default:
		b, _ := json.Marshal(t) // numbers and booleans always encode
		out[path] = string(b)
	}
}

// recreated tells if any object of the mission was deleted or replaced.
func recreated(before, after snapshot) bool {
	for name, old := range before {
		if now, ok := after[name]; !ok || now[uidField] != old[uidField] {
			return true
		}
	}
	return false
}

func diff(before, after snapshot) []Change {
	out := []Change{}
	for name, old := range before {
		now, ok := after[name]
		if !ok {
			out = append(out, Change{Object: name, Kind: "removed"})
			continue
		}
		for path, v := range old {
			if now[path] != v && path != uidField {
				out = append(out, Change{Object: name, Kind: "changed", Path: path, From: v, To: now[path]})
			}
		}
		for path, v := range now {
			if _, ok := old[path]; !ok {
				out = append(out, Change{Object: name, Kind: "changed", Path: path, To: v})
			}
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			out = append(out, Change{Object: name, Kind: "added"})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Object+"\x00"+out[i].Path < out[j].Object+"\x00"+out[j].Path
	})
	return out[:min(len(out), maxChanges)]
}
