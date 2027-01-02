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
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func webImageApp(generation int64) *appv1alpha1.App {
	return projectionApp(func(a *appv1alpha1.App) {
		a.Name = "whoami"
		a.UID = "fixture"
		a.Generation = generation
		a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
		a.Spec.Image = "docker.io/traefik/whoami:v1.10.3"
		a.Status.ReleaseGeneration = generation
	})
}

// A prebuilt tag is resolved once per release, not once per reconcile: the
// cluster shares one anonymous Docker Hub quota (w4/m243 t008).
func TestWebImageTagReadsTheRegistryOncePerRelease(t *testing.T) {
	requests := 0
	registry := imageConfigRegistry(t, `"80/tcp":{}`)
	r := &AppReconciler{HTTPClient: &http.Client{Transport: imageNetworkTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		return registry.Transport.RoundTrip(req)
	})}}
	app := webImageApp(1)
	image, port, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image)
	if err != nil {
		t.Fatal(err)
	}
	if port != 80 || !strings.HasPrefix(image, "docker.io/traefik/whoami@sha256:") {
		t.Fatalf("image=%q port=%d, want the pinned digest on 80", image, port)
	}
	perRead := requests
	for range 3 {
		again, _, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image)
		if err != nil || again != image {
			t.Fatalf("reconcile re-resolved to %q (%v), want the cached %q", again, err, image)
		}
	}
	if requests != perRead {
		t.Fatalf("registry requests = %d after repeated reconciles, want %d", requests, perRead)
	}
	// A new deploy re-reads the tag, as Render re-pulls it.
	app.Status.ReleaseGeneration = 2
	if _, _, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image); err != nil {
		t.Fatal(err)
	}
	if requests != 2*perRead {
		t.Fatalf("registry requests = %d after a new release, want %d", requests, 2*perRead)
	}
}

// A registry 429 keeps the deploy open with a waiting reason and honors
// Retry-After; a definitive 404 still fails (w4/m243 t008).
func TestImageRegistryThrottleWaitsInsteadOfFailing(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	for _, tc := range []struct {
		name    string
		status  int
		header  string
		waiting bool
		reason  string
		requeue time.Duration
		most    time.Duration
	}{
		{"rate limited with Retry-After", http.StatusTooManyRequests, "120", true, reasonImageRegistryRateLimited, 2 * time.Minute, 2 * time.Minute},
		{"rate limited with a short Retry-After", http.StatusTooManyRequests, "3", true, reasonImageRegistryRateLimited, 3 * time.Second, 3 * time.Second},
		{"rate limited without Retry-After", http.StatusTooManyRequests, "", true, reasonImageRegistryRateLimited, time.Second, 2 * time.Second},
		{"Retry-After is capped", http.StatusTooManyRequests, "86400", true, reasonImageRegistryRateLimited, imageRegistryRetryMax, imageRegistryRetryMax},
		{"server error", http.StatusBadGateway, "", true, reasonImageRegistryUnavailable, imageRegistryRetry, imageRegistryRetry},
		{"server error with a short Retry-After", http.StatusServiceUnavailable, "3", true, reasonImageRegistryUnavailable, imageRegistryRetry, imageRegistryRetry},
		{"missing manifest fails", http.StatusNotFound, "", false, "", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := webImageApp(1)
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithStatusSubresource(app).Build()
			r := &AppReconciler{Client: cl, Scheme: scheme, HTTPClient: &http.Client{Transport: imageNetworkTransport(func(*http.Request) (*http.Response, error) {
				header := make(http.Header)
				if tc.header != "" {
					header.Set("Retry-After", tc.header)
				}
				return &http.Response{StatusCode: tc.status, Header: header, Body: io.NopCloser(strings.NewReader(""))}, nil
			})}}
			_, _, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image)
			if err == nil {
				t.Fatal("a refused read resolved")
			}
			res, waiting := r.imageRegistryWait(t.Context(), app, err)
			if waiting != tc.waiting {
				t.Fatalf("waiting = %v for %v, want %v", waiting, err, tc.waiting)
			}
			if !waiting {
				return
			}
			ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
			if res.RequeueAfter < tc.requeue || res.RequeueAfter > tc.most || app.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Reason != tc.reason {
				t.Fatalf("requeue=%v phase=%q ready=%+v, want %v to %v Deploying %s", res.RequeueAfter, app.Status.Phase, ready, tc.requeue, tc.most, tc.reason)
			}
		})
	}
}

// A metadata read that cannot reach bex's own egress proxy waits as any failed
// read does, but as the platform's failure: neither the wait nor the deploy it
// fails blames the image's registry (w27/014).
func TestAnImageReadTheProxyStopsIsThePlatformsFailure(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	proxy := httptest.NewServer(http.NotFoundHandler())
	proxy.Close()
	external, err := boundedhttp.NewExternalRegistryClient(boundedhttp.RequestTimeout, proxy.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	app := webImageApp(1)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithStatusSubresource(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, ExternalRegistryHTTPClient: external}
	_, _, err = r.resolveImageNetwork(t.Context(), app, app.Spec.Image)
	if _, waiting := r.imageRegistryWait(t.Context(), app, err); !waiting {
		t.Fatalf("the read did not wait: %v", err)
	}
	if ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady); ready == nil || ready.Message != imageInternalWaitMessage {
		t.Errorf("Ready = %+v, want the platform's wait %q", ready, imageInternalWaitMessage)
	}
	want := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalFailed, appv1alpha1.DeployReasonParam{Name: "image", Value: app.Spec.Image})
	if got := registryUnreachableError(app, app.Spec.Image, err).Error(); got != want {
		t.Errorf("failure = %q, want %q", got, want)
	}
}

