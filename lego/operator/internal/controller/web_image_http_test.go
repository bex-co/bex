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
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/healthprobe"
	"github.com/bex-co/bex/lego/operator/internal/portscan"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestWebImageHTTPSelectionUsesReadyCandidateAndIsSticky(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer server.Close()
	_, portText, _ := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	httpPort, _ := strconv.Atoi(portText)
	scanner := &cannedScanner{}
	r, app, dep := detectFixture(t, time.Minute, scanner, func(a *appv1alpha1.App, pod *corev1.Pod) {
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
		a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "image@sha256:1", Revision: "rev-1", PrimaryPort: 1, Ports: []int32{1, int32(httpPort)}}
		pod.Status.PodIP = "127.0.0.1"
		pod.Status.ContainerStatuses[0].Ready = true
	})
	waiting, message := r.selectWebImageHTTP(context.Background(), app, dep)
	if !waiting || app.Status.ImageNetwork.PrimaryPort != int32(httpPort) || app.Status.ImageNetwork.HTTPSelection != "http" || !strings.Contains(message, strconv.Itoa(httpPort)) {
		t.Fatalf("waiting=%v network=%+v message=%q", waiting, app.Status.ImageNetwork, message)
	}
	server.Close()
	r.Client = nil
	if waiting, _ := r.selectWebImageHTTP(t.Context(), app, dep); waiting {
		t.Fatal("resolved digest was scanned again after listener stopped")
	}
}

func TestWebImageWithoutEXPOSEUsesRuntimePortAndHonestStall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer server.Close()
	_, portText, _ := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	httpPort, _ := strconv.Atoi(portText)
	scanner := &httpDiscoveryScanner{open: []int{httpPort}}
	r, app, dep := detectFixture(t, time.Minute, scanner, func(a *appv1alpha1.App, pod *corev1.Pod) {
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
		a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "image", PrimaryPort: 1, Ports: []int32{1}, NoDeclaredPorts: true}
		pod.Status.PodIP = "127.0.0.1"
	})
	if hint := imagePortStallHint(app, 1); !strings.Contains(hint, "image declares no TCP ports") || strings.Contains(hint, "declared TCP ports (") {
		t.Fatalf("dishonest fallback hint: %s", hint)
	}
	r.selectWebImageHTTP(t.Context(), app, dep)
	if scanner.fullCalls != 1 || scanner.boundedCalls != 0 {
		t.Fatalf("HTTP discovery reused TCP-only early stop: full=%d bounded=%d", scanner.fullCalls, scanner.boundedCalls)
	}
	if ports := app.Status.ImageNetwork.Ports; len(ports) != 1 || ports[0] != int32(httpPort) {
		t.Fatalf("runtime detection kept invented port: %v", ports)
	}
}

// The fallback waits for the discovery window, then for a port to fall back
// to (w8-routine/m818): the primary once it listens, or any port while the
// pod's listeners cannot be read. A pod whose every listener was read and
// found none keeps looking.
func TestWebHTTPFallbackWaitsForStartupAndDoesNotChangePrivateOrExplicit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		age     time.Duration
		scanner portscan.Scanner
		want    string
	}{
		{"inside the window", time.Minute, &cannedScanner{open: []int{1}}, ""},
		{"the primary listens", 2 * time.Minute, &cannedScanner{open: []int{1}}, appv1alpha1.HTTPSelectionFallback},
		{"no listener source", 2 * time.Minute, nil, appv1alpha1.HTTPSelectionFallback},
		{"nothing listens", 2 * time.Minute, &cannedScanner{}, ""},
	} {
		r, app, dep := detectFixture(t, tc.age, tc.scanner, func(a *appv1alpha1.App, pod *corev1.Pod) {
			a.Spec.Type = appv1alpha1.TypeWebService
			a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
			a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "image", PrimaryPort: 1, Ports: []int32{1}}
			pod.Status.PodIP = "127.0.0.1"
		})
		r.selectWebImageHTTP(t.Context(), app, dep)
		if network := app.Status.ImageNetwork; network.HTTPSelection != tc.want || network.PrimaryPort != 1 {
			t.Errorf("%s: selection=%q primary=%d, want %q on 1", tc.name, network.HTTPSelection, network.PrimaryPort, tc.want)
		}
	}
	for _, spec := range []appv1alpha1.AppSpec{
		{Type: appv1alpha1.TypePrivateService, PortMode: appv1alpha1.PortModeImageV1},
		{Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageConfiguredV1},
	} {
		app := &appv1alpha1.App{Spec: spec, Status: appv1alpha1.AppStatus{ImageNetwork: &appv1alpha1.ImageNetworkStatus{}}}
		if webImageHTTPSelectionPending(app) {
			t.Fatalf("explicit/private network requires discovery: %+v", spec)
		}
	}
	app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1}, Status: appv1alpha1.AppStatus{EnvPort: 10000, ImageNetwork: &appv1alpha1.ImageNetworkStatus{}}}
	if webImageHTTPSelectionPending(app) {
		t.Fatal("PORT=10000 must override HTTP discovery")
	}
}

