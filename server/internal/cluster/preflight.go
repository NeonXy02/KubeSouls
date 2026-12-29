package cluster

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Feature is the outcome of one preflight check: yes, no or unknown.
type Feature string

const (
	Yes     Feature = "yes"
	No      Feature = "no"
	Unknown Feature = "unknown"
)

type Preflight struct {
	StorageClass  Feature `json:"storageClass"`
	MetricsServer Feature `json:"metricsServer"`
	NetworkPolicy Feature `json:"networkPolicy"`
}

// Missing returns the first required feature that the cluster lacks.
func (p Preflight) Missing(requires []string) string {
	have := map[string]Feature{"storageClass": p.StorageClass, "metricsServer": p.MetricsServer, "networkPolicy": p.NetworkPolicy}
	for _, r := range requires {
		if have[r] != Yes {
			return r
		}
	}
	return ""
}

// QuickPreflight runs the checks that only read the API.
func (c *Cluster) QuickPreflight(ctx context.Context) Preflight {
	p := Preflight{StorageClass: Unknown, MetricsServer: Unknown, NetworkPolicy: Unknown}
	if l, err := c.kube.StorageV1().StorageClasses().List(ctx, metav1.ListOptions{}); err == nil {
		p.StorageClass = No
		for _, s := range l.Items {
			if s.Annotations["storageclass.kubernetes.io/is-default-class"] == "true" {
				p.StorageClass = Yes
			}
		}
	}
	_, err := c.kube.Discovery().ServerResourcesForGroupVersion("metrics.k8s.io/v1beta1")
	switch {
	case err == nil:
		p.MetricsServer = Yes
	case apierrors.IsNotFound(err):
		p.MetricsServer = No
	}
	return p
}

// ProbeNetworkPolicy runs a pod in the arena that tries to reach the server,
// which the base NetworkPolicy forbids. A CNI without support for policies
// accepts them silently, so trying is the only way to know.
func (c *Cluster) ProbeNetworkPolicy(ctx context.Context) Feature {
	if c.cfg.IgnorePolicies {
		return No
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	no, yes, uid := false, true, int64(65532)
	pods := c.kube.CoreV1().Pods(c.cfg.Arena)
	pod, err := pods.Create(ctx, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "preflight-", Labels: map[string]string{probeLabel: "true"}},
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			AutomountServiceAccountToken: &no,
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: &yes, RunAsUser: &uid,
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{{
				Name: "probe", Image: c.cfg.WorkloadImage, Args: []string{"probe"},
				Env: []corev1.EnvVar{{Name: "PROBE_TARGET", Value: c.cfg.ProbeTarget}},
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: &no,
					Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
			}},
		},
	}, metav1.CreateOptions{})
	if err != nil {
		return Unknown
	}
	for {
		select {
		case <-ctx.Done():
			return Unknown
		case <-time.After(500 * time.Millisecond):
		}
		p, err := c.pods.Get(pod.Name)
		if err != nil || len(p.Status.ContainerStatuses) == 0 {
			continue
		}
		if t := p.Status.ContainerStatuses[0].State.Terminated; t != nil {
			switch t.ExitCode { // see cmd/workload
			case 0:
				return Yes
			case 10:
				return No
			}
			return Unknown
		}
	}
}