// The Ingress and every status port follow the serving network until the
// candidate is promoted, so a PORT=9999 deploy of an image listening on 80
// never takes the host down, and a failed one leaves it on 80 (w4/m243 t007).
func TestWebImageRouteFollowsTheServingNetworkUntilPromotion(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := webImageApp(2)
	app.Spec.PortMode = appv1alpha1.PortModeWebImageConfiguredV1
	app.Status.EnvPort = 9999
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: "whoami@sha256:old", Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}}
	app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "whoami@sha256:new", Revision: "rev-2", PrimaryPort: 9999, Ports: []int32{80, 9999}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme}

	assertServing := func(want int32) {
		t.Helper()
		svc, port, err := r.ingressBackend(t.Context(), app, 9999, false, true)
		if err != nil || svc != app.Name || port != want {
			t.Fatalf("ingress backend = %s:%d (%v), want %s:%d", svc, port, err, app.Name, want)
		}
		if app.ServicePort() != want || !reflect.DeepEqual(app.OpenPorts(), []int32{want}) {
			t.Fatalf("status port=%d openPorts=%v, want %d", app.ServicePort(), app.OpenPorts(), want)
		}
	}
	assertServing(80)

	moved, err := r.promoteImageNetwork(t.Context(), app, "whoami@sha256:new", 9999)
	if err != nil || !moved {
		t.Fatalf("promotion moved=%v err=%v, want the route to move", moved, err)
	}
	assertServing(9999)
	if moved, err := r.promoteImageNetwork(t.Context(), app, "whoami@sha256:new", 9999); err != nil || moved {
		t.Fatalf("re-promotion moved=%v err=%v, want a no-op", moved, err)
	}
}

// A configured-port web service keeps routing to the port it was given.
func TestConfiguredWebRouteIsUnchanged(t *testing.T) {
	app := projectionApp(func(a *appv1alpha1.App) { a.ObjectMeta = metav1.ObjectMeta{Name: "plain", Namespace: "default"} })
	r := &AppReconciler{}
	svc, port, err := r.ingressBackend(t.Context(), app, 8080, false, true)
	if err != nil || svc != "plain" || port != 8080 {
		t.Fatalf("ingress backend = %s:%d (%v), want plain:8080", svc, port, err)
	}
}

// Activity detection reads the Traefik series of the port the App's Ingress
// routes to: an image-port App's image network (w4/m243 t009).
func TestImagePortActivityReadsThePublishedPortSeries(t *testing.T) {
	app := webImageApp(1)
	app.Namespace = "tea-a"
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: "whoami@sha256:x", Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}}
	if q := activityQuery(app, 15*time.Minute); !strings.Contains(q, `tea-a-whoami-80@kubernetes`) || strings.Contains(q, "-10000@") {
		t.Fatalf("activity query = %q, want the published port 80", q)
	}
}

// Every tenant container Always-pulls, a digest-pinned one included: a node
// that already holds a private image must still have the registry check the
// pod's own credentials before it runs (w4/426).
func TestTenantContainersAlwaysPullEvenADigest(t *testing.T) {
	const digest = "ghcr.io/acme/private@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	web := project(projectionApp(), deploymentParams{image: digest, port: 10000})
	if got := web.Spec.Template.Spec.Containers[0].ImagePullPolicy; got != corev1.PullAlways {
		t.Fatalf("web container pull policy = %q, want Always", got)
	}
	cron := (&AppReconciler{}).cronPodSpec(projectionApp(func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob }), digest, 0, nil, launchMode(""), "")
	if got := cron.Spec.Containers[0].ImagePullPolicy; got != corev1.PullAlways {
		t.Fatalf("cron container pull policy = %q, want Always", got)
	}
	job := predeploy.Job(predeploy.Options{Name: "web", Namespace: "tea-a", Image: digest, Command: []string{"migrate"}})
	if got := job.Spec.Template.Spec.Containers[0].ImagePullPolicy; got != corev1.PullAlways {
		t.Fatalf("pre-deploy container pull policy = %q, want Always", got)
	}
}

