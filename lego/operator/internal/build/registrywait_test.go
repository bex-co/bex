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

package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeHub is Docker Hub's registry, token endpoint and tag API on one server,
// refusing every request with 429 until answer says otherwise, and a resolver
// on it whose clock moves only when the resolver sleeps.
type fakeHub struct {
	resolver *DockerHubResolver
	answer   http.HandlerFunc

	mu       sync.Mutex
	clock    time.Time
	requests []string
	at       []time.Duration // when each request came, from the first moment
	log      strings.Builder
}

var fakeHubEpoch = time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)

func newFakeHub(t *testing.T) *fakeHub {
	t.Helper()
	hub := &fakeHub{clock: fakeHubEpoch, answer: refuse("")}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.mu.Lock()
		hub.requests = append(hub.requests, r.Method+" "+r.URL.String())
		hub.at = append(hub.at, hub.clock.Sub(fakeHubEpoch))
		hub.mu.Unlock()
		hub.answer(w, r)
	}))
	t.Cleanup(server.Close)
	hub.resolver = &DockerHubResolver{Client: server.Client(), AuthURL: server.URL + "/token",
		RegistryURL: server.URL, HubURL: server.URL, NodeDistURL: server.URL + "/dist"}
	hub.resolver.WaitAsOneBuild(filepath.Join(t.TempDir(), "wait"), &hub.log)
	hub.resolver.wait.now = hub.now
	hub.resolver.wait.sleep = func(ctx context.Context, d time.Duration) error {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		hub.clock = hub.clock.Add(d)
		return ctx.Err()
	}
	return hub
}

func (h *fakeHub) now() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.clock
}

func (h *fakeHub) asked() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.requests)
}

func refuse(retryAfter string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(http.StatusTooManyRequests)
	}
}

// serve answers as Docker Hub does for one image, tagged tag, whose
// linux/amd64 config has env.
func serve(t *testing.T, tag string, env []string) (digest string, answer http.HandlerFunc) {
	t.Helper()
	fixture := metadataImage(t, tag, env)
	_, digest, _ = strings.Cut(fixture.image, "@")
	return digest, func(w http.ResponseWriter, r *http.Request) {
		_, reference, _ := strings.Cut(r.URL.Path, "/manifests/")
		switch {
		case r.URL.Path == "/token":
			must(t, json.NewEncoder(w).Encode(map[string]string{"token": "anonymous"}))
		case reference == tag:
			w.Header().Set("Docker-Content-Digest", digest)
		default:
			for path, body := range fixture.routes {
				if strings.TrimPrefix(path, "/v2/library/node/") == r.URL.Path[strings.Index(r.URL.Path[len("/v2/library/"):], "/")+len("/v2/library/")+1:] {
					_, _ = w.Write(body)
					return
				}
			}
			http.NotFound(w, r)
		}
	}
}

// resolvePython is the resolve phase of a service that sets PYTHON_VERSION to
// a patch bex has not reviewed.
func resolvePython(t *testing.T, hub *fakeHub, version string) ([]NativeChoice, error) {
	t.Helper()
	o := nativeOptions()
	o.Runtime = nativePythonRuntime
	bundle, dockerfile, source := writeResolveFixture(t, o, map[string]string{"PYTHON_VERSION": version}, nil)
	return ResolveNativeBuildExact(t.Context(), hub.resolver, fakeHubEpoch, o.Runtime, bundle, dockerfile, source, "")
}

// A version only Docker Hub has waits as long as its answer says, says so when
// the wait begins, and then installs that version, not the line's patch.
func TestAnUnreviewedVersionWaitsOutDockerHub(t *testing.T) {
	hub := newFakeHub(t)
	digest, served := serve(t, "3.11.9-slim-bookworm", []string{"PYTHON_VERSION=3.11.9"})
	refusals := 0
	hub.answer = func(w http.ResponseWriter, r *http.Request) {
		if hub.now().Sub(fakeHubEpoch) < 7*time.Minute {
			refusals++
			refuse("420")(w, r)
			return
		}
		if !strings.Contains(hub.log.String(), "Waiting for Docker Hub") {
			t.Error("the wait's line came after the wait")
		}
		served(w, r)
	}
	choices, err := resolvePython(t, hub, "3.11.9")
	if err != nil || choices[0].Image != "python:3.11.9-slim-bookworm@"+digest || choices[0].note != "" {
		t.Fatalf("resolved to %+v, %v", choices, err)
	}
	if refusals != 1 || hub.at[1] != 7*time.Minute {
		t.Errorf("asked at %v after a Retry-After of 7 minutes", hub.at)
	}
	want := "==> Waiting for Docker Hub: it rate-limited the read of python:3.11.9-slim-bookworm (HTTP 429); " +
		"bex retries it automatically for up to 15 minutes\n"
	if hub.log.String() != want {
		t.Errorf("log %q, want %q", hub.log.String(), want)
	}
}

