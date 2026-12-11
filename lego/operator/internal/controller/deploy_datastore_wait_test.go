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
	"errors"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/184: Render's umami and langfuse4-template Blueprints pair a prebuilt
// image service with a Postgres Database and a KeyValue created in the same
// sync. The service runs migrations on startup and exits if it starts before
// the datastores are ready. deployDatastoreGate holds the release until every
// referenced creating Database and KeyValue becomes ready.
func TestDeployDatastoreWaitHoldsImageServiceUntilDatastoresAreReady(t *testing.T) {
	ctx := context.Background()
	const (
		ws      = "tea-umamiumamiumamiumami"
		appName = "srv-umami"
		dbName  = "dpg-umami"
		kvName  = "red-umami"
	)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: appName, Namespace: ws, UID: "uid-umami", Generation: 1,
			Labels:      map[string]string{labelWorkspace: ws},
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"},
		},
		Spec: appv1alpha1.AppSpec{
			Image: "ghcr.io/umami-software/umami:3",
			Type:  appv1alpha1.TypeWebService,
			Port:  3000,
			Env: []appv1alpha1.EnvVar{
				{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{
					SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: appv1alpha1.ApplicationSecretName(dbName), Key: "uri"}}},
				{Name: "REDIS_URL", ValueFrom: &appv1alpha1.EnvVarSource{
					SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: kvName, Key: "uri"}}},
			},
		},
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: dbName, Namespace: ws},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseProvisioning},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: kvName, Namespace: ws},
		Status:     appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseProvisioning},
	}

	cl := fake.NewClientBuilder().
		WithScheme(reachScheme(t)).
		WithStatusSubresource(app, db, kv).
		WithObjects(app, db, kv).
		Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ws, Name: appName}}
	depKey := client.ObjectKey{Namespace: ws, Name: appName}

	// Pass 1 stamps the finalizer; pass 2 hits deployDatastoreGate while Postgres is provisioning.
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("finalizer pass: %v", err)
	}
	res, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatalf("reconcile while db provisioning: %v", err)
	}
	if res.RequeueAfter != deployDatastoreWaitRequeue {
		t.Fatalf("requeue = %v, want %v", res.RequeueAfter, deployDatastoreWaitRequeue)
	}
	if err := cl.Get(ctx, depKey, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
		t.Fatalf("Deployment created while Database is provisioning: err = %v", err)
	}
	var got appv1alpha1.App
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	ready := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
	if got.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Reason != appv1alpha1.ReasonDatastorePending {
		t.Fatalf("status = phase %q ready %+v, want Deploying/%s", got.Status.Phase, ready, appv1alpha1.ReasonDatastorePending)
	}
	wantDBMsg := "Waiting for linked database " + dbName + " to become available"
	if ready.Message != wantDBMsg {
		t.Fatalf("ready.Message = %q, want %q", ready.Message, wantDBMsg)
	}
	requireReleaseHeldWithoutStart(t, &got)

	// Database becomes Ready while KeyValue is still provisioning -> still held, now naming KeyValue.
	db.Status.Phase = appv1alpha1.DBPhaseReady
	db.Status.Provisioned = true
	if err := cl.Status().Update(ctx, db); err != nil {
		t.Fatal(err)
	}
	res, err = r.Reconcile(ctx, req)
	if err != nil {
		t.Fatalf("reconcile while kv provisioning: %v", err)
	}
	if res.RequeueAfter != deployDatastoreWaitRequeue {
		t.Fatalf("requeue while kv provisioning = %v, want %v", res.RequeueAfter, deployDatastoreWaitRequeue)
	}
	if err := cl.Get(ctx, depKey, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
		t.Fatalf("Deployment created while KeyValue is provisioning: err = %v", err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	ready = meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
	wantKVMsg := "Waiting for linked Key Value " + kvName + " to become available"
	if ready == nil || ready.Reason != appv1alpha1.ReasonDatastorePending || ready.Message != wantKVMsg {
		t.Fatalf("ready = %+v, want %s / %q", ready, appv1alpha1.ReasonDatastorePending, wantKVMsg)
	}
	requireReleaseHeldWithoutStart(t, &got)

	// KeyValue becomes Ready -> Deployment is now created and rollout starts.
	kv.Status.Phase = appv1alpha1.KVPhaseReady
	kv.Status.CredentialRevision = "rev-1"
	if err := cl.Status().Update(ctx, kv); err != nil {
		t.Fatal(err)
	}
	left := time.Now()
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile after datastores ready: %v", err)
	}
	var dep appsv1.Deployment
	if err := cl.Get(ctx, depKey, &dep); err != nil {
		t.Fatalf("expected Deployment once datastores are ready: %v", err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	requireReleaseStartedSince(t, &got, left)
}

// requireReleaseHeldWithoutStart asserts that the release a pre-dispatch gate
// holds has no start yet (w22/073): bex-api dates its deploy's start, and the
// log's first rollout line, from status.releaseStart, so a start stamped when
// the release was adopted dated "Deploying image" to when the wait began.
func requireReleaseHeldWithoutStart(t *testing.T, app *appv1alpha1.App) {
	t.Helper()
	rs := app.Status.ReleaseStart
	if rs == nil || rs.Generation != app.Status.ReleaseGeneration || rs.StartedAt != "" {
		t.Fatalf("releaseStart = %+v while generation %d waits, want that generation with no start", rs, app.Status.ReleaseGeneration)
	}
}

// requireReleaseStartedSince asserts that the release which left its wait
// started no earlier than since, the second it was let through (w22/073).
func requireReleaseStartedSince(t *testing.T, app *appv1alpha1.App, since time.Time) {
	t.Helper()
	rs := app.Status.ReleaseStart
	if rs == nil || rs.Generation != app.Status.ReleaseGeneration {
		t.Fatalf("releaseStart = %+v once generation %d left its wait, want that generation", rs, app.Status.ReleaseGeneration)
	}
	at, err := time.Parse(time.RFC3339, rs.StartedAt)
	if err != nil {
		t.Fatalf("releaseStart.startedAt = %q once the release left its wait: %v", rs.StartedAt, err)
	}
	if at.Before(since.Truncate(time.Second)) {
		t.Fatalf("releaseStart.startedAt = %s, want no earlier than %s, when the release left its wait", at, since.UTC())
	}
}

// w22/070: Render's otari-render-template pairs a prebuilt image service with a
// basic-256mb Postgres its Blueprint creates. On production pin f1bb378f3af3
// the release started a minute into the database's creation, met "Connection
// refused" and restarted twice. While CNPG bootstraps a new Cluster it writes
// it constantly, so the operator's update of it lost the optimistic-lock race
// on pass after pass, and each lost race marked the Database Failed /
// ClusterFailed until the next pass; the gate reads a failed database as one
// that holds nothing (w6/184), and let the release through. A lost race is no
// verdict since w3-routine/233, so the database stays creating and the release
// keeps waiting until it is Ready.
func TestDeployDatastoreWaitHoldsWhileANewDatabaseLosesAClusterWriteRace(t *testing.T) {
	ctx := context.Background()
	const (
		ws      = "tea-otariotariotariotari"
		appName = "srv-otari"
		dbName  = "dpg-otari"
	)
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name: dbName, Namespace: ws, UID: "uid-dpg-otari",
			Labels: map[string]string{labelWorkspace: ws}, Finalizers: []string{dbFinalizer},
		},
		Spec: appv1alpha1.DatabaseSpec{Name: "otari-db", Plan: "basic-256mb", DatabaseName: "otari", DatabaseUser: "otari"},
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: appName, Namespace: ws, UID: "uid-otari", Generation: 1,
			Labels:      map[string]string{labelWorkspace: ws},
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"},
		},
		Spec: appv1alpha1.AppSpec{
			Image: "docker.io/mzdotai/otari:0.2.0", Type: appv1alpha1.TypeWebService, Port: 8000,
			Env: []appv1alpha1.EnvVar{{Name: "OTARI_DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{
				SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: appv1alpha1.ApplicationSecretName(dbName), Key: "uri"}}}},
		},
	}
	scheme := reachScheme(t)
	for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgDatabaseGVK, cnpgBackupGVK, cnpgScheduledBackupGVK, cnpgPoolerGVK} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
	}
	refuse := &refuseOnce{}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, app).
		WithStatusSubresource(&appv1alpha1.Database{}, &appv1alpha1.App{}).
		WithInterceptorFuncs(refuse.update(func(obj client.Object) bool {
			u, ok := obj.(*unstructured.Unstructured)
			return ok && u.GroupVersionKind() == cnpgClusterGVK
		})).Build()
	databases := &DatabaseReconciler{Client: cl, Scheme: scheme}
	apps := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes}
	dbReq := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ws, Name: dbName}}
	appReq := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ws, Name: appName}}
	held := func(when string) {
		t.Helper()
		res, err := apps.Reconcile(ctx, appReq)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if err := cl.Get(ctx, appReq.NamespacedName, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
			t.Fatalf("%s: the release created its Deployment before the database was Ready (err = %v)", when, err)
		}
		var got appv1alpha1.App
		if err := cl.Get(ctx, appReq.NamespacedName, &got); err != nil {
			t.Fatal(err)
		}
		ready := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
		want := "Waiting for linked database " + dbName + " to become available"
		if res.RequeueAfter != deployDatastoreWaitRequeue || ready == nil || ready.Reason != appv1alpha1.ReasonDatastorePending || ready.Message != want {
			t.Fatalf("%s: requeue %v, Ready %+v; want %v and %s %q", when, res.RequeueAfter, ready, deployDatastoreWaitRequeue, appv1alpha1.ReasonDatastorePending, want)
		}
	}

	// The sync applies the database first, then the service.
	if got := reconcileDB(t, databases, cl, dbReq); got.Status.Phase != appv1alpha1.DBPhaseProvisioning {
		t.Fatalf("new database: phase %q, want Provisioning", got.Status.Phase)
	}
	if _, err := apps.Reconcile(ctx, appReq); err != nil {
		t.Fatalf("finalizer pass: %v", err)
	}
	held("while the database provisions")

	// CNPG wrote the Cluster as it bootstraps, so the operator's next update
	// of it loses the race: the state the database was in at 00:38:36.
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, dbReq.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(cluster.Object, int64(3), "spec", "instances"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(ctx, cluster); err != nil {
		t.Fatal(err)
	}
	refuse.armed = apierrors.NewConflict(schema.GroupResource{Group: cnpgClusterGVK.Group, Resource: "clusters"}, dbName,
		errors.New("the object has been modified; please apply your changes to the latest version and try again"))
	if _, err := databases.Reconcile(ctx, dbReq); err == nil || refuse.refused != 1 {
		t.Fatalf("the database pass made %d refused Cluster writes and returned %v, want 1 and the conflict", refuse.refused, err)
	}
	held("after the database lost a Cluster write race")

	// CNPG reports the Cluster healthy: the database is Ready and the release
	// rolls out.
	setClusterStatus(t, cl, dbReq, "Cluster in healthy state", 1, 0)
	if got := reconcileDB(t, databases, cl, dbReq); got.Status.Phase != appv1alpha1.DBPhaseReady || !got.Status.Provisioned {
		t.Fatalf("healthy cluster: phase %q provisioned %v, want Ready", got.Status.Phase, got.Status.Provisioned)
	}
	if _, err := apps.Reconcile(ctx, appReq); err != nil {
		t.Fatalf("reconcile after the database is Ready: %v", err)
	}
	if err := cl.Get(ctx, appReq.NamespacedName, &appsv1.Deployment{}); err != nil {
		t.Fatalf("expected the Deployment once the database is Ready: %v", err)
	}
}