// A prebuilt-image web service runs the digest its saved tag resolved to; that
// is the saved image, not an undeployed change (w4/m243 t014).
func TestServedDigestOfTheSavedTagIsTheSavedImage(t *testing.T) {
	const digest = "docker.io/mendhak/http-https-echo@sha256:82b7"
	app := webImageApp(2)
	app.Spec.Image = "docker.io/mendhak/http-https-echo:latest"
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: digest, Source: app.Spec.Image, Revision: "rev-2", PrimaryPort: 8080, Ports: []int32{8080}}
	for _, tc := range []struct {
		name   string
		mutate func(*appv1alpha1.App)
		served string
		want   bool
	}{
		{"the digest resolved from the saved tag", func(*appv1alpha1.App) {}, digest, true},
		{"the saved tag itself", func(*appv1alpha1.App) {}, "docker.io/mendhak/http-https-echo:latest", true},
		{"the saved tag, spelled short", func(*appv1alpha1.App) {}, "mendhak/http-https-echo", true},
		{"a digest resolved from the saved tag, spelled short", func(a *appv1alpha1.App) {
			a.Status.ServingNetwork.Source = "mendhak/http-https-echo"
		}, digest, true},
		{"a saved image change", func(a *appv1alpha1.App) { a.Spec.Image = "docker.io/mendhak/http-https-echo:v2" }, digest, false},
		{"an override resolved from another reference", func(a *appv1alpha1.App) {
			a.Status.ServingNetwork.Source = "docker.io/mendhak/http-https-echo:canary"
		}, digest, false},
		{"a candidate network not yet promoted (w4/456)", func(a *appv1alpha1.App) {
			a.Status.ImageNetwork, a.Status.ServingNetwork = a.Status.ServingNetwork, nil
		}, digest, true},
		{"a candidate resolved from another reference", func(a *appv1alpha1.App) {
			a.Status.ImageNetwork, a.Status.ServingNetwork = a.Status.ServingNetwork, nil
			a.Status.ImageNetwork.Source = "docker.io/mendhak/http-https-echo:canary"
		}, digest, false},
		{"a network recorded before Source", func(a *appv1alpha1.App) { a.Status.ServingNetwork.Source = "" }, digest, false},
		{"a configured-port image service runs its tag", func(a *appv1alpha1.App) { a.Spec.PortMode = "" }, digest, false},
	} {
		a := app.DeepCopy()
		tc.mutate(a)
		if got := servesSavedImage(a, tc.served, ""); got != tc.want {
			t.Errorf("%s: servesSavedImage = %v, want %v", tc.name, got, tc.want)
		}
	}

	// w4/531: a rollback (or a Restart of it) serves a release's digest as
	// written, so its network records the digest as its own source; the
	// release record keeps the tag that digest came from.
	rolledBack := app.DeepCopy()
	rolledBack.Status.ServingNetwork.Source = digest
	for _, tc := range []struct {
		name     string
		recorded string
		want     bool
	}{
		{"a rollback to the saved tag's deploy", "docker.io/mendhak/http-https-echo:latest", true},
		{"a rollback to an override deploy", "docker.io/mendhak/http-https-echo:canary", false},
		{"a record from before the source was kept", "", false},
	} {
		if got := servesSavedImage(rolledBack, digest, tc.recorded); got != tc.want {
			t.Errorf("%s: servesSavedImage = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Through a same-image, same-port rollout the stable Services select every
// App pod, so the new pod is an endpoint before the Deployment drains the old
// one. A port change and an unpromoted web image change pin the serving revision
// (w4/428, w4/m320); a same-image redeploy, an env save or a restart does not,
// since it holds no pods to pin to (w4/m243 t012).
func TestImagePortSelectorPinsARevisionForAPortOrImageChange(t *testing.T) {
	serving := &appv1alpha1.ImageNetworkStatus{Image: "whoami@sha256:a", Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}}
	for _, tc := range []struct {
		name      string
		candidate *appv1alpha1.ImageNetworkStatus
		pinned    bool
	}{
		{"a redeploy on the same ports", &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionRetained, Image: "whoami@sha256:a", Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}}, false},
		{"a new image on the same ports, discovering", &appv1alpha1.ImageNetworkStatus{Image: "whoami@sha256:b", Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}}, true},
		{"a new image on the same ports, detected", &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "whoami@sha256:b", Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}}, true},
		{"a new primary", &appv1alpha1.ImageNetworkStatus{Image: "whoami@sha256:a", Revision: "rev-2", PrimaryPort: 9999, Ports: []int32{80, 9999}}, true},
		{"a new port set", &appv1alpha1.ImageNetworkStatus{Image: "whoami@sha256:b", Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80, 443}}, true},
	} {
		app := webImageApp(2)
		app.Status.ServingNetwork, app.Status.ImageNetwork = serving.DeepCopy(), tc.candidate
		selector, _, err := privateServiceProjection(app, 80)
		if err != nil {
			t.Fatal(err)
		}
		if got, pinned := selector[labelRevision]; pinned != tc.pinned || (pinned && got != "rev-1") {
			t.Errorf("%s: selector %v, pinned=%v want %v (serving rev-1)", tc.name, selector, pinned, tc.pinned)
		}
	}
}