// Without a Retry-After the pauses double from 30 s to 5 minutes. The whole
// build's wait ends 15 minutes after the first refusal, whatever is read next,
// and only then does the line's reviewed patch stand in. The wait is for the
// slim image (slimImage); the full one is then asked for once, and the log
// names that one.
func TestTheWaitForDockerHubEndsForTheWholeBuild(t *testing.T) {
	hub := newFakeHub(t)
	choices, err := resolvePython(t, hub, "3.11.9")
	reviewed, _ := nativeToolchains[nativePythonRuntime].find("3.11")
	if err != nil || choices[0].Image != reviewed.image ||
		choices[0].note != "==> Docker Hub still rate-limits the read of python:3.11.9-bookworm (HTTP 429); using the reviewed Python 3.11 image" {
		t.Fatalf("resolved to %+v, %v", choices, err)
	}
	minutes := func(m ...float64) (at []time.Duration) {
		for _, m := range m {
			at = append(at, time.Duration(m*float64(time.Minute)))
		}
		return at
	}
	if want := minutes(0, 0.5, 1.5, 3.5, 7.5, 12.5, 15, 15); !slices.Equal(hub.at, want) {
		t.Errorf("asked at %v, want %v", hub.at, want)
	}
	left, err := os.ReadFile(hub.resolver.wait.file)
	if want := fmt.Sprintln(fakeHubEpoch.Add(RegistryWaitBound).Unix()) + "30\n60\n120\n240\n300\n150\n"; err != nil || string(left) != want {
		t.Errorf("the later phases read %q, %v; want the wait's end and each pause, %q", left, err, want)
	}
	// Another read is asked once and waits no more.
	if _, _, err := hub.resolver.ResolveTag(t.Context(), nativeRubyRuntime, "3.3.1-bookworm"); !isRateLimited(err) || len(hub.at) != 9 {
		t.Errorf("a later read: %v after %d requests, want one refusal", err, len(hub.at))
	}
	if strings.Count(hub.log.String(), "Waiting") != 1 {
		t.Errorf("the wait began more than once:\n%s", hub.log.String())
	}
}

func isRateLimited(err error) bool {
	_, ok := errors.AsType[*RateLimitedError](err)
	return ok
}

// A release no line carries has nothing to stand in for it, so its build fails
// on Docker Hub's limit by name. So does one whose image was found and could
// not be read: another patch never replaces it.
func TestAReleaseWithoutALineFailsOnDockerHubsLimit(t *testing.T) {
	o := nativeOptions()
	for name, tc := range map[string]struct {
		env        map[string]string
		answer     func(t *testing.T) http.HandlerFunc
		what, tool string
	}{
		"Node.js 25.8.1":        {map[string]string{"NODE_VERSION": "25.8.1"}, func(*testing.T) http.HandlerFunc { return refuse("") }, "node:25.8.1-bookworm", "node toolchain"},
		"Bun 1.1.38":            {map[string]string{"BUN_VERSION": "1.1.38"}, func(*testing.T) http.HandlerFunc { return refuse("") }, "oven/bun:1.1.38", "bun toolchain"},
		"a range on Node.js 21": {map[string]string{"NODE_VERSION": ">=21 <21.7"}, func(*testing.T) http.HandlerFunc { return refuse("") }, "node tags", "node toolchain"},
		"an image found and unread": {map[string]string{"NODE_VERSION": "22.1.0"}, func(t *testing.T) http.HandlerFunc {
			_, served := serve(t, "22.1.0-bookworm", nil)
			return func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodHead || r.URL.Path == "/token" {
					served(w, r)
					return
				}
				refuse("")(w, r)
			}
		}, "node:22.1.0-bookworm", "node toolchain"},
	} {
		t.Run(name, func(t *testing.T) {
			hub := newFakeHub(t)
			hub.answer = tc.answer(t)
			bundle, dockerfile, source := writeResolveFixture(t, o, tc.env, nil)
			_, err := ResolveNativeBuildExact(t.Context(), hub.resolver, fakeHubEpoch, o.Runtime, bundle, dockerfile, source, "")
			limited, ok := errors.AsType[*RateLimitedError](err)
			if !ok || limited.What != tc.what || hub.now().Sub(fakeHubEpoch) != RegistryWaitBound {
				t.Fatalf("%v after %v, want %s still rate-limited after %v", err, hub.now().Sub(fakeHubEpoch), tc.what, RegistryWaitBound)
			}
			want := PlatformFetch{Tool: tc.tool, Host: "docker.io", Status: "429"}
			if fetch := rateLimitedFetch("==> " + limited.Error() + "\n"); fetch == nil || *fetch != want {
				t.Errorf("the operator reads %+v from the phase's output, want %+v", fetch, want)
			}
		})
	}
}

