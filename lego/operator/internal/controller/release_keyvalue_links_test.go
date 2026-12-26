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
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// release_keyvalue_links_test.go pins w22/m1113 t003: a release reads its Key
// Value's connection strings from its own copy, so a node whose kubelet still
// serves an earlier `<id>` to new pods cannot hand the deploy after Enable
// Internal Authentication the credential-free URL.

const linkedKV = "red-linked0000000000000"

// keyValueConnection is the store's connection Secret as the Key Value
// operator writes it: controlled by the KeyValue.
func keyValueConnection(uri string) *corev1.Secret {
	controller := true
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: linkedKV, Namespace: snapshotTestNS, OwnerReferences: []metav1.OwnerReference{{
			APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "KeyValue", Name: linkedKV, UID: "kv-uid", Controller: &controller,
		}}},
		Data: map[string][]byte{"uri": []byte(uri)},
	}
}

func keyValueLinkEnv() []appv1alpha1.EnvVar {
	ref := func(name, key string) *appv1alpha1.EnvVarSource {
		return &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: name, Key: key}}
	}
	return []appv1alpha1.EnvVar{
		{Name: "REDIS_URL", ValueFrom: ref(linkedKV, "uri")},
		{Name: "DATABASE_URL", ValueFrom: ref("dpg-linked-app", "uri")},
	}
}

func linkedApp(served, release int64) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: snapshotTestNS, UID: "api-uid", Generation: release},
		Spec:       appv1alpha1.AppSpec{Image: "nginx:1", Port: 3000, Replicas: 1, Env: keyValueLinkEnv()},
		Status:     appv1alpha1.AppStatus{ReleaseGeneration: release, ConfigSnapshotGeneration: served, ActiveRevision: "rev-served", Image: "nginx:1"},
	}
}

// secretEnvNames is the Secret each SecretKeyRef variable of the app container reads.
func secretEnvNames(t *testing.T, dep *appsv1.Deployment) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range dep.Spec.Template.Spec.Containers[0].Env {
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			out[e.Name] = e.ValueFrom.SecretKeyRef.Name
		}
	}
	return out
}

func readURI(t *testing.T, cl client.Client, name string) string {
	t.Helper()
	s := &corev1.Secret{}
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: snapshotTestNS, Name: name}, s); err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(s.Data["uri"])
}

func dispatchAndProject(t *testing.T, r *AppReconciler, app *appv1alpha1.App, dep *appsv1.Deployment) {
	t.Helper()
	ctx := context.Background()
	if err := r.ensureReleaseConfigSnapshot(ctx, app); err != nil {
		t.Fatal(err)
	}
	if _, err := r.applyServingDeployment(ctx, app, dep, deploymentParams{image: "nginx:1", port: 3000, replicas: 1}, nil); err != nil {
		t.Fatal(err)
	}
}

// A release names its own copy of the store's connection Secret, and keeps
// reading it when the store writes `<id>` again: the change reaches the
// service on its next deploy, under a name no kubelet has cached. A database's
// credentials keep their own name.
func TestAReleaseReadsItsOwnCopyOfAKeyValueConnection(t *testing.T) {
	ctx := context.Background()
	app := linkedApp(3, 4)
	database := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-linked-app", Namespace: snapshotTestNS},
		Data: map[string][]byte{"uri": []byte("postgresql://dpg-linked")}}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithStatusSubresource(app).
		WithObjects(app, database, keyValueConnection("redis://"+linkedKV+":6379")).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}

	dispatchAndProject(t, r, app, dep)
	copy4 := appv1alpha1.AppReleaseSnapshotName(app.Name, linkedKV, 4)
	got := secretEnvNames(t, dep)
	if got["REDIS_URL"] != copy4 {
		t.Fatalf("release 4's REDIS_URL reads %q, want its own copy %q", got["REDIS_URL"], copy4)
	}
	if got["DATABASE_URL"] != "dpg-linked-app" {
		t.Errorf("DATABASE_URL reads %q, want the database's own Secret", got["DATABASE_URL"])
	}
	copied := &corev1.Secret{}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: snapshotTestNS, Name: copy4}, copied); err != nil {
		t.Fatal(err)
	}
	if !metav1.IsControlledBy(copied, app) || copied.Labels[appv1alpha1.ReleaseSnapshotGenerationLabel] != "4" {
		t.Errorf("copy %s: owner %v, generation label %q; want the App's, \"4\", so the release window reclaims it",
			copy4, copied.OwnerReferences, copied.Labels[appv1alpha1.ReleaseSnapshotGenerationLabel])
	}

	// Enable Internal Authentication: the Key Value operator writes `<id>`
	// again with the password in `uri`.
	if err := cl.Delete(ctx, keyValueConnection("")); err != nil {
		t.Fatal(err)
	}
	credentialed := "redis://" + linkedKV + ":secret@" + linkedKV + ":6379"
	if err := cl.Create(ctx, keyValueConnection(credentialed)); err != nil {
		t.Fatal(err)
	}
	before := dep.Spec.Template.DeepCopy()
	dispatchAndProject(t, r, app, dep)
	if !equality.Semantic.DeepEqual(*before, dep.Spec.Template) {
		t.Fatal("the store's change rolled release 4: a linked service takes it on its next deploy")
	}
	if readURI(t, cl, copy4) == credentialed {
		t.Fatal("release 4's copy was rewritten; it must keep what the release was dispatched with")
	}

	app.Generation, app.Status.ReleaseGeneration = 5, 5
	dispatchAndProject(t, r, app, dep)
	copy5 := appv1alpha1.AppReleaseSnapshotName(app.Name, linkedKV, 5)
	if got := secretEnvNames(t, dep)["REDIS_URL"]; got != copy5 {
		t.Fatalf("release 5's REDIS_URL reads %q, want %q", got, copy5)
	}
	if readURI(t, cl, copy5) != credentialed {
		t.Error("the deploy after Enable Internal Authentication does not read the credentialed uri")
	}
}

