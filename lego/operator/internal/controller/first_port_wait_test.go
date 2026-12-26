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
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	firstPortWS     = "tea-notebooknotebooknote"
	firstPortReader = "srv-notebook"
	firstPortTarget = "srv-surreal"
)

// firstPortReaderApp is Render's open-notebook-render as a Blueprint sync
// writes it: a web service reading the hostport of a private service the same
// sync creates, seeded with Render's default port and recorded for bex-api to
// rewrite once that service serves (w22/m1225).
func firstPortReaderApp() *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: firstPortReader, Namespace: firstPortWS, UID: "uid-notebook", Generation: 1,
			Labels: map[string]string{labelWorkspace: firstPortWS, appv1alpha1.LabelAwaitingFirstPorts: "true"},
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration: "1",
				appv1alpha1.AnnotationWaitForServices:   firstPortTarget,
				appv1alpha1.AnnotationPendingFirstPorts: `[{"key":"SURREAL_ADDRESS","target":"` + firstPortTarget + `","uid":"uid-surreal","property":"hostport"}]`,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Image: "docker.io/lfnovo/open_notebook:v1-latest",
			Type:  appv1alpha1.TypeWebService,
			Port:  8502,
			Env:   []appv1alpha1.EnvVar{{Name: "SURREAL_ADDRESS", Value: firstPortTarget + ":10000"}},
		},
	}
}

// firstPortTargetApp is the private service the reader waits for: its image
// listens on 8000 and sets no PORT.
func firstPortTargetApp() *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: firstPortTarget, Namespace: firstPortWS, UID: "uid-surreal", Generation: 1},
		Spec: appv1alpha1.AppSpec{
			Image: "docker.io/surrealdb/surrealdb:v2", Type: appv1alpha1.TypePrivateService,
			PortMode: appv1alpha1.PortModeImageV1,
		},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
	}
}

// promoteFirstPortTarget is the target going live on the port its image
// listens on.
func promoteFirstPortTarget(target *appv1alpha1.App) {
	target.Status.Phase = appv1alpha1.PhaseRunning
	target.Status.ActiveRevision = "rev-1"
	target.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Revision: "rev-1", PrimaryPort: 8000, Ports: []int32{8000}}
}

// w22/m1225: on Render a service that waited for another service of its
// Blueprint reads the address that service went live with. bex seeds the
// address with Render's default port while the service has served none, and
// bex-api rewrites it once the service is promoted. The reader's first
// release, held for the service, stays held until that rewrite and then runs
// it as the same release: no deploy of its own follows with the right port.
func TestReleaseWaitingForAServiceRunsItsFirstPort(t *testing.T) {
	ctx := context.Background()
	reader, target := firstPortReaderApp(), firstPortTargetApp()
	cl := fake.NewClientBuilder().
		WithScheme(reachScheme(t)).
		WithStatusSubresource(reader, target).
		WithObjects(reader, target).
		Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: firstPortWS, Name: firstPortReader}}
	reconcileHeld := func(when string) {
		t.Helper()
		res, err := r.Reconcile(ctx, req)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if res.RequeueAfter != deployDatastoreWaitRequeue {
			t.Fatalf("%s: requeue = %v, want the wait's %v", when, res.RequeueAfter, deployDatastoreWaitRequeue)
		}
		if err := cl.Get(ctx, req.NamespacedName, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
			t.Fatalf("%s: the reader's Deployment exists (err = %v), want its release held", when, err)
		}
		requireReleaseHeldWithoutStart(t, readerApp(t, cl))
	}

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("finalizer pass: %v", err)
	}
	reconcileHeld("while surrealdb deploys")

	promoteFirstPortTarget(target)
	if err := cl.Status().Update(ctx, target); err != nil {
		t.Fatal(err)
	}
	reconcileHeld("once surrealdb is live, before bex-api rewrites its address")

	// bex-api rewrites the seeded literal and consumes the record in one
	// write, without a release of its own.
	updateApp(t, cl, req.NamespacedName, func(a *appv1alpha1.App) {
		a.Spec.Env[0].Value = firstPortTarget + ":8000"
		delete(a.Annotations, appv1alpha1.AnnotationPendingFirstPorts)
		delete(a.Labels, appv1alpha1.LabelAwaitingFirstPorts)
		a.Generation = 2
	})
	left := time.Now()
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile after the rewrite: %v", err)
	}
	var dep appsv1.Deployment
	if err := cl.Get(ctx, req.NamespacedName, &dep); err != nil {
		t.Fatalf("the release did not start once its address was rewritten: %v", err)
	}
	if value := envValue(appContainerOf(t, &dep).Env, "SURREAL_ADDRESS"); value != firstPortTarget+":8000" {
		t.Fatalf("the release runs SURREAL_ADDRESS=%q, want %s:8000, the port surrealdb went live on", value, firstPortTarget)
	}
	got := readerApp(t, cl)
	if got.Status.ReleaseGeneration != 1 {
		t.Fatalf("status.releaseGeneration = %d, want 1: the rewrite is part of the sync's release, not one no deploy records", got.Status.ReleaseGeneration)
	}
	if got.Status.ReleaseFingerprint != desiredAppReleaseIdentity(got.Spec).release {
		t.Fatal("the release runs a spec other than the rewritten one")
	}
	requireReleaseStartedSince(t, got, left)

	// The next pass keeps the release as it started.
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile after the release started: %v", err)
	}
	after := readerApp(t, cl)
	if after.Status.ReleaseGeneration != 1 || after.Status.ReleaseFingerprint != got.Status.ReleaseFingerprint ||
		after.Status.ReleaseStart.StartedAt != got.Status.ReleaseStart.StartedAt {
		t.Fatalf("the started release moved: generation %d, start %+v", after.Status.ReleaseGeneration, after.Status.ReleaseStart)
	}
}

