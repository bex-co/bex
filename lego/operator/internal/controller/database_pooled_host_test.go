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
	"context"
	"net/url"
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1095: a pooled database's Cluster asks CNPG for PgBouncer's port on
// the private host, and an unpooled one's does not, so turning pooling off
// takes the port away again. A read replica's direct Service follows the same
// rule. The port names a target no instance Pod has.
func TestPooledClusterSpecServesPgBouncerOnThePrivateHost(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
	ports := func(services any) any {
		t.Helper()
		additional, _, _ := unstructured.NestedSlice(map[string]any{"s": services}, "s", "additional")
		if len(additional) != 1 {
			t.Fatalf("managed.services.additional = %v, want one Service", additional)
		}
		got, _, _ := unstructured.NestedFieldNoCopy(additional[0].(map[string]any), "serviceTemplate", "spec", "ports")
		return got
	}
	want := []any{map[string]any{"name": "pgbouncer", "port": int64(6432), "protocol": "TCP", "targetPort": "pgbouncer"}}
	for _, pooled := range []bool{true, false} {
		spec := cnpgClusterSpec(clusterParams{name: "dpg-x", plan: plan, storageGB: gb, dbname: "d", owner: "d_user", pooled: pooled})
		got := ports(spec["managed"].(map[string]any)["services"])
		if pooled && !reflect.DeepEqual(got, want) {
			t.Errorf("pooled private host ports = %v, want %v", got, want)
		}
		if !pooled && got != nil {
			t.Errorf("unpooled private host ports = %v, want CNPG's default alone", got)
		}

		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
			Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Pooler: pooled, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
		primary, _, _ := unstructured.NestedMap(replicaPrimary(t, db, 1, 18).Object, "spec")
		replica := readReplicaClusterSpec(db, "a", primary, nil)
		got = ports(replica["managed"].(map[string]any)["services"])
		if pooled != reflect.DeepEqual(got, want) {
			t.Errorf("pooled=%v replica direct Service ports = %v", pooled, got)
		}
	}
}

// pgbouncerPod is a running PgBouncer Pod of the Pooler pooler on cluster.
func pgbouncerPod(name, ns, cluster, pooler, ip string, ready bool) *corev1.Pod {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, UID: types.UID("uid-" + name), Labels: map[string]string{
			cnpgPoolerNameLabel: pooler, cnpgClusterLabel: cluster, cnpgPodRoleLabel: cnpgPodRolePooler,
		}},
		Spec: corev1.PodSpec{NodeName: "node-" + name, Containers: []corev1.Container{{
			Name: "pgbouncer", Ports: []corev1.ContainerPort{{Name: "pgbouncer", ContainerPort: 5432}, {Name: "metrics", ContainerPort: 9127}},
		}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: ip, PodIPs: []corev1.PodIP{{IP: ip}},
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: status}}},
	}
}

// pooledEndpoint is the endpoint a PgBouncer Pod should have in the slice.
func pooledEndpoint(pod *corev1.Pod, ready, serving, terminating bool) discoveryv1.Endpoint {
	return discoveryv1.Endpoint{
		Addresses:  []string{pod.Status.PodIP},
		Conditions: discoveryv1.EndpointConditions{Ready: new(ready), Serving: new(serving), Terminating: new(terminating)},
		NodeName:   new(pod.Spec.NodeName),
		TargetRef:  &corev1.ObjectReference{Kind: "Pod", Namespace: pod.Namespace, Name: pod.Name, UID: pod.UID},
	}
}

// assertPooledSlice checks that got serves svc's PgBouncer port on
// PgBouncer's 5432 with exactly endpoints, labelled for svc and owned by it.
func assertPooledSlice(t *testing.T, got *discoveryv1.EndpointSlice, svc *corev1.Service, endpoints ...discoveryv1.Endpoint) {
	t.Helper()
	if got.Labels[discoveryv1.LabelServiceName] != svc.Name || got.Labels[discoveryv1.LabelManagedBy] != pooledEndpointsManager {
		t.Errorf("slice labels = %v, want %s's, managed by the operator", got.Labels, svc.Name)
	}
	if want := []metav1.OwnerReference{{APIVersion: "v1", Kind: "Service", Name: svc.Name, UID: svc.UID}}; !reflect.DeepEqual(got.OwnerReferences, want) {
		t.Errorf("slice owners = %v, want the Service %s", got.OwnerReferences, svc.Name)
	}
	if want := []discoveryv1.EndpointPort{{Name: new("pgbouncer"), Port: new(int32(5432)), Protocol: new(corev1.ProtocolTCP)}}; !reflect.DeepEqual(got.Ports, want) {
		t.Errorf("slice ports = %v, want the Service's pgbouncer port on PgBouncer's 5432", got.Ports)
	}
	if !reflect.DeepEqual(got.Endpoints, endpoints) {
		t.Errorf("slice endpoints = %+v, want %+v", got.Endpoints, endpoints)
	}
}