func TestWebHTTPRetainsServingDigestButNotNewImageOrRemovedPORT(t *testing.T) {
	app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1}, Status: appv1alpha1.AppStatus{ServingNetwork: &appv1alpha1.ImageNetworkStatus{Image: "image-a", ConfiguredPort: new(int32(0)), PrimaryPort: 15672, Ports: []int32{4369, 15672}, ProcessPort: 10000}}}
	candidate := &appv1alpha1.ImageNetworkStatus{Image: "image-a", PrimaryPort: 4369, Ports: []int32{4369, 15672}, ProcessPort: 10000}
	retainWebHTTPSelection(app, candidate, false)
	if candidate.PrimaryPort != 15672 || candidate.HTTPSelection != "retained" {
		t.Fatalf("known-unconfigured serving choice changed: %+v", candidate)
	}
	candidate = &appv1alpha1.ImageNetworkStatus{Image: "image-b", PrimaryPort: 4369}
	retainWebHTTPSelection(app, candidate, false)
	if candidate.HTTPSelection != "" {
		t.Fatal("new digest inherited old decision")
	}
	app.Status.ServingNetwork.HTTPSelection = "configured"
	candidate = &appv1alpha1.ImageNetworkStatus{Image: "image-a", PrimaryPort: 4369}
	retainWebHTTPSelection(app, candidate, false)
	if candidate.HTTPSelection != "" {
		t.Fatal("removed PORT retained configured choice")
	}
}

// w4/615: a listener chosen while the process had another PORT (a network
// resolved before w4/615 gave it the primary) is not carried into a release
// that gives it Render's 10000: a process listening on $PORT has moved, so the
// release discovers its HTTP port again. Its own release keeps it, and a
// legacy choice already on 10000 is still kept.
func TestWebHTTPChoiceMadeUnderAnotherPORTIsDiscoveredAgain(t *testing.T) {
	registry := imageConfigRegistry(t, `"3000/tcp":{}`)
	r := &AppReconciler{HTTPClient: registry}
	app := webImageApp(1)
	image, _, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image)
	if err != nil {
		t.Fatal(err)
	}
	if got := app.Status.ImageNetwork.ProcessPort; got != appv1alpha1.DefaultPort {
		t.Fatalf("a fresh web network's ProcessPort = %d, want 10000", got)
	}
	for name, tc := range map[string]struct {
		primary int32
		keep    bool
	}{"a legacy choice on 3000": {3000, false}, "a legacy choice on 10000": {10000, true}} {
		legacy := app.Status.ImageNetwork.DeepCopy()
		legacy.ProcessPort, legacy.HTTPSelection, legacy.PrimaryPort, legacy.Ports = 0, appv1alpha1.HTTPSelectionDetected, tc.primary, []int32{3000, tc.primary}
		app.Status.ImageNetwork, app.Status.ServingNetwork = legacy, legacy.DeepCopy()
		if got := processPort(app, int(tc.primary)); got != int(tc.primary) {
			t.Errorf("%s: its own release's PORT = %d, want the primary it started with", name, got)
		}
		if _, _, err := r.resolveImageNetwork(t.Context(), app, image); err != nil {
			t.Fatal(err)
		}
		if network := app.Status.ImageNetwork; network != legacy || network.HTTPSelection != appv1alpha1.HTTPSelectionDetected {
			t.Errorf("%s: its own release re-resolved: %+v", name, network)
		}
		app.Status.ReleaseGeneration++ // a new release of the same image
		if _, _, err := r.resolveImageNetwork(t.Context(), app, image); err != nil {
			t.Fatal(err)
		}
		network := app.Status.ImageNetwork
		if network.ProcessPort != appv1alpha1.DefaultPort {
			t.Errorf("%s: the next release's ProcessPort = %d, want 10000", name, network.ProcessPort)
		}
		if kept := network.HTTPSelection != ""; kept != tc.keep {
			t.Errorf("%s: next release kept the choice = %v, want %v: %+v", name, kept, tc.keep, network)
		}
	}
}

type httpDiscoveryScanner struct {
	open                    []int
	fullCalls, boundedCalls int
}

func (s *httpDiscoveryScanner) Scan(context.Context, string) ([]int, error) {
	s.fullCalls++
	return s.open, nil
}
func (s *httpDiscoveryScanner) ScanPorts(context.Context, string, []int) ([]int, error) {
	s.boundedCalls++
	return []int{1}, nil
}

func TestWebHTTPDecisionSurvivesSameDigestMetadataRefresh(t *testing.T) {
	previous := &appv1alpha1.ImageNetworkStatus{Image: "image-a", ConfiguredPort: new(int32(0)), HTTPSelection: "http", PrimaryPort: 15672, Ports: []int32{4369, 15672}, ProcessPort: 10000}
	app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1}, Status: appv1alpha1.AppStatus{ImageNetwork: previous}}
	candidate := &appv1alpha1.ImageNetworkStatus{Image: "image-a", PrimaryPort: 4369, Ports: []int32{4369, 15672}, Revision: "next", ProcessPort: 10000}
	retainWebHTTPSelection(app, candidate, false)
	if candidate.PrimaryPort != 15672 || candidate.HTTPSelection != "http" {
		t.Fatalf("same digest reselected its listener: %+v", candidate)
	}
	candidate.Ports[0] = 1
	if previous.Ports[0] != 4369 {
		t.Fatal("reused port set aliases previous release")
	}
}

