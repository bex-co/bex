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
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// closedImagePort stands in for a port an image declares with EXPOSE that
// nothing listens on (Umami's 3000): connects to it are refused.
const closedImagePort int32 = 1

// lateListenerFixture is the first release of a web service on an image that
// declares closedImagePort, with a Health Check Path, whose process gets
// processPort as PORT and whose app container started age ago. reader is the
// node's listener reader for its pod.
func lateListenerFixture(t *testing.T, age time.Duration, processPort int32, reader *cannedListeners) (*AppReconciler, *appv1alpha1.App, *appsv1.Deployment) {
	t.Helper()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1,
			Image: "ghcr.io/umami-software/umami:3", HealthCheckPath: "/api/heartbeat",
		},
		Status: appv1alpha1.AppStatus{
			ReleaseGeneration: 1,
			ImageNetwork: &appv1alpha1.ImageNetworkStatus{
				Image: "ghcr.io/umami-software/umami@sha256:1", Revision: "rev-1", ConfiguredPort: new(int32(0)),
				PrimaryPort: closedImagePort, Ports: []int32{closedImagePort}, ProcessPort: processPort,
			},
		},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web-1", Namespace: "default", Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "127.0.0.1", ContainerStatuses: []corev1.ContainerStatus{{
			Name: appContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(time.Now().Add(-age))}},
		}}},
	}
	dep := progressDeadlineDep("web")
	dep.Status.Conditions = nil
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, pod).WithStatusSubresource(app).Build()
	return &AppReconciler{Client: cl, Listeners: reader}, app, dep
}

// lateListenerPass runs one rollout pass at the HTTP selection, as the next
// scan interval: whether it halted there, and the Ready message it left.
func lateListenerPass(t *testing.T, r *AppReconciler, app *appv1alpha1.App, dep *appsv1.Deployment) (bool, string) {
	t.Helper()
	r.portScanned.Delete("http/" + app.Namespace + "/" + app.Name)
	_, halt, err := r.reportDeploymentStarting(t.Context(), app, dep, app.Spec.Image, int(app.Status.ImageNetwork.PrimaryPort), true)
	if err != nil {
		t.Fatal(err)
	}
	ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil {
		return halt, ""
	}
	return halt, ready.Message
}