// A source-built reader waits before its build, so its build reads the
// rewritten address too: the release takes it until its build Job exists.
// The status that says the build is held is cleared only on the pass that
// sees the Job, and a build that started keeps the address it read.
func TestHeldSourceBuildTakesItsFirstPortUntilItsJobExists(t *testing.T) {
	ctx := context.Background()
	for _, started := range []bool{false, true} {
		reader := firstPortReaderApp()
		reader.Spec.Image, reader.Spec.Repo, reader.Spec.Builder = "", "https://github.com/lfnovo/open-notebook", build.BuilderDockerfile
		seeded := desiredAppReleaseIdentity(reader.Spec).release
		reader.Status = appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseBuilding, ReleaseGeneration: 1, ReleaseFingerprint: seeded,
			BuildHold: &appv1alpha1.BuildHoldStatus{Generation: 1, Cause: appv1alpha1.BuildHoldDatastore},
		}
		// bex-api's rewrite.
		reader.Spec.Env[0].Value = firstPortTarget + ":8000"
		delete(reader.Annotations, appv1alpha1.AnnotationPendingFirstPorts)
		delete(reader.Labels, appv1alpha1.LabelAwaitingFirstPorts)
		reader.Generation = 2
		objs := []client.Object{reader}
		if started {
			objs = append(objs, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
				Name: build.JobName(firstPortReader, appv1alpha1.BuildRevision(1)), Namespace: firstPortWS,
				Labels: map[string]string{
					appv1alpha1.LabelBuild: firstPortReader, execution.LabelApp: firstPortReader,
					execution.LabelAppUID: string(reader.UID),
				},
			}})
		}
		cl := fake.NewClientBuilder().WithScheme(reachScheme(t)).WithObjects(objs...).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
		readopt, err := r.heldReleaseReadsSavedSpec(ctx, reader)
		if err != nil {
			t.Fatal(err)
		}
		if readopt == started {
			t.Fatalf("build started %v: the held release takes the rewrite = %v", started, readopt)
		}
		if started {
			continue
		}
		decision := readoptHeldRelease(reader)
		if !decision.releaseChanged || reader.Status.ReleaseGeneration != 1 || reader.Status.ReleaseFingerprint == seeded {
			t.Fatalf("readopted %+v at generation %d: want the rewritten spec as release 1", decision, reader.Status.ReleaseGeneration)
		}
	}
}

// The hold reads only a record bex-api will act on, for a release that has
// not left its gate: anything else proceeds as before (w6/189).
func TestFirstPortWaitHoldsOnlyAHeldReleaseForTheServiceItRecords(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reader func(*appv1alpha1.App)
		target func(*appv1alpha1.App)
		holds  bool
	}{
		{name: "held release, target promoted", holds: true},
		{name: "target served without a promoted image network", target: func(a *appv1alpha1.App) { a.Status.ServingNetwork = nil }},
		{name: "target failed its first deploy", target: func(a *appv1alpha1.App) {
			a.Status = appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseFailed}
		}},
		{name: "release already started", reader: func(a *appv1alpha1.App) {
			a.Status.ReleaseStart.StartedAt = "2026-12-26T00:23:30Z"
		}},
		{name: "newer deploy requested", reader: func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "2"
		}},
		{name: "save waits for the next deploy", reader: func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "2"
		}},
		{name: "record without its label", reader: func(a *appv1alpha1.App) {
			delete(a.Labels, appv1alpha1.LabelAwaitingFirstPorts)
		}},
		{name: "unreadable record", reader: func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationPendingFirstPorts] = "{"
		}},
		{name: "record names another service of that name", reader: func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationPendingFirstPorts] = `[{"key":"SURREAL_ADDRESS","target":"` + firstPortTarget + `","uid":"uid-old","property":"hostport"}]`
		}},
		{name: "target serves a configured port", target: func(a *appv1alpha1.App) {
			a.Spec.PortMode, a.Spec.Port = "", 8000
		}},
		{name: "target deleting", target: func(a *appv1alpha1.App) {
			a.DeletionTimestamp = &metav1.Time{Time: time.Now()}
			a.Finalizers = []string{finalizer}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, target := firstPortReaderApp(), firstPortTargetApp()
			reader.Status = appv1alpha1.AppStatus{
				Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 1,
				ReleaseStart: &appv1alpha1.ReleaseStart{Generation: 1},
			}
			promoteFirstPortTarget(target)
			if tc.reader != nil {
				tc.reader(reader)
			}
			if tc.target != nil {
				tc.target(target)
			}
			cl := fake.NewClientBuilder().WithScheme(reachScheme(t)).WithObjects(target).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			name, err := r.servicePending(context.Background(), reader)
			if err != nil {
				t.Fatal(err)
			}
			if held := name == firstPortTarget; held != tc.holds {
				t.Fatalf("servicePending = %q, want held %v", name, tc.holds)
			}
		})
	}
}

func readerApp(t *testing.T, cl client.Client) *appv1alpha1.App {
	t.Helper()
	a := liveApp(t, cl, types.NamespacedName{Namespace: firstPortWS, Name: firstPortReader})
	return &a
}
