package cluster

import (
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/apimachinery/pkg/labels"
)

// Pod is a character of the game.
type Pod struct {
	Name     string `json:"name"`
	State    string `json:"state"`  // one of the State constants
	Reason   string `json:"reason"` // what kubectl would show under STATUS
	Ready    bool   `json:"ready"`
	Restarts int32  `json:"restarts"`
	Warning  string `json:"warning,omitempty"` // for the Event Radar
}

// Workload is a controller. It matters most when it has no pods to show.
type Workload struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Ready   int32  `json:"ready"`
	Want    int32  `json:"want"`
	Warning string `json:"warning,omitempty"`
}

type Service struct {
	Name      string `json:"name"`
	Endpoints int    `json:"endpoints"` // ready ones
}

type World struct {
	Pods      []Pod      `json:"pods"`
	Services  []Service  `json:"services"`
	Workloads []Workload `json:"workloads"`
}

// Quiet removes the warnings, for a player without the Event Radar.
func (w World) Quiet() World {
	for i := range w.Pods {
		w.Pods[i].Warning = ""
	}
	for i := range w.Workloads {
		w.Workloads[i].Warning = ""
	}
	return w
}

const (
	StatePending     = "pending"
	StateImagePull   = "imagePull"
	StateRunning     = "running"
	StateNotReady    = "notReady"
	StateCrashLoop   = "crashLoop"
	StateOOMKilled   = "oomKilled"
	StateError       = "error"
	StateCompleted   = "completed"
	StateTerminating = "terminating"
)

// World describes the arena as the watches see it now.
func (c *Cluster) World() World {
	w := World{Pods: []Pod{}, Services: []Service{}, Workloads: []Workload{}}
	warnings := c.latestWarnings()
	pods, _ := c.pods.List(labels.Everything()) // a lister reads memory and never fails
	for _, p := range pods {
		if p.Labels[probeLabel] == "" {
			d := describePod(p)
			if !d.Ready && d.State != StateCompleted {
				d.Warning = warnings["Pod/"+p.Name]
			}
			w.Pods = append(w.Pods, d)
		}
	}
	services, _ := c.services.List(labels.Everything())
	for _, s := range services {
		w.Services = append(w.Services, Service{Name: s.Name, Endpoints: c.readyEndpoints(s.Name)})
	}
	deployments, _ := c.deployments.List(labels.Everything())
	for _, d := range deployments {
		w.Workloads = append(w.Workloads, workload("Deployment", d.Name, d.Status.ReadyReplicas, d.Spec.Replicas, warnings))
	}
	sets, _ := c.statefulSets.List(labels.Everything())
	for _, s := range sets {
		w.Workloads = append(w.Workloads, workload("StatefulSet", s.Name, s.Status.ReadyReplicas, s.Spec.Replicas, warnings))
	}
	sort.Slice(w.Workloads, func(i, j int) bool { return w.Workloads[i].Name < w.Workloads[j].Name })
	sort.Slice(w.Pods, func(i, j int) bool { return w.Pods[i].Name < w.Pods[j].Name })
	sort.Slice(w.Services, func(i, j int) bool { return w.Services[i].Name < w.Services[j].Name })
	return w
}

func workload(kind, name string, ready int32, replicas *int32, warnings map[string]string) Workload {
	w := Workload{Name: name, Kind: kind, Ready: ready, Want: 1}
	if replicas != nil {
		w.Want = *replicas
	}
	if w.Ready < w.Want {
		w.Warning = warnings[kind+"/"+name]
	}
	return w
}

const maxWarning = 160

// latestWarnings maps Kind/name to the most recent warning. The complaints of
// a ReplicaSet go to its Deployment, which is what the player knows.
func (c *Cluster) latestWarnings() map[string]string {
	events, _ := c.warnings.List(labels.Everything())
	when := func(e *corev1.Event) time.Time {
		return latest(e.LastTimestamp.Time, e.EventTime.Time, e.CreationTimestamp.Time)
	}
	sort.Slice(events, func(i, j int) bool { return when(events[i]).Before(when(events[j])) })
	out := map[string]string{}
	for _, e := range events {
		kind, name := e.InvolvedObject.Kind, e.InvolvedObject.Name
		if i := strings.LastIndex(name, "-"); kind == "ReplicaSet" && i > 0 {
			kind, name = "Deployment", name[:i]
		}
		text := []rune(e.Reason + ": " + e.Message)
		if len(text) > maxWarning {
			text = append(text[:maxWarning-1], '…')
		}
		out[kind+"/"+name] = string(text)
	}
	return out
}

func latest(ts ...time.Time) time.Time {
	var out time.Time
	for _, t := range ts {
		if t.After(out) {
			out = t
		}
	}
	return out
}

func describePod(p *corev1.Pod) Pod {
	out := Pod{Name: p.Name, State: StatePending, Reason: string(p.Status.Phase), Ready: podReady(p)}
	switch p.Status.Phase {
	case corev1.PodRunning:
		out.State = StateNotReady
		if out.Ready {
			out.State = StateRunning
		}
	case corev1.PodSucceeded:
		out.State, out.Reason = StateCompleted, "Completed"
	case corev1.PodFailed:
		out.State, out.Reason = StateError, "Error"
		if p.Status.Reason != "" {
			out.Reason = p.Status.Reason
		}
	}
	for _, s := range p.Status.ContainerStatuses {
		out.Restarts += s.RestartCount
		oom := (s.State.Terminated != nil && s.State.Terminated.Reason == "OOMKilled") ||
			(s.State.Running == nil && s.LastTerminationState.Terminated != nil && s.LastTerminationState.Terminated.Reason == "OOMKilled")
		switch {
		case oom:
			out.State, out.Reason = StateOOMKilled, "OOMKilled"
		case s.State.Waiting != nil && s.State.Waiting.Reason != "":
			out.Reason = s.State.Waiting.Reason
			switch out.Reason {
			case "CrashLoopBackOff":
				out.State = StateCrashLoop
			case "ErrImagePull", "ImagePullBackOff", "InvalidImageName", "ErrImageNeverPull":
				out.State = StateImagePull
			case "ContainerCreating", "PodInitializing":
				out.State = StatePending
			default:
				out.State = StateError
			}
		case s.State.Terminated != nil && s.State.Terminated.ExitCode != 0:
			out.State, out.Reason = StateError, "Error"
		}
	}
	if p.DeletionTimestamp != nil {
		out.State, out.Reason = StateTerminating, "Terminating"
	}
	return out
}

func podReady(p *corev1.Pod) bool {
	if p.DeletionTimestamp != nil {
		return false
	}
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

func (c *Cluster) readyEndpoints(service string) int {
	slices, _ := c.slices.List(labels.SelectorFromSet(labels.Set{discoveryv1.LabelServiceName: service}))
	seen := map[string]bool{} // a dual-stack pod appears once for each address family
	for _, s := range slices {
		for _, e := range s.Endpoints {
			if e.Conditions.Ready != nil && !*e.Conditions.Ready {
				continue
			}
			key := ""
			if e.TargetRef != nil {
				key = string(e.TargetRef.UID)
			} else if len(e.Addresses) > 0 {
				key = e.Addresses[0]
			}
			seen[key] = true
		}
	}
	return len(seen)
}
