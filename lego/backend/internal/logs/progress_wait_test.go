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

package logs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// --- m99: a queued deploy says why it waits ---
//
// The operator already writes the wait to the App's `Ready` condition; before
// m99 bex-api dropped it, so an 8¾-minute capacity wait read exactly like a
// stuck deploy (`==> Build queued`, then silence). These tests pin what a
// tenant is now told — and, just as load-bearing, what it is NOT told.

const workspaceCapMessage = "workspace has 2/2 concurrent builds active; waiting for a slot"

// queuedWaitDeploy is a repo-backed row still queued: created, never started.
func queuedWaitDeploy() DeployProgress {
	return DeployProgress{
		ID:        "dep-queued-1",
		Status:    "queued",
		Commit:    "abc1234def5678",
		CreatedAt: time.Date(2026, 9, 14, 10, 23, 1, 0, time.UTC),
	}
}

// waitingApp is a repo-backed App parked in PhaseBuilding with one wait reason
// on its current generation's Ready condition — exactly the shape the operator
// leaves behind while a build waits for a slot, a node, or a registry credential.
func waitingApp(name, reason, message string) *appv1alpha1.App {
	app := sampleApp(name)
	app.Spec.Repo = "https://github.com/x/y.git"
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.Conditions = []metav1.Condition{{
		Type:               appv1alpha1.ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: app.Generation,
		LastTransitionTime: metav1.NewTime(time.Date(2026, 9, 14, 10, 23, 1, 0, time.UTC)),
	}}
	return app
}

// queuedWaitService wires a store-backed build read over one queued row.
func queuedWaitService(t *testing.T, app *appv1alpha1.App, extra ...client.Object) *Service {
	t.Helper()
	svc := newService(nil, append([]client.Object{app}, extra...)...)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{queuedWaitDeploy()}, nil
	}
	return svc
}

// buildNarration is the messages of app's deploy story, its build's lines and
// its rollout's, which a type=app&type=build read answers (w6/m1166).
func buildNarration(t *testing.T, svc *Service, app string) []string {
	t.Helper()
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: app, Types: []string{LogTypeApp, LogTypeBuild}})
	if err != nil {
		t.Fatalf("QueryLogs(type=app&type=build): %v", err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Message)
	}
	return out
}

// TestQueuedDeployNarratesTheWorkspaceBuildSlotWait is the milestone's first
// definition-of-done bullet: the tenant's own workspace cap is named, with its
// own counts, right under the queued line.
func TestQueuedDeployNarratesTheWorkspaceBuildSlotWait(t *testing.T) {
	svc := queuedWaitService(t, waitingApp("web", appv1alpha1.ReasonBuildQueued, workspaceCapMessage))
	got := buildNarration(t, svc, "web")
	want := []string{
		"==> Build queued",
		"==> Waiting for a build slot: this workspace has 2/2 builds running",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("queued narration = %v, want %v", got, want)
	}
}

