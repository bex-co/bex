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
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// discoveryCheckStallFixture is w22/176's production fixture: go-httpbin
// declares 8080 and listens on $PORT, with a Health Check Path that answers
// 503. Its first release checks the path on the port discovery would choose,
// and its one pod has failed that check for two minutes.
func discoveryCheckStallFixture(t *testing.T) (*appv1alpha1.App, *appsv1.Deployment, *corev1.Pod) {
	t.Helper()
	app := webImageApp(1)
	app.Spec.HealthCheckPath = "/status/503"
	app.Status.Phase = appv1alpha1.PhaseDeploying
	app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:1", Revision: releaseRevision(app), PrimaryPort: 8080, Ports: []int32{8080}, ProcessPort: 10000}
	p := execParams()
	p.port = 8080
	dep := project(app, p)
	c := appContainerOf(t, dep)
	if _, ok := healthProbeDiscoveryPorts(c.StartupProbe.Exec); !ok {
		t.Fatalf("startup probe = %+v, want the check on the port discovery would choose", c.StartupProbe.ProbeHandler)
	}
	started := false
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name + "-a", Namespace: dep.Namespace, Labels: dep.Spec.Template.Labels},
		Spec:       dep.Spec.Template.Spec,
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
			Name: appContainerName, Started: &started,
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(time.Now().Add(-2 * time.Minute))}},
		}}},
	}
	return app, dep, pod
}

// w22/176: once its release chose the port, a stalled check on the port
// discovery would choose says GET <path> on that port, as a release whose
// port is known does, on the Ready condition that REST, GraphQL, MCP and the
// dashboard word, in flight and once the deploy failed. While the port is
// being discovered the stall names no port, never port 0.
func TestADiscoveryCheckStallNamesThePortItsReleaseChose(t *testing.T) {
	app, dep, pod := discoveryCheckStallFixture(t)

	if _, text := probeStallMessage(app, []corev1.Pod{*pod}); text != appv1alpha1.OtherProbeStallReason("startup", 0) || strings.Contains(text, "port 0") {
		t.Fatalf("stall while the port is discovered = %q, want the sentence that names no port", text)
	}

	if !chooseWebHTTPPort(app.Status.ImageNetwork, 10000, appv1alpha1.HTTPSelectionDetected) {
		t.Fatal("the port was not chosen")
	}
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	if _, err := r.reportRolloutProgress(t.Context(), app, dep, 1, 10000, "waiting"); err != nil {
		t.Fatal(err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Reason != reasonHealthCheckFailing {
		t.Fatalf("Ready = %+v, want the health check's stall", ready)
	}
	const sentence = "so the rollout is waiting: GET /status/503 on port 10000."
	if !strings.Contains(ready.Message, sentence) || strings.Contains(ready.Message, "port 0") {
		t.Fatalf("stall = %q, want it to say %q", ready.Message, sentence)
	}
	for text, want := range map[string]string{
		ready.Message: appv1alpha1.DeployReasonProbeHTTPWaiting,
		appv1alpha1.TerminalStallText(ready.Message): appv1alpha1.DeployReasonProbeHTTPFailed,
	} {
		code, params, ok := appv1alpha1.ParseDeployReason(text)
		got := map[string]string{}
		for _, p := range params {
			got[p.Name] = p.Value
		}
		if !ok || code != want || got["path"] != "/status/503" || got["port"] != "10000" {
			t.Errorf("%q parses as %s %v (ok=%v), want %s on /status/503 and 10000", text, code, got, ok, want)
		}
	}
}

// w22/176: a pod is worded with its own release's port. The served release
// keeps the port it chose while the next release discovers its own, and a pod
// of a release no network of the App describes names none.
func TestADiscoveryCheckStallNamesItsOwnReleasesPort(t *testing.T) {
	app, _, pod := discoveryCheckStallFixture(t)
	chooseWebHTTPPort(app.Status.ImageNetwork, 10000, appv1alpha1.HTTPSelectionDetected)
	app.Status.ActiveRevision, app.Status.ServingNetwork = releaseRevision(app), app.Status.ImageNetwork.DeepCopy()
	app.Generation, app.Status.ReleaseGeneration = 2, 2
	app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:2", Revision: releaseRevision(app), PrimaryPort: 8080, Ports: []int32{8080}, ProcessPort: 10000}

	served := appv1alpha1.ProbeStallReason("startup", false, "/status/503", "10000", 0)
	portless := appv1alpha1.OtherProbeStallReason("startup", 0)
	candidate := pod.DeepCopy()
	candidate.Labels = map[string]string{labelRevision: releaseRevision(app)}
	unknown := pod.DeepCopy()
	unknown.Labels = map[string]string{labelRevision: "rev-9"}
	for name, tc := range map[string]struct {
		pod    *corev1.Pod
		choose int32
		want   string
	}{
		"the served release's pod":                          {pod: pod, want: served},
		"the served release's pod, the next one chose 3030": {pod: pod, choose: 3030, want: served},
		"the next release's pod, discovering":               {pod: candidate, want: portless},
		"the next release's pod, 3030 chosen":               {pod: candidate, choose: 3030, want: appv1alpha1.ProbeStallReason("startup", false, "/status/503", "3030", 0)},
		"a pod of no release the App describes":             {pod: unknown, choose: 3030, want: portless},
	} {
		next := app.DeepCopy()
		if tc.choose > 0 {
			chooseWebHTTPPort(next.Status.ImageNetwork, tc.choose, appv1alpha1.HTTPSelectionDetected)
		}
		if _, text := probeStallMessage(next, []corev1.Pod{*tc.pod}); text != tc.want {
			t.Errorf("%s: stall = %q, want %q", name, text, tc.want)
		}
	}
}