// w8-routine/m818: Umami's image declares EXPOSE 3000 and reads PORT, which
// bex sets to 10000 (w4/615). Its first start runs migrations and listens on
// $PORT about 100 s in, after HTTP discovery's 90-second window. The window
// used to end in a fallback on 3000, where nothing listens, so the health
// check on /api/heartbeat failed until the budget, 12 minutes after the app
// was ready. Discovery now keeps looking while nothing listens and serves the
// late listener as it serves one found inside the window: the route, the
// Services and the health check move to it, and the process keeps its PORT.
func TestWebHTTPServesAListenerThatStartsAfterTheWindow(t *testing.T) {
	late := int32(httpListenerPort(t))
	reader := &cannedListeners{}
	r, app, dep := lateListenerFixture(t, 2*time.Minute, appv1alpha1.DefaultPort, reader)
	for pass := range 2 {
		halt, stall := lateListenerPass(t, r, app, dep)
		if !halt || app.Status.ImageNetwork.HTTPSelection != "" {
			t.Fatalf("pass %d, nothing listening: halt=%v network=%+v, want discovery to keep looking", pass, halt, app.Status.ImageNetwork)
		}
		// The deploy log's scan goes on, and nothing says it is over (t001 step 4).
		if scan, _ := appv1alpha1.ReadPortScan(stall); scan != appv1alpha1.PortScanNoOpenPort || strings.Contains(stall, "No port answered HTTP") {
			t.Fatalf("pass %d stall = %q (scan %d), want the scan still running", pass, stall, scan)
		}
	}

	reader.open = []int{int(late)} // the server starts listening
	halt, stall := lateListenerPass(t, r, app, dep)
	network := app.Status.ImageNetwork
	if want := "Detected HTTP on port " + strconv.Itoa(int(late)) + "; serving it"; !halt || stall != want {
		t.Fatalf("halt=%v stall=%q, want the pass to stop on %q", halt, stall, want)
	}
	if network.HTTPSelection != appv1alpha1.HTTPSelectionDetected || network.PrimaryPort != late || !slices.Equal(network.Ports, []int32{closedImagePort, late}) {
		t.Fatalf("network = %+v, want the late listener %d detected beside the declared port", network, late)
	}

	if got := app.ActiveImageNetwork().PrimaryPort; got != late {
		t.Fatalf("the route names port %d, want %d", got, late)
	}
	_, ports, err := privateServiceProjection(app, int(late))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(ports, func(p corev1.ServicePort) bool { return p.Port == late && p.TargetPort.IntValue() == int(late) }) {
		t.Fatalf("Service ports = %+v, want %d", ports, late)
	}
	c := appContainerOf(t, project(app, deploymentParams{image: network.Image, port: int(network.PrimaryPort), replicas: 1}))
	if get := c.StartupProbe.HTTPGet; get == nil || get.Path != "/api/heartbeat" || get.Port.IntValue() != int(late) {
		t.Fatalf("startup probe = %+v, want GET /api/heartbeat on %d", c.StartupProbe.ProbeHandler, late)
	}
	if got := envValue(c.Env, "PORT"); got != strconv.Itoa(appv1alpha1.DefaultPort) {
		t.Fatalf("PORT = %q, want the process to keep 10000", got)
	}
	if halt, _ := lateListenerPass(t, r, app, dep); halt {
		t.Fatal("the pass after the choice halted again, want it to roll out on the chosen port")
	}
}

// t001 step 2 and t003: once the window is over, a release whose HTTP port
// was not found falls back only to a port that listens, so a check that
// passes on one open port can never settle it live on another. The primary
// wins, then the port in PORT, which bex told the process to listen on; a
// listener elsewhere that answers no HTTP is served once Render's scan is
// over, as Render routes to the open port it found. While nothing listens on
// 0.0.0.0 discovery keeps looking, pass after pass, and the release fails at
// its budget unless a port opens.
func TestWebHTTPFallsBackOnlyToAPortThatListens(t *testing.T) {
	noHTTP := func(net.Conn) {} // closes every connection unanswered
	process, other := int32(rawListenerPort(t, noHTTP)), int32(rawListenerPort(t, noHTTP))
	for _, tc := range []struct {
		name      string
		age       time.Duration
		open      []int
		loopback  []int
		primary   int32
		selection string
		stall     string
	}{
		{"the primary listens", 2 * time.Minute, []int{int(closedImagePort), int(process)}, nil, closedImagePort, appv1alpha1.HTTPSelectionFallback, ""},
		{"the port in PORT listens", 2 * time.Minute, []int{int(process)}, nil, process, appv1alpha1.HTTPSelectionFallback, ""},
		{"another port listens, during the scan", 2 * time.Minute, []int{int(other)}, nil, closedImagePort, "", "Ports are open on 0.0.0.0 (" + strconv.Itoa(int(other)) + ") but none answers HTTP yet"},
		{"another port listens, after the scan", webHTTPScanLength + time.Minute, []int{int(other)}, nil, other, appv1alpha1.HTTPSelectionFallback, ""},
		{"nothing listens, after the scan", webHTTPScanLength + time.Minute, nil, nil, closedImagePort, "", "No port answers HTTP yet"},
		{"only localhost listens, after the scan", webHTTPScanLength + time.Minute, nil, []int{int(process)}, closedImagePort, "", "ports are open on localhost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, app, dep := lateListenerFixture(t, tc.age, process, &cannedListeners{open: tc.open, loopback: tc.loopback})
			halt, stall := lateListenerPass(t, r, app, dep)
			network := app.Status.ImageNetwork
			if !halt || network.HTTPSelection != tc.selection || network.PrimaryPort != tc.primary {
				t.Fatalf("halt=%v network=%+v, want selection %q on %d", halt, network, tc.selection, tc.primary)
			}
			if tc.selection == "" {
				if !strings.Contains(stall, tc.stall) {
					t.Fatalf("stall = %q, want it to say %q", stall, tc.stall)
				}
				if halt, _ := lateListenerPass(t, r, app, dep); !halt || app.Status.ImageNetwork.HTTPSelection != "" {
					t.Fatalf("second pass: halt=%v network=%+v, want discovery still looking", halt, app.Status.ImageNetwork)
				}
				return
			}
			if !slices.Contains(network.Ports, tc.primary) {
				t.Fatalf("ports %v do not publish the fallback %d", network.Ports, tc.primary)
			}
			if want := "using fallback port " + strconv.Itoa(int(tc.primary)); !strings.Contains(stall, want) {
				t.Fatalf("stall = %q, want %q", stall, want)
			}
		})
	}
}