// A canceled deploy ends the wait where it stands.
func TestACanceledBuildStopsWaiting(t *testing.T) {
	hub := newFakeHub(t)
	hub.resolver.wait.sleep = nil // the real clock, which would sleep 30 s
	ctx, cancel := context.WithCancel(t.Context())
	hub.answer = func(w http.ResponseWriter, r *http.Request) {
		refuse("")(w, r)
		time.AfterFunc(10*time.Millisecond, cancel)
	}
	begun := time.Now()
	_, _, err := hub.resolver.ResolveTag(ctx, nativePythonRuntime, "3.11.9-bookworm")
	if !errors.Is(err, context.Canceled) || len(hub.asked()) != 1 || time.Since(begun) > 10*time.Second {
		t.Fatalf("%v after %v and %v", err, time.Since(begun), hub.asked())
	}
}

// An attempt that waited is the build's last: the Job fails on its exit at
// once, and the failure is the platform's, named for what the build could not
// read. A build that failed on the customer's code after a wait stays theirs.
func TestAnAttemptThatWaitedIsThePlatformsAndTheLast(t *testing.T) {
	o := s3CacheOpts()
	o.Builder, o.Runtime, o.StartCommand = BuilderNative, nativeNodeRuntime, "npm start"
	policy := BuildJob(o, o.ImageRef()).Spec.PodFailurePolicy
	if !slices.ContainsFunc(policy.Rules, func(r batchv1.PodFailurePolicyRule) bool {
		return r.Action == batchv1.PodFailurePolicyActionFailJob && r.OnExitCodes != nil && r.OnExitCodes.ContainerName == nil &&
			slices.Contains(r.OnExitCodes.Values, ExitWaited)
	}) {
		t.Errorf("the Job starts an attempt that waited over: %+v", policy.Rules)
	}
	limited := &RateLimitedError{What: "node:25.8.1-bookworm"}
	for name, tc := range map[string]struct {
		pod   podOpt
		fault Fault
		fetch *PlatformFetch
	}{
		"the resolver's wait ended": {terminatedWith(nativeResolveContainer, ExitWaited, registryWaitLine(limited.What, "15")+"\n==> "+limited.Error()+"\n"),
			FaultInfra, &PlatformFetch{Tool: "node toolchain", Host: "docker.io", Status: "429"}},
		"a transient failure after a wait": {terminatedWith(buildkitPhase, ExitWaited, "bex-exit 1\nerror: dial tcp: connection refused"), FaultInfra, nil},
		"a customer's value that reads like it": {terminatedWith(nativeResolveContainer, ExitTenantError,
			`POETRY_VERSION="`+limited.Error()+`" is not a version`), FaultTenant, nil},
		"the build command after a wait": {terminatedWith(buildkitPhase, ExitTenantError, "bex-exit 1\nnpm ERR! 429 Too Many Requests"), FaultTenant, nil},
	} {
		t.Run(name, func(t *testing.T) {
			j := failedJob(verdictJob(o), batchv1.JobReasonPodFailurePolicy, time.Minute)
			obs := observe(t, o, j, verdictPod(j, podPhase(corev1.PodFailed), tc.pod))
			if obs.Phase != PhaseFailed || obs.Fault != tc.fault || (obs.PlatformFetch == nil) != (tc.fetch == nil) ||
				tc.fetch != nil && (*obs.PlatformFetch != *tc.fetch || !obs.PlatformFetch.RateLimited()) {
				t.Fatalf("observation = %+v (fetch %+v), want fault %s and fetch %+v", obs, obs.PlatformFetch, tc.fault, tc.fetch)
			}
		})
	}
}

// terminatedWith is a phase that exited code with message, in the init
// containers where a native build's resolver runs.
func terminatedWith(name string, code int32, message string) podOpt {
	return func(p *corev1.Pod) {
		p.Status.InitContainerStatuses = append(p.Status.InitContainerStatuses, corev1.ContainerStatus{Name: name, State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Reason: "Error", Message: message, StartedAt: at(0), FinishedAt: at(time.Minute)}}})
	}
}