// A port change holds its old pods after a new one is Ready
// (minReadySeconds), routes to the new pod as soon as it is Ready, and keeps
// the Services pinned to the new revision until the old pods are gone
// (w4/428). The public route keeps the old port, which the Services alias to
// the new listener from their first write, until the rollout completes
// (w4/430). Every other rollout holds nothing.
func TestPortChangeRoutesEarlyWhileTheOldPodsAreHeld(t *testing.T) {
	serving := &appv1alpha1.ImageNetworkStatus{HTTPSelection: "http", Image: "echo@sha256:a", Revision: "rev-1", PrimaryPort: 8080, Ports: []int32{8080}}
	candidate := &appv1alpha1.ImageNetworkStatus{HTTPSelection: "http", Image: "echo@sha256:a", Revision: "rev-2", PrimaryPort: 9090, Ports: []int32{9090}}
	app := webImageApp(2)
	app.Namespace, app.UID = "tea-a", "fixture"
	app.Status.ServingNetwork, app.Status.ImageNetwork = serving.DeepCopy(), candidate.DeepCopy()

	held := project(app, deploymentParams{image: candidate.Image, port: 9090})
	if held.Spec.MinReadySeconds != portChangeHoldSeconds {
		t.Fatalf("port change minReadySeconds = %d, want %d", held.Spec.MinReadySeconds, portChangeHoldSeconds)
	}
	same := app.DeepCopy()
	same.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{HTTPSelection: "http", Image: "echo@sha256:a", Revision: "rev-2", PrimaryPort: 8080, Ports: []int32{8080}}
	if got := project(same, deploymentParams{image: "echo@sha256:a", port: 8080}).Spec.MinReadySeconds; got != 0 {
		t.Fatalf("same-port rollout minReadySeconds = %d, want 0", got)
	}

	// No candidate pod Ready yet: nothing moves.
	dep := project(app, deploymentParams{image: candidate.Image, port: 9090})
	dep.Namespace, dep.UID = app.Namespace, "dep-uid"
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app.DeepCopy()).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if moved, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 9090, *dep.Spec.Replicas); err != nil || moved || app.Status.PriorServingNetwork != nil {
		t.Fatalf("no ready pod: moved=%v err=%v prior=%v, want nothing moved", moved, err, app.Status.PriorServingNetwork)
	}

	// A Ready pod of the written template: routing moves now, the served
	// network is kept.
	cl = fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(append(readyTemplatePod(dep, "final", dep.Spec.Template), app.DeepCopy())...).Build()
	r = &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	moved, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 9090, *dep.Spec.Replicas)
	if err != nil || !moved || !reflect.DeepEqual(app.Status.ServingNetwork, candidate) || !reflect.DeepEqual(app.Status.PriorServingNetwork, serving) {
		t.Fatalf("ready pod: moved=%v err=%v serving=%+v prior=%+v", moved, err, app.Status.ServingNetwork, app.Status.PriorServingNetwork)
	}
	if svc, port, err := r.ingressBackend(t.Context(), app, 9090, false, true); err != nil || svc != app.Name || port != 8080 {
		t.Fatalf("ingress after early promotion = %s:%d (%v), want :8080 until the rollout completes", svc, port, err)
	}
	// Old pods (rev-1, no 9090 listener) may still run: the Service written at
	// promotion already pins rev-2, and keeps 8080 as an alias of 9090 for the
	// route that still names it.
	var svc corev1.Service
	if err := cl.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Spec.Selector[labelRevision] != "rev-2" {
		t.Fatalf("selector written at early promotion = %v, want pinned to rev-2", svc.Spec.Selector)
	}
	targets := map[int32]int32{}
	for _, p := range svc.Spec.Ports {
		targets[p.Port] = p.TargetPort.IntVal
	}
	// The private 10000 follows the new primary too (w3/m273).
	if !reflect.DeepEqual(targets, map[int32]int32{8080: 9090, 9090: 9090, 10000: 9090}) {
		t.Fatalf("Service ports written at early promotion = %v, want 8080, 9090 and 10000 → 9090", targets)
	}
	// Completion clears the prior network: the route names 9090 and the alias goes.
	done := app.DeepCopy()
	done.Status.PriorServingNetwork = nil
	if _, port, err := r.ingressBackend(t.Context(), done, 9090, false, true); err != nil || port != 9090 {
		t.Fatalf("ingress after completion = %d (%v), want 9090", port, err)
	}
	if _, ports, err := privateServiceProjection(done, 9090); err != nil || len(ports) != 1 || ports[0].Port != 9090 {
		t.Fatalf("Service ports after completion = %v (%v), want 9090 alone", ports, err)
	}
	// A new image that still declares 8080 need not listen there: told
	// PORT=9090, an image that EXPOSEs 8080 listens on 9090 alone. The route
	// stays on 8080 and the declared port is pointed at 9090 until the
	// rollout completes (w4/430, live 502s on qa-20261028-lx01-port).
	kept := app.DeepCopy()
	kept.Status.ServingNetwork.Ports = []int32{8080, 9090}
	if _, port, err := r.ingressBackend(t.Context(), kept, 9090, false, true); err != nil || port != 8080 {
		t.Fatalf("ingress with 8080 still declared = %d (%v), want 8080 until completion", port, err)
	}
	_, keptPorts, err := privateServiceProjection(kept, 9090)
	if err != nil {
		t.Fatal(err)
	}
	keptTargets := map[int32]int32{}
	for _, p := range keptPorts {
		keptTargets[p.Port] = p.TargetPort.IntVal
	}
	if !reflect.DeepEqual(keptTargets, map[int32]int32{8080: 9090, 9090: 9090}) {
		t.Fatalf("Service ports with 8080 still declared = %v, want 8080→9090 and 9090→9090", keptTargets)
	}
	// The hold is lifted once routing has moved.
	if got := project(app, deploymentParams{image: candidate.Image, port: 9090}).Spec.MinReadySeconds; got != 0 {
		t.Fatalf("minReadySeconds after early promotion = %d, want 0", got)
	}
}

// A Ready pod of the same release under a replaced template (HTTP port
// discovery's probe on /) is drained once the written template's ReplicaSet
// exists, so it never moves routing: the Services stay on the serving release
// until a pod of the written template is Ready (w8/m142 t006).
func TestPortChangeRoutesOnlyToTheWrittenTemplate(t *testing.T) {
	serving := &appv1alpha1.ImageNetworkStatus{HTTPSelection: "http", Image: "echo@sha256:a", Revision: "rev-1", PrimaryPort: 8080, Ports: []int32{8080}}
	candidate := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "echo@sha256:a", Revision: "rev-2", PrimaryPort: 10000, Ports: []int32{10000}}
	app := webImageApp(2)
	app.Namespace = "tea-a"
	app.Status.ServingNetwork, app.Status.ImageNetwork = serving, candidate
	dep := project(app, deploymentParams{image: candidate.Image, port: 10000})
	dep.Namespace, dep.UID = app.Namespace, "dep-uid"
	replaced := dep.Spec.Template.DeepCopy()
	replaced.Spec.Containers[0].ReadinessProbe = &corev1.Probe{ProbeHandler: healthCheckHandler("/", 10000, "")}

	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(append(readyTemplatePod(dep, "discovery", *replaced), app.DeepCopy())...).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if moved, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 10000, *dep.Spec.Replicas); err != nil || moved || app.Status.PriorServingNetwork != nil {
		t.Fatalf("ready pod of a replaced template: moved=%v err=%v prior=%v, want nothing moved", moved, err, app.Status.PriorServingNetwork)
	}
	if !reflect.DeepEqual(app.Status.ServingNetwork, serving) {
		t.Fatalf("serving network = %+v, want the serving release's", app.Status.ServingNetwork)
	}
}

// readyTemplatePod is a Ready pod of tmpl and its ReplicaSet, as fake-client
// objects.
func readyTemplatePod(dep *appsv1.Deployment, hash string, tmpl corev1.PodTemplateSpec) []client.Object {
	rs, pod := templateReplicaSetPod(dep, hash, tmpl, true)
	return []client.Object{rs, pod}
}

