package cluster

import (
	"context"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// Signals are the four golden signals of the arena. Latency, traffic and
// errors come from the game's own requests, the only traffic there is.
type Signals struct {
	LatencyMS  int `json:"latencyMs"`  // median of the good answers, 0 without any
	PerMinute  int `json:"perMinute"`  // requests
	ErrorsPct  int `json:"errorsPct"`  // share of failed requests
	Saturation int `json:"saturation"` // the fuller of the CPU and memory limits, against the quota
	Samples    int `json:"samples"`
}

const signalWindow = 30 * time.Second

type sample struct {
	at   time.Time
	took time.Duration
	ok   bool
}

type signals struct {
	mu      sync.Mutex
	samples []sample
}

func (s *signals) reset() {
	s.mu.Lock()
	s.samples = nil
	s.mu.Unlock()
}

func (s *signals) add(took time.Duration, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.samples = append(s.samples, sample{now, took, ok})
	s.trim(now)
}

func (s *signals) trim(now time.Time) {
	s.samples = slices.DeleteFunc(s.samples, func(x sample) bool { return now.Sub(x.at) > signalWindow })
}

func (s *signals) summary() Signals {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.trim(now)
	out := Signals{Samples: len(s.samples)}
	if out.Samples == 0 {
		return out
	}
	var good []time.Duration
	for _, x := range s.samples {
		if x.ok {
			good = append(good, x.took)
		}
	}
	if len(good) > 0 {
		slices.Sort(good)
		out.LatencyMS = max(1, int(good[len(good)/2].Milliseconds()))
	}
	out.ErrorsPct = 100 * (out.Samples - len(good)) / out.Samples
	span := max(now.Sub(s.samples[0].at), time.Second)
	out.PerMinute = int(float64(out.Samples) * float64(time.Minute) / float64(span))
	return out
}

// Signals reads the quota to know the saturation.
func (c *Cluster) Signals(ctx context.Context) Signals {
	out := c.signals.summary()
	q, err := c.arenaQuota(ctx)
	if err != nil {
		return out
	}
	for _, r := range []corev1.ResourceName{corev1.ResourceLimitsCPU, corev1.ResourceLimitsMemory} {
		used, hard := q.Status.Used[r], q.Spec.Hard[r]
		if h := hard.MilliValue(); h > 0 {
			out.Saturation = max(out.Saturation, int(100*used.MilliValue()/h))
		}
	}
	return out
}