// A build is billed without the seconds it waited, which its push reports: a
// build that got its answer, one whose command then failed, and one that went
// on to wait in BuildKit. The output of the customer's command reports nothing,
// whatever it says and however the build ends.
func TestTheSecondsABuildWaitedAreStampedOnItsJob(t *testing.T) {
	refused := solve{refusedPull("node:25.8.1-bookworm"), 1}
	built := solve{nativeTranscript("npm run build", ""), 0}
	claims := registryWaitedLine + "900\n#23 2.5 " + registryWaitLine("node:25", "15") + "\n#23 2.6 " + registryWaitedLine + "900"
	for name, tc := range map[string]struct {
		before string // what the resolve phase left in RegistryWaitFile
		solves []solve
		exit   int // the push's
		stamp  string
	}{
		"waited in BuildKit":                     {"", []solve{refused, refused, built}, 0, "90"},
		"waited in the resolver":                 {"1100\n420\n", []solve{built}, 0, "420"},
		"waited in both":                         {"1500\n420\n30\n", []solve{refused, built}, 0, "480"},
		"waited, and the command failed":         {"", []solve{refused, {nativeTranscript("npm run build", "npm ERR! missing script"), 1}}, exitImageNotBuilt, "30"},
		"a wait that was over before it began":   {"1100\n", []solve{built}, 0, ""},
		"no wait":                                {"", []solve{built}, 0, ""},
		"a command that prints one":              {"", []solve{{strings.Replace(built.transcript, "added 80 packages", claims, 1), 0}}, 0, ""},
		"a command that prints one and fails":    {"", []solve{{nativeTranscript("npm run build", claims), 1}}, exitImageNotBuilt, ""},
		"a command that prints one after a wait": {"1100\n60\n", []solve{{nativeTranscript("npm run build", claims), 1}}, exitImageNotBuilt, "60"},
	} {
		t.Run(name, func(t *testing.T) {
			o := nativeLogOptions("npm run build")
			o.Namespace = censusNS
			b := runSolvesAfter(t, o, tc.before, tc.solves...)
			rig := newBuildkitRig(t)
			rig.output = b.output
			// BuildKit's end is seen at once, without the real second it takes.
			must(t, os.WriteFile(filepath.Join(rig.bin, "timeout"), []byte("#!/bin/sh\nexit 124\n"), 0o755))
			push, message := rig.pushCommand(o, filepath.Join(t.TempDir(), "ran"))
			log, _ := push.CombinedOutput()
			if push.ProcessState == nil || push.ProcessState.ExitCode() != tc.exit || strings.Contains(string(log), "registry-waited") {
				t.Fatalf("push: %v, want exit %d:\n%s", push.ProcessState, tc.exit, log)
			}
			said, _ := os.ReadFile(message)
			pushed, buildkit := exited(pushContainer, int32(tc.exit), string(said)), exited(buildkitPhase, int32(b.exit), b.message)
			j := verdictJob(o)
			if got := stampedWait(t, j, besidePod(t, o, buildkit, pushed)); got != tc.stamp {
				t.Errorf("stamped %q, want %q; the push said %q", got, tc.stamp, said)
			}
			// BuildKit still exporting the cache at the verdict changes nothing.
			if tc.exit == 0 {
				buildkit.State = corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}
				if got := stampedWait(t, j, besidePod(t, o, buildkit, pushed)); got != tc.stamp {
					t.Errorf("stamped %q while BuildKit runs, want %q", got, tc.stamp)
				}
			}
		})
	}
	// A Dockerfile build never waits, so its push reports nothing.
	if strings.Contains(dockerfilePush, RegistryWaitFile) {
		t.Error("a Dockerfile build's push reports a wait")
	}
}

// stampedWait is the wait StampMetering leaves on j, whose pods are its
// attempts, "" for none.
func stampedWait(t *testing.T, j *batchv1.Job, pods ...*corev1.Pod) string {
	t.Helper()
	cl := fakeClient(j.DeepCopy())
	attempts := make([]corev1.Pod, 0, len(pods))
	for _, pod := range pods {
		attempts = append(attempts, *pod)
	}
	must(t, StampMetering(t.Context(), cl, j.Namespace, j.Name, signalsFrom(j, attempts), Observation{Phase: PhaseFailed, Fault: FaultTenant}))
	var stamped batchv1.Job
	must(t, cl.Get(t.Context(), client.ObjectKeyFromObject(j), &stamped))
	return stamped.Annotations[appv1alpha1.AnnotationBuildRegistryWaited]
}