// A datastore that already provisioned once (restarting/upgrading), failed, or
// is suspended never blocks a service deploy; neither does a suspended or
// already-serving App.
func TestDeployDatastoreWaitNonBlockingCases(t *testing.T) {
	ctx := context.Background()
	const ws = "tea-nonblocknonblocknonb"

	baseApp := func() *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "srv-web", Namespace: ws, UID: "uid-web", Generation: 1,
				Labels:      map[string]string{labelWorkspace: ws},
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"},
			},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Type: appv1alpha1.TypeWebService, Port: 3000,
				Env: []appv1alpha1.EnvVar{
					{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{
						SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "dpg-one-app", Key: "uri"}}},
					{Name: "REDIS_URL", ValueFrom: &appv1alpha1.EnvVarSource{
						SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "red-one", Key: "uri"}}},
				},
			},
		}
	}

	for _, tc := range []struct {
		name string
		app  func(*appv1alpha1.App)
		objs []client.Object
	}{
		{
			name: "already-provisioned database restarting",
			objs: []client.Object{&appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-one", Namespace: ws},
				Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseProvisioning, Provisioned: true},
			}},
		},
		{
			name: "already-ready key value restarting",
			objs: []client.Object{&appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-one", Namespace: ws},
				Status:     appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseProvisioning, CredentialRevision: "rev-1"},
			}},
		},
		{
			name: "failed database",
			objs: []client.Object{&appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-one", Namespace: ws},
				Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseFailed},
			}},
		},
		{
			name: "suspended database",
			objs: []client.Object{&appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-one", Namespace: ws},
				Spec:       appv1alpha1.DatabaseSpec{Suspended: true},
				Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseProvisioning},
			}},
		},
		{
			name: "suspended key value",
			objs: []client.Object{&appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-one", Namespace: ws},
				Spec:       appv1alpha1.KeyValueSpec{Suspended: true},
				Status:     appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseProvisioning},
			}},
		},
		{
			name: "suspended app with creating database",
			app:  func(a *appv1alpha1.App) { a.Spec.Suspended = true },
			objs: []client.Object{&appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-one", Namespace: ws},
				Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseProvisioning},
			}},
		},
		{
			name: "already-serving release with creating database",
			app: func(a *appv1alpha1.App) {
				a.Status.ActiveRevision = "rev-1"
				a.Status.ReleaseGeneration = 1
				a.Status.Image = "nginx:1"
			},
			objs: []client.Object{&appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-one", Namespace: ws},
				Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseProvisioning},
			}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := baseApp()
			if tc.app != nil {
				tc.app(app)
			}
			cl := fake.NewClientBuilder().WithScheme(reachScheme(t)).WithObjects(append([]client.Object{app}, tc.objs...)...).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			_, halted, err := r.deployDatastoreGate(ctx, app)
			if err != nil {
				t.Fatalf("deployDatastoreGate: %v", err)
			}
			if halted {
				t.Fatalf("expected deployDatastoreGate not to hold (%s)", tc.name)
			}
		})
	}
}