// TestPooledURLIsThePrivateHostOnPort6432 (w6/m1095): once CNPG gives the
// private host PgBouncer's port, the pooled URL a service's
// `fromDatabase … connectionPoolString` reads is "<id>-a:6432", as Render's is
// its direct URL on 6432, and the host's port 6432 lists exactly the
// database's PgBouncer Pods, following them as they come and go. Until then,
// and once pooling is off, nothing names the private host's 6432.
func TestPooledURLIsThePrivateHostOnPort6432(t *testing.T) {
	ctx := context.Background()
	const ns = "tea-pooled"
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-x", Namespace: ns, UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Pooler: true},
		Status:     appv1alpha1.DatabaseStatus{SecretName: "dpg-x-app"},
	}
	r, cl := replicaFixture(t, db)
	cluster := replicaPrimary(t, db, 1, 18)
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-x-a", Namespace: ns, UID: "svc-uid", Labels: map[string]string{cnpgClusterLabel: "dpg-x"}},
		Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "postgres", Port: 5432, TargetPort: intstr.FromInt32(5432)}}},
	}
	first := pgbouncerPod("dpg-x-pooler-1", ns, "dpg-x", "dpg-x-pooler", "10.0.0.7", true)
	starting := pgbouncerPod("dpg-x-pooler-2", ns, "dpg-x", "dpg-x-pooler", "10.0.0.8", false)
	other := pgbouncerPod("dpg-y-pooler-1", ns, "dpg-y", "dpg-y-pooler", "10.0.0.9", true)
	instance := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-x-1", Namespace: ns, Labels: map[string]string{cnpgClusterLabel: "dpg-x", cnpgPodRoleLabel: cnpgPodRoleInstance}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "postgres", Ports: []corev1.ContainerPort{{Name: "postgresql", ContainerPort: 5432}}}}},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.10"},
	}
	source := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x-app", Namespace: ns},
		Data: map[string][]byte{"username": []byte("d_user"), "password": []byte("pw"), "dbname": []byte("d")}}
	for _, o := range []client.Object{svc, first, starting, other, instance, source} {
		if err := cl.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	pass := func() {
		t.Helper()
		if _, err := r.reconcilePooler(ctx, db, cluster); err != nil {
			t.Fatal(err)
		}
	}
	// What a service's `fromDatabase … connectionPoolString` reads, as a
	// Blueprint resolves it and as its build and container read it.
	pooledURL := func() *url.URL {
		t.Helper()
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: ns}}
		app.Spec.Env = []appv1alpha1.EnvVar{{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{
			Name: appv1alpha1.PoolerConnectionSecretName(db.Name, db.Status.SecretName), Key: "uri",
		}}}}
		values, err := (&AppReconciler{Client: cl, Scheme: r.Scheme}).readBuildEnvRefs(ctx, app, buildEnvRefs(app))
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(string(values["DATABASE_URL"]))
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	slice := func() (*discoveryv1.EndpointSlice, bool) {
		t.Helper()
		var s discoveryv1.EndpointSlice
		err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "dpg-x-a-pgbouncer"}, &s)
		if apierrors.IsNotFound(err) {
			return nil, false
		}
		if err != nil {
			t.Fatal(err)
		}
		return &s, true
	}

	pass()
	if got, want := db.Status.PoolerHost, "dpg-x-pooler."+ns+".svc"; got != want {
		t.Fatalf("before CNPG serves the port: status.poolerHost = %q, want %q", got, want)
	}
	if u := pooledURL(); u.Host != "dpg-x-pooler."+ns+".svc:6432" {
		t.Fatalf("before CNPG serves the port: connectionPoolString = %q, want the Pooler's own Service", u.Redacted())
	}
	if _, ok := slice(); ok {
		t.Fatal("an EndpointSlice serves a port the private host does not have yet")
	}
	if !pooledHostsPending(db) {
		t.Fatal("the pooled host is not pending while the private host lacks the port")
	}

	// CNPG applies the Cluster's serviceTemplate.
	svc.Spec.Ports = append([]corev1.ServicePort{{Name: "pgbouncer", Port: 6432, Protocol: corev1.ProtocolTCP, TargetPort: intstr.FromString("pgbouncer")}}, svc.Spec.Ports...)
	if err := cl.Update(ctx, svc); err != nil {
		t.Fatal(err)
	}
	pass()
	if got := db.Status.PoolerHost; got != "dpg-x-a" {
		t.Fatalf("status.poolerHost = %q, want the private host dpg-x-a", got)
	}
	if u := pooledURL(); u.Hostname() != "dpg-x-a" || u.Port() != "6432" || u.User.Username() != "d_user" || u.Path != "/d" {
		t.Fatalf("connectionPoolString = %q, want postgresql://d_user:…@dpg-x-a:6432/d", u.Redacted())
	}
	if pooledHostsPending(db) {
		t.Fatal("the pooled host is still pending once the private host serves it")
	}
	got, ok := slice()
	if !ok {
		t.Fatal("no EndpointSlice serves the private host's PgBouncer port")
	}
	assertPooledSlice(t, got, svc, pooledEndpoint(first, true, true, false), pooledEndpoint(starting, false, false, false))

	// A pass with nothing to change writes nothing.
	version := got.ResourceVersion
	pass()
	if again, _ := slice(); again.ResourceVersion != version {
		t.Error("an unchanged pass rewrote the EndpointSlice")
	}

	// PgBouncer rolls: the old Pod terminates, the new one is ready.
	first.Finalizers = []string{"test/hold"}
	if err := cl.Update(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(first), first); err != nil {
		t.Fatal(err)
	}
	starting.Status.Conditions[0].Status = corev1.ConditionTrue
	if err := cl.Status().Update(ctx, starting); err != nil {
		t.Fatal(err)
	}
	pass()
	got, _ = slice()
	if want := []discoveryv1.Endpoint{pooledEndpoint(first, false, true, true), pooledEndpoint(starting, true, true, false)}; !reflect.DeepEqual(got.Endpoints, want) {
		t.Errorf("after a roll: slice endpoints = %+v, want the terminating Pod out of rotation and the new one in", got.Endpoints)
	}

	// Pooling off: nothing names the private host's 6432 any more.
	db.Spec.Pooler = false
	pass()
	if _, ok := slice(); ok {
		t.Error("an unpooled database kept the private host's PgBouncer EndpointSlice")
	}
	if db.Status.PoolerHost != "" || pooledHostsPending(db) {
		t.Errorf("unpooled: status.poolerHost = %q, pending %v", db.Status.PoolerHost, pooledHostsPending(db))
	}
}