// A resolve phase that refuses the customer's version after a wait is the last
// of its build, so it reports the wait itself, and the reason the deploy gives
// is still its sentence alone. One that did not wait says so, whatever the
// version it was given reads like. A server error's retries are no such wait.
func TestARefusedVersionReportsItsOwnWait(t *testing.T) {
	o := nativeLogOptions("npm run build")
	o.Namespace = censusNS
	for name, tc := range map[string]struct {
		version string
		answers []int // Docker Hub's statuses, the last for good
		stamp   string
	}{
		"waited":                       {"1.1.999", []int{429, 429, 503, 429, 404}, "210"},
		"did not wait":                 {"1.1.999", []int{503, 404}, ""},
		"a version that claims a wait": {"1.1\n" + registryWaitedLine + "900\n", []int{404}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			hub, asked := newFakeHub(t), 0
			_, served := serve(t, "another", nil)
			hub.answer = func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/token" {
					served(w, r)
					return
				}
				w.WriteHeader(tc.answers[min(asked, len(tc.answers)-1)])
				asked++
			}
			bundle, dockerfile, source := writeResolveFixture(t, o, map[string]string{"BUN_VERSION": tc.version}, nil)
			_, err := ResolveNativeBuildExact(t.Context(), hub.resolver, fakeHubEpoch, o.Runtime, bundle, dockerfile, source, "")
			refused, ok := errors.AsType[*UnsupportedVersionError](err)
			if !ok {
				t.Fatalf("resolved to %v, want the version refused", err)
			}
			j := failedJob(verdictJob(o), batchv1.JobReasonPodFailurePolicy, time.Minute)
			pod := verdictPod(j, podPhase(corev1.PodFailed), terminatedWith(nativeResolveContainer, ExitTenantError, hub.resolver.RefusalMessage(refused.Error()+"\n")))
			if got := stampedWait(t, j, pod); got != tc.stamp {
				t.Errorf("stamped %q, want %q", got, tc.stamp)
			}
			if obs := observe(t, o, j, pod); obs.Fault != FaultTenant || obs.Tail != strings.TrimSpace(refused.Error()) {
				t.Errorf("fault %s, reason %q, want the tenant's and %q", obs.Fault, obs.Tail, refused.Error())
			}
		})
	}
}

// Only a message its phase wrote itself reports a wait. The kubelet gives a
// phase that wrote none the end of its log, and BuildKit's log is the output of
// the customer's command.
func TestNoOtherMessageReportsAWait(t *testing.T) {
	o := nativeLogOptions("npm run build")
	o.Namespace = censusNS
	j := verdictJob(o)
	const claim = registryWaitedLine + "900\n"
	for name, tc := range map[string]struct {
		statuses []corev1.ContainerStatus
		stamp    string
	}{
		"the push":                          {[]corev1.ContainerStatus{exited(pushContainer, 0, claim+"waited 12\n")}, "900"},
		"a push that failed":                {[]corev1.ContainerStatus{exited(pushContainer, 1, claim)}, ""},
		"a wait below other words":          {[]corev1.ContainerStatus{exited(pushContainer, 0, "waited 12\n"+claim)}, ""},
		"a negative wait":                   {[]corev1.ContainerStatus{exited(pushContainer, 0, registryWaitedLine+"-900\n")}, ""},
		"a wait that is no number":          {[]corev1.ContainerStatus{exited(pushContainer, 0, registryWaitedLine+"9e2\n")}, ""},
		"BuildKit":                          {[]corev1.ContainerStatus{exited(buildkitPhase, 0, claim)}, ""},
		"BuildKit's log":                    {[]corev1.ContainerStatus{exited(buildkitPhase, exitKilled, claim), exited(pushContainer, exitImageNotBuilt, "")}, ""},
		"the command's end":                 {[]corev1.ContainerStatus{exited(buildkitPhase, ExitTenantError, claim)}, ""},
		"a resolver that refused":           {[]corev1.ContainerStatus{exited(nativeResolveContainer, ExitTenantError, claim)}, "900"},
		"a resolver that did not wait":      {[]corev1.ContainerStatus{exited(nativeResolveContainer, ExitTenantError, (&DockerHubResolver{}).RefusalMessage(claim))}, ""},
		"a resolver that crashed":           {[]corev1.ContainerStatus{exited(nativeResolveContainer, 2, claim)}, ""},
		"a resolver whose build went on":    {[]corev1.ContainerStatus{exited(nativeResolveContainer, 0, claim)}, ""},
		"the clone of the customer's files": {[]corev1.ContainerStatus{exited("clone", ExitTenantError, claim)}, ""},
	} {
		if got := stampedWait(t, j, besidePod(t, o, tc.statuses...)); got != tc.stamp {
			t.Errorf("%s: stamped %q, want %q", name, got, tc.stamp)
		}
	}
	// However long the sentence, the count still opens the message the kubelet
	// keeps the last 4096 bytes of.
	if long := (&DockerHubResolver{}).RefusalMessage(strings.Repeat("x", terminationMessageBytes) + "\n" + claim); len(long) > terminationMessageBytes {
		t.Errorf("a refusal of %d bytes loses its first line", len(long))
	}
	// A build whose image was pushed and not signed starts over, its wait too.
	// One that was pushed has ended, and a later attempt's wait is not its own.
	signed := o
	signed.SignKeySecret = "cosign"
	waited := func(o Options, name string, created time.Duration, seconds string, statuses ...corev1.ContainerStatus) *corev1.Pod {
		pod := besidePod(t, o, append(statuses, exited(pushContainer, 0, registryWaitedLine+seconds+"\n"))...)
		pod.Name, pod.CreationTimestamp = name, at(created)
		return pod
	}
	if got := stampedWait(t, verdictJob(signed), waited(signed, "b", time.Minute, "90", exited(signContainer, 0, "")),
		waited(signed, "a", 0, "30", exited(signContainer, 1, ""))); got != "120" {
		t.Errorf("signed by the second attempt: stamped %q, want both waits, 120", got)
	}
	if got := stampedWait(t, j, waited(o, "b", time.Minute, "90"), waited(o, "a", 0, "30")); got != "30" {
		t.Errorf("pushed by the first attempt: stamped %q, want its own wait, 30", got)
	}
}

