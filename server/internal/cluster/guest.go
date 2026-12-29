package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// OpenGuest starts the shell of a co-op guest. Before, it lets that pod reach
// the Kubernetes API and nothing else: the address may have changed since the
// last time, as it does when Docker restarts a kind node.
func (c *Cluster) OpenGuest(ctx context.Context) error {
	api, err := c.apiServers(ctx)
	if err != nil {
		return err
	}
	policies := c.kube.NetworkingV1().NetworkPolicies(c.cfg.System)
	p, err := policies.Get(ctx, c.cfg.GuestToolbox+"-api", metav1.GetOptions{})
	if err != nil {
		return err
	}
	p.Spec.Egress = api
	if _, err := policies.Update(ctx, p, metav1.UpdateOptions{}); err != nil {
		return err
	}
	return c.scaleGuest(ctx, 1)
}

// CloseGuest stops the shell of the guest.
func (c *Cluster) CloseGuest(ctx context.Context) error { return c.scaleGuest(ctx, 0) }

func (c *Cluster) scaleGuest(ctx context.Context, n int32) error {
	sets := c.kube.AppsV1().StatefulSets(c.cfg.System)
	s, err := sets.GetScale(ctx, c.cfg.GuestToolbox, metav1.GetOptions{})
	if err != nil || s.Spec.Replicas == n {
		return err
	}
	s.Spec.Replicas = n
	_, err = sets.UpdateScale(ctx, c.cfg.GuestToolbox, s, metav1.UpdateOptions{})
	return err
}

// apiServers allows the address of the Service "kubernetes" and the one behind
// it: some CNIs look at a packet before the translation, others after.
func (c *Cluster) apiServers(ctx context.Context) ([]netv1.NetworkPolicyEgressRule, error) {
	raw, err := c.kube.Discovery().RESTClient().Get().AbsPath("/api").DoRaw(ctx)
	if err != nil {
		return nil, err
	}
	var v metav1.APIVersions
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	addresses := []string{net.JoinHostPort(os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT"))}
	for _, s := range v.ServerAddressByClientCIDRs {
		addresses = append(addresses, s.ServerAddress)
	}
	return apiEgress(addresses)
}

func apiEgress(addresses []string) ([]netv1.NetworkPolicyEgressRule, error) {
	var out []netv1.NetworkPolicyEgressRule
	tcp := corev1.ProtocolTCP
	for _, a := range addresses {
		host, port, err := net.SplitHostPort(a)
		ip := net.ParseIP(host)
		n, perr := strconv.Atoi(port)
		if err != nil || ip == nil || perr != nil {
			continue // a name, on some managed clusters: the other address has to do
		}
		cidr := ip.String() + "/32"
		if ip.To4() == nil {
			cidr = ip.String() + "/128"
		}
		to := intstr.FromInt32(int32(n))
		out = append(out, netv1.NetworkPolicyEgressRule{
			To:    []netv1.NetworkPolicyPeer{{IPBlock: &netv1.IPBlock{CIDR: cidr}}},
			Ports: []netv1.NetworkPolicyPort{{Protocol: &tcp, Port: &to}},
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no usable address of the Kubernetes API in %v", addresses)
	}
	return out, nil
}