// templateReplicaSetPod is what the Deployment controller and kubelet write
// for tmpl: a ReplicaSet controlled by dep under the pod-template-hash hash,
// and one pod of it, Ready when ready is set.
func templateReplicaSetPod(dep *appsv1.Deployment, hash string, tmpl corev1.PodTemplateSpec, ready bool) (*appsv1.ReplicaSet, *corev1.Pod) {
	labels := maps.Clone(tmpl.Labels)
	labels[appsv1.DefaultDeploymentUniqueLabelKey] = hash
	tmpl.Labels = labels
	owner := func(kind, name string, uid types.UID) []metav1.OwnerReference {
		return []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: kind, Name: name, UID: uid, Controller: new(true)}}
	}
	// The ReplicaSet selects what its Deployment does, as the Deployment
	// controller's would: an App's pods by name, its edge-cache tier's by tier.
	selector := map[string]string{labelApp: labels[labelApp]}
	if dep.Spec.Selector != nil {
		selector = maps.Clone(dep.Spec.Selector.MatchLabels)
	}
	selector[appsv1.DefaultDeploymentUniqueLabelKey] = hash
	rs := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{Name: dep.Name + "-" + hash, Namespace: dep.Namespace, Labels: labels, OwnerReferences: owner("Deployment", dep.Name, dep.UID)},
		Spec: appsv1.ReplicaSetSpec{
			Replicas: new(int32(1)),
			Selector: &metav1.LabelSelector{MatchLabels: selector},
			Template: tmpl,
		},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: rs.Name + "-0", Namespace: dep.Namespace, Labels: labels, OwnerReferences: owner("ReplicaSet", rs.Name, rs.UID)},
		Spec:       tmpl.Spec,
	}
	if ready {
		pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
	}
	return rs, pod
}

// w4/m320: a web image change takes no request before promotion, as in
// Render's zero-downtime deploy. While its HTTP port is discovered, and through
// the roll that swaps discovery's probe on / for the final one, the Services
// pin the serving revision and the Deployment holds the serving pods. The pod
// of the final template moves routing to the new revision in one step; the hold
// then lifts so the old pods drain, and the pin follows the new revision until
// they are gone. A configured PORT, a same-image redeploy and a private
// service hold nothing.
func TestWebImageChangeTakesNoTrafficUntilPromotion(t *testing.T) {
	serving := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:a", Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}, ConfiguredPort: new(int32(0))}
	candidate := &appv1alpha1.ImageNetworkStatus{Image: "nginx@sha256:b", Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}, ConfiguredPort: new(int32(0))}
	app := webImageApp(2)
	app.Namespace = "tea-a"
	app.Status.ActiveRevision = "rev-1"
	app.Status.ServingNetwork, app.Status.ImageNetwork = serving.DeepCopy(), candidate.DeepCopy()

	pinnedTo := func(a *appv1alpha1.App) string {
		t.Helper()
		selector, _, err := privateServiceProjection(a, 80)
		if err != nil {
			t.Fatal(err)
		}
		return selector[labelRevision]
	}
	// Discovering: held and pinned to the serving release.
	if got := project(app, deploymentParams{image: candidate.Image, port: 80}).Spec.MinReadySeconds; got != webImageHTTPSelectionHoldSeconds {
		t.Fatalf("discovering minReadySeconds = %d, want %d", got, webImageHTTPSelectionHoldSeconds)
	}
	if got := pinnedTo(app); got != "rev-1" {
		t.Fatalf("discovering selector pin = %q, want rev-1", got)
	}
	// Detected: the final template rolls once more, still held and pinned.
	app.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionDetected
	dep := project(app, deploymentParams{image: candidate.Image, port: 80})
	dep.Namespace, dep.UID = app.Namespace, "dep-uid"
	if dep.Spec.MinReadySeconds != webImageHTTPSelectionHoldSeconds || pinnedTo(app) != "rev-1" || !routesEarly(app) {
		t.Fatalf("detected, unpromoted: minReadySeconds=%d pin=%q routesEarly=%v, want held, rev-1, true", dep.Spec.MinReadySeconds, pinnedTo(app), routesEarly(app))
	}
	// Discovery's Ready pod (probe on /) never moves routing.
	discovery := dep.Spec.Template.DeepCopy()
	discovery.Spec.Containers[0].ReadinessProbe = &corev1.Probe{ProbeHandler: healthCheckHandler("/", 80, "")}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(append(readyTemplatePod(dep, "discovery", *discovery), app.DeepCopy())...).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if moved, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 80, *dep.Spec.Replicas); err != nil || moved || !reflect.DeepEqual(app.Status.ServingNetwork, serving) {
		t.Fatalf("discovery pod Ready: moved=%v err=%v serving=%+v, want nothing moved", moved, err, app.Status.ServingNetwork)
	}
	// The final template's pod: routing moves to rev-2 and the Service written
	// then already pins it.
	cl = fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(append(readyTemplatePod(dep, "final", dep.Spec.Template), app.DeepCopy())...).Build()
	r = &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if _, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 80, *dep.Spec.Replicas); err != nil {
		t.Fatal(err)
	}
	if app.Status.ServingNetwork.Revision != "rev-2" || !reflect.DeepEqual(app.Status.PriorServingNetwork, serving) {
		t.Fatalf("final pod Ready: serving=%+v prior=%+v, want rev-2 serving and rev-1 recorded", app.Status.ServingNetwork, app.Status.PriorServingNetwork)
	}
	var svc corev1.Service
	if err := cl.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Spec.Selector[labelRevision] != "rev-2" {
		t.Fatalf("selector written at promotion = %v, want pinned to rev-2", svc.Spec.Selector)
	}
	if got := project(app, deploymentParams{image: candidate.Image, port: 80}).Spec.MinReadySeconds; got != 0 || webImageReleaseHeld(app) {
		t.Fatalf("after promotion minReadySeconds = %d held=%v, want 0 and released", got, webImageReleaseHeld(app))
	}
	done := app.DeepCopy()
	done.Status.PriorServingNetwork = nil
	if got := pinnedTo(done); got != "" {
		t.Fatalf("after the rollout completes the selector pins %q, want no pin", got)
	}

	for name, mutate := range map[string]func(*appv1alpha1.App){
		"a configured PORT":     func(a *appv1alpha1.App) { a.Status.EnvPort = 8080 },
		"a configured port":     func(a *appv1alpha1.App) { a.Spec.PortMode = appv1alpha1.PortModeWebImageConfiguredV1 },
		"a same-image redeploy": func(a *appv1alpha1.App) { a.Status.ImageNetwork.Image = serving.Image },
		"a private service": func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.PortMode = appv1alpha1.TypePrivateService, appv1alpha1.PortModeImageV1
		},
		"a first deploy": func(a *appv1alpha1.App) { a.Status.ServingNetwork, a.Status.ActiveRevision = nil, "" },
	} {
		a := webImageApp(2)
		a.Status.ActiveRevision = "rev-1"
		a.Status.ServingNetwork = serving.DeepCopy()
		a.Status.ImageNetwork = candidate.DeepCopy()
		a.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionDetected
		mutate(a)
		if webImageReleaseHeld(a) {
			t.Errorf("%s: held, want the ordinary rollout", name)
		}
	}
	// A git-built Docker service with no PORT of its own discovers its port on
	// every new digest too (the injected PORT=10000 is not the user's), so a
	// rebuild is held like an image tag change (live round 36).
	built := webImageApp(2)
	built.Spec.Image, built.Spec.Repo = "", "https://github.com/bex-co/bex"
	built.Status.ActiveRevision = "rev-1"
	built.Status.ServingNetwork, built.Status.ImageNetwork = serving.DeepCopy(), candidate.DeepCopy()
	built.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionDetected
	if !webImageReleaseHeld(built) || pinnedTo(built) != "rev-1" {
		t.Errorf("git-built rebuild: held=%v pin=%q, want held on rev-1", webImageReleaseHeld(built), pinnedTo(built))
	}
}