// When a service already has a serving prior release and a newer release adds a
// creating database, deployDatastoreGate keeps the prior release's Deployment
// untouched while holding the newer release.
func TestDeployDatastoreWaitPreservesServingPriorRelease(t *testing.T) {
	ctx := context.Background()
	const (
		ws      = "tea-priorpriorpriorprior"
		appName = "srv-web"
		dbName  = "dpg-new"
	)
	one := int32(1)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: appName, Namespace: ws, UID: "uid-web", Generation: 2,
			Finalizers:  []string{finalizer},
			Labels:      map[string]string{labelWorkspace: ws},
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"},
		},
		Spec: appv1alpha1.AppSpec{
			Image: "nginx:2", Type: appv1alpha1.TypeWebService, Port: 3000,
			Env: []appv1alpha1.EnvVar{{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{
				SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: appv1alpha1.ApplicationSecretName(dbName), Key: "uri"}}}},
		},
		Status: appv1alpha1.AppStatus{
			Phase:             appv1alpha1.PhaseRunning,
			Image:             "nginx:1",
			ActiveRevision:    "rev-1",
			ReleaseGeneration: 1,
		},
	}
	priorDep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: appName, Namespace: ws},
		Spec: appsv1.DeploymentSpec{
			Replicas: &one,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelRevision: "rev-1"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "nginx:1"}}},
			},
		},
		Status: appsv1.DeploymentStatus{Replicas: 1, ReadyReplicas: 1},
	}
	priorSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: appName, Namespace: ws},
		Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3000}}},
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: dbName, Namespace: ws},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseProvisioning},
	}

	cl := fake.NewClientBuilder().
		WithScheme(reachScheme(t)).
		WithStatusSubresource(app, db, priorDep).
		WithObjects(app, priorDep, priorSvc, db).
		Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ws, Name: appName}}

	res, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if res.RequeueAfter == 0 || res.RequeueAfter > deployDatastoreWaitRequeue {
		t.Fatalf("RequeueAfter = %v, want <= %v", res.RequeueAfter, deployDatastoreWaitRequeue)
	}
	var dep appsv1.Deployment
	if err := cl.Get(ctx, req.NamespacedName, &dep); err != nil {
		t.Fatal(err)
	}
	if dep.Spec.Template.Labels[labelRevision] != "rev-1" || dep.Spec.Template.Spec.Containers[0].Image != "nginx:1" {
		t.Fatalf("prior Deployment was overwritten while database is provisioning: rev=%q image=%q",
			dep.Spec.Template.Labels[labelRevision], dep.Spec.Template.Spec.Containers[0].Image)
	}
	var got appv1alpha1.App
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	ready := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
	if got.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Reason != appv1alpha1.ReasonDatastorePending {
		t.Fatalf("status = phase %q ready %+v, want Deploying/%s", got.Status.Phase, ready, appv1alpha1.ReasonDatastorePending)
	}
}

