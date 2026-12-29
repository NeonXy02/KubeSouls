// Package cluster is the only place that talks to the Kubernetes API.
package cluster

import (
	"context"
	"fmt"
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	appslisters "k8s.io/client-go/listers/apps/v1"
	corelisters "k8s.io/client-go/listers/core/v1"
	discoverylisters "k8s.io/client-go/listers/discovery/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"kubesouls/internal/mission"
)

const (
	// probeLabel marks the preflight pod, which the game never shows.
	probeLabel = "kubesouls.io/probe"
	revision   = "deployment.kubernetes.io/revision"
	// releaseMark is an annotation of a Deployment in a mission. It asks for a
	// new revision of the one that is already there, not for a new object.
	releaseMark = "kubesouls.io/release"
)

// Config names everything the server works with.
type Config struct {
	IgnorePolicies   bool   // pretend that the CNI has no NetworkPolicies
	Arena            string // namespace of the missions
	System           string // namespace of the game
	GuestToolbox     string // StatefulSet with the shell of a co-op guest
	ToolboxContainer string
	WorkloadImage    string
	ProbeTarget      string // address in the system namespace that the arena must not reach
}

type Cluster struct {
	cfg  Config
	rest *rest.Config
	kube kubernetes.Interface
	dyn  dynamic.Interface

	factories    []informers.SharedInformerFactory
	pods         corelisters.PodNamespaceLister
	services     corelisters.ServiceNamespaceLister
	slices       discoverylisters.EndpointSliceNamespaceLister
	deployments  appslisters.DeploymentNamespaceLister
	statefulSets appslisters.StatefulSetNamespaceLister
	warnings     corelisters.EventNamespaceLister
	onChange     func()
	signals      signals
}

// New builds a client from the pod's service account.
func New(rc *rest.Config, cfg Config, onChange func()) (*Cluster, error) {
	// The defaults suit a controller, not a reset of 17 kinds that a person
	// is waiting for.
	rc = rest.CopyConfig(rc)
	rc.QPS, rc.Burst = 40, 80
	kube, err := kubernetes.NewForConfig(rc)
	if err != nil {
		return nil, err
	}
	dyn, err := dynamic.NewForConfig(rc)
	if err != nil {
		return nil, err
	}
	c := newWith(kube, dyn, cfg, onChange)
	c.rest = rc
	return c, nil
}

func newWith(kube kubernetes.Interface, dyn dynamic.Interface, cfg Config, onChange func()) *Cluster {
	f := informers.NewSharedInformerFactoryWithOptions(kube, 0, informers.WithNamespace(cfg.Arena))
	w := informers.NewSharedInformerFactoryWithOptions(kube, 0, informers.WithNamespace(cfg.Arena),
		informers.WithTweakListOptions(func(o *metav1.ListOptions) { o.FieldSelector = "type=" + corev1.EventTypeWarning }))
	c := &Cluster{
		cfg: cfg, kube: kube, dyn: dyn, factories: []informers.SharedInformerFactory{f, w}, onChange: onChange,
		pods:         f.Core().V1().Pods().Lister().Pods(cfg.Arena),
		services:     f.Core().V1().Services().Lister().Services(cfg.Arena),
		slices:       f.Discovery().V1().EndpointSlices().Lister().EndpointSlices(cfg.Arena),
		deployments:  f.Apps().V1().Deployments().Lister().Deployments(cfg.Arena),
		statefulSets: f.Apps().V1().StatefulSets().Lister().StatefulSets(cfg.Arena),
		warnings:     w.Core().V1().Events().Lister().Events(cfg.Arena),
	}
	h := cache.ResourceEventHandlerFuncs{
		AddFunc:    func(any) { onChange() },
		UpdateFunc: func(any, any) { onChange() },
		DeleteFunc: func(any) { onChange() },
	}
	for _, i := range []cache.SharedIndexInformer{
		f.Core().V1().Pods().Informer(),
		f.Core().V1().Services().Informer(),
		f.Discovery().V1().EndpointSlices().Informer(),
		f.Apps().V1().Deployments().Informer(),
		f.Apps().V1().StatefulSets().Informer(),
		w.Core().V1().Events().Informer(),
	} {
		_, _ = i.AddEventHandler(h) // fails only on a stopped informer
	}
	return c
}