// A held web image release has not served, so the progress stamp leaves the
// serving release active, with its image digest, even when every pod of the
// new revision is Ready (w4/m320, amending w4/405 for this case). Once it is
// promoted it is stamped active with its own digest, read off its pinned
// reference, in the same write (w4/m320 t011).
func TestRolloutProgressLeavesAHeldWebImageReleaseInactive(t *testing.T) {
	for _, tc := range []struct {
		name    string
		serving *appv1alpha1.ImageNetworkStatus
		active  string
		digest  appv1alpha1.ImageDigestStatus
	}{
		{"held", &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@" + digestA, Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}},
			"rev-1", appv1alpha1.ImageDigestStatus{Generation: 1, Digest: digestA}},
		{"promoted", &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@" + digestB, Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}},
			"rev-2", appv1alpha1.ImageDigestStatus{Generation: 2, Digest: digestB}},
	} {
		app := webImageApp(2)
		app.Namespace = "default"
		app.Status.Phase, app.Status.ActiveRevision, app.Status.Image = appv1alpha1.PhaseDeploying, "rev-1", "nginx@"+digestB
		app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 1, Digest: digestA}
		app.Status.ServingNetwork = tc.serving
		app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@" + digestB, Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}}
		dep := progressDeadlineDep(app.Name)
		dep.Spec.Template.Labels[labelRevision] = "rev-2"
		dep.Status.Conditions = nil
		// Labelled to match the Deployment's selector, so the release's pod
		// is Ready as far as the operator can see.
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: app.Name + "-0", Namespace: "default", Labels: map[string]string{"app": app.Name, labelRevision: "rev-2"}}}
		pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
		if _, err := r.reportRolloutProgress(t.Context(), app, dep, 1, 80, "waiting"); err != nil {
			t.Fatal(err)
		}
		if app.Status.ActiveRevision != tc.active {
			t.Errorf("%s: ActiveRevision = %q, want %q", tc.name, app.Status.ActiveRevision, tc.active)
		}
		if got := app.Status.ImageDigest; got == nil || *got != tc.digest {
			t.Errorf("%s: ImageDigest = %+v, want %+v", tc.name, got, tc.digest)
		}
	}
}

// A held web image release canceled before promotion is rolled back with the
// Services still pinned to the served release, whose held pods restore from
// its recorded template: no candidate pod joins an endpoint while it is
// removed (w4/m320). Without that record (a projected rollback rolls new pods)
// or once something is already recorded, nothing changes.
func TestCanceledHeldWebImageReleaseKeepsTheServedPin(t *testing.T) {
	served := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:a", Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}}
	record := func(revision string) *corev1.Secret {
		raw, err := json.Marshal(corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelRevision: revision}}})
		if err != nil {
			t.Fatal(err)
		}
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "tea-a", Name: appv1alpha1.ReleaseRecordName("whoami", 1)},
			Data: map[string][]byte{appv1alpha1.ReleaseRecordPodTemplateKey: raw}}
	}
	for _, tc := range []struct {
		name    string
		objects []client.Object
		prior   *appv1alpha1.ImageNetworkStatus
		want    *appv1alpha1.ImageNetworkStatus
	}{
		{"recorded served template", []client.Object{record("rev-1")}, nil, served},
		{"no record", nil, nil, nil},
		{"a record of another revision", []client.Object{record("rev-9")}, nil, nil},
		{"already pinned", []client.Object{record("rev-1")}, &appv1alpha1.ImageNetworkStatus{Revision: "rev-0"}, &appv1alpha1.ImageNetworkStatus{Revision: "rev-0"}},
	} {
		app := webImageApp(2)
		app.Namespace = "tea-a"
		app.Status.ActiveRevision = "rev-1"
		app.Status.ServingNetwork, app.Status.PriorServingNetwork = served.DeepCopy(), tc.prior
		cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(tc.objects...).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
		if err := r.pinServedThroughCancel(t.Context(), app, served); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !reflect.DeepEqual(app.Status.PriorServingNetwork, tc.want) {
			t.Errorf("%s: prior = %+v, want %+v", tc.name, app.Status.PriorServingNetwork, tc.want)
		}
		// The restore projects the served network, pinned while it is recorded.
		app.Status.ImageNetwork = served.DeepCopy()
		selector, _, err := privateServiceProjection(app, 80)
		if err != nil {
			t.Fatal(err)
		}
		if pinned := selector[labelRevision] == "rev-1"; pinned != (tc.want != nil) {
			t.Errorf("%s: restore selector %v, pinned=%v", tc.name, selector, pinned)
		}
	}
}