func TestWebHTTPDiscoveryKeepsPriorServingEvidenceWithoutPromotingReadyCandidate(t *testing.T) {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 2}, Status: appv1alpha1.AppStatus{ActiveRevision: "rev-old"}}
	dep := progressDeadlineDep("web")
	dep.Status.Conditions = nil
	readyPod := func(name, revision string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{"app": "web", labelRevision: revision}}, Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}}}
	}
	old, candidate := readyPod("old", "rev-old"), readyPod("candidate", "rev-1")
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, old, candidate).WithStatusSubresource(app).Build()
	r := &AppReconciler{Client: cl}
	if _, err := r.reportWebHTTPSelection(t.Context(), app, dep, "candidate", "Detecting HTTP", 4369); err != nil {
		t.Fatal(err)
	}
	if app.Status.ActiveRevision != "rev-old" || app.Status.Phase != appv1alpha1.PhaseDeploying || !meta.IsStatusConditionTrue(app.Status.Conditions, appv1alpha1.ConditionServing) || meta.IsStatusConditionTrue(app.Status.Conditions, appv1alpha1.ConditionReady) {
		t.Fatalf("pending selection promoted or lost serving release: %+v", app.Status)
	}
}

// pairedHTTPListeners starts two loopback listeners and answers GET / with
// lowerAnswer on the lower port and a fast 404 on the higher one.
func pairedHTTPListeners(t *testing.T, lowerAnswer func(net.Conn)) (lower, higher int32) {
	t.Helper()
	ports := loopbackListeners(t, lowerAnswer, answer404)
	return ports[0], ports[1]
}

// answer404 is an HTTP listener's fast answer.
func answer404(conn net.Conn) { _, _ = io.WriteString(conn, "HTTP/1.1 404 Not Found\r\n") }

// loopbackListeners starts one loopback listener per answer, lowest port
// first, and answers each request on the i-th port with answers[i]; an answer
// that writes nothing closes the connection unanswered, as a listener that
// speaks another protocol does.
func loopbackListeners(t *testing.T, answers ...func(net.Conn)) []int32 {
	t.Helper()
	listeners := make([]net.Listener, len(answers))
	for i := range listeners {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners[i] = l
	}
	slices.SortFunc(listeners, func(a, b net.Listener) int {
		return a.Addr().(*net.TCPAddr).Port - b.Addr().(*net.TCPAddr).Port
	})
	var mu sync.Mutex
	active := make(map[net.Conn]struct{})
	var handlers, accepting sync.WaitGroup
	for i, l := range listeners {
		accepting.Go(func() {
			for {
				conn, err := l.Accept()
				if err != nil {
					return
				}
				mu.Lock()
				active[conn] = struct{}{}
				mu.Unlock()
				handlers.Go(func() {
					defer func() { _ = conn.Close(); mu.Lock(); delete(active, conn); mu.Unlock() }()
					_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
					if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
						return
					}
					answers[i](conn)
				})
			}
		})
	}
	t.Cleanup(func() {
		for _, l := range listeners {
			_ = l.Close()
		}
		accepting.Wait()
		mu.Lock()
		for conn := range active {
			_ = conn.Close()
		}
		mu.Unlock()
		handlers.Wait()
	})
	ports := make([]int32, len(listeners))
	for i, l := range listeners {
		ports[i] = int32(l.Addr().(*net.TCPAddr).Port)
	}
	return ports
}

// w8/m141 t007: RabbitMQ without PORT chose Prometheus 15692 when the
// management listener's cold first GET / on 15672 outlasted the per-port
// budget while 15692 answered a fast 404. Within the discovery window the
// slow lower port is retried rather than passed over; after the window a
// still-silent lower port no longer blocks the lowest answering one.
func TestWebHTTPWaitsForASlowLowerListenerBeforeCommittingAHigherOne(t *testing.T) {
	var cold atomic.Bool
	cold.Store(true)
	lower, higher := pairedHTTPListeners(t, func(conn net.Conn) {
		if cold.Swap(false) {
			time.Sleep(4 * time.Second) // beyond the per-port budget
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n")
	})
	web := func(image string, ports ...int32) func(*appv1alpha1.App, *corev1.Pod) {
		return func(a *appv1alpha1.App, pod *corev1.Pod) {
			a.Spec.Type = appv1alpha1.TypeWebService
			a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
			a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: image, PrimaryPort: ports[0], Ports: ports}
			pod.Status.PodIP = "127.0.0.1"
		}
	}
	// Port 1 is refused, like RabbitMQ's unbound declared ports.
	r, app, dep := detectFixture(t, time.Minute, &cannedScanner{}, web("rabbitmq@sha256:1", 1, lower, higher))
	waiting, message := r.selectWebImageHTTP(t.Context(), app, dep)
	if !waiting || app.Status.ImageNetwork.HTTPSelection != "" || app.Status.ImageNetwork.PrimaryPort != 1 || !strings.Contains(message, strconv.Itoa(int(lower))) {
		t.Fatalf("cold scan committed past the slow lower port: network=%+v message=%q", app.Status.ImageNetwork, message)
	}
	r.portScanned.Delete("http/" + app.Namespace + "/" + app.Name) // the next scan interval
	waiting, message = r.selectWebImageHTTP(t.Context(), app, dep)
	if !waiting || app.Status.ImageNetwork.HTTPSelection != appv1alpha1.HTTPSelectionDetected || app.Status.ImageNetwork.PrimaryPort != lower || !strings.Contains(message, "Detected HTTP on port "+strconv.Itoa(int(lower))) {
		t.Fatalf("warm scan network=%+v message=%q, want lower port %d", app.Status.ImageNetwork, message, lower)
	}

	silentLower, answering := pairedHTTPListeners(t, func(conn net.Conn) { _, _ = io.Copy(io.Discard, conn) })
	r, app, dep = detectFixture(t, 2*time.Minute, &cannedScanner{}, web("image@sha256:2", silentLower, answering))
	if _, message := r.selectWebImageHTTP(t.Context(), app, dep); app.Status.ImageNetwork.PrimaryPort != answering || app.Status.ImageNetwork.HTTPSelection != appv1alpha1.HTTPSelectionDetected {
		t.Fatalf("after the window a silent lower port blocked the HTTP choice: network=%+v message=%q", app.Status.ImageNetwork, message)
	}
}