// TestQueuedWaitCopyNeverLeaksAnotherTenantsActivity is the leak guard. The
// cluster-wide cap counts OTHER tenants' builds and the scheduler wait quotes a
// Kubernetes message naming nodes and taints; neither may reach a tenant. Only
// the one provably workspace-scoped message shape renders operator digits.
func TestQueuedWaitCopyNeverLeaksAnotherTenantsActivity(t *testing.T) {
	for _, tc := range []struct {
		name    string
		reason  string
		message string
		want    string
	}{
		{"workspace cap", appv1alpha1.ReasonBuildQueued, workspaceCapMessage,
			"==> Waiting for a build slot: this workspace has 2/2 builds running"},
		{"cluster cap", appv1alpha1.ReasonBuildQueued, "cluster has 4/4 concurrent builds active; waiting for a slot",
			waitLineNeutral},
		{"scheduler wait", appv1alpha1.ReasonBuildQueued, "Waiting for build capacity: 0/7 nodes are available: 7 Insufficient cpu",
			waitLineNeutral},
		{"lost the last slot", appv1alpha1.ReasonBuildQueued, "A concurrent dispatch took the last build slot; waiting for a slot",
			waitLineNeutral},
		{"message a newer operator invents", appv1alpha1.ReasonBuildQueued, "tenant tea-other is hogging 9 builders on node-3",
			waitLineNeutral},
		{"empty message", appv1alpha1.ReasonBuildQueued, "", waitLineNeutral},
		{"registry credentials", appv1alpha1.ReasonRegistryCredsPending, "Waiting for the registry to accept this app's build credential",
			waitLineRegistryCreds},
		{"queued database before build", appv1alpha1.ReasonBuildQueued, "Waiting for linked database dpg-umami to become available before building",
			"==> Waiting for linked database dpg-umami to become available before building"},
		{"queued key value before build", appv1alpha1.ReasonBuildQueued, "Waiting for linked Key Value red-umami to become available before building",
			"==> Waiting for linked Key Value red-umami to become available before building"},
		{"queued datastore secret before build", appv1alpha1.ReasonBuildQueued, "Waiting for a linked datastore's connection details before building",
			"==> Waiting for a linked datastore's connection details before building"},
		{"forged database id before build", appv1alpha1.ReasonBuildQueued, "Waiting for linked database ../secret to become available before building",
			waitLineNeutral},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := queuedWaitService(t, waitingApp("web", tc.reason, tc.message))
			got := buildNarration(t, svc, "web")
			if len(got) != 2 || got[1] != tc.want {
				t.Fatalf("narration = %v, want [\"==> Build queued\" %q]", got, tc.want)
			}
			if tc.want != waitLineNeutral {
				return
			}
			// The neutral line is a fixed constant, so nothing the operator
			// wrote can survive into it — least of all a count of builds this
			// tenant does not own.
			if strings.ContainsAny(got[1], "0123456789") {
				t.Errorf("neutral wait line %q carries a count — a tenant must not learn platform capacity", got[1])
			}
		})
	}
}

// TestQueuedWaitLineIsAbsentWithoutAReadableReason is the failure mode: an App
// with no Ready condition, or one stamped for a superseded generation, says
// nothing extra rather than guessing.
func TestQueuedWaitLineIsAbsentWithoutAReadableReason(t *testing.T) {
	bare := sampleApp("web")
	bare.Spec.Repo = "https://github.com/x/y.git"
	if got := buildNarration(t, queuedWaitService(t, bare), "web"); !slices.Equal(got, []string{"==> Build queued"}) {
		t.Errorf("no Ready condition => %v, want the bare queued line", got)
	}

	stale := waitingApp("web", appv1alpha1.ReasonBuildQueued, workspaceCapMessage)
	stale.Generation = 7 // the condition still reports generation 0
	if got := buildNarration(t, queuedWaitService(t, stale), "web"); !slices.Equal(got, []string{"==> Build queued"}) {
		t.Errorf("stale-generation condition => %v, want the bare queued line", got)
	}

	running := waitingApp("web", appv1alpha1.ReasonBuilding, "Building image from https://github.com/x/y.git")
	if got := buildNarration(t, queuedWaitService(t, running), "web"); !slices.Equal(got, []string{"==> Build queued"}) {
		t.Errorf("Building reason => %v, want no wait line", got)
	}
}

// TestNonQueuedRowsKeepTheirNarrationByteIdentical is the control: a wait
// reason lingering on the App must not add a line to a row that has already
// started or finished, and the pre-m99 lines are unchanged.
func TestNonQueuedRowsKeepTheirNarrationByteIdentical(t *testing.T) {
	app := waitingApp("web", appv1alpha1.ReasonBuildQueued, workspaceCapMessage)
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	row := inFlightDeploy() // build_in_progress: created + started
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}
	want := []string{"==> Build queued", "==> Building from https://github.com/x/y.git@abc1234"}
	if got := buildNarration(t, svc, "web"); !slices.Equal(got, want) {
		t.Fatalf("in-flight narration = %v, want %v", got, want)
	}
}