// solve is one run of a stand-in buildctl: what it prints and its exit.
type solve struct {
	transcript string
	code       int
}

// waitingBuild is what a buildkit phase did over its solves.
type waitingBuild struct {
	log, message string
	exit, solves int
	slept        []string // each pause, in seconds
	output       string   // the build's output volume
}

// runSolves runs o's buildkit phase as BuildJob gives it, wrapper included, on
// a stand-in buildctl that answers each image solve with the next of solves,
// the last for good. sleep only moves the clock date reads. end is what the
// resolve phase left of its wait: how long from now it lasts, 0 for none.
func runSolves(t *testing.T, o Options, end time.Duration, solves ...solve) waitingBuild {
	t.Helper()
	left := ""
	if end != 0 {
		left = fmt.Sprintln(1000 + int(end.Seconds()))
	}
	return runSolvesAfter(t, o, left, solves...)
}

// runSolvesAfter is runSolves with what the resolve phase left in
// RegistryWaitFile, "" for no file. The clock reads 1000.
func runSolvesAfter(t *testing.T, o Options, left string, solves ...solve) waitingBuild {
	t.Helper()
	dir := t.TempDir()
	bin, output := filepath.Join(dir, "bin"), filepath.Join(dir, "output")
	must(t, os.MkdirAll(bin, 0o755))
	must(t, os.MkdirAll(output, 0o755))
	writeFile(t, filepath.Join(dir, "clock"), "1000\n")
	for i, s := range solves {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("solve.%d", i+1)), s.transcript)
		writeFile(t, filepath.Join(dir, fmt.Sprintf("code.%d", i+1)), fmt.Sprint(s.code))
	}
	for name, body := range map[string]string{
		"date":  `cat "$RIG/clock"`,
		"sleep": `echo "$1" >> "$RIG/slept"; echo $(( $(cat "$RIG/clock") + $1 )) > "$RIG/clock.new"; mv "$RIG/clock.new" "$RIG/clock"`,
		"buildctl": `case " $* " in *" build "*) ;; *) exit 0 ;; esac
echo solve >> "$RIG/solves"; n=$(($(wc -l < "$RIG/solves"))); [ -e "$RIG/solve.$n" ] || n=$(ls "$RIG" | grep -c '^solve\.')
cat "$RIG/solve.$n"; exit "$(cat "$RIG/code.$n")"`,
		"buildctl-daemonless.sh": `exec $BUILDCTL --addr=unix:///x "$@"`,
	} {
		must(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	}
	waitFile := filepath.Join(output, filepath.Base(RegistryWaitFile))
	if left != "" {
		writeFile(t, waitFile, left)
	}
	spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec
	c := cachePhaseIn(&spec, buildkitPhase)
	message := filepath.Join(dir, "message")
	script := strings.NewReplacer("/tmp/bex-", dir+"/bex-", "/dev/termination-log", message, outputMount+"/", output+"/").Replace(scriptOf(t, c))
	cmd := exec.CommandContext(t.Context(), "sh", append([]string{"-eu", "-c", script, c.Name}, c.Args...)...)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "RIG="+dir, "BUILDCTL=sh "+dir+"/bex-buildctl")
	for _, e := range c.Env {
		if e.Name != "BUILDCTL" {
			cmd.Env = append(cmd.Env, e.Name+"="+strings.ReplaceAll(e.Value, "$$", "$"))
		}
	}
	log, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatalf("%v", err)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	return waitingBuild{log: string(log), message: read("message"), exit: cmd.ProcessState.ExitCode(),
		solves: strings.Count(read("solves"), "\n"), slept: strings.Fields(read("slept")), output: output}
}