// A candidate that crash-loops before discovery ever sees it Running is named
// as the crash, worded as on the configured-port path, not as "waiting for the
// container" until the deadline (w4/437). A merely starting container keeps
// the discovery hint.
func TestWebHTTPSelectionNamesCrashLoopBeforeDiscovery(t *testing.T) {
	const waiting = "Waiting for the container to start before detecting its HTTP port"
	pod := func(cs corev1.ContainerStatus) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "candidate", Namespace: "default", Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
			Status:     corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{cs}},
		}
	}
	for _, tc := range []struct {
		name         string
		status       corev1.ContainerStatus
		exit         *int32 // recorded with the reason (w3-routine/289)
		reason, text string
	}{
		{
			name: "crash loop",
			status: corev1.ContainerStatus{
				Name:                 appContainerName,
				State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: crashLoopBackOff}},
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1}},
			},
			exit:   new(int32(1)),
			reason: crashLoopBackOff,
			text:   "Container exited shortly after start and is restarting repeatedly (last exit code 1) — check the service logs for the crash output. If the crash is a port bind: the process must listen on $PORT (10000).",
		},
		{
			name:   "creating",
			status: corev1.ContainerStatus{Name: appContainerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: appv1alpha1.ReasonContainerCreating}}},
			reason: appv1alpha1.ReasonHTTPPortDiscovery,
			text:   waiting,
		},
		{
			name:   "running within grace",
			status: corev1.ContainerStatus{Name: appContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.Now()}}},
			reason: appv1alpha1.ReasonHTTPPortDiscovery,
			text:   waiting,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 2}, Status: appv1alpha1.AppStatus{ReleaseGeneration: 1}}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, pod(tc.status)).WithStatusSubresource(app).Build()
			r := &AppReconciler{Client: cl}
			if _, err := r.reportWebHTTPSelection(t.Context(), app, dep, "candidate", waiting, 10000); err != nil {
				t.Fatal(err)
			}
			ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
			if ready == nil || ready.Reason != tc.reason || ready.Message != tc.text || app.Status.Phase != appv1alpha1.PhaseDeploying {
				t.Fatalf("Ready = %+v, phase %q; want %s %q while deploying", ready, app.Status.Phase, tc.reason, tc.text)
			}
			if f := app.Status.RolloutFailure; (f == nil) != (tc.exit == nil) || f != nil && (f.ExitCode == nil || *f.ExitCode != *tc.exit) {
				t.Fatalf("rolloutFailure = %+v, want exit %v", f, tc.exit)
			}
		})
	}
}

type partialScanner struct{ open []int }

func (s *partialScanner) Scan(context.Context, string) ([]int, error) {
	return s.open, fmt.Errorf("%w: %w", portscan.ErrPartial, context.DeadlineExceeded)
}

// An image declares a port nothing listens on and the process serves HTTP on
// another (whoami on WHOAMI_PORT_NUMBER=3000). When closed ports drop probes
// the full sweep runs out of time, but what it found is still used (w9/072).
func TestWebImageHTTPUsesTheListenerAPartialScanFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer server.Close()
	_, portText, _ := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	httpPort, _ := strconv.Atoi(portText)
	r, app, dep := detectFixture(t, time.Minute, &partialScanner{open: []int{httpPort}}, func(a *appv1alpha1.App, pod *corev1.Pod) {
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
		// Port 1 stands in for the declared EXPOSE 80 that nothing serves.
		a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "image", PrimaryPort: 1, Ports: []int32{1}}
		pod.Status.PodIP = "127.0.0.1"
	})
	r.selectWebImageHTTP(t.Context(), app, dep)
	network := app.Status.ImageNetwork
	if network.PrimaryPort != int32(httpPort) || network.HTTPSelection != appv1alpha1.HTTPSelectionDetected {
		t.Fatalf("network = %+v, want the partial scan's HTTP listener %d detected", network, httpPort)
	}
}