// TestReplicaPooledURLIsItsDirectHostOnPort6432 (w6/m1095): a read replica's
// pooled URL follows its own direct host the same way, once CNPG gives that
// Service PgBouncer's port, and lists only that replica's PgBouncer.
func TestReplicaPooledURLIsItsDirectHostOnPort6432(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10, Pooler: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}},
	}
	r, cl := replicaFixture(t, db)
	primary := replicaPrimary(t, db, 1, 18)
	plan, _ := resolvePlan(db.Spec)
	reconcile := func() {
		t.Helper()
		state, err := r.reconcileReadReplicas(ctx, db, primary, 0, plan, 10)
		if err != nil {
			t.Fatal(err)
		}
		r.updateExternalAddressStatus(db, state)
	}
	reconcile() // creates the replica clusters, which their PgBouncers follow
	reconcile()
	direct := func(name string) string { return appv1alpha1.ReadReplicaServiceName(db.Name, name) }
	clusterOf := func(name string) string { return appv1alpha1.ReadReplicaClusterName(db.Name, name) }
	poolerOf := func(name string) string { return appv1alpha1.ReadReplicaPoolerName(db.Name, name) }
	for _, name := range []string{"a", "b"} {
		svc := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: direct(name), Namespace: db.Namespace, Labels: map[string]string{cnpgClusterLabel: clusterOf(name)}},
			Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "postgres", Port: 5432, TargetPort: intstr.FromInt32(5432)}}},
		}
		if name == "a" { // CNPG has applied a's serviceTemplate, not yet b's
			svc.Spec.Ports = append(svc.Spec.Ports, corev1.ServicePort{Name: "pgbouncer", Port: 6432, Protocol: corev1.ProtocolTCP, TargetPort: intstr.FromString("pgbouncer")})
		}
		pod := pgbouncerPod(poolerOf(name)+"-1", db.Namespace, clusterOf(name), poolerOf(name), map[string]string{"a": "10.0.1.1", "b": "10.0.1.2"}[name], true)
		for _, o := range []client.Object{svc, pod} {
			if err := cl.Create(ctx, o); err != nil {
				t.Fatal(err)
			}
		}
	}
	reconcile()
	hosts := map[string]appv1alpha1.DatabaseReadReplicaStatus{}
	for _, s := range db.Status.ReadReplicaStatuses {
		hosts[s.Name] = s
	}
	if a := hosts["a"]; a.PoolerHost != a.InternalHost || a.InternalHost != direct("a")+".tea-a.svc" {
		t.Errorf("replica a hosts = %+v, want its pooled host to be its direct one", a)
	}
	if b := hosts["b"]; b.PoolerHost != poolerOf("b")+".tea-a.svc" {
		t.Errorf("replica b pooled host = %q, want its Pooler's Service until its direct host serves the port", b.PoolerHost)
	}
	if !pooledHostsPending(db) {
		t.Error("replica b's pooled host is not pending")
	}
	var slice discoveryv1.EndpointSlice
	if err := cl.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: direct("a") + "-pgbouncer"}, &slice); err != nil {
		t.Fatalf("replica a's direct host has no PgBouncer EndpointSlice: %v", err)
	}
	if len(slice.Endpoints) != 1 || slice.Endpoints[0].Addresses[0] != "10.0.1.1" {
		t.Errorf("replica a's slice endpoints = %+v, want its own PgBouncer alone", slice.Endpoints)
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: direct("b") + "-pgbouncer"}, &discoveryv1.EndpointSlice{}); !apierrors.IsNotFound(err) {
		t.Errorf("replica b's direct host has a PgBouncer EndpointSlice before it serves the port: %v", err)
	}

	// Pooling off removes replica a's slice.
	db.Spec.Pooler = false
	reconcile()
	if err := cl.Get(ctx, client.ObjectKeyFromObject(&slice), &discoveryv1.EndpointSlice{}); !apierrors.IsNotFound(err) {
		t.Errorf("an unpooled database kept replica a's PgBouncer EndpointSlice: %v", err)
	}
}