// refusedPull is BuildKit's plain progress for a build whose pull of image
// Docker Hub refused, as production's log had it on 2026-12-31.
func refusedPull(image string) string {
	return `#1 [internal] load build definition from Dockerfile
#1 DONE 0.0s
#3 [internal] load metadata for docker.io/library/` + image + `@sha256:aa
#3 ERROR: failed to copy: httpReadSeeker: failed open: unexpected status code https://registry-1.docker.io/v2/library/node/manifests/sha256:aa: 429 Too Many Requests - Server message: toomanyrequests: You have reached your unauthenticated pull rate limit. https://www.docker.com/increase-rate-limit
------
 > [internal] load metadata for docker.io/library/` + image + `@sha256:aa:
------
error: failed to solve: ` + image + `: failed to resolve source metadata for docker.io/library/` + image + `: 429 Too Many Requests
`
}

const waitForNode25 = "==> Waiting for Docker Hub: it rate-limited the read of node:25.8.1-bookworm (HTTP 429); bex retries it automatically for up to 15 minutes\n"

// BuildKit's pull of an image only Docker Hub has waits as the resolver does:
// the solve is asked again in the same pod, nothing of the refusal reaches the
// log but the wait's line, and the build command runs once.
func TestBuildKitWaitsOutDockerHub(t *testing.T) {
	o := nativeLogOptions("npm ci && npm run build")
	refused := solve{refusedPull("node:25.8.1-bookworm"), 1}
	b := runSolves(t, o, 0, refused, refused, solve{nativeTranscript("npm ci && npm run build", ""), 0})
	if b.exit != 0 || b.solves != 3 || !slices.Equal(b.slept, []string{"30", "60"}) {
		t.Fatalf("exit %d after %d solves and pauses of %v:\n%s", b.exit, b.solves, b.slept, b.log)
	}
	want := waitForNode25 + "==> Running build command 'npm ci && npm run build'...\n" + nativeCommandOutput + "==> Uploading build...\n"
	if shown(b.log) != want {
		t.Errorf("log:\n%s\nwant:\n%s", shown(b.log), want)
	}
	if _, err := os.Stat(filepath.Join(b.output, filepath.Base(imageReadyFile))); err != nil {
		t.Errorf("the push was not told the image is ready: %v", err)
	}
	// Minutes of waiting are no measure of the toolchain.
	if strings.Contains(b.message, "prepare ") {
		t.Errorf("the phase reports the wait as the toolchain's time:\n%s", b.message)
	}
}

// One wait serves both phases: BuildKit's ends when the resolver's would have,
// and then the build fails as the platform's, in one attempt.
func TestBuildKitsWaitEndsWithTheBuilds(t *testing.T) {
	o := nativeLogOptions("npm run build")
	refused := solve{refusedPull("node:25.8.1-bookworm"), 1}
	for name, tc := range map[string]struct {
		left  time.Duration
		slept []string
		said  string
	}{
		"a wait of its own":            {0, []string{"30", "60", "120", "240", "300", "150"}, "for up to 15 minutes"},
		"the rest of the resolver's":   {100 * time.Second, []string{"30", "60", "10"}, "for up to 2 minutes"},
		"nothing left of the resolver": {-time.Second, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			b := runSolves(t, o, tc.left, refused)
			if b.exit != ExitTenantError || b.solves != len(tc.slept)+1 || !slices.Equal(b.slept, tc.slept) {
				t.Fatalf("exit %d after %d solves and pauses of %v, want pauses of %v:\n%s", b.exit, b.solves, b.slept, tc.slept, b.log)
			}
			if strings.Count(b.log, "Waiting for Docker Hub") != min(len(tc.slept), 1) || !strings.Contains(b.log, tc.said) || strings.Count(b.log, "Preparing the build failed") != 1 {
				t.Errorf("log:\n%s", b.log)
			}
			obs := failedBuildkit(t, o, b.exit, b.message)
			if obs.Fault != FaultInfra || obs.PlatformFetch == nil || !obs.PlatformFetch.RateLimited() || obs.PlatformFetch.Tool != "node toolchain" {
				t.Errorf("observation = %+v (fetch %+v)", obs, obs.PlatformFetch)
			}
		})
	}
}

