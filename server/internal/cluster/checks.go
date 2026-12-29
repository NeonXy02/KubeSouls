package cluster

import (
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	authv1 "k8s.io/api/authorization/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"kubesouls/internal/mission"
)

// httpClient never follows redirects: a mission service must answer by itself.
var httpClient = &http.Client{
	Timeout:       2 * time.Second,
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Check tells if the cluster is in the state that a check asks for. It looks
// at results only, so any valid solution passes.
func (c *Cluster) Check(ctx context.Context, k mission.Check) bool {
	switch k.Type {
	case "podsReady":
		sel, err := labels.Parse(k.Selector)
		if err != nil {
			return false
		}
		pods, _ := c.pods.List(sel)
		n := 0
		for _, p := range pods {
			if podReady(p) {
				n++
			}
		}
		return n >= k.Min
	case "endpointsReady":
		return c.readyEndpoints(k.Service) >= k.Min
	case "httpGet":
		begin := time.Now()
		ok := c.httpStatus(ctx, k) == k.ExpectStatus
		c.signals.add(time.Since(begin), ok)
		return ok
	case "rolloutComplete":
		d, err := c.deployments.Get(k.Deployment)
		if err != nil || d.Status.ObservedGeneration < d.Generation {
			return false
		}
		s := d.Status
		return int(s.AvailableReplicas) >= k.Min && s.UpdatedReplicas == s.Replicas && s.AvailableReplicas == s.Replicas
	case "jobComplete":
		l, err := c.kube.BatchV1().Jobs(c.cfg.Arena).List(ctx, metav1.ListOptions{LabelSelector: k.Selector})
		if err != nil {
			return false
		}
		for _, j := range l.Items {
			for _, cond := range j.Status.Conditions {
				if cond.Type == batchv1.JobComplete && cond.Status == corev1.ConditionTrue {
					return true
				}
			}
		}
		return false
	case "claimBound", "claimBindable":
		pvc, err := c.kube.CoreV1().PersistentVolumeClaims(c.cfg.Arena).Get(ctx, k.Claim, metav1.GetOptions{})
		if err != nil || pvc.DeletionTimestamp != nil {
			return false
		}
		if pvc.Status.Phase == corev1.ClaimBound || k.Type == "claimBound" {
			return pvc.Status.Phase == corev1.ClaimBound
		}
		return pvc.Spec.StorageClassName == nil || *pvc.Spec.StorageClassName == ""
	case "policyAllows":
		return c.policyAllows(ctx, k)
	case "disruptionsAllowed":
		p, err := c.kube.PolicyV1().PodDisruptionBudgets(c.cfg.Arena).Get(ctx, k.PDB, metav1.GetOptions{})
		return err == nil && p.Status.ObservedGeneration >= p.Generation && int(p.Status.DisruptionsAllowed) >= k.Min
	case "accessAllowed":
		r, err := c.kube.AuthorizationV1().LocalSubjectAccessReviews(c.cfg.Arena).Create(ctx, &authv1.LocalSubjectAccessReview{
			ObjectMeta: metav1.ObjectMeta{Namespace: c.cfg.Arena},
			Spec: authv1.SubjectAccessReviewSpec{
				User:               "system:serviceaccount:" + c.cfg.Arena + ":" + k.ServiceAccount,
				Groups:             []string{"system:serviceaccounts", "system:serviceaccounts:" + c.cfg.Arena, "system:authenticated"},
				ResourceAttributes: &authv1.ResourceAttributes{Namespace: c.cfg.Arena, Verb: k.Verb, Resource: k.Resource},
			},
		}, metav1.CreateOptions{})
		return err == nil && r.Status.Allowed == k.Allowed
	}
	return false
}

// httpStatus calls the ClusterIP, not the DNS name: the player can edit
// Services, and an ExternalName one could send this request anywhere.
func (c *Cluster) httpStatus(ctx context.Context, k mission.Check) int {
	svc, err := c.services.Get(k.Service)
	if err != nil || net.ParseIP(svc.Spec.ClusterIP) == nil {
		return 0
	}
	path := k.Path
	if path == "" {
		path = "/"
	}
	url := "http://" + net.JoinHostPort(svc.Spec.ClusterIP, strconv.Itoa(int(k.Port))) + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	_, _ = io.CopyN(io.Discard, res.Body, 1024)
	return res.StatusCode
}
