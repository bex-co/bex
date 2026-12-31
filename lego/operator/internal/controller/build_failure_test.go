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
	"unicode"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// internalMarkers is what w6/m123 exists to keep out of the tenant's sight:
// Kubernetes Job condition text leaked the internal build namespace, the Job
// naming scheme (with the workspace id embedded), a bare exit code, and bex's
// own PodFailurePolicy configuration.
var internalMarkers = []string{"PodFailurePolicy", "bex-build/", "bld-tea-", "FailJob rule", "exit code 90"}

// TestBuildFailureMessageNeverLeaksJobInternals pins the w6/m123 defect: every
// fault class, with and without a captured tail, must compose a tenant-facing
// sentence free of Kubernetes Job internals — even when the raw Job message is
// present on the observation (it is; it belongs to the operator log only).
func TestBuildFailureMessageNeverLeaksJobInternals(t *testing.T) {
	rawJobMessage := "PodFailurePolicy: Container buildkit for pod bex-build/bld-tea-d98210cbbpdc73dcrkvg-x-gen-2-hhtxp failed with exit code 90 matching FailJob rule at index 1"
	tail := "error: failed to solve: failed to read dockerfile: open NoSuchDockerfile: no such file or directory"

	for _, fault := range []build.Fault{build.FaultTenant, build.FaultInfra, build.FaultTimeout, build.FaultNone} {
		for _, withTail := range []bool{true, false} {
			obs := build.Observation{Phase: build.PhaseFailed, Fault: fault, Message: rawJobMessage}
			if withTail {
				obs.Tail = tail
				obs.FailedStep = "docker build"
			}
			msg := buildFailureMessage(viewForBuildFault(fault), obs)
			if msg == "" {
				t.Fatalf("%s/tail=%v: empty message", fault, withTail)
			}
			for _, marker := range internalMarkers {
				if strings.Contains(msg, marker) {
					t.Errorf("%s/tail=%v: message leaks %q: %q", fault, withTail, marker, msg)
				}
			}
		}
	}
}

// TestBuildFailureMessageQuotesTheFailingStep is the missing-Dockerfile
// fixture's acceptance shape: a tenant fault with a captured tail names the
// failing step and carries the step's own output — the sentence the tenant can
// act on. It asserts structure (step named, tail present), not exact wording.
func TestBuildFailureMessageQuotesTheFailingStep(t *testing.T) {
	obs := build.Observation{
		Phase: build.PhaseFailed, Fault: build.FaultTenant,
		FailedStep: "docker build",
		Tail:       "failed to read dockerfile: open NoSuchDockerfile: no such file or directory",
	}
	msg := buildFailureMessage(viewForBuildFault(build.FaultTenant), obs)
	if !strings.Contains(msg, "docker build") {
		t.Errorf("message does not name the failing step: %q", msg)
	}
	if !strings.Contains(msg, "NoSuchDockerfile") {
		t.Errorf("message does not carry the step's own error: %q", msg)
	}

	// Without a tail (reaped pod), the message must still stand on its own and
	// point somewhere actionable rather than trail off.
	obs.Tail = ""
	bare := buildFailureMessage(viewForBuildFault(build.FaultTenant), obs)
	if !strings.Contains(bare, "build logs") {
		t.Errorf("tail-less message gives no place to look: %q", bare)
	}

	// A timeout has no failing container by construction; its message carries
	// the budget that expired instead of quoting output.
	timeout := buildFailureMessage(viewForBuildFault(build.FaultTimeout), build.Observation{Fault: build.FaultTimeout})
	if !strings.Contains(timeout, "time limit") {
		t.Errorf("timeout message does not name the expired budget: %q", timeout)
	}
}

