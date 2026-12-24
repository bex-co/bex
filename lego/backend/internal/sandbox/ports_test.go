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

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// exposedSet is the store's exposed set: "<sandbox>:<port>" -> workspace,
// and the sandboxes and workspaces an operator holds.
type exposedSet struct {
	mu    sync.Mutex
	ports map[string]string
	held  map[string]bool // sandbox id or workspace id
}

func newExposedSet() *exposedSet {
	return &exposedSet{ports: map[string]string{}, held: map[string]bool{}}
}

func portKey(sandboxID string, port int) string { return sandboxID + ":" + strconv.Itoa(port) }

func (e *exposedSet) ExposedSandboxPort(_ context.Context, sandboxID string, port int) (store.ExposedSandboxPort, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ws, ok := e.ports[portKey(sandboxID, port)]; ok {
		return store.ExposedSandboxPort{Workspace: ws, Held: e.held[ws] || e.held[sandboxID]}, nil
	}
	return store.ExposedSandboxPort{}, store.ErrNotFound
}

func (e *exposedSet) SandboxExposedPorts(_ context.Context, workspaceID, sandboxID string) ([]int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.set(workspaceID, sandboxID), nil
}

// set is the sandbox's ports, lowest first; e.mu is held.
func (e *exposedSet) set(workspaceID, sandboxID string) []int {
	ports := []int{}
	for key, ws := range e.ports {
		id, port, _ := strings.Cut(key, ":")
		if id == sandboxID && ws == workspaceID {
			n, _ := strconv.Atoi(port)
			ports = append(ports, n)
		}
	}
	slices.Sort(ports)
	return ports
}

func (e *exposedSet) ExposeSandboxPort(_ context.Context, workspaceID, sandboxID string, port, limit int) (int, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	set := e.set(workspaceID, sandboxID)
	if slices.Contains(set, port) {
		return len(set), false, nil
	}
	if len(set) >= limit {
		return len(set), true, nil
	}
	e.ports[portKey(sandboxID, port)] = workspaceID
	return len(set) + 1, false, nil
}

func (e *exposedSet) HideSandboxPort(_ context.Context, workspaceID, sandboxID string, port int) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ports[portKey(sandboxID, port)] != workspaceID {
		return false, nil
	}
	delete(e.ports, portKey(sandboxID, port))
	return true, nil
}

func (e *exposedSet) DropSandboxExposedPorts(_ context.Context, workspaceID, sandboxID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, port := range e.set(workspaceID, sandboxID) {
		delete(e.ports, portKey(sandboxID, port))
	}
	return nil
}

func (e *exposedSet) hold(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held[id] = true
}

// untouchedActivity fails a test that records activity: a public URL request
// must never move a sandbox's idle deadline.
type untouchedActivity struct{ t *testing.T }

func (a untouchedActivity) TouchSandboxActivity(context.Context, string, string, time.Time) (*time.Time, error) {
	a.t.Error("a port resolve recorded sandbox activity")
	return nil, nil
}
func (a untouchedActivity) ClaimSandboxIdleSuspend(context.Context, string, string, time.Time, time.Time, time.Time, time.Time) (bool, error) {
	return false, nil
}
func (a untouchedActivity) ClearSandboxSuspendClaim(context.Context, string, string) error {
	return nil
}
func (a untouchedActivity) PruneSandboxActivity(context.Context, string, []string) error { return nil }

const (
	portsWS    = "tea-d4mvfo6vpot3h9ff1aaa"
	portsSbx   = "sbx-d4mvfo6vpot3h9ff1bbb"
	portsAgent = "sbx-d4mvfo6vpot3h9ff1ccc"
	portsOther = "sbx-d4mvfo6vpot3h9ff1ddd"
)

type portsFixture struct {
	svc   *Service
	mu    sync.Mutex
	state map[string]string // public id -> OpenSandbox state
	posts []string          // every non-GET OpenSandbox call (a resume would be one)
}

func (f *portsFixture) setState(id, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state[id] = state
}