// A rollout routed early that fails before it served (the second replica's
// pull fails, or the deadline passes) has its template put back on the served
// release; its Services must follow, or they keep pinning the failed pods as
// those drain (w4/m320 review). A record left behind by an earlier rollout
// does not pin a newer release that holds nothing.
func TestServedRoutingFollowsAFailedEarlyRoutedRollout(t *testing.T) {
	served := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:a", Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}}
	promoted := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:b", Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}}
	app := webImageApp(2)
	app.Namespace = "tea-a"
	app.Status.ActiveRevision = "rev-1"
	app.Status.ServingNetwork, app.Status.PriorServingNetwork, app.Status.ImageNetwork = promoted.DeepCopy(), served.DeepCopy(), promoted.DeepCopy()
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app.DeepCopy()).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if err := r.restoreServedRouting(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(app.Status.ServingNetwork, served) || app.Status.PriorServingNetwork != nil {
		t.Fatalf("serving=%+v prior=%+v, want the served network back and no record", app.Status.ServingNetwork, app.Status.PriorServingNetwork)
	}
	var svc corev1.Service
	if err := cl.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Spec.Selector[labelRevision] != "rev-1" {
		t.Fatalf("restored selector = %v, want pinned to the served rev-1 (the failed image stays held)", svc.Spec.Selector)
	}
	// Once the release served (its pods all Ready, recorded active), nothing
	// is restored.
	served2 := app.DeepCopy()
	served2.Status.ActiveRevision = "rev-2"
	served2.Status.ServingNetwork, served2.Status.PriorServingNetwork = promoted.DeepCopy(), served.DeepCopy()
	if restoreServedNetwork(served2) {
		t.Fatal("a release that served was restored")
	}

	// A newer same-image release adopted before the early-routed one
	// completed is not pinned by the record it left.
	newer := webImageApp(3)
	newer.Status.ServingNetwork, newer.Status.PriorServingNetwork = promoted.DeepCopy(), served.DeepCopy()
	newer.Status.ImageNetwork = promoted.DeepCopy()
	newer.Status.ImageNetwork.Revision = "rev-3"
	selector, _, err := privateServiceProjection(newer, 80)
	if err != nil {
		t.Fatal(err)
	}
	if pin, ok := selector[labelRevision]; ok {
		t.Fatalf("a newer same-image release is pinned to %q by a leftover record", pin)
	}
}

// w4/571: a held release on several instances starts all of them at once and
// keeps every serving pod, and routing moves only when each new instance is
// Ready, so the new release never serves on fewer instances than the old one.
// The hold's strategy lifts with the hold. A quota that refuses part of the
// surge promotes at the first Ready pod, as a single surge pod did.
func TestHeldWebImageReleasePromotesAFullSetOfInstances(t *testing.T) {
	serving := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:a", Revision: "rev-1", PrimaryPort: 80, Ports: []int32{80}, ConfiguredPort: new(int32(0))}
	candidate := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:b", Revision: "rev-2", PrimaryPort: 80, Ports: []int32{80}, ConfiguredPort: new(int32(0))}
	held := func() *appv1alpha1.App {
		app := webImageApp(2)
		app.Namespace = "tea-a"
		app.Status.ActiveRevision = "rev-1"
		app.Status.ServingNetwork, app.Status.ImageNetwork = serving.DeepCopy(), candidate.DeepCopy()
		return app
	}
	params := deploymentParams{image: candidate.Image, port: 80, replicas: 3}
	app := held()
	dep := project(app, params)
	dep.Namespace, dep.UID = app.Namespace, "dep-uid"
	if *dep.Spec.Replicas != 3 || !apiequality.Semantic.DeepEqual(dep.Spec.Strategy, heldReleaseStrategy()) {
		t.Fatalf("held release: replicas %d strategy %+v, want 3 surged at once with none unavailable", *dep.Spec.Replicas, dep.Spec.Strategy)
	}

	// readyPods is the final template's ReplicaSet with n Ready pods of 3,
	// Ready since readySince.
	readySince := metav1.Now()
	readyPods := func(n int, mutate ...func(*appsv1.ReplicaSet)) client.Client {
		rs, pod := templateReplicaSetPod(dep, "final", dep.Spec.Template, false)
		for _, m := range mutate {
			m(rs)
		}
		objs := make([]client.Object, 0, 5)
		objs = append(objs, rs, app.DeepCopy())
		for i := range 3 {
			p := pod.DeepCopy()
			p.Name = fmt.Sprintf("%s-%d", rs.Name, i)
			if i < n {
				p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue, LastTransitionTime: readySince}}
			}
			objs = append(objs, p)
		}
		return fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(objs...).Build()
	}
	for _, n := range []int{1, 2} {
		cl := readyPods(n)
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
		if moved, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 80, *dep.Spec.Replicas); err != nil || moved || !reflect.DeepEqual(app.Status.ServingNetwork, serving) {
			t.Fatalf("%d of 3 Ready: moved=%v err=%v serving=%+v, want routing still on rev-1", n, moved, err, app.Status.ServingNetwork)
		}
	}
	cl := readyPods(3)
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if _, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 80, *dep.Spec.Replicas); err != nil || app.Status.ServingNetwork.Revision != "rev-2" {
		t.Fatalf("3 of 3 Ready: err=%v serving=%+v, want rev-2", err, app.Status.ServingNetwork)
	}
	// Promoted: the hold lifts, and the strategy is every rolling
	// Deployment's again, so the old pods drain as in any rollout.
	released := dep.DeepCopy()
	applyDeploymentSpec(released, app, params)
	if !apiequality.Semantic.DeepEqual(released.Spec.Strategy, defaultRollingUpdateStrategy()) || released.Spec.MinReadySeconds != 0 {
		t.Fatalf("after promotion strategy %+v minReadySeconds %d, want the default and 0", released.Spec.Strategy, released.Spec.MinReadySeconds)
	}
	// A service that never held rolls with the same strategy (w6/m633).
	unheld := project(projectionApp(), webParams())
	if !apiequality.Semantic.DeepEqual(unheld.Spec.Strategy, defaultRollingUpdateStrategy()) {
		t.Fatalf("an unheld Deployment's strategy = %+v, want %+v", unheld.Spec.Strategy, defaultRollingUpdateStrategy())
	}

	// The rest are slow: before the first Ready pod's hold would let the
	// Deployment drain a serving pod, it promotes on its own.
	app = held()
	readySince = metav1.NewTime(time.Now().Add(-heldReleaseFullSetWait - time.Second))
	cl = readyPods(1)
	r = &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if _, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 80, *dep.Spec.Replicas); err != nil || app.Status.ServingNetwork.Revision != "rev-2" {
		t.Fatalf("1 of 3 Ready for %s: err=%v serving=%+v, want rev-2", heldReleaseFullSetWait, err, app.Status.ServingNetwork)
	}
	readySince = metav1.Now()

	// The quota refuses the rest of the surge: the first Ready pod promotes.
	app = held()
	cl = readyPods(1, func(rs *appsv1.ReplicaSet) {
		rs.Status.Conditions = []appsv1.ReplicaSetCondition{{Type: appsv1.ReplicaSetReplicaFailure, Status: corev1.ConditionTrue,
			Reason: "FailedCreate", Message: `pods "whoami-final-2" is forbidden: exceeded quota: tenant-compute-quota`}}
	})
	r = &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if !r.rolloutQuotaBlocked(t.Context(), dep) {
		t.Fatal("the fixture's quota refusal is not seen")
	}
	if _, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 80, *dep.Spec.Replicas); err != nil || app.Status.ServingNetwork.Revision != "rev-2" {
		t.Fatalf("quota-limited surge, 1 Ready: err=%v serving=%+v, want rev-2", err, app.Status.ServingNetwork)
	}
}