// Watch starts the watches on the arena and waits for the first full list.
func (c *Cluster) Watch(ctx context.Context) error {
	wait, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for _, f := range c.factories {
		f.Start(ctx.Done())
		for t, ok := range f.WaitForCacheSync(wait.Done()) {
			if !ok {
				return fmt.Errorf("the watch on %v did not start", t)
			}
		}
	}
	return nil
}

// ArenaQuota returns the hard limits of the arena.
func (c *Cluster) ArenaQuota(ctx context.Context) (corev1.ResourceList, error) {
	q, err := c.arenaQuota(ctx)
	if err != nil {
		return nil, err
	}
	return q.Spec.Hard, nil
}

func (c *Cluster) arenaQuota(ctx context.Context) (*corev1.ResourceQuota, error) {
	l, err := c.kube.CoreV1().ResourceQuotas(c.cfg.Arena).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	if len(l.Items) == 0 {
		return nil, fmt.Errorf("namespace %s has no ResourceQuota", c.cfg.Arena)
	}
	return &l.Items[0], nil
}

// Apply creates the setup objects of a mission, and returns them as the
// cluster stored them. An object with the same name is replaced: the player
// may have taken a name that a later wave of a boss needs. A Deployment that
// appears twice is first created, then updated once the first release is up,
// and so is one that a later phase marks as a release.
func (c *Cluster) Apply(ctx context.Context, objs []*unstructured.Unstructured) ([]*unstructured.Unstructured, error) {
	var out []*unstructured.Unstructured
	created := map[string]bool{}
	for _, o := range objs {
		key := o.GetKind() + "/" + o.GetName()
		_, err := c.deployments.Get(o.GetName())
		if created[key] || (o.GetKind() == "Deployment" && o.GetAnnotations()[releaseMark] != "" && err == nil) {
			made, err := c.release(ctx, o)
			if err != nil {
				return nil, fmt.Errorf("update %s: %w", key, err)
			}
			out = append(out, made)
			continue
		}
		created[key] = true
		gvk := o.GroupVersionKind()
		res := mission.AllowedKinds[o.GetAPIVersion()+"/"+o.GetKind()]
		if res == "" {
			return nil, fmt.Errorf("kind %s is not allowed", gvk)
		}
		ri := c.dyn.Resource(gvk.GroupVersion().WithResource(res)).Namespace(c.cfg.Arena)
		var made *unstructured.Unstructured
		for range 20 {
			made, err = ri.Create(ctx, o.DeepCopy(), metav1.CreateOptions{FieldManager: "kubesouls"})
			if !apierrors.IsAlreadyExists(err) {
				break
			}
			grace := int64(1)
			if derr := ri.Delete(ctx, o.GetName(), metav1.DeleteOptions{GracePeriodSeconds: &grace}); derr != nil && !apierrors.IsNotFound(derr) {
				return nil, derr
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		if err != nil {
			return nil, fmt.Errorf("create %s %s: %w", o.GetKind(), o.GetName(), err)
		}
		out = append(out, made)
	}
	return out, nil
}

// release updates a Deployment to its next revision, after the first one has
// become available. Otherwise the controller might never see the first one.
func (c *Cluster) release(ctx context.Context, next *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	ri := c.dyn.Resource(appsv1.SchemeGroupVersion.WithResource("deployments")).Namespace(c.cfg.Arena)
	for {
		d, err := c.deployments.Get(next.GetName())
		if err == nil && d.Annotations[revision] != "" && d.Spec.Replicas != nil && d.Status.AvailableReplicas >= *d.Spec.Replicas {
			o := next.DeepCopy()
			// Without it the controller would number the new release from 1.
			a := o.GetAnnotations()
			if a == nil {
				a = map[string]string{}
			}
			a[revision] = d.Annotations[revision]
			o.SetAnnotations(a)
			o.SetResourceVersion(d.ResourceVersion)
			made, err := ri.Update(ctx, o, metav1.UpdateOptions{FieldManager: "kubesouls"})
			if !apierrors.IsConflict(err) {
				return made, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// Objects lists what the player and the mission have in the arena now, minus
// what a controller made.
func (c *Cluster) Objects(ctx context.Context) ([]*unstructured.Unstructured, error) {
	var out []*unstructured.Unstructured
	for _, r := range resettable {
		l, err := c.dyn.Resource(r.gvr).Namespace(c.cfg.Arena).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, err
		}
		for i := range l.Items {
			o := &l.Items[i]
			if len(o.GetOwnerReferences()) == 0 && !r.keeps(o.GetName()) && o.GetDeletionTimestamp() == nil {
				out = append(out, o)
			}
		}
	}
	return out, nil
}

type resetKind struct {
	gvr  schema.GroupVersionResource
	keep []string // names that the chart or the control plane own
}

func (r resetKind) keeps(name string) bool { return slices.Contains(r.keep, name) }

func kind(group, version, resource string, keep ...string) resetKind {
	return resetKind{schema.GroupVersionResource{Group: group, Version: version, Resource: resource}, keep}
}

// resettable is every kind that the player or a mission can create, owners
// first. Keep it in step with both Roles on the arena in the chart. The names
// to keep are exact, so the player cannot hide an object from the reset.
var resettable = []resetKind{
	kind("autoscaling", "v2", "horizontalpodautoscalers"),
	kind("batch", "v1", "cronjobs"),
	kind("batch", "v1", "jobs"),
	kind("apps", "v1", "deployments"),
	kind("apps", "v1", "statefulsets"),
	kind("apps", "v1", "replicasets"),
	kind("", "v1", "pods"),
	kind("", "v1", "persistentvolumeclaims"),
	kind("policy", "v1", "poddisruptionbudgets"),
	kind("", "v1", "services"),
	kind("", "v1", "configmaps", "kube-root-ca.crt"),
	kind("", "v1", "secrets"),
	kind("networking.k8s.io", "v1", "networkpolicies", "kubesouls-base", "kubesouls-ingress", "kubesouls-internal"),
	kind("rbac.authorization.k8s.io", "v1", "rolebindings", "kubesouls-server", "kubesouls-player", "kubesouls-dev", "kubesouls-platform", "kubesouls-guest"),
	kind("rbac.authorization.k8s.io", "v1", "roles", "kubesouls-server", "kubesouls-player", "kubesouls-dev", "kubesouls-platform", "kubesouls-guest"),
	kind("", "v1", "serviceaccounts", "default", "kubesouls-dev", "kubesouls-platform"),
}

// Reset empties the arena and returns when nothing is left.
func (c *Cluster) Reset(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	c.signals.reset()
	grace := int64(1)
	background := metav1.DeletePropagationBackground
	for {
		left := ""
		for _, r := range resettable {
			ri := c.dyn.Resource(r.gvr).Namespace(c.cfg.Arena)
			l, err := ri.List(ctx, metav1.ListOptions{})
			if err != nil {
				return fmt.Errorf("list %s: %w", r.gvr.Resource, err)
			}
			for _, o := range l.Items {
				if r.keeps(o.GetName()) {
					continue
				}
				left = r.gvr.Resource + "/" + o.GetName()
				if o.GetDeletionTimestamp() != nil {
					continue
				}
				err := ri.Delete(ctx, o.GetName(), metav1.DeleteOptions{GracePeriodSeconds: &grace, PropagationPolicy: &background})
				if err != nil && !apierrors.IsNotFound(err) {
					return fmt.Errorf("delete %s: %w", left, err)
				}
			}
		}
		if left == "" {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the arena is still not empty: %s", left)
		case <-time.After(500 * time.Millisecond):
		}
	}
}
