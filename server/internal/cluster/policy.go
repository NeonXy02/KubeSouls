package cluster

import (
	"context"
	"slices"

	corev1 "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"kubesouls/internal/mission"
)

// policyAllows works out what a CNI would do with the NetworkPolicies of the
// arena. The game uses it only where the real CNI ignores them.
func (c *Cluster) policyAllows(ctx context.Context, k mission.Check) bool {
	from, err1 := labels.Parse(k.From)
	to, err2 := labels.Parse(k.To)
	l, err := c.kube.NetworkingV1().NetworkPolicies(c.cfg.Arena).List(ctx, metav1.ListOptions{})
	if err != nil || err1 != nil || err2 != nil {
		return false
	}
	clients, _ := c.pods.List(from)
	servers, _ := c.pods.List(to)
	if len(clients) == 0 || len(servers) == 0 {
		return false
	}
	for _, s := range servers {
		for _, p := range clients {
			if !ingressAllowed(l.Items, c.cfg.Arena, p, s, k.Port) {
				return false
			}
		}
	}
	return true
}

func matches(s *metav1.LabelSelector, set map[string]string) bool {
	sel, err := metav1.LabelSelectorAsSelector(s) // a nil selector matches nothing
	return err == nil && sel.Matches(labels.Set(set))
}

// ingressAllowed: without a policy that selects the pod everything may enter;
// with some, at least one rule must allow the traffic.
func ingressAllowed(policies []netv1.NetworkPolicy, namespace string, from, to *corev1.Pod, port int32) bool {
	selected := false
	for _, p := range policies {
		if !matches(&p.Spec.PodSelector, to.Labels) || !slices.Contains(p.Spec.PolicyTypes, netv1.PolicyTypeIngress) {
			continue
		}
		selected = true
		for _, r := range p.Spec.Ingress {
			if peerAllowed(r.From, namespace, from) && portAllowed(r.Ports, to, port) {
				return true
			}
		}
	}
	return !selected
}

func peerAllowed(peers []netv1.NetworkPolicyPeer, namespace string, from *corev1.Pod) bool {
	for _, p := range peers {
		if p.IPBlock != nil {
			continue
		}
		if p.NamespaceSelector != nil && !matches(p.NamespaceSelector, map[string]string{corev1.LabelMetadataName: namespace}) {
			continue
		}
		if p.PodSelector == nil || matches(p.PodSelector, from.Labels) {
			return true
		}
	}
	return len(peers) == 0
}

func portAllowed(ports []netv1.NetworkPolicyPort, to *corev1.Pod, port int32) bool {
	for _, p := range ports {
		if p.Protocol != nil && *p.Protocol != corev1.ProtocolTCP {
			continue
		}
		if p.Port == nil || (p.Port.StrVal == "" && (p.Port.IntVal == port || (p.EndPort != nil && p.Port.IntVal <= port && port <= *p.EndPort))) {
			return true
		}
		for _, c := range to.Spec.Containers {
			for _, cp := range c.Ports {
				if p.Port.StrVal != "" && cp.Name == p.Port.StrVal && cp.ContainerPort == port {
					return true
				}
			}
		}
	}
	return len(ports) == 0
}