// w4/672: the pass that promotes a held web image release lifts the hold on
// the stored Deployment itself (releasePromotedHold), not the next pass.
func TestPromotingPassLiftsTheHeldReleaseHold(t *testing.T) {
	serving := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "busybox@sha256:a", Revision: "rev-1", PrimaryPort: 10000, Ports: []int32{10000}, ConfiguredPort: new(int32(0))}
	candidate := &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "busybox@sha256:b", Revision: "rev-2", PrimaryPort: 10000, Ports: []int32{10000}, ConfiguredPort: new(int32(0))}
	app := webImageApp(2)
	app.Namespace = "tea-a"
	app.Status.ActiveRevision = "rev-1"
	app.Status.ServingNetwork, app.Status.ImageNetwork = serving.DeepCopy(), candidate.DeepCopy()
	dep := project(app, deploymentParams{image: candidate.Image, port: 10000})
	dep.Namespace, dep.UID, dep.CreationTimestamp = app.Namespace, "dep-uid", metav1.Now()
	if dep.Spec.MinReadySeconds != webImageHTTPSelectionHoldSeconds || !apiequality.Semantic.DeepEqual(dep.Spec.Strategy, heldReleaseStrategy()) {
		t.Fatalf("unpromoted: minReadySeconds %d strategy %+v, want the hold", dep.Spec.MinReadySeconds, dep.Spec.Strategy)
	}
	objs := append(readyTemplatePod(dep, "final", dep.Spec.Template), app.DeepCopy(), dep.DeepCopy())
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(objs...).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if _, err := r.promoteEarly(t.Context(), app, dep, &dep.Spec.Template, candidate.Image, 10000, *dep.Spec.Replicas); err != nil || app.Status.ServingNetwork.Revision != "rev-2" {
		t.Fatalf("promotion: err=%v serving=%+v, want rev-2", err, app.Status.ServingNetwork)
	}
	var stored appsv1.Deployment
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(dep), &stored); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]*appsv1.Deployment{"stored": &stored, "caller's": dep} {
		if got.Spec.MinReadySeconds != 0 || !apiequality.Semantic.DeepEqual(got.Spec.Strategy, defaultRollingUpdateStrategy()) {
			t.Errorf("%s Deployment after the promoting pass: minReadySeconds %d strategy %+v, want 0 and the default", name, got.Spec.MinReadySeconds, got.Spec.Strategy)
		}
	}
	if !apiequality.Semantic.DeepEqual(stored.Spec.Template, dep.Spec.Template) {
		t.Error("lifting the hold changed the pod template")
	}

	// An unpromoted pass leaves the hold in place.
	held := webImageApp(2)
	held.Namespace = "tea-a"
	held.Status.ActiveRevision = "rev-1"
	held.Status.ServingNetwork, held.Status.ImageNetwork = serving.DeepCopy(), candidate.DeepCopy()
	waiting := project(held, deploymentParams{image: candidate.Image, port: 10000})
	waiting.Namespace, waiting.UID, waiting.CreationTimestamp = held.Namespace, "dep-uid", metav1.Now()
	cl = fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(held.DeepCopy(), waiting.DeepCopy()).Build()
	r = &AppReconciler{Client: cl, Scheme: cl.Scheme()}
	if _, err := r.promoteEarly(t.Context(), held, waiting, &waiting.Spec.Template, candidate.Image, 10000, *waiting.Spec.Replicas); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(waiting), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Spec.MinReadySeconds != webImageHTTPSelectionHoldSeconds {
		t.Errorf("no Ready pod: stored minReadySeconds %d, want the hold kept", stored.Spec.MinReadySeconds)
	}
}