// A disk service rolls with Recreate, so nothing serves while its candidate
// starts: the candidate's HTTP port is looked for once it is Ready, not 20 s
// after it started, and the pass that finds it is followed at once by the one
// that projects and promotes it (w6/162). A rolling candidate is too once its
// node's reader names the lowest port it listens on and that port answers
// HTTP (w22/m1175). A candidate not Ready yet, and a rolling one whose
// listeners cannot be read, keep waiting at the old cadence.
func TestWebHTTPRecreateCandidateIsProbedOnceReady(t *testing.T) {
	httpPort := int32(httpListenerPort(t))
	const waitingText = "Waiting for the container to start before detecting its HTTP port"
	for _, tc := range []struct {
		name      string
		strategy  appsv1.DeploymentStrategyType
		ready     bool
		reader    ListenerSource
		selection string
		requeue   time.Duration
	}{
		{"recreate, Ready", appsv1.RecreateDeploymentStrategyType, true, nil, appv1alpha1.HTTPSelectionDetected, webHTTPChosenRequeue},
		{"recreate, starting", appsv1.RecreateDeploymentStrategyType, false, nil, "", 5 * time.Second},
		{"rolling, Ready, its only listener answers HTTP", appsv1.RollingUpdateDeploymentStrategyType, true, &cannedListeners{open: []int{int(httpPort)}}, appv1alpha1.HTTPSelectionDetected, webHTTPChosenRequeue},
		{"rolling, starting", appsv1.RollingUpdateDeploymentStrategyType, false, &cannedListeners{open: []int{int(httpPort)}}, "", 5 * time.Second},
		{"rolling, Ready, no reader", appsv1.RollingUpdateDeploymentStrategyType, true, nil, "", 5 * time.Second},
		{"rolling, Ready, its node runs no reader", appsv1.RollingUpdateDeploymentStrategyType, true, &cannedListeners{err: errNoListenerReader}, "", 5 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1, Image: "traefik/whoami:v1.10.3"},
				Status: appv1alpha1.AppStatus{
					ActiveRevision: "rev-0",
					ServingNetwork: &appv1alpha1.ImageNetworkStatus{Image: "traefik/whoami@sha256:2", Revision: "rev-0", PrimaryPort: httpPort, Ports: []int32{httpPort}, HTTPSelection: appv1alpha1.HTTPSelectionDetected},
					ImageNetwork:   &appv1alpha1.ImageNetworkStatus{Image: "traefik/whoami@sha256:3", Revision: "rev-1", PrimaryPort: httpPort, Ports: []int32{httpPort}},
				},
			}
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "web-1", Namespace: "default", Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName}}},
				Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "127.0.0.1", ContainerStatuses: []corev1.ContainerStatus{{
					Name: appContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(time.Now().Add(-time.Second))}},
				}}},
			}
			if tc.ready {
				pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
			}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			dep.Spec.Strategy.Type = tc.strategy
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, pod).WithStatusSubresource(app).Build()
			r := &AppReconciler{Client: cl, PortScanner: &cannedScanner{}, Listeners: tc.reader}
			res, halt, err := r.reportDeploymentStarting(t.Context(), app, dep, app.Spec.Image, int(httpPort), true)
			if err != nil || !halt {
				t.Fatalf("halt=%v err=%v, want the pass to stop at HTTP selection", halt, err)
			}
			ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
			want := waitingText
			if tc.selection != "" {
				want = "Detected HTTP on port " + strconv.Itoa(int(httpPort))
			}
			if got := app.Status.ImageNetwork.HTTPSelection; got != tc.selection || ready == nil || !strings.HasPrefix(ready.Message, want) {
				t.Fatalf("selection=%q Ready=%+v, want selection %q and a message starting %q", got, ready, tc.selection, want)
			}
			if res.RequeueAfter != tc.requeue {
				t.Fatalf("requeue after %s, want %s", res.RequeueAfter, tc.requeue)
			}
		})
	}
}

// The pass that starts a rollout reports it, and no later one takes back what
// Ready has said of it since (w3-routine/371): bex-api reads Ready between two
// writes of a pass, and a diagnosis gone for a moment ended the port scan its
// deploy log narrates. Nor does a setting saved during the rollout.
func TestDeploymentStartingLeavesARolloutsDiagnosis(t *testing.T) {
	const stall = "No open port was detected on the instance"
	for _, tc := range []struct {
		name     string
		phase    appv1alpha1.AppPhase
		observed int64 // the generation Ready was written for
		reason   string
	}{
		{"its image was just built", appv1alpha1.PhaseBuilding, 3, "Deploying"},
		{"it is stalled", appv1alpha1.PhaseDeploying, 3, reasonHealthCheckFailing},
		{"it is stalled and a setting was saved", appv1alpha1.PhaseDeploying, 2, reasonHealthCheckFailing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Port: 3000, Image: "nginx:1"},
				Status: appv1alpha1.AppStatus{Phase: tc.phase, Conditions: []metav1.Condition{{
					Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reasonHealthCheckFailing, Message: stall, ObservedGeneration: tc.observed,
				}}},
			}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app).WithStatusSubresource(app).Build()
			if _, halt, err := (&AppReconciler{Client: cl}).reportDeploymentStarting(t.Context(), app, dep, app.Spec.Image, 3000, true); halt || err != nil {
				t.Fatalf("halt=%v err=%v, want the pass to go on", halt, err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady); stored.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Reason != tc.reason {
				t.Fatalf("stored phase %s, Ready %+v, want Deploying with reason %s", stored.Status.Phase, ready, tc.reason)
			}
		})
	}
}