func portPod(name, sandboxID, ip string, ready bool, extra map[string]string) *corev1.Pod {
	labels := map[string]string{metadataPublicID: sandboxID, metadataRegime: metadataSandboxRegime}
	for k, v := range extra {
		labels[k] = v
	}
	readiness := corev1.ConditionFalse
	if ready {
		readiness = corev1.ConditionTrue
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: store.SandboxNamespace(portsWS), Labels: labels},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: ip,
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: readiness}}},
	}
}

// newPortsFixture serves one workspace whose sandbox exposes 8080, 6080 and
// 44772, execd's port in a pod created before w22/m957, an agent session's
// sandbox that claims a port, and a sandbox of another workspace that an
// exposed row wrongly names.
func newPortsFixture(t *testing.T, pods ...client.Object) *portsFixture {
	t.Helper()
	f := &portsFixture{state: map[string]string{portsSbx: "Running", portsAgent: "Running", portsOther: "Running"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			f.mu.Lock()
			f.posts = append(f.posts, r.Method+" "+r.URL.Path)
			f.mu.Unlock()
			http.Error(w, "no", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get(tenantKeyHeader) != "key-"+portsWS || r.URL.Path != "/sandboxes" {
			http.NotFound(w, r)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var rows []osSandbox
		for id, state := range f.state {
			row := osSandbox{ID: "os-" + id, Metadata: map[string]string{
				metadataOwner: "usr-a", metadataWorkspace: portsWS, metadataRegime: metadataSandboxRegime,
				metadataNetworkPolicy: string(NetworkPolicyDenyAll), metadataPublicID: id,
			}}
			switch id {
			case portsAgent:
				row.Metadata[agentsession.LabelSession] = "ags-a"
			case portsOther:
				row.Metadata[metadataWorkspace] = "tea-d4mvfo6vpot3h9ff1eee"
			}
			row.Status.State = state
			rows = append(rows, row)
		}
		_ = json.NewEncoder(w).Encode(rows)
	}))
	t.Cleanup(srv.Close)
	f.svc = &Service{
		Base:   &core.Base{Namespace: "default"},
		Client: NewClient(srv.URL),
		Keys:   &byIDKeys{keys: map[string]string{portsWS: "key-" + portsWS}},
		ExposedPorts: &exposedSet{ports: map[string]string{
			portsSbx + ":8080": portsWS, portsSbx + ":6080": portsWS,
			portsSbx + ":" + strconv.Itoa(sandboxhost.ExecdPort): portsWS,
			portsAgent + ":8080": portsWS, portsOther + ":8080": portsWS,
		}, held: map[string]bool{}},
		Pods:     podReader(t, pods...),
		Activity: untouchedActivity{t},
	}
	return f
}

// podReader supplies a fake Kubernetes client seeded with pods or quotas.
func podReader(t *testing.T, pods ...client.Object) client.WithWatch {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(pods...).Build()
}

func resolveOverHTTP(t *testing.T, svc *Service, sandboxID string, port int) (int, sandboxhost.Target) {
	t.Helper()
	return askOverHTTP(t, svc, sandboxhost.ResolvePath(sandboxID, port))
}

// wakeOverHTTP is the resolve a request to the port asks, which may wake a
// suspended sandbox (w8-routine/m990).
func wakeOverHTTP(t *testing.T, svc *Service, sandboxID string, port int) (int, sandboxhost.Target) {
	t.Helper()
	return askOverHTTP(t, svc, sandboxhost.WakePath(sandboxID, port))
}

func askOverHTTP(t *testing.T, svc *Service, path string) (int, sandboxhost.Target) {
	t.Helper()
	rec := httptest.NewRecorder()
	svc.PortResolveHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var target sandboxhost.Target
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &target); err != nil {
			t.Fatalf("resolve body %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, target
}

// A running sandbox's exposed port resolves to its ready pod, over the verb
// the edge calls, and the resolve neither records activity nor resumes,
// whether a request asked it or the edge's watch: "Requests to a running
// sandbox's public URLs do not reset its idle timeout."
func TestResolvePortServesARunningSandboxsReadyPod(t *testing.T) {
	f := newPortsFixture(t,
		portPod("os-sbx-0", portsSbx, "10.0.0.7", true, nil),
		portPod("os-other-0", portsOther, "10.0.0.9", true, nil))
	for _, ask := range []func(*testing.T, *Service, string, int) (int, sandboxhost.Target){resolveOverHTTP, wakeOverHTTP} {
		for _, port := range []int{8080, 6080} {
			code, target := ask(t, f.svc, portsSbx, port)
			if code != http.StatusOK || !target.Serves() || target.PodIP != "10.0.0.7" || target.Workspace != portsWS ||
				target.Namespace != store.SandboxNamespace(portsWS) {
				t.Fatalf("port %d = %d %+v, want the ready pod of %s", port, code, target, portsWS)
			}
		}
	}
	if len(f.posts) != 0 {
		t.Fatalf("a resolve wrote to OpenSandbox: %v", f.posts)
	}
}

// Every host that serves nothing is one 404: a port not in the set, an
// unknown sandbox, an agent session's sandbox, a sandbox whose workspace is
// not the set's, and a host that is not a sandbox port at all.
func TestResolvePortNotFoundCases(t *testing.T) {
	f := newPortsFixture(t, portPod("os-sbx-0", portsSbx, "10.0.0.7", true, nil))
	for _, tc := range []struct {
		name    string
		sandbox string
		port    int
	}{
		{"port not exposed", portsSbx, 3000},
		{"unknown sandbox", "sbx-d4mvfo6vpot3h9ff1fff", 8080},
		{"agent session", portsAgent, 8080},
		{"another workspace", portsOther, 8080},
		{"port out of range", portsSbx, 65536},
		{"not an sbx id", "sbg-d4mvfo6vpot3h9ff1bbb", 8080},
	} {
		for _, wake := range []bool{false, true} {
			if _, err := f.svc.resolvePort(context.Background(), tc.sandbox, tc.port, wake); !errors.Is(err, errPortNotExposed) {
				t.Errorf("%s (wake %v): err = %v, want errPortNotExposed", tc.name, wake, err)
			}
		}
		if code, _ := resolveOverHTTP(t, f.svc, tc.sandbox, tc.port); code != http.StatusNotFound {
			t.Errorf("%s: verb answered %d, want 404", tc.name, code)
		}
		if code, _ := wakeOverHTTP(t, f.svc, tc.sandbox, tc.port); code != http.StatusNotFound {
			t.Errorf("%s: the wake verb answered %d, want 404", tc.name, code)
		}
	}
	rec := httptest.NewRecorder()
	f.svc.PortResolveHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/sandbox-ports/"+portsSbx+"/http", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("a non-numeric port answered %d", rec.Code)
	}
}

// 44772 is served from a pod that runs no execd (w22/m957): one the BatchSandbox
// template marked. A pod without the mark was created before then, or resumed
// from such a sandbox's template, and may still run execd there, so the edge
// is told nothing listens and never gets its address for 44772; its other
// ports serve as before. The answer travels over the verb the edge calls.
func TestResolvePortServes44772OnlyFromAPodWithoutExecd(t *testing.T) {
	for name, tc := range map[string]struct {
		labels map[string]string
		serves bool
	}{
		"marked":         {map[string]string{sandboxhost.ExecdLabel: sandboxhost.ExecdNone}, true},
		"unmarked":       {nil, false},
		"another value":  {map[string]string{sandboxhost.ExecdLabel: "true"}, false},
		"an empty value": {map[string]string{sandboxhost.ExecdLabel: ""}, false},
	} {
		f := newPortsFixture(t, portPod("os-sbx-0", portsSbx, "10.0.0.7", true, tc.labels))
		code, target := resolveOverHTTP(t, f.svc, portsSbx, sandboxhost.ExecdPort)
		if code != http.StatusOK || target.Status != string(StatusRunning) || target.Workspace != portsWS {
			t.Fatalf("%s: 44772 = %d %+v, want the running sandbox", name, code, target)
		}
		if tc.serves && (!target.Serves() || target.PodIP != "10.0.0.7" || target.NoListener) {
			t.Errorf("%s: 44772 = %+v, want the pod's address", name, target)
		}
		if !tc.serves && (target.Serves() || target.PodIP != "" || !target.NoListener) {
			t.Errorf("%s: 44772 = %+v, want no listener and no address", name, target)
		}
		if _, target := resolveOverHTTP(t, f.svc, portsSbx, 8080); !target.Serves() || target.PodIP != "10.0.0.7" || target.NoListener {
			t.Errorf("%s: 8080 = %+v, want the pod's address", name, target)
		}
	}
}

// A resume recreates a sandbox's pod from the template the sandbox was created
// with (OpenSandbox's continueResume swaps only the images), so a sandbox
// created before w22/m957 runs execd after every resume and one created since
// never does. While the suspend's pod is still ending beside the resumed one,
// 44772 follows the resumed pod, the one the edge is sent to: its label alone
// decides, never the ending pod's.
func TestResolvePort44772FollowsThePodAResumeStarted(t *testing.T) {
	marked := map[string]string{sandboxhost.ExecdLabel: sandboxhost.ExecdNone}
	for name, tc := range map[string]struct {
		suspended, resumed map[string]string
		serves             bool
	}{
		"created before w22/m957":     {nil, nil, false},
		"created since w22/m957":      {marked, marked, true},
		"only the ending pod marked":  {marked, nil, false},
		"only the resumed pod marked": {nil, marked, true},
	} {
		// The ending pod sorts first, so a check that read any pod but the
		// serving one would decide by it.
		ending := portPod("os-sbx-0", portsSbx, "10.0.0.7", true, tc.suspended)
		now := metav1.Now()
		ending.DeletionTimestamp, ending.Finalizers = &now, []string{"test"}
		f := newPortsFixture(t, ending, portPod("os-sbx-1", portsSbx, "10.0.0.8", true, tc.resumed))
		_, target := resolveOverHTTP(t, f.svc, portsSbx, sandboxhost.ExecdPort)
		if tc.serves && (!target.Serves() || target.PodIP != "10.0.0.8") {
			t.Errorf("%s: 44772 = %+v, want the resumed pod's address", name, target)
		}
		if !tc.serves && (target.Serves() || target.PodIP != "" || !target.NoListener) {
			t.Errorf("%s: 44772 = %+v, want no listener and no address", name, target)
		}
		if _, target := resolveOverHTTP(t, f.svc, portsSbx, 8080); !target.Serves() || target.PodIP != "10.0.0.8" {
			t.Errorf("%s: 8080 = %+v, want the resumed pod's address", name, target)
		}
	}
}

// A sandbox that is not running gets no address: suspended, resuming, and
// suspending, whose frozen pod still reads Running and Ready while the pause
// commits its disk. A resolve without the wake (the edge's watch of open
// connections) resumes nothing, so a sandbox that suspends under an open
// WebSocket stays suspended. A request's resolve wakes only a suspended
// sandbox (ports_wake_test.go): every other state answers as it reads and
// writes nothing.
func TestResolvePortGivesNoAddressUnlessTheSandboxRuns(t *testing.T) {
	f := newPortsFixture(t, portPod("os-sbx-0", portsSbx, "10.0.0.7", true, nil))
	states := map[string]Status{
		"Paused": StatusSuspended, "Pausing": StatusSuspending, "Resuming": StatusResuming, "Pending": StatusCreating,
	}
	for state, want := range states {
		f.setState(portsSbx, state)
		code, target := resolveOverHTTP(t, f.svc, portsSbx, 8080)
		if code != http.StatusOK || target.Serves() || target.PodIP != "" || target.Status != string(want) {
			t.Fatalf("%s: %d %+v, want status %s and no address", state, code, target, want)
		}
		if state == "Paused" {
			continue
		}
		code, target = wakeOverHTTP(t, f.svc, portsSbx, 8080)
		if code != http.StatusOK || target.Serves() || target.PodIP != "" || target.Status != string(want) {
			t.Fatalf("%s, asked to wake: %d %+v, want status %s and no address", state, code, target, want)
		}
	}
	if len(f.posts) != 0 {
		t.Fatalf("a resolve wrote to OpenSandbox (a resume?): %v", f.posts)
	}
}

// A running sandbox whose pod is not ready, is ending, or is an agent
// session's gets no address.
func TestResolvePortSkipsPodsThatCannotServe(t *testing.T) {
	ending := portPod("os-sbx-0", portsSbx, "10.0.0.7", true, nil)
	now := metav1.Now()
	ending.DeletionTimestamp, ending.Finalizers = &now, []string{"test"}
	for name, pod := range map[string]*corev1.Pod{
		"not ready": portPod("os-sbx-0", portsSbx, "10.0.0.7", false, nil),
		"ending":    ending,
		"no ip":     portPod("os-sbx-0", portsSbx, "", true, nil),
		"agent":     portPod("os-sbx-0", portsSbx, "10.0.0.7", true, map[string]string{agentsession.LabelSession: "ags-a"}),
	} {
		f := newPortsFixture(t, pod)
		target, err := f.svc.resolvePort(context.Background(), portsSbx, 8080, true)
		if err != nil || target.Serves() || target.Status != string(StatusRunning) {
			t.Errorf("%s: %+v, %v; want running with no address", name, target, err)
		}
	}
}

// A read that fails is a 503 from the verb, never a 404 that would tell the
// edge the port is gone.
func TestResolvePortReadFailureIsUnavailable(t *testing.T) {
	f := newPortsFixture(t)
	f.svc.ExposedPorts = failingPorts{newExposedSet()}
	if code, _ := resolveOverHTTP(t, f.svc, portsSbx, 8080); code != http.StatusServiceUnavailable {
		t.Fatalf("a failed store read answered %d, want 503", code)
	}
}

// failingPorts is a store whose resolve read fails.
type failingPorts struct{ *exposedSet }

func (failingPorts) ExposedSandboxPort(context.Context, string, int) (store.ExposedSandboxPort, error) {
	return store.ExposedSandboxPort{}, errors.New("connection refused")
}

// A held sandbox's or workspace's port answers held with no address, before
// any OpenSandbox or pod read, whatever the sandbox's state: the hold takes
// the URL offline even while the sandbox runs (w22/m938), 44772 included. A
// port that is not exposed stays 404 under a hold.
func TestResolvePortAnswersAHold(t *testing.T) {
	for _, holder := range []string{portsSbx, portsWS} {
		f := newPortsFixture(t, portPod("os-sbx-0", portsSbx, "10.0.0.7", true, nil))
		f.svc.ExposedPorts.(*exposedSet).hold(holder)
		f.svc.Client = NewClient("http://127.0.0.1:1") // a read would fail the resolve
		for _, port := range []int{8080, sandboxhost.ExecdPort} {
			for _, ask := range []func(*testing.T, *Service, string, int) (int, sandboxhost.Target){resolveOverHTTP, wakeOverHTTP} {
				code, target := ask(t, f.svc, portsSbx, port)
				if code != http.StatusOK || !target.Held || target.Serves() || target.PodIP != "" ||
					target.Workspace != portsWS || target.Namespace != store.SandboxNamespace(portsWS) {
					t.Fatalf("held by %s: port %d = %d %+v, want held with no address", holder, port, code, target)
				}
			}
		}
		if code, _ := resolveOverHTTP(t, f.svc, portsSbx, 3000); code != http.StatusNotFound {
			t.Fatalf("held by %s: port 3000 answered %d, want 404", holder, code)
		}
	}
}