// TestBuildFailureClassesStayDistinct guards w7/m82/t003's split: a tenant
// fault and an infra fault must keep producing different condition reasons and
// different tenant-facing sentences — m123 improves the message without
// collapsing the classification.
// A toolchain bex supplies that failed to arrive (w8/m148) reads as the
// platform's, with its own sentence, not "Build failed in the docker build
// step:" followed by a digest.
func TestBuildFailureMessageNamesAPlatformFetch(t *testing.T) {
	for _, tc := range []struct {
		fetch build.PlatformFetch
		want  string
	}{
		{build.PlatformFetch{Tool: "Hugo toolchain", Host: "github.com", Status: "504"}, "bex could not download its Hugo toolchain (HTTP 504 from github.com); this is a platform problem"},
		{build.PlatformFetch{Tool: "Hugo toolchain", Host: "github.com", ChecksumMismatch: true}, "bex could not download its Hugo toolchain (github.com served a file that did not match its pinned checksum); this is a platform problem"},
		{build.PlatformFetch{Tool: "FFmpeg toolchain", Host: "docker.io"}, "bex could not download its FFmpeg toolchain (from docker.io); this is a platform problem"},
	} {
		fetch := tc.fetch
		obs := build.Observation{
			Phase: build.PhaseFailed, Fault: build.FaultInfra, FailedStep: "docker build",
			Tail: "error: failed to solve: digest mismatch sha256:bef140a1", PlatformFetch: &fetch,
		}
		view := viewForBuildFault(obs.Fault)
		if got := buildFailureMessage(view, obs); !strings.HasPrefix(got, tc.want) || !strings.Contains(got, "trigger a new deploy to retry") || strings.Contains(got, "sha256") {
			t.Errorf("message = %q, want it to start %q and say to retry", got, tc.want)
		}
		if view.reason != appv1alpha1.ReasonBuildFailedInfrastructure || view.outcome != buildOutcomeInfraFailed {
			t.Errorf("view = %+v, want the infrastructure class", view)
		}
	}
	// Docker Hub refused every ask of a build that waited for it: another deploy
	// at once would be refused too (w8-routine/m1004).
	limited := build.Observation{Phase: build.PhaseFailed, Fault: build.FaultInfra,
		PlatformFetch: &build.PlatformFetch{Tool: "node:25.8.1-bookworm image", Host: "docker.io", Status: "429"}}
	const want = "Docker Hub limits how many images bex may download, and bex could not get its node:25.8.1-bookworm image (HTTP 429 from docker.io) " +
		"in the 15 minutes a build waits; this is a platform problem, not a problem with your code — wait an hour before you deploy again, and contact support if it keeps happening"
	if got := buildFailureMessage(viewForBuildFault(limited.Fault), limited); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

func TestBuildFailureClassesStayDistinct(t *testing.T) {
	tenant := viewForBuildFault(build.FaultTenant)
	infra := viewForBuildFault(build.FaultInfra)
	if tenant.reason == infra.reason {
		t.Fatalf("tenant and infra faults share condition reason %q", tenant.reason)
	}
	tenantMsg := buildFailureMessage(tenant, build.Observation{Fault: build.FaultTenant})
	infraMsg := buildFailureMessage(infra, build.Observation{Fault: build.FaultInfra})
	if tenantMsg == infraMsg {
		t.Fatalf("tenant and infra faults read identically: %q", tenantMsg)
	}
}

// TestBuildFailureMessageReadsBackAsTheBuildsOwnFailure is w8/393: bex-api
// closes a failed build's log with Render's `==> Build failed 😞` only when
// the reason says the build's own work failed. A tenant fault and an
// unclassified one, with or without a tail, must read back that way; an
// infrastructure fault, a platform fetch and a timeout must not.
func TestBuildFailureMessageReadsBackAsTheBuildsOwnFailure(t *testing.T) {
	for _, fault := range []build.Fault{build.FaultTenant, build.FaultNone} {
		for _, obs := range []build.Observation{
			{Fault: fault, FailedStep: "build command", Tail: "error: build command 'exit 3' exited with code 3"},
			{Fault: fault, FailedStep: "docker build"},
			{Fault: fault, Tail: "boom"},
			{Fault: fault},
		} {
			if msg := buildFailureMessage(viewForBuildFault(fault), obs); !appv1alpha1.IsBuildFailed(msg) {
				t.Errorf("%s: %q does not read back as the build's own failure", fault, msg)
			}
		}
	}
	fetch := build.PlatformFetch{Tool: "Hugo toolchain", Host: "github.com", Status: "504"}
	for _, obs := range []build.Observation{
		{Fault: build.FaultInfra, FailedStep: "image push", Tail: "error: 502"},
		{Fault: build.FaultInfra, FailedStep: "docker build", PlatformFetch: &fetch},
		{Fault: build.FaultTimeout},
	} {
		if msg := buildFailureMessage(viewForBuildFault(obs.Fault), obs); appv1alpha1.IsBuildFailed(msg) {
			t.Errorf("%s: %q reads as the build's own failure", obs.Fault, msg)
		}
	}
}

// TestEveryBuildFailureMessageOpensASentence is w3-routine/248: the reason a
// tenant reads on Notices, the Deploys row and Events opens a sentence, as
// Render's do, for every fault class with or without a tail. A toolchain bex
// could not download opens with the brand.
func TestEveryBuildFailureMessageOpensASentence(t *testing.T) {
	fetch := build.PlatformFetch{Tool: "Hugo toolchain", Host: "github.com", Status: "504"}
	for _, fault := range []build.Fault{build.FaultTenant, build.FaultInfra, build.FaultTimeout, build.FaultNone} {
		for _, obs := range []build.Observation{
			{Fault: fault, FailedStep: "build command", Tail: "error: build command 'exit 3' exited with code 3"},
			{Fault: fault, FailedStep: "docker build"},
			{Fault: fault, Tail: "boom"},
			{Fault: fault},
			{Fault: fault, OOMKilled: true, MemoryLimit: "8G"},
			{Fault: fault, MemoryPressureEvicted: true, Message: "Build stopped after two attempts were evicted because the build node ran low on memory."},
		} {
			msg := buildFailureMessage(viewForBuildFault(fault), obs)
			if first, _ := utf8.DecodeRuneInString(msg); !unicode.IsUpper(first) {
				t.Errorf("%s: %q opens in lower case", fault, msg)
			}
		}
	}
	if msg := buildFailureMessage(viewForBuildFault(build.FaultInfra), build.Observation{Fault: build.FaultInfra, PlatformFetch: &fetch}); !strings.HasPrefix(msg, "bex could not download its ") {
		t.Errorf("platform fetch: %q, want it to open with the brand", msg)
	}
}

// TestStampBuildRun pins the failure-path timing projection (w6/m123): a
// reported window lands on the App status attributed to the release
// generation; an unreported one (zero times) writes nothing, so bex-api leaves
// the deploy row's started_at honestly null instead of inheriting a stale or
// fabricated window.
func TestStampBuildRun(t *testing.T) {
	start := time.Date(2026, 8, 27, 19, 56, 10, 0, time.UTC)
	finish := start.Add(68 * time.Second)

	app := &appv1alpha1.App{}
	app.Generation = 4
	app.Status.ReleaseGeneration = 3

	stampBuildRun(app, start, finish)
	br := app.Status.BuildRun
	if br == nil || br.Generation != 3 {
		t.Fatalf("BuildRun = %+v, want release-generation 3 attribution", br)
	}
	gotStart, _ := time.Parse(time.RFC3339, br.StartedAt)
	gotFinish, _ := time.Parse(time.RFC3339, br.FinishedAt)
	if !gotStart.Equal(start) || !gotFinish.Equal(finish) {
		t.Fatalf("window = %s..%s, want %s..%s", br.StartedAt, br.FinishedAt, start, finish)
	}

	// An unknown window must not clobber nothing onto the status either way.
	fresh := &appv1alpha1.App{}
	stampBuildRun(fresh, time.Time{}, time.Time{})
	if fresh.Status.BuildRun != nil {
		t.Fatalf("zero window stamped %+v, want nil", fresh.Status.BuildRun)
	}
}

// w33/m590: a build that ran out of its memory reads Render's sentence with
// the limit, "Ran out of memory (used over 8GB) while building your code",
// and what to do, never the infrastructure sentence; it is the tenant's in
// the metrics and the condition, and bex-api closes its log as a build
// failure.
func TestABuildThatRanOutOfMemorySaysSo(t *testing.T) {
	obs := build.Observation{
		Phase: build.PhaseFailed, Fault: build.FaultTenant, OOMKilled: true, MemoryLimit: "8G",
		FailedStep: "build command", Tail: "vite v5.4.0 building SSR bundle for production...",
	}
	view := viewForBuildFault(obs.Fault)
	if view.outcome != buildOutcomeUserFailed || view.reason != appv1alpha1.ReasonBuildFailedUserError {
		t.Errorf("view = %+v, want the tenant's class", view)
	}
	msg := buildFailureMessage(view, obs)
	if !strings.HasPrefix(msg, "Ran out of memory (used over 8GB) while building your code. ") ||
		!strings.Contains(msg, "NODE_OPTIONS=--max-old-space-size") {
		t.Errorf("message = %q, want Render's sentence with the 8GB limit and the remedy", msg)
	}
	if strings.Contains(msg, "infrastructure") || strings.Contains(msg, "retry") {
		t.Errorf("message = %q blames the platform", msg)
	}
	if !appv1alpha1.IsBuildFailed(msg) || !appv1alpha1.IsBuildOutOfMemory(msg) {
		t.Errorf("%q does not read back as a build that ran out of memory", msg)
	}
}

// The build's OOM and exit ride status.buildRun beside its window, under the
// release generation bex-api attributes them to, and the next build's window
// replaces them (w33/m590, w6/396).
func TestStampBuildFailure(t *testing.T) {
	start := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	oom := build.Observation{OOMKilled: true, MemoryLimit: "8G", ExitCode: new(int32(137))}

	app := &appv1alpha1.App{}
	app.Status.ReleaseGeneration = 3
	stampBuildRun(app, start, start.Add(time.Minute))
	stampBuildFailure(app, oom)
	if br := app.Status.BuildRun; br == nil || br.Generation != 3 || !br.OOMKilled || br.MemoryLimit != "8G" || br.ExitCode == nil || *br.ExitCode != 137 || br.StartedAt == "" {
		t.Fatalf("BuildRun = %+v, want generation 3's window with its OOM and exit 137", br)
	}

	// A window the Job never reported still records the OOM, and never on
	// an earlier release's record.
	app.Status.ReleaseGeneration = 4
	stampBuildRun(app, time.Time{}, time.Time{})
	stampBuildFailure(app, oom)
	if br := app.Status.BuildRun; br == nil || br.Generation != 4 || !br.OOMKilled || br.StartedAt != "" {
		t.Fatalf("BuildRun = %+v, want generation 4's OOM alone", br)
	}

	// A build that exited records its exit alone.
	app.Status.ReleaseGeneration = 5
	stampBuildRun(app, start, start.Add(time.Minute))
	stampBuildFailure(app, build.Observation{ExitCode: new(int32(2))})
	if br := app.Status.BuildRun; br == nil || br.Generation != 5 || br.OOMKilled || br.ExitCode == nil || *br.ExitCode != 2 || br.StartedAt == "" {
		t.Fatalf("BuildRun = %+v, want generation 5's window with exit 2", br)
	}

	app.Status.ReleaseGeneration = 6
	stampBuildRun(app, start, start.Add(time.Minute))
	stampBuildFailure(app, build.Observation{})
	if br := app.Status.BuildRun; br == nil || br.OOMKilled || br.MemoryLimit != "" || br.ExitCode != nil {
		t.Fatalf("BuildRun = %+v, want the next build's window without the OOM or an exit", br)
	}
}