// A rolling candidate is served at Ready only on the port the scan after the
// grace would choose, and only when that port is the lowest it listens on
// (w22/m1175). An image shaped like RabbitMQ keeps the grace: epmd's binary
// listener opens first, so its HTTP port is chosen after the grace, whether it
// already answers at Ready or opens later (w8/m141). So does an image whose
// lowest listener answers HTTP while a higher declared port does too, which
// the scan after the grace picks. A candidate is looked at once, a node
// without a reader is never swept for it, and a configured port is not
// looked for at all.
func TestWebHTTPRollingCandidateKeepsTheGraceUnlessItsLowestListenerAnswersHTTP(t *testing.T) {
	var opened atomic.Bool
	closes := func(net.Conn) {} // a binary protocol drops the request unanswered
	late := func(conn net.Conn) {
		if opened.Load() {
			answer404(conn)
		}
	}
	ports := loopbackListeners(t, closes, late, answer404)
	epmd, management, other := ports[0], ports[1], ports[2]
	waiting := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHTTPPortWaiting)
	detected := func(port int32) string {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHTTPPortDetected, portParam(port))
	}
	fixture := func(t *testing.T, started time.Duration, reader *cannedListeners, network appv1alpha1.ImageNetworkStatus) (*AppReconciler, *appv1alpha1.App, *appsv1.Deployment, *cannedScanner) {
		t.Helper()
		scanner := &cannedScanner{}
		r, app, dep := detectFixture(t, started, scanner, func(a *appv1alpha1.App, pod *corev1.Pod) {
			a.Spec.Type = appv1alpha1.TypeWebService
			a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
			a.Status.ImageNetwork = &network
			pod.UID = "pod-1"
			pod.Status.PodIP = "127.0.0.1"
			pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
		})
		r.Listeners = reader
		return r, app, dep, scanner
	}
	declared := func(ports ...int32) appv1alpha1.ImageNetworkStatus {
		return appv1alpha1.ImageNetworkStatus{Image: "image@sha256:1", PrimaryPort: ports[0], Ports: ports}
	}
	expect := func(t *testing.T, r *AppReconciler, app *appv1alpha1.App, dep *appsv1.Deployment, selection string, primary int32, message string) {
		t.Helper()
		waiting, got := r.selectWebImageHTTP(t.Context(), app, dep)
		if network := app.Status.ImageNetwork; !waiting || network.HTTPSelection != selection || network.PrimaryPort != primary || got != message {
			t.Fatalf("selection=%q primary=%d message=%q, want %q on %d with %q", network.HTTPSelection, network.PrimaryPort, got, selection, primary, message)
		}
	}

	t.Run("the HTTP port opens after a binary one", func(t *testing.T) {
		opened.Store(false)
		reader := &cannedListeners{open: []int{int(epmd)}}
		r, app, dep, _ := fixture(t, time.Second, reader, declared(epmd, management))
		expect(t, r, app, dep, "", epmd, waiting)
		expect(t, r, app, dep, "", epmd, waiting)
		if n := reader.calls.Load(); n != 1 {
			t.Fatalf("the candidate's listeners were read %d times inside the grace, want once", n)
		}
		// Another candidate of the same release is looked at once too.
		var pod corev1.Pod
		if err := r.Get(t.Context(), client.ObjectKey{Namespace: dep.Namespace, Name: "web-1"}, &pod); err != nil {
			t.Fatal(err)
		}
		pod.UID = "pod-2"
		if err := r.Update(t.Context(), &pod); err != nil {
			t.Fatal(err)
		}
		expect(t, r, app, dep, "", epmd, waiting)
		if n := reader.calls.Load(); n != 2 {
			t.Fatalf("a new candidate's listeners were read %d times in all, want 2", n)
		}

		opened.Store(true)
		r, app, dep, _ = fixture(t, time.Minute, &cannedListeners{open: []int{int(epmd), int(management)}}, declared(epmd, management))
		expect(t, r, app, dep, appv1alpha1.HTTPSelectionDetected, management, detected(management))
	})

	t.Run("a binary port below one that already answers HTTP", func(t *testing.T) {
		reader := &cannedListeners{open: []int{int(epmd), int(other)}}
		r, app, dep, _ := fixture(t, time.Second, reader, declared(epmd, other))
		expect(t, r, app, dep, "", epmd, waiting)
		r, app, dep, _ = fixture(t, time.Minute, reader, declared(epmd, other))
		expect(t, r, app, dep, appv1alpha1.HTTPSelectionDetected, other, detected(other))
	})

	t.Run("a lower HTTP listener the image does not declare", func(t *testing.T) {
		opened.Store(true)
		reader := &cannedListeners{open: []int{int(management), int(other)}}
		r, app, dep, _ := fixture(t, time.Second, reader, declared(other))
		expect(t, r, app, dep, "", other, waiting)
		r, app, dep, _ = fixture(t, time.Minute, reader, declared(other))
		expect(t, r, app, dep, appv1alpha1.HTTPSelectionDetected, other, detected(other))
	})

	t.Run("an image that declares no port", func(t *testing.T) {
		// Port 1 stands in for the PORT nothing listens on.
		network := appv1alpha1.ImageNetworkStatus{Image: "image@sha256:1", PrimaryPort: 1, Ports: []int32{1}, NoDeclaredPorts: true}
		r, app, dep, scanner := fixture(t, time.Second, &cannedListeners{open: []int{int(other)}}, network)
		expect(t, r, app, dep, appv1alpha1.HTTPSelectionDetected, other, detected(other))
		if ports := app.Status.ImageNetwork.Ports; !slices.Equal(ports, []int32{other}) || scanner.calls != 0 {
			t.Fatalf("ports = %v after %d sweeps, want only the listener found, read from the node's reader", ports, scanner.calls)
		}
	})

	t.Run("a node without a reader", func(t *testing.T) {
		r, app, dep, scanner := fixture(t, time.Second, &cannedListeners{err: errNoListenerReader}, declared(other))
		expect(t, r, app, dep, "", other, waiting)
		if scanner.calls != 0 {
			t.Fatalf("the candidate was swept %d times inside the grace, want none", scanner.calls)
		}
	})

	t.Run("a configured port", func(t *testing.T) {
		reader := &cannedListeners{open: []int{int(other)}}
		r, app, dep, _ := fixture(t, time.Second, reader, declared(other))
		app.Spec.PortMode = appv1alpha1.PortModeWebImageConfiguredV1
		if waiting, message := r.selectWebImageHTTP(t.Context(), app, dep); waiting || message != "" || reader.calls.Load() != 0 {
			t.Fatalf("waiting=%v message=%q after %d reads, want no detection for a configured port", waiting, message, reader.calls.Load())
		}
	})
}

