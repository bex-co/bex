/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"cmp"
	"context"
	"net/netip"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A pooled Postgres's pooled internal URL is its direct one on port 6432, as
// on Render (w6/m1095, ADR009 § The pooled internal URL is the direct one on
// port 6432). Render's pooled URLs "are almost identical to your database's
// direct connection URLs, with one difference: they use the PgBouncer port
// 6432". The direct host is a Service CNPG keeps on the primary
// (readWriteServices), and PgBouncer runs in the Pooler's own Pods, which no
// selector of that Service can reach. So the Service also lists PgBouncer's
// port, aimed at a container port name no instance Pod has, and Kubernetes'
// EndpointSlice controller gives that port no endpoint. The operator lists
// the Pooler's Pods for it in an EndpointSlice of its own, which kube-proxy
// and Cilium merge with the controller's by port name. Port 5432 keeps
// following the primary through CNPG's own role label, so a failover moves it
// exactly as fast as the -rw Service; PgBouncer's Pods do not move on a
// failover at all. A read replica's direct Service does the same with its own
// PgBouncer. The Pooler's own Service keeps both its ports, so a pooled URL
// handed out before still connects.

const (
	// pooledPortName names the direct Service's PgBouncer port. It is also
	// the port's target: the name CNPG gives PgBouncer's container port,
	// which an instance Pod never carries.
	pooledPortName = "pgbouncer"
	// pooledEndpointsManager is the managed-by label of the operator's
	// EndpointSlices, which Kubernetes' EndpointSlice controller leaves alone.
	pooledEndpointsManager = "operator.bex.co"
	// pooledEndpointsSuffix names a direct Service's PgBouncer EndpointSlice:
	// the controller's own carry a five-character random suffix.
	pooledEndpointsSuffix = "-pgbouncer"
	// pooledHostRequeue polls for CNPG to give the direct Service PgBouncer's
	// port, which no watch reports.
	pooledHostRequeue = 10 * time.Second
	cnpgPodRolePooler = "pooler"
)

// pooledDirectPort is the direct Service's PgBouncer port, as CNPG's
// serviceTemplate takes it, with the protocol the API would default spelled
// out so that a projection is stable.
func pooledDirectPort() map[string]any {
	return map[string]any{
		"name":       pooledPortName,
		pgKeyPort:    int64(appv1alpha1.PoolerPort),
		"protocol":   string(corev1.ProtocolTCP),
		"targetPort": pooledPortName,
	}
}

// servesPooledPort reports whether svc is the direct Service of cluster and
// CNPG has given it PgBouncer's port.
func servesPooledPort(svc *corev1.Service, cluster string) bool {
	if svc.Labels[cnpgClusterLabel] != cluster {
		return false
	}
	return slices.ContainsFunc(svc.Spec.Ports, func(p corev1.ServicePort) bool {
		return p.Name == pooledPortName && p.Port == appv1alpha1.PoolerPort &&
			p.TargetPort == intstr.FromString(pooledPortName)
	})
}

// reconcilePooledHost lists the PgBouncer Pods of the Pooler pooler in an
// EndpointSlice for the direct Service service of cluster, once CNPG has
// given that Service PgBouncer's port, and reports whether service now
// answers PgBouncer on appv1alpha1.PoolerPort. The slice is owned by the
// Service, so it goes with it: when its cluster is deleted, or a replica
// removed.
func (r *DatabaseReconciler) reconcilePooledHost(ctx context.Context, db *appv1alpha1.Database, cluster, service, pooler string) (bool, error) {
	var svc corev1.Service
	if err := r.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: service}, &svc); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	if !servesPooledPort(&svc, cluster) {
		return false, nil
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(db.Namespace), client.MatchingLabels{cnpgPoolerNameLabel: pooler}); err != nil {
		return false, err
	}
	want := pooledEndpointSlice(&svc, pods.Items)
	var live discoveryv1.EndpointSlice
	err := r.endpointReader().Get(ctx, client.ObjectKeyFromObject(want), &live)
	switch {
	case apierrors.IsNotFound(err):
		return true, r.Create(ctx, want)
	case err != nil:
		return false, err
	case equality.Semantic.DeepEqual(live.Labels, want.Labels) &&
		equality.Semantic.DeepEqual(live.OwnerReferences, want.OwnerReferences) &&
		equality.Semantic.DeepEqual(live.Ports, want.Ports) &&
		equality.Semantic.DeepEqual(live.Endpoints, want.Endpoints):
		return true, nil
	}
	live.Labels, live.OwnerReferences, live.Ports, live.Endpoints = want.Labels, want.OwnerReferences, want.Ports, want.Endpoints
	return true, r.Update(ctx, &live)
}

// removePooledHost deletes the PgBouncer EndpointSlice of the direct Service
// service, once its database is no longer pooled.
func (r *DatabaseReconciler) removePooledHost(ctx context.Context, db *appv1alpha1.Database, service string) error {
	slice := &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Namespace: db.Namespace, Name: service + pooledEndpointsSuffix}}
	return deleteTolerantly(ctx, r.Client, slice)
}

// endpointReader reads EndpointSlices without starting an informer for them.
func (r *DatabaseReconciler) endpointReader() client.Reader {
	return cmp.Or(r.EndpointReader, client.Reader(r.Client))
}