// TestPgBouncerPodEventsReachTheirDatabase (w6/m1095): a PgBouncer Pod's
// events enqueue the Database whose primary or replica cluster it serves, and
// only events that change its endpoint pass.
func TestPgBouncerPodEventsReachTheirDatabase(t *testing.T) {
	primary := pgbouncerPod("dpg-x-pooler-1", "tea-a", "dpg-x", "dpg-x-pooler", "10.0.0.1", true)
	replica := pgbouncerPod("rp-1", "tea-a", appv1alpha1.ReadReplicaClusterName("dpg-x", "a"), appv1alpha1.ReadReplicaPoolerName("dpg-x", "a"), "10.0.0.2", true)
	for _, pod := range []*corev1.Pod{primary, replica} {
		got := poolerPodDatabase(context.Background(), pod)
		if len(got) != 1 || got[0].Namespace != "tea-a" || got[0].Name != "dpg-x" {
			t.Errorf("Pod %s enqueues %v, want tea-a/dpg-x", pod.Name, got)
		}
	}
	instance := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x-1", Namespace: "tea-a",
		Labels: map[string]string{cnpgClusterLabel: "dpg-x", cnpgPodRoleLabel: cnpgPodRoleInstance}}}
	if got := poolerPodDatabase(context.Background(), instance); got != nil {
		t.Errorf("an instance Pod enqueues %v", got)
	}

	changed := poolerPodChanged()
	if !changed.Create(event.CreateEvent{Object: primary}) || changed.Create(event.CreateEvent{Object: instance}) {
		t.Error("create events: want a PgBouncer Pod's alone")
	}
	update := func(mutate func(*corev1.Pod)) bool {
		after := primary.DeepCopy()
		mutate(after)
		return changed.Update(event.UpdateEvent{ObjectOld: primary, ObjectNew: after})
	}
	if update(func(p *corev1.Pod) { p.Labels["app.bex.co/region"] = "oregon" }) {
		t.Error("a label change passed")
	}
	for what, mutate := range map[string]func(*corev1.Pod){
		"readiness":   func(p *corev1.Pod) { p.Status.Conditions[0].Status = corev1.ConditionFalse },
		"address":     func(p *corev1.Pod) { p.Status.PodIP, p.Status.PodIPs = "10.0.0.3", []corev1.PodIP{{IP: "10.0.0.3"}} },
		"termination": func(p *corev1.Pod) { p.DeletionTimestamp = &metav1.Time{Time: time.Now()} },
		"phase":       func(p *corev1.Pod) { p.Status.Phase = corev1.PodFailed },
	} {
		if !update(mutate) {
			t.Errorf("a %s change did not pass", what)
		}
	}
}