// TestQueuedWaitNarrationIsNotSourcedFromFailureReason keeps `failureReason`
// terminal-only on the narration side: a live wait must never be rendered from
// the field that means "this deploy failed" (the row carries none while it
// waits, and if one somehow existed it would still not surface here).
func TestQueuedWaitNarrationIsNotSourcedFromFailureReason(t *testing.T) {
	app := waitingApp("web", appv1alpha1.ReasonBuildQueued, workspaceCapMessage)
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	row := queuedWaitDeploy()
	row.FailureReason = "The build never started: " + workspaceCapMessage
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}
	for _, msg := range buildNarration(t, svc, "web") {
		if strings.Contains(msg, "The build never started") {
			t.Fatalf("queued narration %q rendered a terminal failureReason", msg)
		}
	}
}

// TestQueuedWaitLineIsIdenticalOnEveryLogSurface is t003: the line is produced
// once, in the core verb, so REST `GET /v1/logs`, GraphQL `logs` and the MCP
// `list_logs` tool carry it byte for byte. Driving all three in one test is the
// point — asserting each in isolation would not catch an adapter that rewrote
// or truncated it.
func TestQueuedWaitLineIsIdenticalOnEveryLogSurface(t *testing.T) {
	const wantLine = "==> Waiting for a build slot: this workspace has 2/2 builds running"
	// The wait line is stamped at the fixture's transition; a read without a
	// startTime reads only the last seven days (w6/350).
	const since = "2026-09-14T10:00:00Z"
	svc := queuedWaitService(t, waitingApp("web", appv1alpha1.ReasonBuildQueued, workspaceCapMessage))

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/logs?resource=web&type=build&startTime="+since, nil))
	var env renderLogList
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode REST logs: %v (body %s)", err, rec.Body.String())
	}
	var restLine string
	for _, l := range env.Logs {
		if strings.HasPrefix(l.Message, "==> Waiting") {
			restLine = l.Message
		}
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	data := runQuery(t, schema, `{ logs(resource:"web", type:"build", startTime:"`+since+`") { logs { message } } }`)
	var gqlLine string
	for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
		msg, _ := row.(map[string]any)["message"].(string)
		if strings.HasPrefix(msg, "==> Waiting") {
			gqlLine = msg
		}
	}

	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("mcp client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{"web"}, "type": []string{LogTypeBuild}, "startTime": since,
	}})
	if err != nil || out.IsError {
		t.Fatalf("list_logs = %+v, err %v", out, err)
	}
	var mcpEnv struct {
		Logs []struct {
			Message string `json:"message"`
		} `json:"logs"`
	}
	mcpText := out.Content[0].(*mcp.TextContent).Text
	if err := json.Unmarshal([]byte(mcpText), &mcpEnv); err != nil {
		t.Fatalf("decode MCP list_logs payload: %v (%s)", err, mcpText)
	}
	var mcpLine string
	for _, l := range mcpEnv.Logs {
		if strings.HasPrefix(l.Message, "==> Waiting") {
			mcpLine = l.Message
		}
	}

	if restLine != wantLine {
		t.Errorf("REST line = %q, want %q", restLine, wantLine)
	}
	if gqlLine != restLine {
		t.Errorf("GraphQL line = %q, REST line = %q — the surfaces have drifted", gqlLine, restLine)
	}
	if mcpLine != restLine {
		t.Errorf("MCP line = %q, REST line = %q — the surfaces have drifted", mcpLine, restLine)
	}
}