// w22/m1236: RabbitMQ's shape with a Health Check Path, epmd's and AMQP's
// binary listeners below the management port, passes its check on the
// management port while that port is discovered, so its candidate is Ready.
// The look at Ready still declines it, epmd being the lowest listener
// (w8/m141), the scan after the grace picks the management port, and the
// template projected before the choice is the one after it.
func TestRabbitMQShapeWithAPathIsCheckedOnItsManagementPortAndKeepsTheGrace(t *testing.T) {
	healthy := func(conn net.Conn) { _, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n") }
	amqp := func(conn net.Conn) { _, _ = io.WriteString(conn, "AMQP\x00\x00\x09\x01") }
	ports := loopbackListeners(t, func(net.Conn) {}, amqp, healthy)
	epmd, broker, management := ports[0], ports[1], ports[2]
	network := func() *appv1alpha1.ImageNetworkStatus {
		return &appv1alpha1.ImageNetworkStatus{Image: "rabbitmq@sha256:1", PrimaryPort: epmd, Ports: []int32{epmd, broker, management}}
	}

	app := webImageApp(1)
	app.Spec.HealthCheckPath = "/health"
	app.Status.ImageNetwork = network()
	p := execParams()
	dep := project(app, p)
	declared := discoveryCheckOf(t, appContainerOf(t, dep), "/health")
	if !slices.Equal(declared, []int32{epmd, broker, management}) {
		t.Fatalf("declared = %v, want the image's three ports", declared)
	}
	stored := dep.Spec.Template.DeepCopy()
	asInts := func(ports []int32) []int {
		out := make([]int, len(ports))
		for i, port := range ports {
			out[i] = int(port)
		}
		return out
	}
	reserved := asInts(appv1alpha1.ReservedImagePorts())
	if err := healthprobe.CheckPorts(t.Context(), "127.0.0.1", asInts(declared), nil, reserved, "/health", "", 2*time.Second); err != nil {
		t.Fatalf("the candidate's check: %v, want it to pass on the management port", err)
	}

	reader := &cannedListeners{open: asInts(ports)}
	look := func(started time.Duration) *appv1alpha1.ImageNetworkStatus {
		r, candidate, deployment := detectFixture(t, started, &cannedScanner{}, func(a *appv1alpha1.App, pod *corev1.Pod) {
			a.Spec.Type, a.Spec.PortMode, a.Spec.HealthCheckPath = appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1, "/health"
			a.Status.ImageNetwork = network()
			pod.UID, pod.Status.PodIP = "pod-1", "127.0.0.1"
			pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
		})
		r.Listeners = reader
		r.selectWebImageHTTP(t.Context(), candidate, deployment)
		return candidate.Status.ImageNetwork
	}
	if got := look(time.Second); got.HTTPSelection != "" {
		t.Fatalf("at Ready: selection %q on %d, want the grace kept below epmd", got.HTTPSelection, got.PrimaryPort)
	}
	chosen := look(time.Minute)
	if chosen.HTTPSelection != appv1alpha1.HTTPSelectionDetected || chosen.PrimaryPort != management {
		t.Fatalf("after the grace: selection %q on %d, want the management port %d", chosen.HTTPSelection, chosen.PrimaryPort, management)
	}

	app.Status.ImageNetwork = chosen
	applyDeploymentSpec(dep, app, p)
	if !apiequality.Semantic.DeepEqual(dep.Spec.Template, *stored) {
		t.Fatalf("choosing the management port changed the template:\n%+v", appContainerOf(t, dep))
	}
}

// w22/m1236: when the look at Ready declines a candidate and leaves its port
// to the grace, it says why, naming the ports where there are any, and the
// operator logs that once per pod, however many passes see the candidate. A
// candidate not Ready yet, or one already looked at, is no decline, and one
// chosen at Ready logs only the line naming its port.
func TestTheLookAtReadyLogsWhyItDeclined(t *testing.T) {
	closes := func(net.Conn) {}
	silent := func(conn net.Conn) { _, _ = conn.Read(make([]byte, 1)) }
	ports := loopbackListeners(t, closes, silent, answer404)
	binary, quiet, web := ports[0], ports[1], ports[2]
	candidate := func(ip string) (*appv1alpha1.App, *corev1.Pod) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1},
			Status:     appv1alpha1.AppStatus{ImageNetwork: &appv1alpha1.ImageNetworkStatus{Image: "image@sha256:1", PrimaryPort: web, Ports: []int32{web}}},
		}
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "web-1", Namespace: "tea-a", UID: "pod-1"},
			Status:     corev1.PodStatus{PodIP: ip, Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}},
		}
		return app, pod
	}
	for _, tc := range []struct {
		name    string
		reader  ListenerSource
		ip      string
		declare []int32
		port    int32
		decline string
		detail  []any
	}{
		{"no listener reader", nil, "127.0.0.1", nil, 0, declineNoReader, nil},
		{"the reader's error", &cannedListeners{err: errors.New("connection reset")}, "127.0.0.1", nil, 0, declineReadFailed,
			[]any{"error", "reading listeners on node : connection reset"}},
		{"only reserved listeners", &cannedListeners{open: []int{18012, 19099}}, "127.0.0.1", nil, 0, declineNoCandidate, nil},
		{"the probe's error", &cannedListeners{open: []int{int(web)}}, "pod-ip", nil, 0, declineProbeFailed,
			[]any{"error", "httpport: a numeric pod IP is required"}},
		{"no listener answers HTTP", &cannedListeners{open: []int{int(binary)}}, "127.0.0.1", []int32{binary}, 0, declineNoHTTP, nil},
		{"a lower listener", &cannedListeners{open: []int{int(binary), int(web)}}, "127.0.0.1", nil, 0, declineLowerPort,
			[]any{"lowest", binary, "found", web}},
		{"a port that has not answered", &cannedListeners{open: []int{int(quiet), int(web)}}, "127.0.0.1", []int32{quiet, web}, 0, declineNotAnswering,
			[]any{"unanswered", quiet}},
		{"its lowest listener answers HTTP", &cannedListeners{open: []int{int(web)}}, "127.0.0.1", nil, web, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, pod := candidate(tc.ip)
			if tc.declare != nil {
				app.Status.ImageNetwork.Ports = tc.declare
			}
			r := &AppReconciler{}
			if tc.reader != nil {
				r.Listeners = tc.reader
			}
			look := r.lookAtReady(t.Context(), app, pod)
			if look.port != tc.port || look.decline != tc.decline || !slices.Equal(look.detail, tc.detail) {
				t.Fatalf("look = %+v, want port %d declined %q with %v", look, tc.port, tc.decline, tc.detail)
			}
			if again := r.lookAtReady(t.Context(), app, pod); again.port != 0 || again.decline != "" {
				t.Fatalf("a second look at the same pod = %+v, want none", again)
			}

			var log capturedLog
			ctx := log.into(t.Context())
			r = &AppReconciler{}
			if tc.reader != nil {
				r.Listeners = tc.reader
			}
			for range 3 {
				r.httpPortAtReady(ctx, app, pod)
			}
			lines := strings.Count(log.String(), "HTTP port left to the startup grace")
			if want := min(len(tc.decline), 1); lines != want || tc.decline != "" && !strings.Contains(log.String(), `"decline"="`+tc.decline+`"`) {
				t.Fatalf("logged %q, want %d line naming %q", log.String(), want, tc.decline)
			}
		})
	}

	t.Run("a candidate not Ready yet", func(t *testing.T) {
		app, pod := candidate("127.0.0.1")
		pod.Status.Conditions = nil
		var log capturedLog
		if port := (&AppReconciler{}).httpPortAtReady(log.into(t.Context()), app, pod); port != 0 || log.String() != "" {
			t.Fatalf("port %d, logged %q; want nothing", port, log.String())
		}
	})

	t.Run("a candidate chosen at Ready", func(t *testing.T) {
		r, app, dep := detectFixture(t, time.Second, &cannedScanner{}, func(a *appv1alpha1.App, pod *corev1.Pod) {
			a.Spec.Type, a.Spec.PortMode = appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1
			a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "image@sha256:1", PrimaryPort: web, Ports: []int32{web}}
			pod.UID, pod.Status.PodIP = "pod-1", "127.0.0.1"
			pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
		})
		r.Listeners = &cannedListeners{open: []int{int(web)}}
		var log capturedLog
		r.selectWebImageHTTP(log.into(t.Context()), app, dep)
		want := `"msg"="Detected HTTP on port ` + strconv.Itoa(int(web)) + `; serving it"`
		if len(log.lines) != 1 || !strings.Contains(log.lines[0], want) {
			t.Fatalf("logged %q, want the one line %s", log.String(), want)
		}
	})
}