// Source builds also wait on a creating KeyValue, not only a Postgres Database.
func TestDatastorePendingHoldsKeyValueWhileCreating(t *testing.T) {
	ctx := context.Background()
	app := reachApp("mysite", wsA)
	app.Spec.Env = []appv1alpha1.EnvVar{{Name: "REDIS_URL", ValueFrom: &appv1alpha1.EnvVarSource{
		SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "red-one", Key: "uri"}}}}

	for phase, wantHold := range map[appv1alpha1.KeyValuePhase]bool{
		"": true, appv1alpha1.KVPhasePending: true, appv1alpha1.KVPhaseProvisioning: true,
		appv1alpha1.KVPhaseReady: false, appv1alpha1.KVPhaseFailed: false,
	} {
		kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-one", Namespace: wsA}}
		kv.Status.Phase = phase
		r, _ := reachReconciler(t, kv)
		got, err := r.datastorePending(ctx, wsA, buildEnvRefs(app))
		if err != nil {
			t.Fatal(err)
		}
		if (got.kind == pendingDatastoreKeyValue && got.name == "red-one") != wantHold {
			t.Errorf("kv phase %q: pending = %+v, want hold=%v", phase, got, wantHold)
		}
		if wantHold {
			if msg := got.buildWaitMessage(); msg != "Waiting for linked Key Value red-one to become available before building" {
				t.Errorf("buildWaitMessage = %q", msg)
			}
			if msg := got.deployWaitMessage(); msg != "Waiting for linked Key Value red-one to become available" {
				t.Errorf("deployWaitMessage = %q", msg)
			}
		}
	}
}