// TestBuildTailReEmitsOnlyWhenTheWaitReasonChanges is the re-emission contract:
// the SSE tail (the fourth surface, which shares this producer) narrates the
// CURRENT reason, once per distinct reason — not once per poll.
func TestBuildTailReEmitsOnlyWhenTheWaitReasonChanges(t *testing.T) {
	pending := buildPodFor("web", "bld-web-gen-1-wait", "builds", "buildkit", time.Unix(1, 0))
	pending.Status = corev1.PodStatus{Phase: corev1.PodPending}
	app := waitingApp("web", appv1alpha1.ReasonBuildQueued, workspaceCapMessage)
	svc := newService(map[string][]string{
		pending.Name: {"2026-09-14T10:31:40Z #1 real build line"},
	}, app, pending)
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 5 * time.Millisecond
	// The row never leaves its build here; the close wait is not under test.
	svc.BuildCloseWait = 20 * time.Millisecond
	// Advance only after the tail has polled each reason three times. A timed
	// writer can overwrite a transient reason before a loaded reader sees it;
	// this synchronous source seam proves deduplication across actual polls.
	polls := 0
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		polls++
		switch polls {
		case 4:
			setWaitReason(t, svc, "web", appv1alpha1.ReasonBuildQueued, "workspace has 1/2 concurrent builds active; waiting for a slot")
		case 7:
			setWaitReason(t, svc, "web", appv1alpha1.ReasonRegistryCredsPending, "Waiting for the registry to accept this app's build credential")
		case 10:
			started := buildPodFor("web", pending.Name, "builds", "buildkit", time.Unix(1, 0))
			var cur corev1.Pod
			if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "builds", Name: pending.Name}, &cur); err != nil {
				t.Fatalf("get build pod: %v", err)
			}
			started.ResourceVersion = cur.ResourceVersion
			if err := svc.Client.Status().Update(context.Background(), started); err != nil {
				t.Fatalf("flip pod to Running: %v", err)
			}
		}
		return []DeployProgress{queuedWaitDeploy()}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var msgs []string
	if err := svc.FollowLogs(ctx, LogQuery{App: "web", Types: []string{LogTypeBuild}}, func(e LogEntry) error {
		msgs = append(msgs, e.Message)
		return nil
	}); err != nil {
		t.Fatalf("FollowLogs: %v", err)
	}
	want := []string{
		"==> Build queued",
		"==> Waiting for a build slot: this workspace has 2/2 builds running",
		"==> Waiting for a build slot: this workspace has 1/2 builds running",
		waitLineRegistryCreds,
		"#1 real build line",
	}
	if !slices.Equal(msgs, want) {
		t.Fatalf("tail = %v,\nwant one line per distinct reason (never per poll): %v", msgs, want)
	}
}

// setWaitReason rewrites the App's Ready condition mid-tail, the way a
// reconcile does.
func setWaitReason(t *testing.T, svc *Service, name, reason, message string) {
	t.Helper()
	ctx := context.Background()
	var cur appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &cur); err != nil {
		t.Errorf("get app: %v", err)
		return
	}
	cur.Status.Conditions[0].Reason = reason
	cur.Status.Conditions[0].Message = message
	if err := svc.Client.Update(ctx, &cur); err != nil {
		t.Errorf("update app condition: %v", err)
	}
}

// --- w4/m110 t004: no build, no build narration ---
//
// Every repo-backed deploy used to be narrated as a build, because the two
// lines were synthesized from the row's own timestamps. Live on 2026-09-17,
// three config-change deploys that reused the active artifact (13-30s, no
// build steps, no Build events, same image digest) each logged
// `==> Build queued` / `==> Building from …@039c347` and read as builds. The
// rollback told the same story about its intentional reuse.

// buildLessRow is a terminal repo-backed deploy the Events tab has no
// build_started fact for — the shape of a reuse rollout.
func buildLessRow() DeployProgress {
	d := inFlightDeploy()
	d.Status = "live"
	d.FinishedAt = d.StartedAt.Add(13 * time.Second)
	d.Built = false
	return d
}