// t002: a fallback is not the next release's choice. A redeploy of the tag, or
// a restart or rollback of the digest, starts from the image's own ports and
// looks for its HTTP port again, held behind the serving release meanwhile,
// whether the fallback stayed on the declared port or moved to the one in
// PORT. The release that fell back keeps its choice through its own passes,
// and a choice discovery found is still kept by the next release.
func TestWebHTTPFallbackIsNotKeptByTheNextRelease(t *testing.T) {
	r := &AppReconciler{HTTPClient: imageConfigRegistry(t, `"3000/tcp":{}`)}
	for _, tc := range []struct {
		name      string
		selection string
		primary   int32
		keep      bool
	}{
		{"a fallback on the declared port", appv1alpha1.HTTPSelectionFallback, 3000, false},
		{"a fallback on PORT", appv1alpha1.HTTPSelectionFallback, appv1alpha1.DefaultPort, false},
		{"a detected port", appv1alpha1.HTTPSelectionDetected, appv1alpha1.DefaultPort, true},
	} {
		for _, restart := range []bool{false, true} {
			app := webImageApp(1)
			image, _, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image)
			if err != nil {
				t.Fatal(err)
			}
			if !chooseWebHTTPPort(app.Status.ImageNetwork, tc.primary, tc.selection) {
				t.Fatal("the fixture's port did not fit")
			}
			app.Status.ServingNetwork = app.Status.ImageNetwork.DeepCopy()
			app.Status.ActiveRevision = app.Status.ImageNetwork.Revision
			if _, _, err := r.resolveImageNetwork(t.Context(), app, image); err != nil {
				t.Fatal(err)
			}
			if got := app.Status.ImageNetwork; got.HTTPSelection != tc.selection || got.PrimaryPort != tc.primary {
				t.Fatalf("%s: its own release lost the choice: %+v", tc.name, got)
			}

			next := app.Spec.Image
			if restart {
				next = image
			}
			app.Status.ReleaseGeneration++
			if _, _, err := r.resolveImageNetwork(t.Context(), app, next); err != nil {
				t.Fatal(err)
			}
			network := app.Status.ImageNetwork
			if kept := network.HTTPSelection == tc.selection && network.PrimaryPort == tc.primary; kept != tc.keep {
				t.Fatalf("%s, next release from %s: kept the choice = %v, want %v: %+v", tc.name, next, kept, tc.keep, network)
			}
			if tc.keep {
				continue
			}
			if network.HTTPSelection != "" || network.PrimaryPort != 3000 || !slices.Equal(network.Ports, []int32{3000}) {
				t.Fatalf("%s, next release from %s = %+v, want discovery from the image's port 3000", tc.name, next, network)
			}
			if !webImageReleaseHeld(app) {
				t.Fatalf("%s, next release from %s takes traffic before its port is chosen", tc.name, next)
			}
		}
	}
}