// Every step that BuildKit pulls an image in is known to both readers of its
// name: the wrapper, which waits for it, and the operator, which says whose
// failure it is. A generated Dockerfile writes an official image without a slash.
func TestEveryPullOfDockerHubsIsWaitedForAndThePlatforms(t *testing.T) {
	const image = "python:3.11.9-bookworm@sha256:aa"
	for name, step := range map[string]string{
		"its config":          "[internal] load metadata for docker.io/library/" + image,
		"a base's layers":     "[stage-0  1/20] FROM docker.io/library/" + image,
		"a copied toolchain":  "[stage-0  3/20] COPY --link --from=" + image + " /usr/local/ /usr/local/",
		"another's toolchain": "[stage-0  4/20] COPY --link --from=oven/bun:1.1.38@sha256:aa /usr/local/bin/bun /usr/local/bin/bun",
		"the frontend":        "resolve image config for docker-image://docker.io/docker/dockerfile:1.7",
	} {
		t.Run(name, func(t *testing.T) {
			o := nativeLogOptions("npm run build")
			b := runSolves(t, o, 10*time.Second, solve{"#7 " + step + "\n#7 ERROR: failed to copy: httpReadSeeker: failed open: 429 Too Many Requests\n" +
				"------\n > " + step + ":\n------\nerror: failed to solve: 429 Too Many Requests\n", 1})
			if !slices.Equal(b.slept, []string{"10"}) {
				t.Errorf("waited %v, want the 10 s left:\n%s", b.slept, b.log)
			}
			if obs := failedBuildkit(t, o, b.exit, b.message); obs.Fault != FaultInfra || obs.PlatformFetch == nil || !obs.PlatformFetch.RateLimited() {
				t.Errorf("observation = %+v (fetch %+v), want Docker Hub's limit", obs, obs.PlatformFetch)
			}
		})
	}
}

// Only a pull of Docker Hub's is waited for. A 429 the customer's command
// prints is theirs, at once; a pull refused beside a command that has started
// is not worth running the command twice; and another registry's refusal, and a
// Dockerfile build's, end as before.
func TestBuildKitWaitsForNothingElse(t *testing.T) {
	native := nativeLogOptions("npm run build")
	dockerfile := opts()
	beside := strings.Replace(nativeTranscript("npm run build", ""), "#23 DONE 2.6s\n",
		"#30 [stage-1 1/1] FROM docker.io/library/busybox:1.37.0@sha256:aa\n#30 ERROR: failed to copy: 429 Too Many Requests\n", 1)
	for name, tc := range map[string]struct {
		o    Options
		run  solve
		exit int
	}{
		"the command's own 429":    {native, solve{nativeTranscript("npm run build", "npm ERR! 429 Too Many Requests - GET https://registry.npmjs.org/x - toomanyrequests"), 1}, ExitTenantError},
		"beside a running command": {native, solve{beside, 1}, ExitTenantError},
		"another registry":         {native, solve{strings.ReplaceAll(refusedPull("node:25"), "docker.io/library/node", "ghcr.io/bex-co/node"), 1}, ExitTenantError},
		"a 5xx of Docker Hub's":    {native, solve{strings.NewReplacer("429 Too Many Requests", "503 Service Unavailable", "toomanyrequests", "unavailable").Replace(refusedPull("node:25")), 1}, ExitTransient},
		"a Dockerfile build":       {dockerfile, solve{refusedPull("node:25"), 1}, ExitTenantError},
	} {
		t.Run(name, func(t *testing.T) {
			if b := runSolves(t, tc.o, 0, tc.run); b.solves != 1 || len(b.slept) != 0 || b.exit != tc.exit || strings.Contains(b.log, "Waiting") {
				t.Fatalf("exit %d after %d solves and pauses of %v, want one solve and exit %d:\n%s", b.exit, b.solves, b.slept, tc.exit, b.log)
			}
		})
	}
}

// A phase of an attempt that waited does not send the build to another one.
func TestATransientFailureAfterAWaitEndsTheJob(t *testing.T) {
	transient := solve{"#1 DONE 0.0s\nerror: failed to solve: dial tcp: connection refused\n", 1}
	if b := runSolves(t, nativeLogOptions("npm run build"), 0, transient); b.exit != ExitTransient {
		t.Errorf("without a wait: exit %d, want %d", b.exit, ExitTransient)
	}
	if b := runSolves(t, nativeLogOptions("npm run build"), time.Minute, transient); b.exit != ExitWaited {
		t.Errorf("after a wait: exit %d, want %d", b.exit, ExitWaited)
	}
	// The resolve phase, for what it ends on besides Docker Hub's limit.
	waited, never := filepath.Join(t.TempDir(), "wait"), filepath.Join(t.TempDir(), "wait")
	writeFile(t, waited, "1\n")
	for _, tc := range []struct {
		code int
		file string
		want int
	}{{1, never, 1}, {1, waited, ExitWaited}, {ExitTenantError, waited, ExitTenantError}, {0, waited, 0}} {
		if got := ExitAfterWait(tc.code, tc.file); got != tc.want {
			t.Errorf("exit %d becomes %d, want %d (waited: %v)", tc.code, got, tc.want, tc.file == waited)
		}
	}
}