func TestBuildlessDeployNarratesTheRolloutNotABuild(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	row := buildLessRow()
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}

	got := buildNarration(t, svc, "web")
	for _, line := range got {
		if strings.Contains(line, "Build queued") || strings.Contains(line, "Building from") {
			t.Fatalf("buildless deploy claims a build: %v", got)
		}
	}
	want := []string{"==> Deploy queued", "==> Rolling out the current release", rendersLive}
	if !slices.Equal(got, want) {
		t.Fatalf("buildless narration = %v, want %v", got, want)
	}
}

// A rollback carries the exact image it restores, so it names it rather than
// claiming a build of the commit that image happens to hold.
func TestRollbackNarratesTheRestoredImage(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	row := buildLessRow()
	row.Image = "zot.example/ws/web:gen-1@sha256:f825b7"
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}

	want := []string{
		"==> Deploy queued",
		"==> Deploying image zot.example/ws/web:gen-1@sha256:f825b7",
		rendersLive,
	}
	if got := buildNarration(t, svc, "web"); !slices.Equal(got, want) {
		t.Fatalf("rollback narration = %v, want %v", got, want)
	}
}

// The control: a deploy that DID build keeps its lines byte-identical.
func TestBuiltDeployKeepsItsBuildNarration(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	row := buildLessRow()
	row.Built = true
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}

	want := []string{
		"==> Build queued",
		"==> Building from https://github.com/x/y.git@abc1234",
		rendersLive,
	}
	if got := buildNarration(t, svc, "web"); !slices.Equal(got, want) {
		t.Fatalf("built narration = %v, want %v", got, want)
	}
}

// An OPEN deploy keeps the build story: build_started is written as the
// reconciler observes the dispatch, so a row still in flight may simply not
// have its fact yet, and a still-queued row has none by design. Only a
// terminal row with no fact is settled evidence that no build ran.
func TestOpenDeployIsNotAccusedOfSkippingItsBuild(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	row := inFlightDeploy() // no FinishedAt, Built false
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}

	want := []string{"==> Build queued", "==> Building from https://github.com/x/y.git@abc1234"}
	if got := buildNarration(t, svc, "web"); !slices.Equal(got, want) {
		t.Fatalf("in-flight narration = %v, want %v", got, want)
	}
}

// w6/184: an image service queued while a linked Database or Key Value finishes
// provisioning narrates what it waited for in its deploy log, and falls back to
// a neutral line if the operator writes an unrecognised message.
func TestQueuedImageDeployNarratesDatastoreWait(t *testing.T) {
	for _, tc := range []struct {
		name    string
		message string
		want    string
	}{
		{
			name:    "linked database",
			message: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonWaitingDatabase, appv1alpha1.DeployReasonParam{Name: "database", Value: "dpg-umami"}),
			want:    "==> Waiting for linked database dpg-umami to become available",
		},
		{
			name:    "linked key value",
			message: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonWaitingKeyValue, appv1alpha1.DeployReasonParam{Name: "keyvalue", Value: "red-umami"}),
			want:    "==> Waiting for linked Key Value red-umami to become available",
		},
		{
			name:    "forged message falls back to neutral datastore line",
			message: "Waiting for linked database tea-other/secret to become available",
			want:    waitLineDatastore,
		},
		{
			name:    "free-form operator message falls back to neutral datastore line",
			message: "node-3 is busy",
			want:    waitLineDatastore,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("umami")
			app.Spec.Image = "ghcr.io/umami-software/umami:3"
			app.Status.Phase = appv1alpha1.PhaseDeploying
			app.Status.Conditions = []metav1.Condition{{
				Type:               appv1alpha1.ConditionReady,
				Status:             metav1.ConditionFalse,
				Reason:             appv1alpha1.ReasonDatastorePending,
				Message:            tc.message,
				ObservedGeneration: app.Generation,
				LastTransitionTime: metav1.NewTime(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)),
			}}
			svc := newService(nil, app)
			svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
				return []DeployProgress{{
					ID:        "dep-umami-1",
					Status:    "queued",
					Image:     app.Spec.Image,
					CreatedAt: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC),
				}}, nil
			}
			got := buildNarration(t, svc, "umami")
			want := []string{"==> Deploy queued", tc.want}
			if !slices.Equal(got, want) {
				t.Fatalf("narration = %v, want %v", got, want)
			}
		})
	}
}