// The upgrade rolls no service: a release dispatched before copies existed
// keeps naming the store's Secret, and nothing copies it for that release.
func TestAKeyValueLinkRollsNoReleaseServedBeforeCopies(t *testing.T) {
	ctx := context.Background()
	app := linkedApp(3, 3)
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithStatusSubresource(app).
		WithObjects(app, keyValueConnection("redis://"+linkedKV+":6379")).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
	applyDeploymentSpec(dep, app, deploymentParams{image: "nginx:1", port: 3000, replicas: 1})
	if err := cl.Create(ctx, dep); err != nil {
		t.Fatal(err)
	}
	before := dep.Spec.Template.DeepCopy()

	dispatchAndProject(t, r, app, dep)
	if !equality.Semantic.DeepEqual(*before, dep.Spec.Template) {
		t.Fatalf("the upgrade changed a served release's template: REDIS_URL now reads %q", secretEnvNames(t, dep)["REDIS_URL"])
	}
	err := cl.Get(ctx, client.ObjectKey{Namespace: snapshotTestNS, Name: appv1alpha1.AppReleaseSnapshotName(app.Name, linkedKV, 3)}, &corev1.Secret{})
	if !apierrors.IsNotFound(err) {
		t.Errorf("a copy for the served release 3 was written (err=%v); its next projection would roll it", err)
	}
}

// A Restart or rollback is a release of its own: it reads the store's
// connection strings as they are now, from its own copy.
func TestARestartReadsTheStoresCurrentConnectionFromItsOwnCopy(t *testing.T) {
	ctx := context.Background()
	r, app := selectedReleaseFixture(t, func(spec *appv1alpha1.AppSpec) {
		spec.Env = append(spec.Env, keyValueLinkEnv()[0])
	})
	credentialed := "redis://" + linkedKV + ":secret@" + linkedKV + ":6379"
	if err := r.Create(ctx, keyValueConnection(credentialed)); err != nil {
		t.Fatal(err)
	}
	dep := materializeSelectedTestRelease(t, r, app)
	copy3 := appv1alpha1.AppReleaseSnapshotName(app.Name, linkedKV, 3)
	if got := secretEnvNames(t, dep)["REDIS_URL"]; got != copy3 {
		t.Fatalf("the selected release's REDIS_URL reads %q, want its own copy %q", got, copy3)
	}
	if readURI(t, r.Client, copy3) != credentialed {
		t.Error("the selected release's copy does not hold the store's current uri")
	}
}

// A cron job's runs read their release's copy too: every scheduled run starts
// a pod, and each would otherwise name `<id>` on a node that may serve an
// earlier copy.
func TestACronReleaseReadsItsOwnCopyOfAKeyValueConnection(t *testing.T) {
	scheme := wakeScheme()
	app := activeApp(snapshotTestNS)
	app.UID = "cron-kv-uid"
	app.Generation = 2
	app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}
	app.Spec.Type = appv1alpha1.TypeCronJob
	app.Spec.Tier = ""
	app.Spec.Expose = false
	app.Spec.Schedule = "*/5 * * * *"
	app.Spec.Env = keyValueLinkEnv()[:1]
	app.Status = appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ReleaseGeneration: 2, ConfigSnapshotGeneration: 1,
		ActiveRevision: "rev-1", Image: app.Spec.Image}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, keyValueConnection("redis://"+linkedKV+":6379")).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
	r := wakeReconciler(cl, scheme)
	if _, err := r.reconcileCronJob(t.Context(), app, app.Spec.Image, 0); err != nil {
		t.Fatal(err)
	}
	var cj batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &cj); err != nil {
		t.Fatal(err)
	}
	want := appv1alpha1.AppReleaseSnapshotName(app.Name, linkedKV, 2)
	for _, e := range cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Env {
		if e.Name == "REDIS_URL" {
			if e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil || e.ValueFrom.SecretKeyRef.Name != want {
				t.Fatalf("the cron run's REDIS_URL reads %+v, want its release's copy %q", e.ValueFrom, want)
			}
			return
		}
	}
	t.Fatal("the cron run has no REDIS_URL")
}
