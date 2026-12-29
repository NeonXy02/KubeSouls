package cluster

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func TestIngressAllowed(t *testing.T) {
	from := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "client"}}}
	to := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "db"}},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Ports: []corev1.ContainerPort{{Name: "sql", ContainerPort: 8080}}}}}}
	sel := func(app string) *metav1.LabelSelector {
		return &metav1.LabelSelector{MatchLabels: map[string]string{"app": app}}
	}
	policy := func(target metav1.LabelSelector, rules ...netv1.NetworkPolicyIngressRule) netv1.NetworkPolicy {
		return netv1.NetworkPolicy{Spec: netv1.NetworkPolicySpec{PodSelector: target, Ingress: rules, PolicyTypes: []netv1.PolicyType{netv1.PolicyTypeIngress}}}
	}
	peer := func(p netv1.NetworkPolicyPeer) []netv1.NetworkPolicyPeer { return []netv1.NetworkPolicyPeer{p} }
	port := func(p intstr.IntOrString) []netv1.NetworkPolicyPort { return []netv1.NetworkPolicyPort{{Port: &p}} }
	deny := policy(metav1.LabelSelector{})
	for name, c := range map[string]struct {
		policies []netv1.NetworkPolicy
		want     bool
	}{
		"no policy":         {nil, true},
		"another target":    {[]netv1.NetworkPolicy{policy(*sel("web"))}, true},
		"deny all":          {[]netv1.NetworkPolicy{deny}, false},
		"empty rule":        {[]netv1.NetworkPolicy{policy(*sel("db"), netv1.NetworkPolicyIngressRule{})}, true},
		"policies add up":   {[]netv1.NetworkPolicy{deny, policy(*sel("db"), netv1.NetworkPolicyIngressRule{From: peer(netv1.NetworkPolicyPeer{PodSelector: sel("client")})})}, true},
		"wrong client":      {[]netv1.NetworkPolicy{policy(*sel("db"), netv1.NetworkPolicyIngressRule{From: peer(netv1.NetworkPolicyPeer{PodSelector: sel("other")})})}, false},
		"right port":        {[]netv1.NetworkPolicy{policy(*sel("db"), netv1.NetworkPolicyIngressRule{Ports: port(intstr.FromInt32(8080))})}, true},
		"named port":        {[]netv1.NetworkPolicy{policy(*sel("db"), netv1.NetworkPolicyIngressRule{Ports: port(intstr.FromString("sql"))})}, true},
		"wrong port":        {[]netv1.NetworkPolicy{policy(*sel("db"), netv1.NetworkPolicyIngressRule{Ports: port(intstr.FromInt32(80))})}, false},
		"this namespace":    {[]netv1.NetworkPolicy{policy(*sel("db"), netv1.NetworkPolicyIngressRule{From: peer(netv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"kubernetes.io/metadata.name": "arena"}}})})}, true},
		"another namespace": {[]netv1.NetworkPolicy{policy(*sel("db"), netv1.NetworkPolicyIngressRule{From: peer(netv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"kubernetes.io/metadata.name": "kube-system"}}})})}, false},
	} {
		if got := ingressAllowed(c.policies, "arena", from, to, 8080); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestSignals(t *testing.T) {
	var s signals
	if got := s.summary(); got != (Signals{}) {
		t.Errorf("without requests: %+v", got)
	}
	s.samples = []sample{{at: time.Now().Add(-time.Minute)}} // too old to count
	for _, ms := range []int{10, 20, 900} {
		s.add(time.Duration(ms)*time.Millisecond, true)
	}
	s.add(2*time.Second, false)
	got := s.summary()
	if got.Samples != 4 || got.LatencyMS != 20 || got.ErrorsPct != 25 {
		t.Errorf("got %+v, want 4 samples, 20 ms and 25%%", got)
	}
}