// w6/189: a Blueprint service queued while a linked sibling service finishes
// its first deploy narrates what it waited for in its deploy log (both for
// prebuilt image services and source builds), falling back to a neutral line
// on any unrecognised or forged operator message.
func TestQueuedDeployNarratesServiceWait(t *testing.T) {
	t.Run("image deploy waiting on linked service", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			message string
			want    string
		}{
			{
				name:    "linked service",
				message: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonWaitingService, appv1alpha1.DeployReasonParam{Name: "service", Value: "srv-clickhouse"}),
				want:    "==> Waiting for linked service srv-clickhouse to go live",
			},
			{
				name:    "forged id falls back to neutral service line",
				message: "Waiting for linked service tea-other/srv to go live",
				want:    waitLineService,
			},
			{
				name:    "free-form operator message falls back to neutral service line",
				message: "node-3 is busy",
				want:    waitLineService,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				app := sampleApp("langfuse")
				app.Spec.Image = "docker.io/langfuse/langfuse:4"
				app.Status.Phase = appv1alpha1.PhaseDeploying
				app.Status.Conditions = []metav1.Condition{{
					Type:               appv1alpha1.ConditionReady,
					Status:             metav1.ConditionFalse,
					Reason:             appv1alpha1.ReasonServicePending,
					Message:            tc.message,
					ObservedGeneration: app.Generation,
					LastTransitionTime: metav1.NewTime(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)),
				}}
				svc := newService(nil, app)
				svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
				svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
					return []DeployProgress{{
						ID:        "dep-langfuse-1",
						Status:    "queued",
						Image:     app.Spec.Image,
						CreatedAt: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC),
					}}, nil
				}
				got := buildNarration(t, svc, "langfuse")
				want := []string{"==> Deploy queued", tc.want}
				if !slices.Equal(got, want) {
					t.Fatalf("narration = %v, want %v", got, want)
				}
			})
		}
	})

	t.Run("source build waiting on linked service", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			message string
			want    string
		}{
			{
				name:    "linked service before building",
				message: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedService, appv1alpha1.DeployReasonParam{Name: "service", Value: "srv-history"}),
				want:    "==> Waiting for linked service srv-history to go live before building",
			},
			{
				name:    "forged id falls back to neutral capacity line",
				message: "Waiting for linked service ../bad to go live before building",
				want:    waitLineNeutral,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				app := sampleApp("temporal-worker")
				app.Spec.Repo = "https://github.com/render-examples/temporal"
				app.Status.Phase = appv1alpha1.PhaseBuilding
				app.Status.Conditions = []metav1.Condition{{
					Type:               appv1alpha1.ConditionReady,
					Status:             metav1.ConditionFalse,
					Reason:             appv1alpha1.ReasonBuildQueued,
					Message:            tc.message,
					ObservedGeneration: app.Generation,
					LastTransitionTime: metav1.NewTime(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)),
				}}
				svc := newService(nil, app)
				svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
				svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
					return []DeployProgress{{
						ID:        "dep-worker-1",
						Status:    "queued",
						Repo:      app.Spec.Repo,
						CreatedAt: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC),
					}}, nil
				}
				got := buildNarration(t, svc, "temporal-worker")
				want := []string{"==> Build queued", tc.want}
				if !slices.Equal(got, want) {
					t.Fatalf("narration = %v, want %v", got, want)
				}
			})
		}
	})
}