// pooledEndpointSlice is the EndpointSlice that serves svc's PgBouncer port
// from pods, as Kubernetes' EndpointSlice controller would list them for a
// Service that selected them: a running Pod with an IPv4 address and
// PgBouncer's container port, ready while it is ready and not terminating.
func pooledEndpointSlice(svc *corev1.Service, pods []corev1.Pod) *discoveryv1.EndpointSlice {
	slice := &discoveryv1.EndpointSlice{
		ObjectMeta: metav1.ObjectMeta{
			Name:      svc.Name + pooledEndpointsSuffix,
			Namespace: svc.Namespace,
			Labels: map[string]string{
				discoveryv1.LabelServiceName: svc.Name,
				discoveryv1.LabelManagedBy:   pooledEndpointsManager,
			},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "v1", Kind: "Service", Name: svc.Name, UID: svc.UID,
			}},
		},
		AddressType: discoveryv1.AddressTypeIPv4,
		Endpoints:   []discoveryv1.Endpoint{},
	}
	var port int32
	for i := range pods {
		pod := &pods[i]
		address, podPort := podIPv4(pod), containerPortNamed(pod, pooledPortName)
		if address == "" || podPort == 0 || (port != 0 && podPort != port) ||
			pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		port = podPort
		terminating := pod.DeletionTimestamp != nil
		slice.Endpoints = append(slice.Endpoints, discoveryv1.Endpoint{
			Addresses: []string{address},
			Conditions: discoveryv1.EndpointConditions{
				Ready:       new(podReady(pod) && !terminating),
				Serving:     new(podReady(pod)),
				Terminating: new(terminating),
			},
			NodeName:  new(pod.Spec.NodeName),
			TargetRef: &corev1.ObjectReference{Kind: "Pod", Namespace: pod.Namespace, Name: pod.Name, UID: pod.UID},
		})
	}
	slices.SortFunc(slice.Endpoints, func(a, b discoveryv1.Endpoint) int { return strings.Compare(a.TargetRef.Name, b.TargetRef.Name) })
	if port != 0 {
		slice.Ports = []discoveryv1.EndpointPort{{Name: new(pooledPortName), Port: new(port), Protocol: new(corev1.ProtocolTCP)}}
	}
	return slice
}

// podIPv4 is pod's IPv4 address, or "" before it has one.
func podIPv4(pod *corev1.Pod) string {
	for _, ip := range pod.Status.PodIPs {
		if addr, err := netip.ParseAddr(ip.IP); err == nil && addr.Is4() {
			return ip.IP
		}
	}
	return ""
}

// containerPortNamed is the number of pod's container port called name, or
// 0 when no container declares one.
func containerPortNamed(pod *corev1.Pod, name string) int32 {
	for _, c := range pod.Spec.Containers {
		for _, p := range c.Ports {
			if p.Name == name && (p.Protocol == "" || p.Protocol == corev1.ProtocolTCP) {
				return p.ContainerPort
			}
		}
	}
	return 0
}

// poolerPodDatabase maps a PgBouncer Pod to the Database whose Pooler runs
// it, so a PgBouncer that starts, becomes ready or goes reaches the direct
// host's EndpointSlice without waiting for another event.
func poolerPodDatabase(_ context.Context, object client.Object) []reconcile.Request {
	labels := object.GetLabels()
	if labels[cnpgPodRoleLabel] != cnpgPodRolePooler || labels[cnpgClusterLabel] == "" {
		return nil
	}
	name := appv1alpha1.ClusterDatabase(labels[cnpgClusterLabel])
	return []reconcile.Request{{NamespacedName: client.ObjectKey{Namespace: object.GetNamespace(), Name: name}}}
}

// poolerPodChanged admits the PgBouncer Pod events that change its endpoint:
// it appears or goes, or its address, readiness or termination changes.
func poolerPodChanged() predicate.Predicate {
	pooler := func(o client.Object) bool { return o.GetLabels()[cnpgPodRoleLabel] == cnpgPodRolePooler }
	return predicate.Funcs{
		CreateFunc:  func(e event.CreateEvent) bool { return pooler(e.Object) },
		DeleteFunc:  func(e event.DeleteEvent) bool { return pooler(e.Object) },
		GenericFunc: func(e event.GenericEvent) bool { return pooler(e.Object) },
		UpdateFunc: func(e event.UpdateEvent) bool {
			before, ok := e.ObjectOld.(*corev1.Pod)
			after, ok2 := e.ObjectNew.(*corev1.Pod)
			if !ok || !ok2 || !pooler(after) {
				return false
			}
			return podIPv4(before) != podIPv4(after) || podReady(before) != podReady(after) ||
				(before.DeletionTimestamp == nil) != (after.DeletionTimestamp == nil) || before.Status.Phase != after.Status.Phase
		},
	}
}

// pooledHostsPending reports whether a pooled db still waits for CNPG to give
// its private host, or a provisioned replica's direct Service, PgBouncer's
// port: until then their pooled URLs name the Poolers' own Services.
func pooledHostsPending(db *appv1alpha1.Database) bool {
	if !db.Spec.Pooler {
		return false
	}
	if db.Status.PoolerHost != appv1alpha1.DatabasePrivateHost(db.Name) {
		return true
	}
	return slices.ContainsFunc(db.Status.ReadReplicaStatuses, func(s appv1alpha1.DatabaseReadReplicaStatus) bool {
		return s.PoolerHost != "" && s.PoolerHost != s.InternalHost
	})
}
