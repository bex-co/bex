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

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type failingAutoscalingEventStore struct {
	Store
	failKey string
}

func (s *failingAutoscalingEventStore) InsertServiceEventFacts(ctx context.Context, facts []ServiceEventFact) error {
	for i, fact := range facts {
		if s.failKey == fact.SourceKey {
			if err := s.Store.InsertServiceEventFacts(ctx, facts[:i]); err != nil {
				return err
			}
			return errors.New("test event store unavailable")
		}
	}
	return s.Store.InsertServiceEventFacts(ctx, facts)
}

func TestAutoscalingRelistRecoversSupersededTransitions(t *testing.T) {
	ctx := t.Context()
	rec, store, cl := newTestReconciler(t)
	appID := "srv-test"
	start := time.Now().UTC().Truncate(time.Second)
	transition := func(id string, from, to int32, at time.Time) appv1alpha1.AutoscalingStatus {
		return appv1alpha1.AutoscalingStatus{
			TransitionID: id, FromReplicas: from, ToReplicas: to, StartedAt: at.Format(time.RFC3339Nano),
			State: appv1alpha1.AutoscalingTransitionEnded, FinishedAt: at.Add(time.Second).Format(time.RFC3339Nano),
		}
	}
	first := transition("first", 1, 5, start)
	second := transition("second", 5, 3, start.Add(time.Second))
	current := transition("current", 3, 2, start.Add(2*time.Second))
	current.State = appv1alpha1.AutoscalingTransitionStarted
	current.FinishedAt = ""
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "service"},
		Status: appv1alpha1.AppStatus{
			SupersededAutoscaling: []appv1alpha1.AutoscalingStatus{first, second},
			Autoscaling:           &current,
		},
	}
	if err := cl.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	failure := &failingAutoscalingEventStore{Store: store, failKey: "autoscaling:srv-test:second:ended"}
	rec.Store = failure
	rec.recordAutoscalingObservations(ctx, appID, app)
	readApp := func() *appv1alpha1.App {
		t.Helper()
		var observed appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &observed); err != nil {
			t.Fatal(err)
		}
		return &observed
	}
	if observed := readApp(); observed.Annotations[appv1alpha1.AnnotationAutoscalingObserved] != "" {
		t.Fatalf("acknowledged superseded transitions before storing all their facts: %v", observed.Annotations)
	}
	if _, ok := store.eventFacts["autoscaling:srv-test:current:started"]; ok {
		t.Fatal("published a replacement while its predecessor's end was missing")
	}

	// A relist only sees the latest status. Replay stores both completed
	// transitions and the current start once, then acknowledges the prefix.
	failure.failKey = ""
	rec.recordAutoscalingObservations(ctx, appID, readApp())
	rec.recordAutoscalingObservations(ctx, appID, readApp())
	if observed := readApp(); observed.Annotations[appv1alpha1.AnnotationAutoscalingObserved] != "second" ||
		len(observed.PendingAutoscalingSupersessions()) != 0 {
		t.Fatalf("completed transitions weren't acknowledged: %v", observed.Annotations)
	}
	want := []struct {
		key      string
		from, to int32
	}{
		{"first:started", 1, 5}, {"first:ended", 1, 5},
		{"second:started", 5, 3}, {"second:ended", 5, 3},
		{"current:started", 3, 2},
	}
	if len(store.eventFacts) != len(want) {
		t.Fatalf("want exactly five facts, got %+v", store.eventFacts)
	}
	for _, expected := range want {
		fact, ok := store.eventFacts["autoscaling:"+appID+":"+expected.key]
		if !ok || fact.FromCount == nil || fact.ToCount == nil || *fact.FromCount != expected.from || *fact.ToCount != expected.to {
			t.Errorf("fact %s = %+v, want %d to %d", expected.key, fact, expected.from, expected.to)
		}
	}
}

func TestAppendAutoscalingFactsCarriesUtilizationToEnded(t *testing.T) {
	startedAt := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(30 * time.Second)
	transition := &appv1alpha1.AutoscalingStatus{
		TransitionID:  "tr-1",
		FromReplicas:  1,
		ToReplicas:    3,
		State:         appv1alpha1.AutoscalingTransitionEnded,
		StartedAt:     startedAt.Format(time.RFC3339Nano),
		FinishedAt:    finishedAt.Format(time.RFC3339Nano),
		CurrentCPU:    new(int32(92)),
		TargetCPU:     new(int32(70)),
		CurrentMemory: new(int32(65)),
		TargetMemory:  new(int32(80)),
	}
	facts := appendAutoscalingFacts(nil, "srv-1", transition)
	if len(facts) != 2 {
		t.Fatalf("got %d facts, want 2: %+v", len(facts), facts)
	}
	for _, f := range facts {
		if f.CurrentCPU == nil || *f.CurrentCPU != 92 ||
			f.TargetCPU == nil || *f.TargetCPU != 70 ||
			f.CurrentMemory == nil || *f.CurrentMemory != 65 ||
			f.TargetMemory == nil || *f.TargetMemory != 80 {
			t.Errorf("fact %s utilization = (%v,%v,%v,%v), want (92,70,65,80)",
				f.Type, f.CurrentCPU, f.TargetCPU, f.CurrentMemory, f.TargetMemory)
		}
		args := f.insertArgs()
		if args[20] == nil || args[21] == nil || args[22] == nil || args[23] == nil {
			t.Errorf("fact %s insertArgs dropped utilization: %v", f.Type, args[20:24])
		}
	}
	nonScaling := ServiceEventFact{
		Type:       EventFactServerFailed,
		CurrentCPU: new(int32(92)), TargetCPU: new(int32(70)),
	}.insertArgs()
	for idx := 20; idx <= 23; idx++ {
		if nonScaling[idx].(*int32) != nil {
			t.Errorf("non-autoscaling insertArgs[%d] = %v, want nil", idx, nonScaling[idx])
		}
	}
	if got, ok := pairedAutoscalingStartedKey("autoscaling:srv-1:tr-1:ended"); !ok || got != "autoscaling:srv-1:tr-1:started" {
		t.Errorf("pairedAutoscalingStartedKey = (%q, %v), want (autoscaling:srv-1:tr-1:started, true)", got, ok)
	}
	if _, ok := pairedAutoscalingStartedKey("server-failed:srv-1:ended"); ok {
		t.Errorf("pairedAutoscalingStartedKey matched non-autoscaling key")
	}
}

func newTestReconciler(t *testing.T) (*Reconciler, *memStore, client.Client) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).Build()
	store := newMemStore()
	return NewReconciler(cl, store), store, cl
}

// TestReconcilePassObservesWithItsReadTimes: every observation a pass records
// says when the pass read the spec and the App statuses it comes from, so the
// event checkpoint can refuse one older than what it holds (w3-routine/250).
func TestReconcilePassObservesWithItsReadTimes(t *testing.T) {
	ctx := context.Background()
	rec, st, _ := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "nginx:1.27-alpine", Port: 80, Replicas: 1, Tier: "free"})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	before := time.Now().UTC()
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe: %v", err)
	}
	after := time.Now().UTC()
	st.mu.Lock()
	obs, ok := st.eventCheckpoints[row.ID]
	st.mu.Unlock()
	if !ok {
		t.Fatal("the pass recorded no observation")
	}
	if obs.SpecReadAt.Before(before) || obs.StatusReadAt.Before(obs.SpecReadAt) || obs.At.Before(obs.StatusReadAt) || obs.At.After(after) {
		t.Fatalf("spec read %s, status read %s, observed %s; want the pass's spec read, then its status read, then the observation, within [%s, %s]",
			obs.SpecReadAt, obs.StatusReadAt, obs.At, before, after)
	}
}

func TestObservedImagePullFailureIsImmediateAndGenerationScoped(t *testing.T) {
	at := metav1.NewTime(time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC))
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 7},
		Spec:       appv1alpha1.AppSpec{Image: "registry.invalid/missing:never"},
		Status: appv1alpha1.AppStatus{
			ReleaseGeneration: 7,
			Conditions: []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "ImagePullBackOff",
				ObservedGeneration: 7, LastTransitionTime: at,
			}},
		},
	}
	open := Deploy{ID: "dep-image", AppID: "srv-image", Image: app.Spec.Image, Generation: 7}
	before := time.Now()
	fact, ok := observedImagePullFailure(open, app)
	if !ok || fact.SourceKey != "deploy:dep-image:image_pull_failed" || fact.Type != EventFactImagePullFailed ||
		fact.DeployID != open.ID || fact.Image != open.Image || fact.ReasonCode != EventReasonImagePullBackoff {
		t.Fatalf("image-pull fact = %+v, %v", fact, ok)
	}
	// Dated when it is seen, not when Ready went False (w32/036).
	if fact.At.Before(before) || fact.At.After(time.Now()) {
		t.Fatalf("image-pull fact at %s, want this observation's time, not Ready's transition at %s", fact.At, at.Time)
	}
	open.Generation = 6
	if _, ok := observedImagePullFailure(open, app); ok {
		t.Fatal("stale release generation emitted an image-pull fact")
	}
}

// w32/036: a first image deploy whose registry never answered waits up to 15
// minutes with Ready False (ImageRegistryUnavailable), then fails with Ready
// False (ImagePullFailed). Ready's status does not change, so its
// LastTransitionTime stays at the wait's start; the image_pull_failed event
// was dated there, 15 minutes before the pull failed and the deploy ended.
func TestImagePullFailureAfterARegistryWaitIsDatedWhenItFails(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	const image = "qa.invalid/qa/none:v1"
	row, _ := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: image, Port: 80, Replicas: 1, Tier: "free"})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	history, _ := st.ListDeploys(ctx, row.ID, DeployFilter{})
	if len(history) != 1 {
		t.Fatalf("history = %+v, want the create deploy", history)
	}
	deployID := history[0].ID
	pullFailed := func() (ServiceEventFact, bool) {
		st.mu.Lock()
		defer st.mu.Unlock()
		fact, ok := st.eventFacts["deploy:"+deployID+":image_pull_failed"]
		return fact, ok
	}

	// The registry wait starts: Ready goes False.
	waitStarted := time.Now().Add(-15 * time.Minute).Truncate(time.Second)
	app := getApp(t, cl)
	app.Status.Phase, app.Status.ReleaseGeneration = appv1alpha1.PhaseDeploying, history[0].Generation
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: "ImageRegistryUnavailable",
		Message: "waiting for the image registry", ObservedGeneration: app.Generation, LastTransitionTime: metav1.NewTime(waitStarted),
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if d, _ := st.GetDeploy(ctx, row.ID, deployID); IsTerminalDeployStatus(d.Status) {
		t.Fatalf("deploy during the registry wait = %q, want open", d.Status)
	}
	if fact, ok := pullFailed(); ok {
		t.Fatalf("image_pull_failed recorded during the wait: %+v", fact)
	}

	// The wait expires: the operator's fail writes Ready False again, now
	// ImagePullFailed, through the same SetStatusCondition.
	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseFailed
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonImagePullFailed,
		Message:            "The registry qa.invalid did not answer the read of the image " + image + " for 15 minutes",
		ObservedGeneration: app.Generation,
	})
	if ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady); !ready.LastTransitionTime.Time.Equal(waitStarted) {
		t.Fatalf("setup: Ready's transition moved to %s; the operator's write keeps %s", ready.LastTransitionTime, waitStarted)
	}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	failedAt := time.Now()
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if d, _ := st.GetDeploy(ctx, row.ID, deployID); d.Status != DeployUpdateFailed {
		t.Fatalf("deploy after the wait = %q, want %q", d.Status, DeployUpdateFailed)
	}
	fact, ok := pullFailed()
	if !ok {
		t.Fatal("no image_pull_failed for the failed pull")
	}
	if fact.At.Before(failedAt) || fact.At.After(time.Now()) {
		t.Fatalf("image_pull_failed at %s, want the pass that saw the failure (from %s), not the wait's start %s", fact.At, failedAt, waitStarted)
	}
}

// TestBuildEndedStatus pins the build-outcome table (w7/m66): where the deploy
// has reached decides whether the build is over and with what status.
func TestBuildEndedStatus(t *testing.T) {
	cases := []struct{ name, current, next, want string }{
		{"created, still building", DeployCreated, "", ""},
		{"queued, still building", DeployQueued, "", ""},
		{"build in progress", DeployBuildInProgress, "", ""},
		{"build failed", DeployBuildInProgress, DeployBuildFailed, EventStatusFailed},
		{"advanced to pre-deploy", DeployBuildInProgress, DeployPreDeployInProgress, EventStatusSucceeded},
		{"advanced to update", DeployQueued, DeployUpdateInProgress, EventStatusSucceeded},
		{"fast path straight to live", DeployCreated, DeployLive, EventStatusSucceeded},
		{"pre-deploy failure ⇒ build still succeeded", DeployBuildInProgress, DeployPreDeployFailed, EventStatusSucceeded},
		{"update failure ⇒ build still succeeded", DeployUpdateInProgress, DeployUpdateFailed, EventStatusSucceeded},
		{"canceled during build", DeployBuildInProgress, DeployCanceled, EventStatusCanceled},
		{"canceled after build", DeployUpdateInProgress, DeployCanceled, EventStatusSucceeded},
	}
	for _, c := range cases {
		if got := buildEndedStatus(c.current, c.next); got != c.want {
			t.Errorf("%s: buildEndedStatus(%q, %q) = %q, want %q", c.name, c.current, c.next, got, c.want)
		}
	}
}

// TestBuildLifecycleFacts proves build_started rides the deploy's creation time
// and build_ended appears (with an outcome) only once the build is over. The
// row's Image is empty — a genuine repo build's row is born without one
// (CreateDeploy stamps the service's spec.image, "" for a repo-backed service).
func TestBuildLifecycleFacts(t *testing.T) {
	created := time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC)
	open := Deploy{ID: "dep-1", AppID: "srv-1", Status: DeployBuildInProgress, CreatedAt: created}

	building := buildLifecycleFacts(open, "", nil, nil)
	if len(building) != 1 || building[0].Type != EventFactBuildStarted ||
		building[0].SourceKey != "deploy:dep-1:build_started" || !building[0].At.Equal(created) {
		t.Fatalf("still-building facts = %+v, want a single build_started at created_at", building)
	}

	failed := buildLifecycleFacts(open, DeployBuildFailed, nil, nil)
	if len(failed) != 2 || failed[1].Type != EventFactBuildEnded ||
		failed[1].SourceKey != "deploy:dep-1:build_ended" || failed[1].Status != EventStatusFailed {
		t.Fatalf("failed-build facts = %+v, want build_started + build_ended(failed)", failed)
	}
}

// builtApp is an App whose release generation's build failed, out of its
// memory when oom (status.buildRun, w33/m590).
func builtApp(generation int64, oom bool) *appv1alpha1.App {
	app := &appv1alpha1.App{}
	app.Status.BuildRun = &appv1alpha1.BuildRunStatus{Generation: generation, StartedAt: "2026-11-23T09:00:00Z", FinishedAt: "2026-11-23T09:04:00Z"}
	if oom {
		app.Status.BuildRun.OOMKilled, app.Status.BuildRun.MemoryLimit = true, "8G"
		app.Status.BuildRun.ExitCode = new(int32(137))
	}
	return app
}

// builtAppExited is builtApp for a build that failed with exit status code.
func builtAppExited(generation int64, code int32) *appv1alpha1.App {
	app := builtApp(generation, false)
	app.Status.BuildRun.ExitCode = &code
	return app
}

// w33/m590, w6/396: the failed build_ended of a release whose build ran out
// of memory carries oom_killed and the limit, and one whose build exited
// carries its exit status; another release's record, a build that recorded
// neither, a build that succeeded and the build_started beside them carry
// nothing.
func TestBuildEndedCarriesTheReleasesOutOfMemory(t *testing.T) {
	ctx := context.Background()
	d := DesiredApp{App: App{Repo: "https://example.com/r.git", Type: appv1alpha1.TypeWebService}}
	for _, tc := range []struct {
		name   string
		status string
		app    *appv1alpha1.App
		want   string
	}{
		{"ran out of memory", DeployBuildFailed, builtApp(4, true), EventReasonOOMKilled + " 8G exit 137"},
		{"exited", DeployBuildFailed, builtAppExited(4, 2), "  exit 2"},
		{"failed otherwise", DeployBuildFailed, builtApp(4, false), " "},
		{"an older release ran out", DeployBuildFailed, builtApp(3, true), " "},
		{"an older release exited", DeployBuildFailed, builtAppExited(3, 1), " "},
		{"no record", DeployBuildFailed, &appv1alpha1.App{}, " "},
		{"succeeded", DeployUpdateInProgress, builtApp(4, true), " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, st, _ := newTestReconciler(t)
			open := Deploy{ID: "dep-1", AppID: "srv-1", Generation: 4, Status: DeployBuildInProgress, CreatedAt: time.Now()}
			rec.recordLifecycleFacts(ctx, d, open, tc.app, tc.status)
			st.mu.Lock()
			defer st.mu.Unlock()
			started, ended := st.eventFacts["deploy:dep-1:build_started"], st.eventFacts["deploy:dep-1:build_ended"]
			if started.ReasonCode != "" || started.Message != "" || started.ExitCode != nil || ended.Type != EventFactBuildEnded {
				t.Fatalf("facts = %+v, %+v, want build_started without a reason and build_ended", started, ended)
			}
			got := ended.ReasonCode + " " + ended.Message
			if ended.ExitCode != nil {
				got += fmt.Sprintf(" exit %d", *ended.ExitCode)
			}
			if got != tc.want {
				t.Errorf("build_ended reason, limit and exit = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestBuildLifecycleFactsImageBornRowEmitsNothing is the w6/061 regression: a
// deploy row born with a resolved image (a rollback — CreateRollbackDeploy
// stamps the restored image at open) runs no BuildKit Job, so it must emit
// neither build_started nor build_ended in ANY phase, including the terminal
// ones its 5-second convergence sprints through. Before the per-deploy guard,
// the call sites' per-service d.Repo check let a rollback on a repo-backed
// service report a phantom build on the Events timeline, the build webhooks,
// and the metrics build marker alike.
func TestBuildLifecycleFactsImageBornRowEmitsNothing(t *testing.T) {
	created := time.Date(2026, 8, 27, 12, 28, 57, 0, time.UTC)
	rollback := Deploy{
		ID: "dep-rb", AppID: "srv-1", Trigger: TriggerRollback,
		Image: "reg/x:gen-1@sha256:c0dd", ResolvedImage: "reg/x:gen-1@sha256:c0dd",
		RollbackOf: "dep-old", Status: DeployUpdateInProgress,
		CreatedAt: created, StartedAt: &created,
	}
	for _, newStatus := range []string{"", DeployUpdateInProgress, DeployLive, DeployUpdateFailed, DeployCanceled} {
		if facts := buildLifecycleFacts(rollback, newStatus, nil, nil); facts != nil {
			t.Errorf("image-born deploy observed at %q emitted %+v, want no build facts", newStatus, facts)
		}
	}
	// Same rule through the Cancel verb's derivation (the third call site).
	if facts := CanceledBuildLifecycleFacts(rollback); facts != nil {
		t.Errorf("canceled image-born deploy emitted %+v, want no build facts", facts)
	}
}

// TestBuildStartedRidesRealDispatchNotRowCreation is w6/035: a deploy triggered
// while another build holds the queue opens its row immediately but is not
// dispatched until the earlier build clears (live: 2m17s later). build_started
// used to be stamped at open.CreatedAt for that whole wait.
func TestBuildStartedRidesRealDispatchNotRowCreation(t *testing.T) {
	created := time.Date(2026, 8, 24, 2, 44, 40, 0, time.UTC)
	dispatched := time.Date(2026, 8, 24, 2, 46, 57, 0, time.UTC)

	// Queued behind another build: nothing has been dispatched, so neither
	// fact is emitted — not a build_started dated to the queue-entry time.
	queued := Deploy{ID: "dep-1", AppID: "srv-1", Status: DeployQueued, CreatedAt: created}
	if facts := buildLifecycleFacts(queued, "", nil, nil); facts != nil {
		t.Fatalf("queued deploy emitted %+v, want no facts", facts)
	}
	if facts := buildLifecycleFacts(queued, DeployQueued, nil, nil); facts != nil {
		t.Fatalf("deploy observed queued emitted %+v, want no facts", facts)
	}

	// Canceled while it was still waiting: it never built, so it gets no
	// build_started and no build_ended either.
	if facts := buildLifecycleFacts(queued, DeployCanceled, nil, nil); facts != nil {
		t.Fatalf("canceled-while-queued deploy emitted %+v, want no facts", facts)
	}

	// Leaving the queue: started_at has not been stamped yet (the transition
	// runs after this), so the fact carries now — never the stale CreatedAt.
	leaving := buildLifecycleFacts(queued, DeployBuildInProgress, nil, nil)
	if len(leaving) != 1 || leaving[0].Type != EventFactBuildStarted {
		t.Fatalf("dequeued facts = %+v, want a single build_started", leaving)
	}
	if leaving[0].At.Equal(created) {
		t.Fatal("build_started still dated to the deploy row's creation time")
	}

	// Once the row carries started_at, that is authoritative.
	started := Deploy{
		ID: "dep-1", AppID: "srv-1", Status: DeployBuildInProgress,
		CreatedAt: created, StartedAt: &dispatched,
	}
	facts := buildLifecycleFacts(started, "", nil, nil)
	if len(facts) != 1 || !facts[0].At.Equal(dispatched) {
		t.Fatalf("facts = %+v, want one build_started at %s", facts, dispatched)
	}
}

// TestPreDeployLifecycleFacts proves the pair rides status.preDeploy: nothing
// without a step, started+ended (with the CR's stamps and outcome) with one.
func TestPreDeployLifecycleFacts(t *testing.T) {
	open := Deploy{ID: "dep-1", AppID: "srv-1"}

	if facts := preDeployLifecycleFacts(open, &appv1alpha1.App{}); facts != nil {
		t.Fatalf("no pre-deploy step should emit nothing, got %+v", facts)
	}

	started, finished := "2026-07-31T10:00:00Z", "2026-07-31T10:01:00Z"
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 3},
		Status: appv1alpha1.AppStatus{
			ReleaseGeneration: 3,
			PreDeploy: &appv1alpha1.PreDeployStatus{
				Generation: 3, Status: appv1alpha1.PreDeploySucceeded,
				StartedAt: started, FinishedAt: finished,
			},
		},
	}
	facts := preDeployLifecycleFacts(open, app)
	if len(facts) != 2 || facts[0].Type != EventFactPreDeployStarted ||
		facts[1].Type != EventFactPreDeployEnded || facts[1].Status != EventStatusSucceeded {
		t.Fatalf("succeeded pre-deploy facts = %+v, want started + ended(succeeded)", facts)
	}
	wantStart, _ := time.Parse(time.RFC3339, started)
	wantFinish, _ := time.Parse(time.RFC3339, finished)
	if !facts[0].At.Equal(wantStart) || !facts[1].At.Equal(wantFinish) {
		t.Errorf("pre-deploy fact times = %s / %s, want %s / %s", facts[0].At, facts[1].At, wantStart, wantFinish)
	}
}

func TestCronRunFactsAreObservedAndStable(t *testing.T) {
	started := "2026-08-16T10:00:00.123Z"
	finished := "2026-08-16T10:02:00.456Z"

	running := cronRunFactsWithImage("srv-cron", appv1alpha1.CronRun{
		Name: "nightly-100", StartedAt: started, Status: appv1alpha1.CronRunRunning,
	}, "")
	if len(running) != 1 || running[0].Type != EventFactCronRunStarted ||
		running[0].SourceKey != "cron:srv-cron:nightly-100:started" || running[0].Status != "" {
		t.Fatalf("running facts = %+v, want one stable started fact", running)
	}
	// w4/259: the start names its run's public id while the run is active —
	// the same id the run object and its ended fact derive.
	runID := ids.Derive(ids.CronRun, "nightly-100")
	if running[0].RunID != runID {
		t.Fatalf("started RunID = %q, want %q", running[0].RunID, runID)
	}
	if name, ok := CronRunNameFromStartedKey("fact:" + running[0].SourceKey); !ok || name != "nightly-100" {
		t.Fatalf("started source key does not read back: %q %v", name, ok)
	}

	for _, tc := range []struct {
		mechanism string
		want      string
	}{
		{appv1alpha1.CronRunSucceeded, EventStatusSucceeded},
		{appv1alpha1.CronRunFailed, EventStatusFailed},
		{appv1alpha1.CronRunCanceled, EventStatusCanceled},
	} {
		facts := cronRunFactsWithImage("srv-cron", appv1alpha1.CronRun{
			Name: "nightly-100", StartedAt: started, FinishedAt: finished, Status: tc.mechanism,
		}, "")
		if len(facts) != 2 || facts[1].Type != EventFactCronRunEnded ||
			facts[1].SourceKey != "cron:srv-cron:nightly-100:ended" || facts[1].Status != tc.want ||
			facts[0].RunID != runID || facts[1].RunID != runID {
			t.Errorf("terminal %s facts = %+v, want ended(%s)", tc.mechanism, facts, tc.want)
		}
	}

	// A cancellation request is not an observation. Until status converges to a
	// terminal value with FinishedAt, there is no ended fact.
	intentOnly := cronRunFactsWithImage("srv-cron", appv1alpha1.CronRun{
		Name: "manual-200", StartedAt: started, FinishedAt: finished, Status: appv1alpha1.CronRunRunning,
	}, "")
	if len(intentOnly) != 1 || intentOnly[0].Type != EventFactCronRunStarted {
		t.Fatalf("cancel intent facts = %+v, want started only", intentOnly)
	}
}

// w4/m114: a failed run's ended fact carries the operator's observed cause as a
// closed reason code, the exit status where the cause has one, and the run's
// public crr- id. Success, cancel and an unobserved cause carry no reason.
func TestCronRunEndedFactCarriesWhyTheRunFailed(t *testing.T) {
	ended := func(run appv1alpha1.CronRun) ServiceEventFact {
		t.Helper()
		run.Name, run.StartedAt, run.FinishedAt = "nightly-100", "2026-10-05T05:51:00Z", "2026-10-05T05:51:27Z"
		facts := cronRunFactsWithImage("srv-cron", run, "")
		if len(facts) != 2 {
			t.Fatalf("facts = %+v, want started + ended", facts)
		}
		return facts[1]
	}
	exit := new(int32(3))
	for _, tc := range []struct {
		name       string
		run        appv1alpha1.CronRun
		wantCode   string
		wantExit   *int32
		wantMemLim string
	}{
		{"non-zero exit", appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonNonZeroExit, ExitCode: exit, MemoryLimit: "512Mi"}, EventReasonNonZeroExit, exit, ""},
		{"out of memory", appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonOOMKilled, ExitCode: new(int32(137)), MemoryLimit: "2Gi"}, EventReasonOOMKilled, new(int32(137)), "2Gi"},
		{"out of memory without limit", appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonOOMKilled, ExitCode: new(int32(137))}, EventReasonOOMKilled, new(int32(137)), ""},
		{"evicted", appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonEvicted}, EventReasonEvicted, nil, ""},
		{"deadline", appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonDeadlineExceeded}, EventReasonTimedOut, nil, ""},
		{"cause not observed", appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed}, "", nil, ""},
		{"succeeded", appv1alpha1.CronRun{Status: appv1alpha1.CronRunSucceeded, FailureReason: appv1alpha1.CronRunReasonOOMKilled, ExitCode: exit, MemoryLimit: "512Mi"}, "", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ended(tc.run)
			if f.ReasonCode != tc.wantCode || (f.ExitCode == nil) != (tc.wantExit == nil) || (f.ExitCode != nil && *f.ExitCode != *tc.wantExit) {
				t.Fatalf("ended fact reason %q exit %v, want %q %v", f.ReasonCode, f.ExitCode, tc.wantCode, tc.wantExit)
			}
			if f.MemoryLimit != tc.wantMemLim {
				t.Fatalf("ended fact memoryLimit = %q, want %q", f.MemoryLimit, tc.wantMemLim)
			}
			if f.RunID != ids.Derive(ids.CronRun, "nightly-100") {
				t.Fatalf("run id = %q, want the run's public crr- id", f.RunID)
			}
			if err := validateServiceEventFact(f); err != nil {
				t.Fatalf("ended fact is not storable: %v", err)
			}
		})
	}
}

// Moments of two runs that share a second are put in the order they happened,
// a microsecond apart, and no other moment moves (w3-routine/336).
func TestCronRunsInOrderHoldsAMomentAfterTheOneItFollows(t *testing.T) {
	run := func(name, status, started, finished string) appv1alpha1.CronRun {
		full := func(clock string) string {
			if clock == "" {
				return ""
			}
			return "2026-12-30T13:" + clock + "Z"
		}
		return appv1alpha1.CronRun{Name: name, Status: status, StartedAt: full(started), FinishedAt: full(finished)}
	}
	const running, succeeded, canceled = appv1alpha1.CronRunRunning, appv1alpha1.CronRunSucceeded, appv1alpha1.CronRunCanceled
	for _, c := range []struct {
		name       string
		runs, want []appv1alpha1.CronRun
	}{
		{"a second apart", []appv1alpha1.CronRun{run("b", running, "15:37", ""), run("a", succeeded, "14:06", "15:36")},
			[]appv1alpha1.CronRun{run("a", succeeded, "14:06", "15:36"), run("b", running, "15:37", "")}},
		{"within one second", []appv1alpha1.CronRun{run("b", running, "15:36", ""), run("a", succeeded, "14:06", "15:36")},
			[]appv1alpha1.CronRun{run("a", succeeded, "14:06", "15:36"), run("b", running, "15:36.000001", "")}},
		{"after a cancel stamped to the nanosecond", []appv1alpha1.CronRun{run("b", running, "15:36", ""), run("a", canceled, "14:06", "15:36.345678901")},
			[]appv1alpha1.CronRun{run("a", canceled, "14:06", "15:36.345678901"), run("b", running, "15:36.345679", "")}},
		{"after a run canceled before it started", []appv1alpha1.CronRun{run("b", running, "15:36", ""), run("a", canceled, "", "15:36.5")},
			[]appv1alpha1.CronRun{run("a", canceled, "", "15:36.5"), run("b", running, "15:36.500001", "")}},
		{"a run over within its second, between two others", []appv1alpha1.CronRun{run("c", running, "15:36", ""), run("b", succeeded, "15:36", "15:36"), run("a", succeeded, "14:06", "15:36")},
			[]appv1alpha1.CronRun{run("a", succeeded, "14:06", "15:36"), run("b", succeeded, "15:36.000001", "15:36.000002"), run("c", running, "15:36.000003", "")}},
		{"an ending not recorded yet holds nothing", []appv1alpha1.CronRun{run("b", running, "15:36", ""), run("a", running, "14:06", "15:36")},
			[]appv1alpha1.CronRun{run("a", running, "14:06", "15:36"), run("b", running, "15:36", "")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			given := slices.Clone(c.runs)
			got := cronRunsInOrder(c.runs)
			if !slices.Equal(got, c.want) {
				t.Errorf("runs = %+v\nwant %+v", got, c.want)
			}
			if !slices.Equal(c.runs, given) {
				t.Errorf("the status's own runs became %+v", c.runs)
			}
			// What a fact was held by reads back as the operator's moment.
			for _, held := range got {
				i := slices.IndexFunc(given, func(r appv1alpha1.CronRun) bool { return r.Name == held.Name })
				if at, ok := parseObservedTime(held.StartedAt); ok && recordedCronRunStart(at).Format(time.RFC3339Nano) != given[i].StartedAt {
					t.Errorf("%s's start %s reads back %s, want %s", held.Name, held.StartedAt, recordedCronRunStart(at), given[i].StartedAt)
				}
				if at, ok := parseObservedTime(held.FinishedAt); ok && recordedCronRunEnd(at).Format(time.RFC3339Nano) != given[i].FinishedAt {
					t.Errorf("%s's end %s reads back %s, want %s", held.Name, held.FinishedAt, recordedCronRunEnd(at), given[i].FinishedAt)
				}
			}
		})
	}
}

func TestRecordCronRunFactsIsIdempotentAcrossResyncAndRestart(t *testing.T) {
	st := newMemStore()
	run := appv1alpha1.CronRun{
		Name:       "nightly-100",
		StartedAt:  "2026-08-16T10:00:00Z",
		FinishedAt: "2026-08-16T10:02:00Z",
		Status:     appv1alpha1.CronRunSucceeded,
	}
	first := &Reconciler{Store: st}
	first.recordCronRunFactsWithImage(context.Background(), "srv-cron", []appv1alpha1.CronRun{run}, "")
	first.recordCronRunFactsWithImage(context.Background(), "srv-cron", []appv1alpha1.CronRun{run}, "")

	// A new reconciler instance represents a process restart replaying the same
	// level-triggered App status against the durable store.
	second := &Reconciler{Store: st}
	second.recordCronRunFactsWithImage(context.Background(), "srv-cron", []appv1alpha1.CronRun{run}, "")

	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.eventFacts) != 2 {
		t.Fatalf("facts after replay = %d, want exactly started + ended", len(st.eventFacts))
	}
}

// w35/m932: a cron run that failed its image pull records started, ended with
// reason_code=image_pull_backoff, AND one image_pull_failed fact carrying the
// pulled image and cause sentence (with in-flight stall wording restated as an
// outcome), deduplicated across re-reconciles and restarts.
func TestCronRunImagePullFailedEmitsEndedAndImagePullFailedFacts(t *testing.T) {
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound,
		appv1alpha1.DeployReasonParam{Name: "image", Value: "docker.io/acme/job:gone"})
	run := appv1alpha1.CronRun{
		Name:           "nightly-pull-100",
		StartedAt:      "2026-10-05T05:51:00Z",
		FinishedAt:     "2026-10-05T05:52:30Z",
		Status:         appv1alpha1.CronRunFailed,
		FailureReason:  appv1alpha1.CronRunReasonImagePullFailed,
		FailureMessage: cause,
		Image:          "docker.io/acme/job:gone",
	}
	facts := cronRunFactsWithImage("srv-cron", run, "docker.io/acme/job:fallback")
	if len(facts) != 3 {
		t.Fatalf("facts = %+v, want started + ended + image_pull_failed", facts)
	}
	wantRunID := ids.Derive(ids.CronRun, run.Name)
	ended, pull := facts[1], facts[2]
	if ended.Type != EventFactCronRunEnded || ended.Status != EventStatusFailed ||
		ended.ReasonCode != EventReasonImagePullBackoff || ended.RunID != wantRunID {
		t.Fatalf("ended fact = %+v, want cron_job_run_ended failed image_pull_backoff %s", ended, wantRunID)
	}
	if pull.Type != EventFactImagePullFailed || pull.SourceKey != cronRunSourceKey("srv-cron", run.Name, cronRunImagePullFailed) ||
		pull.Image != "docker.io/acme/job:gone" || pull.Message != cause ||
		pull.ReasonCode != EventReasonImagePullBackoff || pull.RunID != wantRunID || !pull.At.Equal(ended.At) {
		t.Fatalf("image_pull_failed fact = %+v", pull)
	}
	for _, f := range facts {
		if err := validateServiceEventFact(f); err != nil {
			t.Fatalf("fact %+v is not storable: %v", f, err)
		}
	}

	// Empty run.Image falls back to the App's served/configured image, and an
	// in-flight pull stall phrase is restated as an outcome.
	fallbackRun := run
	fallbackRun.Image = ""
	fallbackRun.FailureMessage = appv1alpha1.ImagePullStallWaiting + ": docker.io/acme/job:v2: back-off"
	fallbackFacts := cronRunFactsWithImage("srv-cron", fallbackRun, "docker.io/acme/job:v2")
	if len(fallbackFacts) != 3 || fallbackFacts[2].Image != "docker.io/acme/job:v2" ||
		fallbackFacts[2].Message != appv1alpha1.ImagePullStallFailed+": docker.io/acme/job:v2: back-off" {
		t.Fatalf("fallback image_pull_failed fact = %+v", fallbackFacts)
	}

	// Idempotent across resyncs and process restarts.
	st := newMemStore()
	first := &Reconciler{Store: st}
	first.recordCronRunFactsWithImage(context.Background(), "srv-cron", []appv1alpha1.CronRun{run}, run.Image)
	first.recordCronRunFactsWithImage(context.Background(), "srv-cron", []appv1alpha1.CronRun{run}, run.Image)
	second := &Reconciler{Store: st}
	second.recordCronRunFactsWithImage(context.Background(), "srv-cron", []appv1alpha1.CronRun{run}, run.Image)
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.eventFacts) != 3 {
		t.Fatalf("facts after replay = %d, want exactly started + ended + image_pull_failed", len(st.eventFacts))
	}
}

// w35/m934: cron_job_run_ended facts persist ContainerStartedAt and
// ContainerStartTracked separately from cron_job_run_started's Job start time.
func TestCronRunEndedFactPersistsContainerStartAndTracking(t *testing.T) {
	jobStart := "2026-12-13T10:00:00Z"
	containerStart := "2026-12-13T10:03:00Z"
	finished := "2026-12-13T10:04:00Z"

	waited := cronRunFactsWithImage("srv-cron", appv1alpha1.CronRun{
		Name: "nightly-waited", StartedAt: jobStart, ContainerStartedAt: containerStart,
		ContainerStartTracked: true, FinishedAt: finished, Status: appv1alpha1.CronRunSucceeded,
	}, "")
	if len(waited) != 2 || waited[1].Type != EventFactCronRunEnded ||
		!waited[1].ContainerStartTracked || waited[1].ContainerStartedAt == nil ||
		waited[1].ContainerStartedAt.UTC().Format(time.RFC3339) != containerStart {
		t.Fatalf("waited ended fact = %+v, want ContainerStartedAt=%s tracked=true", waited, containerStart)
	}
	if waited[0].At.UTC().Format(time.RFC3339) != jobStart {
		t.Fatalf("started fact At = %s, want Job start %s", waited[0].At, jobStart)
	}

	pullFailed := cronRunFactsWithImage("srv-cron", appv1alpha1.CronRun{
		Name: "nightly-pull", StartedAt: jobStart, FinishedAt: "2026-12-13T10:01:30Z",
		Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonImagePullFailed,
	}, "")
	if len(pullFailed) != 3 || pullFailed[1].ContainerStartedAt != nil || !pullFailed[1].ContainerStartTracked {
		t.Fatalf("pull-failed ended fact = %+v, want nil ContainerStartedAt with tracked=true", pullFailed)
	}

	canceledWaiting := cronRunFactsWithImage("srv-cron", appv1alpha1.CronRun{
		Name: "nightly-cancel-wait", StartedAt: jobStart, ContainerStartTracked: true,
		FinishedAt: "2026-12-13T10:02:00Z", Status: appv1alpha1.CronRunCanceled,
	}, "")
	if len(canceledWaiting) != 2 || canceledWaiting[1].ContainerStartedAt != nil || !canceledWaiting[1].ContainerStartTracked {
		t.Fatalf("canceled-waiting ended fact = %+v, want nil ContainerStartedAt with tracked=true", canceledWaiting)
	}

	historical := cronRunFactsWithImage("srv-cron", appv1alpha1.CronRun{
		Name: "nightly-legacy", StartedAt: jobStart, FinishedAt: finished, Status: appv1alpha1.CronRunSucceeded,
	}, "")
	if len(historical) != 2 || historical[1].ContainerStartedAt != nil || historical[1].ContainerStartTracked {
		t.Fatalf("historical ended fact = %+v, want nil ContainerStartedAt and tracked=false", historical)
	}
}

func TestObservedServiceStateTreatsConcreteOpenDeployFailureAsInstanceFailure(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 4},
		Status: appv1alpha1.AppStatus{
			Phase:          appv1alpha1.PhaseDeploying,
			ActiveRevision: "rev-3",
			Conditions: []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "ImagePullBackOff",
				ObservedGeneration: 4,
			}},
		},
	}
	for _, reason := range []string{appv1alpha1.ReasonImagePullBackOff, appv1alpha1.ReasonInvalidImageName, appv1alpha1.ReasonCrashLoopBackOff, appv1alpha1.ReasonCreateContainerConfigError} {
		app.Status.Conditions[0].Reason = reason
		obs := observedServiceStateFor("srv-image", app, true)
		if !obs.AvailabilityObserved || obs.Availability != "unhealthy" || !obs.ConcreteFailure {
			t.Fatalf("%s observation = %+v, want unhealthy instance", reason, obs)
		}
	}
	app.Status.Conditions[0].Reason = "Deploying"
	obs := observedServiceStateFor("srv-image", app, true)
	if obs.AvailabilityObserved {
		t.Fatalf("ordinary rollout progress = %+v, must not be an instance failure", obs)
	}
}

// A refusal written before dispatchRuntime has run is not an observation about
// instance health. In particular it must not manufacture a Critical
// server_failed/readiness_failed event after the deploy row closes.
func TestObservedServiceStateExcludesPreRuntimeFailures(t *testing.T) {
	for _, reason := range []string{"ProtectedSecretReference", "PerAppRegistryCredsFailed", "RegistryPullSecretFailed"} {
		t.Run(reason, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Generation: 4},
				Status: appv1alpha1.AppStatus{
					Phase: appv1alpha1.PhaseFailed, ActiveRevision: "rev-3",
					Conditions: []metav1.Condition{{
						Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
						Reason: reason, ObservedGeneration: 4,
					}},
				},
			}
			obs := observedServiceStateFor("srv-config", app, false)
			if obs.AvailabilityObserved || obs.Availability != "" || obs.ReasonCode != "" {
				t.Fatalf("pre-runtime refusal observation = %+v, want availability unobserved", obs)
			}
		})
	}
}

// RolloutSettling is the operator saying "pods fully ready, only Deployment
// bookkeeping lags" (old-pod reap / KCM catch-up) — never an outage, even in
// steady state where any other Ready=False reason counts (w3/m78 live-leg
// finding: phantom server_failed pages during old-ReplicaSet reaping).
func TestObservedServiceStateExcludesRolloutSettling(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 5},
		Status: appv1alpha1.AppStatus{
			Phase:          appv1alpha1.PhaseDeploying,
			ActiveRevision: "rev-3",
			Conditions: []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "RolloutSettling",
				ObservedGeneration: 5,
			}},
		},
	}
	if obs := observedServiceStateFor("srv-settle", app, false); obs.AvailabilityObserved {
		t.Fatalf("steady-state RolloutSettling = %+v, must not be an outage", obs)
	}
	app.Status.Conditions[0].Reason = "RolloutProgressing"
	obs := observedServiceStateFor("srv-settle", app, false)
	if !obs.AvailabilityObserved || obs.Availability != "unhealthy" {
		t.Fatalf("steady-state RolloutProgressing = %+v, want unhealthy (a hung or crashed service presents this way)", obs)
	}
}

// An instance lost with its node (the operator's Ready reason NodeLost) is
// Render's server_hardware_failure with no reason code, while a crash on a
// healthy node stays server_failed, naming its exit (w5/m142).
func TestObservedNodeLossIsAHardwareFailureNotAnAppCrash(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 5},
		Status: appv1alpha1.AppStatus{
			Phase:          appv1alpha1.PhaseRunning,
			ActiveRevision: "rev-3",
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
				Reason: appv1alpha1.ReasonNodeLost, ObservedGeneration: 5,
			}},
			InstanceExits: []appv1alpha1.InstanceExit{{Instance: "web-a", RestartCount: 1, ExitCode: 3}},
		},
	}
	for _, tc := range []struct {
		reason, code string
		want         ServiceEventFactType
	}{
		{appv1alpha1.ReasonNodeLost, "", EventFactServerHardwareFailure},
		{appv1alpha1.ReasonCrashLoopBackOff, EventReasonNonZeroExit, EventFactServerFailed},
	} {
		app.Status.Conditions[0].Reason = tc.reason
		obs := observedServiceStateFor("srv-node", app, false)
		if !obs.AvailabilityObserved || obs.Availability != "unhealthy" || obs.ReasonCode != tc.code {
			t.Fatalf("%s observation = %+v, want unhealthy with reason code %q", tc.reason, obs, tc.code)
		}
		obs.At = time.Now()
		var got []ServiceEventFactType
		for _, f := range observedStateFacts(obs, obs.ServicePhase, "healthy", false, time.Time{}) {
			got = append(got, f.Type)
		}
		if len(got) != 1 || got[0] != tc.want {
			t.Fatalf("%s facts = %v, want exactly [%s]", tc.reason, got, tc.want)
		}
	}
}

// getApp fetches the one public-name "web" CR every test projects. The object
// name intentionally uses the immutable tenant id, not the mutable tenant name.
// Cluster-wide (not InNamespace("default")): App CRs project into their
// workspace's own `<ws>` namespace (ADR043), not a shared namespace.
func getApp(t *testing.T, cl client.Client) *appv1alpha1.App {
	t.Helper()
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps, client.MatchingLabels{core.LabelServiceName: "web"}); err != nil {
		t.Fatalf("list App web: %v", err)
	}
	if len(apps.Items) != 1 {
		t.Fatalf("App web count = %d, want 1", len(apps.Items))
	}
	return &apps.Items[0]
}

func TestReconcileCreatesAppCR(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Image: "traefik/whoami", Branch: "main",
		Port: 80, Replicas: 2, Tier: "starter",
	})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	app := getApp(t, cl)
	if app.Labels[LabelManagedBy] != ManagedByValue || app.Labels[LabelAppID] != row.ID || app.Labels[LabelTenant] != ten.ID {
		t.Errorf("labels = %v", app.Labels)
	}
	if app.Spec.Image != "traefik/whoami" || app.Spec.Port != 80 || app.Spec.Replicas != 2 ||
		app.Spec.Tier != "starter" || !app.Spec.Expose {
		t.Errorf("spec = %+v", app.Spec)
	}
}

func TestProjectAppUsesTenantIDNotMutableTenantName(t *testing.T) {
	rec := &Reconciler{}
	d := DesiredApp{App: App{TenantID: "tea-stable", Name: "web"}, TenantName: "renamed-workspace"}
	app := rec.projectApp(context.Background(), d)
	if app.Name != "tea-stable-web" {
		t.Fatalf("projected name = %q, want stable tenant-id name", app.Name)
	}
	if app.Labels[LabelTenant] != "tea-stable" || app.Labels[LabelAppID] != d.ID {
		t.Fatalf("projected labels = %v", app.Labels)
	}
}

// A row holds no region, so a CR the projector makes for one records the region
// it would read back, and that region's data center.
func TestProjectAppRecordsTheRegionItReadsBack(t *testing.T) {
	app := (&Reconciler{}).projectApp(context.Background(), DesiredApp{App: App{TenantID: "tea-stable", Name: "web"}})
	region, dataCenter := app.Annotations[resourcemeta.AnnotRegion], app.Annotations[resourcemeta.AnnotDataCenter]
	if region != "oregon" || dataCenter != "fsn1" {
		t.Fatalf("records region %q in %q, want oregon in fsn1", region, dataCenter)
	}
	if read := resourcemeta.ResourceRegion(&appv1alpha1.App{}); read != region {
		t.Errorf("records %q, but a CR with no region reads back %q", region, read)
	}
}

// w2/m365: a service re-created while its predecessor's App still tears down
// under CRName records its own object name; the projector creates and names
// everything after it, and its labels keep the public name.
func TestReconcileProjectsARecreatedServiceUnderItsOwnObjectName(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	credentialID := "rgc-private"
	objectName := core.CRName(ten.ID, "web") + "-ab12"
	row, err := store.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", ObjectName: objectName, Image: "ghcr.io/acme/private:1",
		RegistryCredentialID: &credentialID, Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.Slug == "web" {
		t.Fatalf("slug = %q, want a fresh web-xxxx", row.Slug)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	app := getApp(t, cl)
	if app.Name != objectName || app.Labels[LabelTenant] != ten.ID || app.Labels[LabelAppID] != row.ID {
		t.Fatalf("projected %s labels %v, want %s for %s", app.Name, app.Labels, objectName, row.ID)
	}
	if want := objectName + "-registry-pull-" + credentialID; app.Spec.ExternalRegistryPullSecret != want {
		t.Errorf("pull secret = %q, want %q", app.Spec.ExternalRegistryPullSecret, want)
	}
	if got := (App{TenantID: ten.ID, Name: "web"}).AppObjectName(); got != core.CRName(ten.ID, "web") {
		t.Errorf("a row without an object name projects as %q, want CRName", got)
	}
}

func TestReconcileProjectsExplicitRegistryCredential(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	credentialID := "rgc-private"
	row, _ := store.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Image: "ghcr.io/acme/private:1", Branch: "main",
		RegistryCredentialID: &credentialID, Port: 80, Replicas: 1, Tier: "starter",
	})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	app := getApp(t, cl)
	if app.Spec.RegistryCredentialID == nil || *app.Spec.RegistryCredentialID != credentialID {
		t.Fatalf("registry credential id = %v, want %q", app.Spec.RegistryCredentialID, credentialID)
	}
	wantPullSecret := appv1alpha1.ExternalRegistryPullSecretName(core.CRName(ten.ID, "web"), credentialID)
	if app.Spec.ExternalRegistryPullSecret != wantPullSecret {
		t.Errorf("pull secret = %q, want %q", app.Spec.ExternalRegistryPullSecret, wantPullSecret)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	app = getApp(t, cl)
	if app.Spec.ExternalRegistryPullSecret != wantPullSecret {
		t.Errorf("second reconcile cleared pull secret = %q", app.Spec.ExternalRegistryPullSecret)
	}

	// A service that went live before per-credential Secrets keeps naming the
	// legacy one while its credential stands (w8/m529): renaming it would
	// re-release every credentialed service onto a Secret only its next
	// deploy materializes.
	legacy := appv1alpha1.LegacyExternalRegistryPullSecretName(app.Name)
	app.Spec.ExternalRegistryPullSecret = legacy
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("legacy reconcile: %v", err)
	}
	if app = getApp(t, cl); app.Spec.ExternalRegistryPullSecret != legacy {
		t.Errorf("legacy pull secret for an unchanged credential = %q, want %q kept", app.Spec.ExternalRegistryPullSecret, legacy)
	}
	other := "rgc-other"
	if _, err := store.SetAppSource(ctx, row.ID, "", "ghcr.io/acme/private:1", "main", &other); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("switch reconcile: %v", err)
	}
	if app = getApp(t, cl); app.Spec.ExternalRegistryPullSecret != appv1alpha1.ExternalRegistryPullSecretName(app.Name, other) {
		t.Errorf("pull secret after a switch = %q, want the new credential's own", app.Spec.ExternalRegistryPullSecret)
	}

	empty := ""
	if _, err := store.SetAppSource(ctx, row.ID, "", "ghcr.io/acme/private:2", "main", &empty); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile clear: %v", err)
	}
	app = getApp(t, cl)
	if app.Spec.RegistryCredentialID == nil || *app.Spec.RegistryCredentialID != "" {
		t.Fatalf("cleared registry credential id = %v, want explicit empty", app.Spec.RegistryCredentialID)
	}
	if app.Spec.ExternalRegistryPullSecret != "" {
		t.Errorf("cleared pull secret reference = %q, want empty", app.Spec.ExternalRegistryPullSecret)
	}
}

func TestReconcileProtectsCheckedReleaseUntilStoreHandoffSettles(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://github.com/acme/web", Image: "img:rollback", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}

	// The CR accepted a source build before Postgres cleared the rollback image.
	app := getApp(t, cl)
	app.Spec.Image = ""
	app.Spec.BuildCommit = strings.Repeat("a", 40)
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	app.Annotations[resourcemeta.AnnotCheckedDeployReceipt] = `{"generation":2}`
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	desired := store.apps[row.ID]
	desired.Replicas = 3
	store.apps[row.ID] = desired
	store.mu.Unlock()
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	app = getApp(t, cl)
	if app.Spec.Image != "" {
		t.Fatalf("pending checked release restored rollback image %q", app.Spec.Image)
	}
	if app.Spec.Replicas != 3 || app.Spec.BuildCommit != strings.Repeat("a", 40) {
		t.Fatalf("pending handoff blocked other intent or lost its source pin: %+v", app.Spec)
	}

	if err := store.SetAppImage(ctx, row.ID, ""); err != nil {
		t.Fatal(err)
	}
	delete(app.Annotations, resourcemeta.AnnotCheckedDeployReceipt)
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl); got.Spec.Image != "" {
		t.Fatalf("settled handoff restored rollback image %q", got.Spec.Image)
	}

	// Once the receipt settles, a subsequent image intent is projected normally.
	if err := store.SetAppImage(ctx, row.ID, "img:new-intent"); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl); got.Spec.Image != "img:new-intent" {
		t.Fatalf("settled handoff blocked newer image intent: %q", got.Spec.Image)
	}
}

func TestReconcileFencesImageSnapshotTakenBeforeCheckedRelease(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		snapshotVersion, acceptedVersion int64
	}{
		{"initial revision", 0, 0},
		{"equal revision", 7, 7},
		{"older revision", 6, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			rec, store, cl := newTestReconciler(t)
			ten, _ := store.CreateTenant(ctx, "acme", "free")
			row, _ := store.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "web", Repo: "https://github.com/acme/web", Image: "img:rollback", Branch: "main",
				Port: 80, Replicas: 1, Tier: "free",
			})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			racing := &snapshotRaceStore{memStore: store, appSourceRevision: map[string]int64{row.ID: tc.snapshotVersion}}
			rec.Store = racing
			racing.after = func() {
				// Acceptance and cleanup both finish after the old row snapshot,
				// so its paired CR snapshot never sees the transient receipt.
				if err := store.SetAppImage(ctx, row.ID, ""); err != nil {
					t.Fatal(err)
				}
				racing.appSourceRevision[row.ID] = tc.acceptedVersion + 1
				app := getApp(t, cl)
				app.Spec.Image = ""
				if app.Annotations == nil {
					app.Annotations = map[string]string{}
				}
				app.Annotations[resourcemeta.AnnotCheckedImageVersion] = strconv.FormatInt(tc.acceptedVersion, 10)
				if err := cl.Update(ctx, app); err != nil {
					t.Fatal(err)
				}
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if app := getApp(t, cl); app.Spec.Image != "" {
				t.Fatalf("pre-acceptance snapshot restored rollback image %q after receipt cleanup", app.Spec.Image)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if app := getApp(t, cl); app.Spec.Image != "" {
				t.Fatalf("settled source image = %q", app.Spec.Image)
			}

			if err := store.SetAppImage(ctx, row.ID, "img:new-intent"); err != nil {
				t.Fatal(err)
			}
			racing.appSourceRevision[row.ID] = tc.acceptedVersion + 2
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if app := getApp(t, cl); app.Spec.Image != "img:new-intent" {
				t.Fatalf("persistent version fence blocked newer image intent: %q", app.Spec.Image)
			}
		})
	}
}

func TestReconcileMalformedImageVersionKeepsReceiptProtection(t *testing.T) {
	for _, receipt := range []string{"", `{"generation":2}`} {
		t.Run(fmt.Sprint(receipt != ""), func(t *testing.T) {
			ctx := context.Background()
			rec, store, cl := newTestReconciler(t)
			ten, _ := store.CreateTenant(ctx, "acme", "free")
			_, _ = store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:intent", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			app := getApp(t, cl)
			app.Spec.Image = ""
			app.Annotations = map[string]string{
				resourcemeta.AnnotCheckedImageVersion:  "malformed",
				resourcemeta.AnnotCheckedDeployReceipt: receipt,
			}
			if err := cl.Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			want := "img:intent"
			if receipt != "" {
				want = ""
			}
			if app := getApp(t, cl); app.Spec.Image != want {
				t.Fatalf("image = %q, want %q", app.Spec.Image, want)
			}
		})
	}
}

func TestReconcileUpdatesOwnedFieldsOnly(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	// Simulate a field the control plane doesn't own (set by bex-api / defaulting).
	app := getApp(t, cl)
	app.Spec.Builder = "dockerfile"
	app.Spec.RestartedAt = "2026-07-05T00:00:00Z"
	app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 3, Image: "img:override"}
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}

	// Change owned state in the DB: scale up + add domains.
	store.mu.Lock()
	a := store.apps[row.ID]
	a.Replicas, a.Image = 3, "img:2"
	store.apps[row.ID] = a
	store.mu.Unlock()
	if _, err := store.CreateDomain(ctx, row.ID, "extra.example.com", false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateDomain(ctx, row.ID, "web.example.com", true); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.domains["pending-domain"] = Domain{
		ID: "pending-domain", AppID: row.ID, Host: "pending.example.com",
		ClaimState: "pending",
	}
	store.mu.Unlock()

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	app = getApp(t, cl)
	if app.Spec.Replicas != 3 || app.Spec.Image != "img:2" {
		t.Errorf("owned fields not updated: %+v", app.Spec)
	}
	if app.Spec.Host != "web.example.com" || len(app.Spec.Hosts) != 1 || app.Spec.Hosts[0] != "extra.example.com" {
		t.Errorf("hosts: host=%q hosts=%v", app.Spec.Host, app.Spec.Hosts)
	}
	if slices.Contains(app.Spec.Hosts, "pending.example.com") {
		t.Errorf("pending ownership claim reached the reconciler projection: %v", app.Spec.Hosts)
	}
	if selected := app.Spec.ReleaseConfig; selected == nil || selected.Generation != 3 || selected.Image != "img:override" {
		t.Fatalf("projection stomped release selection: %+v", selected)
	}
	if app.Spec.Builder != "dockerfile" || app.Spec.RestartedAt != "2026-07-05T00:00:00Z" {
		t.Errorf("unowned fields stomped: builder=%q restartedAt=%q", app.Spec.Builder, app.Spec.RestartedAt)
	}
}

// TestReconcileTargetsCanonicalCRWhenAStrayDuplicateExists: when a stray
// duplicate shares the live per-tenant projection's app-id label, the byID
// index must pick the CR in its workspace's own namespace — not last-in-list
// order — so spec updates and status write-back keep flowing to the live CR
// while the stray merely gets logged (see ReconcileOnce for why it is never
// deleted here).
func TestReconcileTargetsCanonicalCRWhenAStrayDuplicateExists(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	// Plant the stray: same labels + object name, old shared namespace.
	canonical := getApp(t, cl)
	stray := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: canonical.Name, Namespace: "default", Labels: canonical.Labels,
	}, Spec: *canonical.Spec.DeepCopy()}
	if err := cl.Create(ctx, stray); err != nil {
		t.Fatal(err)
	}

	store.mu.Lock()
	a := store.apps[row.ID]
	a.Image = "img:2"
	store.apps[row.ID] = a
	store.mu.Unlock()
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile with stray present: %v", err)
	}

	var got appv1alpha1.App
	if err := cl.Get(ctx, types.NamespacedName{Namespace: ten.ID, Name: canonical.Name}, &got); err != nil {
		t.Fatalf("get canonical CR: %v", err)
	}
	if got.Spec.Image != "img:2" {
		t.Errorf("canonical CR image = %q, want img:2 (update went to the stray?)", got.Spec.Image)
	}
	if err := cl.Get(ctx, types.NamespacedName{Namespace: "default", Name: canonical.Name}, &got); err != nil {
		t.Fatalf("get stray CR: %v", err)
	}
	if got.Spec.Image != "img:1" {
		t.Errorf("stray CR image = %q, want untouched img:1", got.Spec.Image)
	}
}

func TestReconcileStampsWorkspaceLabel(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "free"}) //nolint:errcheck

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	app := getApp(t, cl)
	if got := app.Labels[LabelWorkspace]; got != ten.ID {
		t.Errorf("LabelWorkspace = %q; want %q", got, ten.ID)
	}
	// workspace label must equal the tenant label — same value, two selectors
	if app.Labels[LabelWorkspace] != app.Labels[LabelTenant] {
		t.Errorf("workspace label %q != tenant label %q", app.Labels[LabelWorkspace], app.Labels[LabelTenant])
	}
}

func TestReconcileProjectsAppsIntoWorkspaceNamespace(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"}) //nolint:errcheck

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	// The App CR must land in the workspace's hosting namespace, not "default".
	var apps appv1alpha1.AppList
	if err := cl.List(ctx, &apps, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 1 {
		t.Fatalf("App count = %d, want 1", len(apps.Items))
	}
	if got, want := apps.Items[0].Namespace, WorkspaceNamespace(ten.ID); got != want {
		t.Errorf("App namespace = %q, want %q", got, want)
	}

	// A second pass is a stable no-op: the cluster-wide list finds it by app-id
	// and updates in place (no duplicate, no move).
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	if err := cl.List(ctx, &apps, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 1 {
		t.Fatalf("App count after resync = %d, want 1 (no duplicate)", len(apps.Items))
	}
}

func TestReconcileWorkspaceLabelSurvivesResync(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("first reconcile: %v", err)
	}

	// Simulate an external party removing the workspace label.
	app := getApp(t, cl)
	delete(app.Labels, LabelWorkspace)
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}

	// A resync after a spec change re-stamps the label.
	store.mu.Lock()
	a := store.apps[row.ID]
	a.Image = "img:2"
	store.apps[row.ID] = a
	store.mu.Unlock()

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	app = getApp(t, cl)
	if got := app.Labels[LabelWorkspace]; got != ten.ID {
		t.Errorf("LabelWorkspace after resync = %q; want %q", got, ten.ID)
	}
}

func TestReconcileProjectsServiceAssociationsForRESTClients(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	store.mu.Lock()
	a := store.apps[row.ID]
	a.ProjectID, a.EnvironmentID = "prj-example", "env-staging"
	store.apps[row.ID] = a
	store.mu.Unlock()

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile association labels: %v", err)
	}
	app := getApp(t, cl)
	if app.Labels[core.LabelProject] != "prj-example" || app.Labels[core.LabelEnvironment] != "env-staging" {
		t.Fatalf("association labels = %v", app.Labels)
	}

	store.mu.Lock()
	a = store.apps[row.ID]
	a.ProjectID, a.EnvironmentID = "", ""
	store.apps[row.ID] = a
	store.mu.Unlock()
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("clear association labels: %v", err)
	}
	app = getApp(t, cl)
	if _, ok := app.Labels[core.LabelProject]; ok {
		t.Fatalf("project label survived clear: %v", app.Labels)
	}
	if _, ok := app.Labels[core.LabelEnvironment]; ok {
		t.Fatalf("environment label survived clear: %v", app.Labels)
	}
}

// TestReconcileWorkspaceLabelDistinct verifies two tenants get distinct workspace
// labels — a cross-workspace NetworkPolicy selector must not accidentally match.
func TestReconcileWorkspaceLabelDistinct(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)

	tenA, _ := store.CreateTenant(ctx, "alpha", "free")
	tenB, _ := store.CreateTenant(ctx, "beta", "free")
	store.CreateApp(ctx, App{TenantID: tenA.ID, Name: "web", Image: "img", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})  //nolint:errcheck
	store.CreateApp(ctx, App{TenantID: tenB.ID, Name: "api", Image: "img2", Branch: "main", Port: 80, Replicas: 1, Tier: "free"}) //nolint:errcheck

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var appA, appB appv1alpha1.App
	if err := cl.Get(ctx, types.NamespacedName{Namespace: WorkspaceNamespace(tenA.ID), Name: core.CRName(tenA.ID, "web")}, &appA); err != nil {
		t.Fatalf("get alpha web: %v", err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Namespace: WorkspaceNamespace(tenB.ID), Name: core.CRName(tenB.ID, "api")}, &appB); err != nil {
		t.Fatalf("get beta api: %v", err)
	}
	wsA := appA.Labels[LabelWorkspace]
	wsB := appB.Labels[LabelWorkspace]
	if wsA == "" || wsB == "" {
		t.Errorf("workspace labels missing: A=%q B=%q", wsA, wsB)
	}
	if wsA == wsB {
		t.Errorf("workspace labels must differ: both = %q", wsA)
	}
}

func TestReconcileDeletesRemovedRowsOnly(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	// A hand-applied App (no managed-by label) must never be touched.
	manual := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "hand-applied", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Image: "img"},
	}
	if err := cl.Create(ctx, manual); err != nil {
		t.Fatal(err)
	}

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if err := store.DeleteApp(ctx, row.ID); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var apps appv1alpha1.AppList
	if err := cl.List(ctx, &apps, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 1 || apps.Items[0].Name != "hand-applied" {
		names := make([]string, 0, len(apps.Items))
		for _, a := range apps.Items {
			names = append(names, a.Name)
		}
		t.Errorf("want only hand-applied to survive, got %v", names)
	}
}

// TestRecordDeployClosesLiveOnHealthy exercises t001's core acceptance
// criterion: a rollout produces exactly one deploy row that transitions to
// live once the projected App CR reports Running. The reconciler only reads
// this pass's already-observed status (cur.Status), so the test drives it the
// same way the real operator would — a status subresource write between two
// ReconcileOnce passes.
func TestRecordDeployClosesLiveOnHealthy(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil { // pass 1: creates the CR, no status yet
		t.Fatalf("reconcile: %v", err)
	}
	if open, ok, _ := openDeployFor(ctx, store, row.ID); !ok || open.Status != DeployCreated {
		t.Fatalf("deploy after create = %+v ok=%v, want one open row", open, ok)
	}

	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseRunning
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil { // pass 2: observes Running, closes the deploy
		t.Fatalf("reconcile: %v", err)
	}

	deploys, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil {
		t.Fatalf("list deploys: %v", err)
	}
	if len(deploys) != 1 || deploys[0].Status != DeployLive || deploys[0].FinishedAt == nil {
		t.Fatalf("deploys = %+v, want exactly one, live, with finished_at set", deploys)
	}
}

// TestRecordDeployClosesLiveBackfillsResolvedImage covers w2/m10's t001: the
// deploy row's ResolvedImage is backfilled from the CR's own Status.Image the
// moment it reaches live — the field Rollback later trusts as a restore
// target, since Image alone stays "" for a build-from-git deploy until a
// build resolves it (recordDeploy has no build here, but the write-back path
// is identical either way — see reconciler.go's own comment).
func TestRecordDeployClosesLiveBackfillsResolvedImage(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.Image = "img:1@sha256:resolved"
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	deploys, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 || deploys[0].Status != DeployLive || deploys[0].ResolvedImage != "img:1@sha256:resolved" {
		t.Fatalf("deploys = %+v (err %v), want exactly one, live, with resolved_image backfilled", deploys, err)
	}
}

// TestRecordDeployProjectsPreDeployStatus covers w1/m33: the reconciler projects
// the App CR's status.preDeploy onto the open deploy row so a client can watch
// the pre-deploy step and, crucially, tell a migration failure apart from a
// health-check failure — a failed pre-deploy closes the deploy update_failed
// AND carries pre_deploy_status "failed".
func TestRecordDeployProjectsPreDeployStatus(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil { // pass 1: creates the CR + opens a deploy
		t.Fatalf("reconcile: %v", err)
	}

	// The migration is running: status.preDeploy for the CR's current generation.
	app := getApp(t, cl)
	app.Status.PreDeploy = &appv1alpha1.PreDeployStatus{
		Job: "predeploy-acme-web-gen-1", Generation: app.Generation,
		Status: appv1alpha1.PreDeployRunning,
	}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil { // projects "running"; deploy stays open
		t.Fatalf("reconcile: %v", err)
	}
	open, ok, _ := openDeployFor(ctx, store, row.ID)
	if !ok || open.PreDeployStatus != PreDeployRunning {
		t.Fatalf("open deploy = %+v ok=%v, want pre_deploy_status=running, still open", open, ok)
	}

	// The migration fails: the CR reaches Failed with status.preDeploy failed.
	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseFailed
	app.Status.PreDeploy.Status = appv1alpha1.PreDeployFailed
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil { // closes update_failed, records pre_deploy_status failed
		t.Fatalf("reconcile: %v", err)
	}

	deploys, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 {
		t.Fatalf("deploys = %+v (err %v), want exactly one", deploys, err)
	}
	d := deploys[0]
	if d.Status != DeployPreDeployFailed || d.PreDeployStatus != PreDeployFailed {
		t.Errorf("deploy = %+v, want pre_deploy_failed with pre_deploy_status=failed (migration failure, not health check)", d)
	}
}

// TestReconcileFastFailedPreDeployKeepsRecordedStart is the w4/316 repro: a
// pre-deploy that failed between two passes was never observed executing, so
// the close used to leave started_at empty and the deploy page lost Started
// and Duration. The failed step's recorded Job start is now the row's start; a
// zero, malformed or empty start keeps it unknown, and an already-observed
// in-progress start is never moved.
func TestReconcileFastFailedPreDeployKeepsRecordedStart(t *testing.T) {
	// recorded stands for the step's start as the operator records it: second
	// precision, a moment after the row was created.
	const recorded = "recorded"
	type wantStart int
	const (
		unknownStart wantStart = iota
		recordedStart
		observedStart
	)
	for _, tc := range []struct {
		name       string
		startedAt  string
		observeRun bool
		want       wantStart
	}{
		{name: "terminal-only failure", startedAt: recorded, want: recordedStart},
		{name: "zero start", startedAt: "0001-01-01T00:00:00Z"},
		{name: "malformed start", startedAt: "not-a-time"},
		{name: "empty start", startedAt: ""},
		{name: "observed running keeps its start", startedAt: recorded, observeRun: true, want: observedStart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			rec, st, cl := newTestReconciler(t)
			ten, _ := st.CreateTenant(ctx, "acme", "free")
			row, _ := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Port: 80, Replicas: 1, Tier: "free"})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			open := onlyDeploy(t, st, row.ID)
			stepStart := open.CreatedAt.Add(2 * time.Second).UTC().Truncate(time.Second)
			startedAt := tc.startedAt
			if startedAt == recorded {
				startedAt = stepStart.Format(time.RFC3339)
			}
			var observed *time.Time
			if tc.observeRun {
				app := getApp(t, cl)
				app.Status.ReleaseGeneration = open.Generation
				app.Status.PreDeploy = &appv1alpha1.PreDeployStatus{
					Job: "pre-web-gen-1", Generation: open.Generation,
					Status: appv1alpha1.PreDeployRunning, StartedAt: startedAt,
				}
				if err := cl.Status().Update(ctx, app); err != nil {
					t.Fatal(err)
				}
				if err := rec.ReconcileOnce(ctx); err != nil {
					t.Fatalf("observe running: %v", err)
				}
				observed = onlyDeploy(t, st, row.ID).StartedAt
				if observed == nil {
					t.Fatal("pre_deploy_in_progress observation recorded no start")
				}
			}
			app := getApp(t, cl)
			app.Status.Phase = appv1alpha1.PhaseFailed
			app.Status.ReleaseGeneration = open.Generation
			app.Status.PreDeploy = &appv1alpha1.PreDeployStatus{
				Job: "pre-web-gen-1", Generation: open.Generation,
				Status: appv1alpha1.PreDeployFailed, StartedAt: startedAt,
				FinishedAt: stepStart.Add(7 * time.Second).Format(time.RFC3339),
			}
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("observe failure: %v", err)
			}
			got := onlyDeploy(t, st, row.ID)
			if got.Status != DeployPreDeployFailed || got.FinishedAt == nil {
				t.Fatalf("deploy = %+v, want pre_deploy_failed with a finish", got)
			}
			switch tc.want {
			case recordedStart:
				if got.StartedAt == nil || !got.StartedAt.Equal(stepStart) {
					t.Errorf("started_at = %v, want the failed step's recorded %v", got.StartedAt, stepStart)
				}
			case observedStart:
				if got.StartedAt == nil || !got.StartedAt.Equal(*observed) {
					t.Errorf("started_at = %v, want the observed in-progress start %v kept", got.StartedAt, observed)
				}
			case unknownStart:
				if got.StartedAt != nil {
					t.Errorf("started_at = %v, want unknown without owned evidence", got.StartedAt)
				}
			}
		})
	}
}

// TestFailedPreDeployStart pins the evidence rule behind w4/316: only a failed
// step recorded for the row's own positive release generation is a start.
func TestFailedPreDeployStart(t *testing.T) {
	const recorded = "2026-10-15T21:12:42Z"
	want, _ := time.Parse(time.RFC3339, recorded)
	for _, tc := range []struct {
		name string
		gen  int64
		pd   *appv1alpha1.PreDeployStatus
		ok   bool
	}{
		{name: "own failed step", gen: 5, pd: &appv1alpha1.PreDeployStatus{Generation: 5, Status: appv1alpha1.PreDeployFailed, StartedAt: recorded}, ok: true},
		{name: "stale generation", gen: 5, pd: &appv1alpha1.PreDeployStatus{Generation: 4, Status: appv1alpha1.PreDeployFailed, StartedAt: recorded}},
		{name: "unattributed row", gen: 0, pd: &appv1alpha1.PreDeployStatus{Generation: 0, Status: appv1alpha1.PreDeployFailed, StartedAt: recorded}},
		{name: "succeeded step", gen: 5, pd: &appv1alpha1.PreDeployStatus{Generation: 5, Status: appv1alpha1.PreDeploySucceeded, StartedAt: recorded}},
		{name: "running step", gen: 5, pd: &appv1alpha1.PreDeployStatus{Generation: 5, Status: appv1alpha1.PreDeployRunning, StartedAt: recorded}},
		{name: "no record", gen: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{}
			app.Status.PreDeploy = tc.pd
			got := failedPreDeployStart(app, Deploy{Generation: tc.gen})
			if tc.ok != (got != nil) || (got != nil && !got.Equal(want)) {
				t.Fatalf("failedPreDeployStart = %v, want ok=%v at %v", got, tc.ok, want)
			}
		})
	}
}

// TestPreDeployStatusForIgnoresStaleGeneration guards the projection's
// generation gate: a status.preDeploy left over from a superseded revision must
// not be projected onto the current rollout's deploy.
func TestPreDeployStatusForIgnoresStaleGeneration(t *testing.T) {
	app := &appv1alpha1.App{}
	app.Generation = 5
	app.Status.PreDeploy = &appv1alpha1.PreDeployStatus{Generation: 4, Status: appv1alpha1.PreDeploySucceeded}
	if got := preDeployStatusFor(app); got != "" {
		t.Errorf("stale-generation pre-deploy projected %q, want empty", got)
	}
	app.Status.PreDeploy.Generation = 5
	if got := preDeployStatusFor(app); got != PreDeploySucceeded {
		t.Errorf("current-generation pre-deploy = %q, want succeeded", got)
	}

	// An operational spec update can advance metadata generation while the same
	// release's pre-deploy remains authoritative.
	app.Generation = 6
	app.Status.ReleaseGeneration = 5
	if got := preDeployStatusFor(app); got != PreDeploySucceeded {
		t.Errorf("release-generation pre-deploy = %q, want succeeded", got)
	}
}

func TestObservedDeployStatusUsesCurrentGenerationEvidence(t *testing.T) {
	gen := int64(7)
	ready := func(reason string) []metav1.Condition {
		return []metav1.Condition{{
			Type: "Ready", Status: metav1.ConditionFalse, Reason: reason,
			ObservedGeneration: gen,
		}}
	}
	app := func(phase appv1alpha1.AppPhase, reason string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Generation: gen},
			Status: appv1alpha1.AppStatus{
				Phase: phase, Conditions: ready(reason),
			},
		}
	}

	tests := []struct {
		name     string
		open     Deploy
		app      *appv1alpha1.App
		timedOut bool
		want     string
	}{
		{"queued build", Deploy{Generation: gen, Status: DeployCreated}, app(appv1alpha1.PhaseBuilding, "BuildQueued"), false, DeployQueued},
		{"running build", Deploy{Generation: gen, Status: DeployQueued}, app(appv1alpha1.PhaseBuilding, "Building"), false, DeployBuildInProgress},
		{"build failed", Deploy{Generation: gen, Status: DeployBuildInProgress}, app(appv1alpha1.PhaseFailed, "BuildFailed"), false, DeployBuildFailed},
		{"build succeeded and rollout began", Deploy{Generation: gen, Status: DeployBuildInProgress}, app(appv1alpha1.PhaseDeploying, "Deploying"), false, DeployUpdateInProgress},
		{"rollout failed", Deploy{Generation: gen, Status: DeployUpdateInProgress}, app(appv1alpha1.PhaseFailed, "IngressFailed"), false, DeployUpdateFailed},
		{"build timed out", Deploy{Generation: gen, Status: DeployBuildInProgress}, app(appv1alpha1.PhasePending, ""), true, DeployBuildFailed},
		{"pre-deploy timed out", Deploy{Generation: gen, Status: DeployPreDeployInProgress}, app(appv1alpha1.PhasePending, ""), true, DeployPreDeployFailed},
		{"rollout timed out", Deploy{Generation: gen, Status: DeployUpdateInProgress}, app(appv1alpha1.PhaseDeploying, ""), true, DeployUpdateFailed},
	}

	preRunning := app(appv1alpha1.PhaseDeploying, "PreDeploy")
	preRunning.Status.PreDeploy = &appv1alpha1.PreDeployStatus{Generation: gen, Status: appv1alpha1.PreDeployRunning}
	tests = append(tests, struct {
		name     string
		open     Deploy
		app      *appv1alpha1.App
		timedOut bool
		want     string
	}{"pre-deploy running", Deploy{Generation: gen, Status: DeployBuildInProgress}, preRunning, false, DeployPreDeployInProgress})

	preFailed := app(appv1alpha1.PhaseFailed, "PreDeployFailed")
	preFailed.Status.PreDeploy = &appv1alpha1.PreDeployStatus{Generation: gen, Status: appv1alpha1.PreDeployFailed}
	tests = append(tests, struct {
		name     string
		open     Deploy
		app      *appv1alpha1.App
		timedOut bool
		want     string
	}{"pre-deploy failed", Deploy{Generation: gen, Status: DeployPreDeployInProgress}, preFailed, false, DeployPreDeployFailed})

	live := app(appv1alpha1.PhaseRunning, "Deployed")
	live.Status.ObservedGeneration = gen
	tests = append(tests, struct {
		name     string
		open     Deploy
		app      *appv1alpha1.App
		timedOut bool
		want     string
	}{"live", Deploy{Generation: gen, Status: DeployUpdateInProgress}, live, false, DeployLive})

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := observedDeployStatus(tc.open, tc.app, tc.timedOut); got != tc.want {
				t.Errorf("observedDeployStatus = %q, want %q", got, tc.want)
			}
		})
	}

	stale := app(appv1alpha1.PhaseFailed, "BuildFailed")
	stale.Status.Conditions[0].ObservedGeneration = gen - 1
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployBuildInProgress}, stale, false); got != "" {
		t.Errorf("stale condition emitted %q, want no transition", got)
	}
	newer := app(appv1alpha1.PhaseDeploying, "Deploying")
	newer.Generation = gen + 1
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployCreated}, newer, false); got != "" {
		t.Errorf("different App generation emitted %q, want no transition", got)
	}

	operational := app(appv1alpha1.PhaseBuilding, "Building")
	operational.Generation = gen + 1
	operational.Status.Conditions[0].ObservedGeneration = gen + 1
	operational.Status.ReleaseGeneration = gen
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployQueued}, operational, false); got != DeployBuildInProgress {
		t.Errorf("operational generation during build emitted %q, want %q", got, DeployBuildInProgress)
	}
	operational.Status.Phase = appv1alpha1.PhaseRunning
	operational.Status.ObservedGeneration = gen + 1
	operational.Status.ActiveRevision = fmt.Sprintf("rev-%d", gen)
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployUpdateInProgress}, operational, false); got != DeployLive {
		t.Errorf("operational generation after rollout emitted %q, want %q", got, DeployLive)
	}
}

func TestObservedDeployStatusClosesRejectedRedeployImmediately(t *testing.T) {
	const generation = int64(2)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: generation},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseFailed, ReleaseGeneration: generation,
			ActiveRevision: "rev-1", ObservedGeneration: 1,
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
				Reason: "ProtectedSecretReference", Message: "refused protected Secret",
				ObservedGeneration: generation,
			}},
		},
	}
	open := Deploy{Generation: generation, Status: DeployQueued}
	if got := observedDeployStatus(open, app, false); got != DeployUpdateFailed {
		t.Fatalf("rejected redeploy status = %q, want %q without waiting for timeout", got, DeployUpdateFailed)
	}
}

// TestObservedDeployStatusCancelsSupersededRow guards the stranded-row fix: a
// git-push redeploy, env-var change, or restart can mint a newer release
// identity without adopting the open row, after which the operator reports
// releaseGeneration past the row's. Generations are monotonic, so that row can
// never advance again — it closes canceled as the missed-observation fallback
// instead of stranding open forever. An
// operator merely lagging BEHIND the row keeps waiting, and a legacy operator
// (no status.releaseGeneration) keeps today's conservative wait: its metadata
// generation also moves for operational churn, which must never cancel.
func TestObservedDeployStatusCancelsSupersededRow(t *testing.T) {
	gen := int64(184)
	superseded := &appv1alpha1.App{}
	superseded.Generation = gen + 2
	superseded.Status.Phase = appv1alpha1.PhaseBuilding
	superseded.Status.ReleaseGeneration = gen + 2

	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployBuildInProgress}, superseded, false); got != DeployCanceled {
		t.Errorf("superseded release => %q, want %q", got, DeployCanceled)
	}
	// Timed out or not: superseded is canceled, never repainted as a failure.
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployBuildInProgress}, superseded, true); got != DeployCanceled {
		t.Errorf("superseded release (timed out) => %q, want %q", got, DeployCanceled)
	}

	// Fresh trigger, operator's first reconcile still pending: releaseGeneration
	// is BEHIND the row — nothing is superseded, keep waiting.
	lagging := &appv1alpha1.App{}
	lagging.Generation = gen
	lagging.Status.Phase = appv1alpha1.PhaseRunning
	lagging.Status.ReleaseGeneration = gen - 1
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployCreated}, lagging, false); got != "" {
		t.Errorf("lagging operator => %q, want no transition", got)
	}
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployQueued, OverlapPending: true}, lagging, true); got != "" {
		t.Errorf("latest-pending queued deploy after active gate => %q, want no transition", got)
	}

	// Legacy operator: metadata generation ahead, no releaseGeneration — the
	// pre-fix behavior (wait, don't guess) is preserved.
	legacy := &appv1alpha1.App{}
	legacy.Generation = gen + 2
	legacy.Status.Phase = appv1alpha1.PhaseBuilding
	if got := observedDeployStatus(Deploy{Generation: gen, Status: DeployBuildInProgress}, legacy, false); got != "" {
		t.Errorf("legacy generation churn => %q, want no transition", got)
	}
}

// TestObservedDeployStatusCancelsOrphanedRowAfterTimeout guards the recreated-CR
// case: an App CR deleted and recreated (e.g. the ADR043 per-tenant-namespace
// migration re-applying every CR) restarts status.releaseGeneration at 1, far
// BELOW the stored generation of any deploy row opened against the prior CR.
// The row can never be adopted, and a healthy PhaseRunning App never trips the
// phase-switch timeout, so before the fix it stayed build_in_progress forever
// (prod dep-d9kge9usnfpc73ajp8a0: generation 495 vs a recreated CR at rev-1).
// Once the row sits past its gate timeout it closes canceled — but only for a
// release-generation-aware operator, and never before the timeout (an operator
// merely lagging one generation behind must keep waiting).
func TestObservedDeployStatusCancelsOrphanedRowAfterTimeout(t *testing.T) {
	orphaned := &appv1alpha1.App{}
	orphaned.Generation = 1
	orphaned.Status.Phase = appv1alpha1.PhaseRunning
	orphaned.Status.ReleaseGeneration = 1
	orphaned.Status.ActiveRevision = "rev-1"
	open := Deploy{Generation: 495, Status: DeployBuildInProgress}

	// Not yet timed out: the operator might still be catching up — keep waiting.
	if got := observedDeployStatus(open, orphaned, false); got != "" {
		t.Errorf("orphaned row before timeout => %q, want no transition", got)
	}
	// Timed out against a recreated CR whose releaseGeneration can never reach the
	// row's: close it canceled instead of stranding it open forever.
	if got := observedDeployStatus(open, orphaned, true); got != DeployCanceled {
		t.Errorf("orphaned row after timeout => %q, want %q", got, DeployCanceled)
	}

	// A legacy operator (no status.releaseGeneration) must still not be reported
	// CANCELED on a metadata-generation mismatch: that generation also moves for
	// operational churn (manual scale), so it is not trustworthy evidence that
	// this release was superseded. But it is not evidence of a healthy build
	// either, and before w6/m95 this branch answered "settled, no status" — which
	// left the row open forever, the exact stranding the branch above exists to
	// prevent. Past the gate timeout it now fails out in its last observed phase.
	legacy := &appv1alpha1.App{}
	legacy.Generation = 1
	legacy.Status.Phase = appv1alpha1.PhaseRunning
	if got := observedDeployStatus(open, legacy, false); got != "" {
		t.Errorf("legacy orphaned row before timeout => %q, want no transition", got)
	}
	if got := observedDeployStatus(open, legacy, true); got != DeployBuildFailed {
		t.Errorf("legacy orphaned row after timeout => %q, want %q — never left open forever", got, DeployBuildFailed)
	}
	if got := observedDeployStatus(open, legacy, true); got == DeployCanceled {
		t.Error("a legacy operator's metadata-generation churn must never be reported as a supersede")
	}
}

// TestRecordDeployCancelsSupersededRow runs the same scenario through the full
// Reconciler pass: an open create-row (generation 1) whose App the operator
// reports at releaseGeneration 3 closes canceled — finished, no failure
// reason, no failure notification semantics (canceled is exempt).
func TestRecordDeployCancelsSupersededRow(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ReleaseGeneration = 3
	app.Status.Conditions = []metav1.Condition{{
		Type: "Ready", Status: metav1.ConditionFalse, Reason: "Building",
		ObservedGeneration: 3,
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	deploys, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 {
		t.Fatalf("deploys = %+v (err %v), want exactly one", deploys, err)
	}
	if deploys[0].Status != DeployCanceled || deploys[0].FinishedAt == nil {
		t.Errorf("deploy = {Status:%s FinishedAt:%v}, want canceled with finished_at set", deploys[0].Status, deploys[0].FinishedAt)
	}
	if deploys[0].FailureReason != "" {
		t.Errorf("failure_reason = %q, want empty — canceled is not a failure", deploys[0].FailureReason)
	}
	if deploys[0].CancelReason == "" {
		t.Error("cancel_reason empty on a supersede cancel, want a neutral superseded cause")
	}
}

// TestRecordDeploySupersededMidBuildEmitsBuildEndedCanceled is w6/m128's other
// route to a canceled build: the supersede path (reconciler.go's
// recordDeploy, generation-mismatch branch) settles a stranded lower-
// generation row canceled without ever routing through recordLifecycleFacts —
// its own comment calls this "a lower-generation row can be settled canceled
// after the reconciler missed its final observation." Unlike the Cancel verb
// (deploys.Service.Cancel), this path already ran through buildLifecycleFacts
// before m128; this test pins that it still closes the pair now that the verb
// path also does, so the two never drift apart.
func TestRecordDeploySupersededMidBuildEmitsBuildEndedCanceled(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}

	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ReleaseGeneration = 1
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "Building", ObservedGeneration: app.Generation,
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe generation 1 building: %v", err)
	}
	deploys, err := st.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 || deploys[0].Status != DeployBuildInProgress {
		t.Fatalf("deploys after building = %+v (err %v), want one build_in_progress", deploys, err)
	}
	deployID := deploys[0].ID

	// A newer release generation lands without ever adopting this row — the
	// missed-observation case supersededDeployStatus exists for.
	app = getApp(t, cl)
	app.Status.ReleaseGeneration = 3
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe supersede: %v", err)
	}

	deploys, err = st.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 || deploys[0].Status != DeployCanceled {
		t.Fatalf("deploys after supersede = %+v (err %v), want one canceled", deploys, err)
	}
	if deploys[0].FailureReason != "" {
		t.Errorf("failure_reason = %q, want empty on supersede cancel", deploys[0].FailureReason)
	}
	if deploys[0].CancelReason != "Superseded by a newer release" {
		// No deploy row yet at generation 3 — fallback line, not a blank.
		t.Errorf("cancel_reason = %q, want the supersede fallback", deploys[0].CancelReason)
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	started, ok := st.eventFacts["deploy:"+deployID+":build_started"]
	if !ok || started.Type != EventFactBuildStarted {
		t.Errorf("build_started = %+v, ok=%v, want present", started, ok)
	}
	ended, ok := st.eventFacts["deploy:"+deployID+":build_ended"]
	if !ok || ended.Type != EventFactBuildEnded || ended.Status != EventStatusCanceled {
		t.Fatalf("build_ended = %+v, ok=%v, want present with status canceled", ended, ok)
	}
	if ended.ReasonCode != EventReasonSuperseded {
		t.Errorf("build_ended reason_code = %q, want %q", ended.ReasonCode, EventReasonSuperseded)
	}
}

// TestRecordDeploySupersedeNamesSuccessor pins w4/089's preferred cancel_reason
// shape: when the superseding deploy row already exists at the CR's release
// generation, the canceled row names that deploy id.
func TestRecordDeploySupersedeNamesSuccessor(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	first, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(first) != 1 {
		t.Fatalf("first deploys = %+v (err %v)", first, err)
	}

	// Open a second deploy at generation 3 (the eventual superseding release).
	second, err := store.CreateDeploy(ctx, row.ID, TriggerAPI, "img:2", 3, CommitInfo{}, "")
	if err != nil {
		t.Fatalf("create successor deploy: %v", err)
	}

	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ReleaseGeneration = 3
	app.Status.Conditions = []metav1.Condition{{
		Type: "Ready", Status: metav1.ConditionFalse, Reason: "Building",
		ObservedGeneration: 3,
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile supersede: %v", err)
	}

	got, err := store.GetDeploy(ctx, row.ID, first[0].ID)
	if err != nil {
		t.Fatalf("get first: %v", err)
	}
	if got.Status != DeployCanceled {
		t.Fatalf("first status = %q, want canceled", got.Status)
	}
	want := "Superseded by " + second.ID
	if got.CancelReason != want {
		t.Errorf("cancel_reason = %q, want %q", got.CancelReason, want)
	}
	if got.FailureReason != "" {
		t.Errorf("failure_reason = %q, want empty", got.FailureReason)
	}
}

// TestReconcileRollbackDeployEmitsNoBuildFacts is the w6/061 live repro driven
// through recordLifecycleFacts' own call site: on a repo-backed service, a
// rollback deploy converging to live must emit neither build_started nor
// build_ended — its row was born with the restored image, so no BuildKit Job
// ever ran. The service's own repo build (the same capture's control) must
// still close its pair, proving the guard discriminates per deploy, not per
// service.
func TestReconcileRollbackDeployEmitsNoBuildFacts(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	deploys, err := st.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 {
		t.Fatalf("deploys after create = %+v (err %v), want the single create row", deploys, err)
	}
	buildDeployID := deploys[0].ID

	// The repo build is observed running (its start is evidenced: w4/m156
	// withholds build facts from a build first seen already live with no
	// recorded window), then converges live (generation 1).
	app := getApp(t, cl)
	app.Status = buildingApp(app.Generation, appv1alpha1.ReasonBuilding, "Building image").Status
	app.Status.ReleaseGeneration = 1
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe building: %v", err)
	}
	if building := onlyDeploy(t, st, row.ID); building.Status != DeployBuildInProgress || building.StartedAt == nil {
		t.Fatalf("repo build = %+v, want build_in_progress with a stamped start", building)
	}
	app = getApp(t, cl)
	app.Status.Conditions = nil
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.ReleaseGeneration = 1
	app.Status.ActiveRevision = "rev-1"
	app.Status.Image = "reg/web:gen-1@sha256:c0dd"
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe live: %v", err)
	}

	// Roll back to it: the new row is born with the restored image (the
	// CreateRollbackDeploy contract), then converges live as generation 2.
	rb, err := st.CreateRollbackDeploy(ctx, row.ID, "reg/web:gen-1@sha256:c0dd", "reg/web:gen-1@sha256:c0dd", buildDeployID, 2, CommitInfo{}, "")
	if err != nil {
		t.Fatalf("create rollback deploy: %v", err)
	}
	app = getApp(t, cl)
	app.Status.ReleaseGeneration = 2
	app.Status.ActiveRevision = "rev-2"
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe rollback live: %v", err)
	}

	got, err := st.GetDeploy(ctx, row.ID, rb.ID)
	if err != nil || got.Status != DeployLive {
		t.Fatalf("rollback deploy = %+v (err %v), want live", got, err)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	// The control: the genuine repo build closed its pair.
	if _, ok := st.eventFacts["deploy:"+buildDeployID+":build_started"]; !ok {
		t.Errorf("repo build's build_started missing — the control must keep emitting")
	}
	if ended := st.eventFacts["deploy:"+buildDeployID+":build_ended"]; ended.Status != EventStatusSucceeded {
		t.Errorf("repo build's build_ended = %+v, want succeeded", ended)
	}
	// The regression: the rollback ran no build, so it reports none.
	for _, key := range []string{"deploy:" + rb.ID + ":build_started", "deploy:" + rb.ID + ":build_ended"} {
		if fact, ok := st.eventFacts[key]; ok {
			t.Errorf("rollback deploy emitted phantom %s = %+v, want no build facts", key, fact)
		}
	}
}

// w35/m1087: a no-build static site's deploy_only release restores a retained
// publication (Spec.ReleaseConfig.StaticPrefix != "", open.Image == "") and
// runs no build, so the reconciler emits neither build_started nor build_ended.
func TestReconcileStaticDeployOnlyEmitsNoBuildFacts(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Type: appv1alpha1.TypeStaticSite,
		Repo: "https://example.com/acme/site.git", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	deploys, _ := st.ListDeploys(ctx, row.ID, DeployFilter{})
	if len(deploys) != 1 {
		t.Fatalf("deploys = %+v, want 1", deploys)
	}
	if _, err := st.TransitionDeploy(ctx, deploys[0].ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}

	// Open a no-build static deploy_only row (empty Image, StaticPrefix selected).
	doRow, err := st.CreateDeploy(WithDeploySkipsBuild(ctx), row.ID, TriggerAPI, "", 2, CommitInfo{Hash: "28aa2ab7"}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl)
	app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, StaticPrefix: "tea-1/site/rev-1/"}
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	// Observe publishing (update_in_progress) then live.
	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseDeploying
	app.Status.ReleaseGeneration = 2
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe publishing: %v", err)
	}
	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.ReleaseGeneration = 2
	app.Status.ActiveRevision = "rev-2"
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe live: %v", err)
	}
	got, err := st.GetDeploy(ctx, row.ID, doRow.ID)
	if err != nil || got.Status != DeployLive {
		t.Fatalf("static deploy_only = %+v (err %v), want live", got, err)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, key := range []string{"deploy:" + doRow.ID + ":build_started", "deploy:" + doRow.ID + ":build_ended"} {
		if fact, ok := st.eventFacts[key]; ok {
			t.Errorf("static deploy_only emitted phantom %s = %+v, want no build facts", key, fact)
		}
	}
}

// TestRecordDeploySupersededRollbackEmitsNoBuildFacts covers the second
// buildLifecycleFacts call site (recordDeploy's generation-mismatch branch)
// for w6/061: a rollback row settled canceled by a newer release must stay as
// silent as its live-converging sibling — it never built, so there is no pair
// to close. TestRecordDeploySupersededMidBuildEmitsBuildEndedCanceled keeps
// proving a genuinely-building superseded row still closes its pair.
func TestRecordDeploySupersededRollbackEmitsNoBuildFacts(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	deploys, _ := st.ListDeploys(ctx, row.ID, DeployFilter{})
	if len(deploys) != 1 {
		t.Fatalf("deploys after create = %+v, want one", deploys)
	}
	if _, err := st.TransitionDeploy(ctx, deploys[0].ID, DeployCanceled, RanImage{}, "", "", "", nil); err != nil {
		t.Fatalf("clear the create row: %v", err)
	}

	rb, err := st.CreateRollbackDeploy(ctx, row.ID, "reg/web:gen-1@sha256:c0dd", "reg/web:gen-1@sha256:c0dd", deploys[0].ID, 2, CommitInfo{}, "")
	if err != nil {
		t.Fatalf("create rollback deploy: %v", err)
	}
	// A newer release generation lands without ever adopting the rollback row —
	// the missed-observation case the supersede branch settles canceled.
	app := getApp(t, cl)
	app.Status.ReleaseGeneration = 4
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe supersede: %v", err)
	}

	got, err := st.GetDeploy(ctx, row.ID, rb.ID)
	if err != nil || got.Status != DeployCanceled {
		t.Fatalf("superseded rollback deploy = %+v (err %v), want canceled", got, err)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, key := range []string{"deploy:" + rb.ID + ":build_started", "deploy:" + rb.ID + ":build_ended"} {
		if fact, ok := st.eventFacts[key]; ok {
			t.Errorf("superseded rollback emitted phantom %s = %+v, want no build facts", key, fact)
		}
	}
}

// TestReconcileOverlapRecordsActiveLiveBeforeLatestQueuedDeploy proves the
// w2/018 history fix end to end through the reconciler. A newer trigger does
// not repaint the release that is already building as canceled: generation 1
// reaches live, generation 2 remains queued without inheriting generation 1's
// evidence, then generation 2 advances and deactivates generation 1.
func TestReconcileOverlapRecordsActiveLiveBeforeLatestQueuedDeploy(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}

	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ReleaseGeneration = 1
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "Building", ObservedGeneration: app.Generation,
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe generation 1 building: %v", err)
	}

	history, _ := st.ListDeploys(ctx, row.ID, DeployFilter{})
	first := history[0]
	if first.Status != DeployBuildInProgress {
		t.Fatalf("generation 1 status = %q, want build_in_progress", first.Status)
	}
	second, err := st.CreateDeploy(ctx, row.ID, TriggerNewCommit, "", 2, CommitInfo{}, "")
	if err != nil || second.Status != DeployQueued {
		t.Fatalf("overlapping generation 2 = %+v (err %v), want queued", second, err)
	}

	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.ReleaseGeneration = 1
	app.Status.ActiveRevision = "rev-1"
	app.Status.Image = "registry.example/acme/web:gen-1"
	app.Status.Conditions = nil
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe generation 1 live: %v", err)
	}
	first, _ = st.GetDeploy(ctx, row.ID, first.ID)
	second, _ = st.GetDeploy(ctx, row.ID, second.ID)
	if first.Status != DeployLive || first.ResolvedImage != "registry.example/acme/web:gen-1" || second.Status != DeployQueued {
		t.Fatalf("after generation 1 rollout: first=%+v second=%+v, want live then queued", first, second)
	}
	if second.PreDeployStatus != "" || second.StartedAt != nil || second.FinishedAt != nil {
		t.Fatalf("future queued row inherited active evidence: %+v", second)
	}

	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ReleaseGeneration = 2
	app.Status.ActiveRevision = "rev-1"
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "BuildQueued", ObservedGeneration: app.Generation,
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe generation 2 capacity-queued: %v", err)
	}
	second, _ = st.GetDeploy(ctx, row.ID, second.ID)
	if second.Status != DeployQueued || second.OverlapPending || second.StartedAt != nil {
		t.Fatalf("adopted generation 2 = %+v, want queued active without a start timestamp", second)
	}

	app = getApp(t, cl)
	app.Status.Conditions[0].Reason = "Building"
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe generation 2 building: %v", err)
	}
	second, _ = st.GetDeploy(ctx, row.ID, second.ID)
	if second.Status != DeployBuildInProgress || second.StartedAt == nil {
		t.Fatalf("generation 2 = %+v, want started build_in_progress", second)
	}

	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.ReleaseGeneration = 2
	app.Status.ActiveRevision = "rev-2"
	app.Status.Image = "registry.example/acme/web:gen-2"
	app.Status.Conditions = nil
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe generation 2 live: %v", err)
	}
	first, _ = st.GetDeploy(ctx, row.ID, first.ID)
	second, _ = st.GetDeploy(ctx, row.ID, second.ID)
	if first.Status != DeployDeactivated || second.Status != DeployLive {
		t.Fatalf("final history: first=%+v second=%+v, want deactivated/live", first, second)
	}
}

// TestRecordDeployClosesFailedOnCRFailed mirrors the above for the CR's own
// Failed phase (a build error, say) — closes update_failed immediately, no
// need to wait out the gate window.
func TestRecordDeployClosesFailedOnCRFailed(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseFailed
	app.Status.Conditions = []metav1.Condition{{
		Type: "Ready", Status: metav1.ConditionFalse, Reason: "IngressFailed",
		Message:            "ingress rejected host example.com",
		ObservedGeneration: app.Generation,
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	deploys, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 || deploys[0].Status != DeployUpdateFailed || deploys[0].FinishedAt == nil {
		t.Fatalf("deploys = %+v (err %v), want exactly one, update_failed, with finished_at set", deploys, err)
	}
	// w9/011: the failing close carries the CR's own diagnosis.
	if deploys[0].FailureReason != "ingress rejected host example.com" {
		t.Errorf("failure_reason = %q, want the Ready-condition message", deploys[0].FailureReason)
	}
}

// TestDeployGateOutlastsTheRolloutBudgetItObserves pins the control-plane end
// of the three timers that bound a rollout. The other two — the startupProbe
// budget and Deployment.spec.progressDeadlineSeconds — live in the operator
// module, which backend must never import; the operator suite asserts those
// two equal each other and equal the shared RolloutBudget, deploybudgets'
// own test pins every gate strictly above its mechanism, and this asserts
// the configured default still carries the intended 18m.
//
// The rule is the same one the build and pre-deploy gates already follow: a
// control-plane budget must be strictly longer than the mechanism it watches
// (build Jobs 120m → gate 125m, pre-deploy Jobs 30m → gate 35m). Equal would be
// a race — the generic "did not become healthy within the health-gate window"
// could beat the Deployment's own specific ProgressDeadlineExceeded and report
// the vague message w7/m79 worked to eliminate.
func TestDeployGateOutlastsTheRolloutBudgetItObserves(t *testing.T) {
	rec, _, _ := newTestReconciler(t)

	if rec.DeployGateTimeout <= deploybudgets.RolloutBudget {
		t.Fatalf("DeployGateTimeout = %v must be strictly longer than the %v rollout budget it "+
			"observes, or the generic health-gate message races the Deployment's own verdict",
			rec.DeployGateTimeout, deploybudgets.RolloutBudget)
	}
	if rec.DeployGateTimeout != 18*time.Minute {
		t.Errorf("DeployGateTimeout = %v, want 18m (15m rollout budget + the same margin the "+
			"build and pre-deploy gates carry)", rec.DeployGateTimeout)
	}
}

// The pre-deploy gate observes the operator's pre-deploy Job, whose deadline
// is Render's 30-minute pre-deploy limit (deploybudgets.PreDeployBudget,
// which backend cannot import from the operator). A gate at or below it would
// close a long migration as timed out while its Job is still within its window.
func TestPreDeployGateOutlastsRendersThirtyMinuteLimit(t *testing.T) {
	rec, _, _ := newTestReconciler(t)

	if rec.PreDeployGateTimeout <= deploybudgets.PreDeployBudget {
		t.Fatalf("PreDeployGateTimeout = %v must be strictly longer than the %v pre-deploy Job deadline it observes",
			rec.PreDeployGateTimeout, deploybudgets.PreDeployBudget)
	}
	if rec.PreDeployGateTimeout != 35*time.Minute {
		t.Errorf("PreDeployGateTimeout = %v, want 35m (30m Job deadline + the 5m margin the build gate carries)", rec.PreDeployGateTimeout)
	}
}

// TestRecordDeployClosesFailedOnGateTimeout covers a deploy that never gates
// healthy and never reaches PhaseFailed either — a bad image stuck
// ImagePullBackOff, which the App CR's own phase machine polls PhaseDeploying
// forever (app_controller.go). Health gating (docs/ADR004-app-deployment.md) still needs
// to report failure eventually, so DeployGateTimeout is the fallback: a
// deploy open longer than it closes update_failed even with the CR still
// mid-rollout.
func TestRecordDeployClosesFailedOnGateTimeout(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	rec.DeployGateTimeout = 0 // any elapsed time trips it — deterministic without sleeping
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row, _ := store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:bad", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil { // pass 1: creates the CR, phase stays Pending
		t.Fatalf("reconcile: %v", err)
	}
	_ = getApp(t, cl)                              // the CR exists but never reports Running or Failed
	if err := rec.ReconcileOnce(ctx); err != nil { // pass 2: still not decisive by phase alone, but the gate window has elapsed
		t.Fatalf("reconcile: %v", err)
	}

	deploys, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil || len(deploys) != 1 || deploys[0].Status != DeployUpdateFailed {
		t.Fatalf("deploys = %+v (err %v), want exactly one, update_failed via the gate timeout", deploys, err)
	}
	// w9/011: a pure-timeout close still explains itself.
	if deploys[0].FailureReason == "" {
		t.Error("failure_reason empty on a gate-timeout close, want the synthesized timeout line")
	}
}

// TestFailureReasonFor pins the w9/011 stamp choice: the operator's concrete
// diagnoses (CrashLoopBackOff / ImagePullBackOff / BuildFailed /
// PreDeployFailed) surface their condition message verbatim; anything else
// gets the synthesized health-gate line.
func TestFailureReasonFor(t *testing.T) {
	mk := func(phase appv1alpha1.AppPhase, reason, msg string) *appv1alpha1.App {
		app := &appv1alpha1.App{}
		app.Generation = 3
		app.Status.Phase = phase
		app.Status.Conditions = []metav1.Condition{{
			Type: "Ready", Status: metav1.ConditionFalse, Reason: reason,
			Message: msg, ObservedGeneration: 3,
		}}
		return app
	}
	crash := "Container exited shortly after start and is restarting repeatedly (last exit code 1) — check the service logs for the crash output. If the crash is a port bind: the process must listen on $PORT (3000)."
	if got, _ := failureReasonFor(mk(appv1alpha1.PhaseDeploying, "CrashLoopBackOff", crash), DeployUpdateFailed); got != crash {
		t.Errorf("CrashLoopBackOff reason = %q, want the condition message", got)
	}
	if got, code := failureReasonFor(mk(appv1alpha1.PhaseDeploying, "ImagePullBackOff", "image pull is failing: 401"), DeployUpdateFailed); got != "image pull is failing: 401" || code != EventReasonImagePullBackoff {
		t.Errorf("ImagePullBackOff reason = %q, want the condition message", got)
	}
	// The served release that a wake starts first cannot create its pods (w5/m123).
	blocked := `the previously deployed release cannot create its pods: pods "web-abc12-" is forbidden: exceeded quota: tenant-quota`
	if got, _ := failureReasonFor(mk(appv1alpha1.PhaseDeploying, appv1alpha1.ReasonServedReleaseCannotStart, blocked), DeployUpdateFailed); got != blocked {
		t.Errorf("ServedReleaseCannotStart reason = %q, want the condition message", got)
	}
	// A bland in-progress condition proves nothing — synthesize the timeout line.
	if got, _ := failureReasonFor(mk(appv1alpha1.PhaseDeploying, "Deploying", "Reconciling Deployment for img"), DeployUpdateFailed); got == "" || got == "Reconciling Deployment for img" {
		t.Errorf("bland Deploying condition reason = %q, want the synthesized timeout line", got)
	}
	// A stale-generation condition proves nothing either.
	stale := mk(appv1alpha1.PhaseDeploying, "CrashLoopBackOff", crash)
	stale.Status.Conditions[0].ObservedGeneration = 2
	if got, _ := failureReasonFor(stale, DeployUpdateFailed); got == crash {
		t.Error("stale-generation condition message must not be stamped")
	}
}

// TestFailureReasonCarriesTheQuotaBlock pins the no-pods-at-all failure leg:
// the workspace ResourceQuota rejects the rollout's surge pod, the ReplicaSet
// records FailedCreate, and no pod object ever exists — so every pod-state
// diagnosis (crash loop, image pull, unresolvable config) stays blind and the
// deploy would close with the generic health-gate line. The operator stamps
// the ReplicaSet's quota verdict as RolloutBlockedByQuota; the deploy record
// must carry that message, like the CreateContainerConfigError gap w7/m79
// closed (the datastore siblings are DiskGrowthBlockedByQuota /
// StorageBlockedByQuota).
func TestFailureReasonCarriesTheQuotaBlock(t *testing.T) {
	app := &appv1alpha1.App{}
	app.Generation = 4
	app.Status.Phase = appv1alpha1.PhaseDeploying
	msg := `the workspace's resource quota is full (instances: 20 of 20 in use, the new instance needs 1): ` +
		appv1alpha1.QuotaStallWaiting + ` — to free it, delete, suspend or downsize another service, or upgrade the plan.`
	app.Status.Conditions = []metav1.Condition{{
		Type: "Ready", Status: metav1.ConditionFalse, Reason: "RolloutBlockedByQuota",
		Message: msg, ObservedGeneration: 4,
	}}

	reason, code := failureReasonFor(app, DeployUpdateFailed)
	if reason != msg {
		t.Errorf("failure_reason = %q\nwant the operator's quota diagnosis naming the quota and its headroom", reason)
	}
	if strings.Contains(reason, "health-gate window") {
		t.Error("the deploy still closes with the generic timeout line — the quota verdict was discarded")
	}
	// No structured reason code, same as CreateContainerConfigError: the
	// free-text failure_reason already carries the actionable detail.
	if code != "" {
		t.Errorf("reason code = %q, want empty", code)
	}
}

// TestDeployTimedOutUsesPhaseSpecificBudgets proves each phase is judged
// against its OWN budget rather than one global one.
//
// Every case is expressed relative to the gate it exercises (just under it, or
// just past it) instead of sharing one wall-clock literal. The table used to
// hang on a single "4 minutes", which only worked while the rollout gate was
// the shortest of the three; when m80 raised it to 18m — past the 12m
// pre-deploy gate — no single elapsed value could express the table's intent
// any more. Anchoring each case to its own gate removes that dependency on the
// accidental ordering among budgets, which is not a property any of them
// promises: they bound sequential phases with unrelated mechanisms (BuildKit's
// 30m Job deadline, the pre-deploy Job's 10m, the rollout's 15m).
func TestDeployTimedOutUsesPhaseSpecificBudgets(t *testing.T) {
	rec := NewReconciler(nil, nil)
	now := time.Now()
	// elapsed builds an UpdatedAt that sits `delta` away from `gate`.
	elapsed := func(gate, delta time.Duration) time.Time { return now.Add(-gate - delta) }
	const margin = time.Minute

	repo := DesiredApp{App: App{Repo: "https://github.com/acme/web"}}

	tests := []struct {
		name string
		app  DesiredApp
		open Deploy
		want bool
	}{
		{
			name: "repo build gets the build budget, not the rollout one",
			app:  repo,
			open: Deploy{Status: DeployBuildInProgress, UpdatedAt: elapsed(defaultDeployGateTimeout, margin)},
		},
		{
			name: "repo created phase gets the build budget",
			app:  repo,
			open: Deploy{Status: DeployCreated, UpdatedAt: elapsed(defaultDeployGateTimeout, margin)},
		},
		{
			name: "pre-deploy gets its own budget",
			open: Deploy{Status: DeployPreDeployInProgress, UpdatedAt: elapsed(defaultPreDeployGateTimeout, -margin)},
		},
		{
			name: "rollout inside its budget survives",
			open: Deploy{Status: DeployUpdateInProgress, UpdatedAt: elapsed(defaultDeployGateTimeout, -margin)},
		},
		{
			name: "build eventually times out",
			open: Deploy{Status: DeployBuildInProgress, UpdatedAt: elapsed(defaultBuildGateTimeout, margin)},
			want: true,
		},
		{
			name: "pre-deploy eventually times out",
			open: Deploy{Status: DeployPreDeployInProgress, UpdatedAt: elapsed(defaultPreDeployGateTimeout, margin)},
			want: true,
		},
		{
			name: "rollout past its budget times out",
			open: Deploy{Status: DeployUpdateInProgress, UpdatedAt: elapsed(defaultDeployGateTimeout, margin)},
			want: true,
		},
		{
			name: "image deploy created phase uses the rollout gate",
			open: Deploy{Status: DeployCreated, UpdatedAt: elapsed(defaultDeployGateTimeout, margin)},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := rec.deployTimedOut(tc.app, tc.open, nil); got != tc.want {
				t.Fatalf("deployTimedOut = %v, want %v", got, tc.want)
			}
		})
	}
}

// fakeDeployNotifier records NotifyDeploy calls. Thread-safe and signals each
// call on a channel: recordDeploy fires DeployNotifier in a goroutine (w3/m9,
// so a slow relay can't block ReconcileOnce), so a test asserting on calls
// must synchronize on that channel rather than reading the slice immediately
// after ReconcileOnce returns.
type fakeDeployNotifier struct {
	mu        sync.Mutex
	calls     []DeployNotification
	notifiedC chan struct{}
}

func newFakeDeployNotifier() *fakeDeployNotifier {
	return &fakeDeployNotifier{notifiedC: make(chan struct{}, 16)}
}

func (f *fakeDeployNotifier) NotifyDeploy(_ context.Context, n DeployNotification) {
	f.mu.Lock()
	f.calls = append(f.calls, n)
	f.mu.Unlock()
	f.notifiedC <- struct{}{}
}

func (f *fakeDeployNotifier) snapshot() []DeployNotification {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]DeployNotification(nil), f.calls...)
}

// awaitCall blocks until NotifyDeploy has been called at least once more since
// the last awaitCall/newFakeDeployNotifier, or fails the test after 2s — the
// bounded wait for the backgrounded goroutine recordDeploy launches.
func (f *fakeDeployNotifier) awaitCall(t *testing.T) {
	t.Helper()
	select {
	case <-f.notifiedC:
	case <-time.After(2 * time.Second):
		t.Fatal("NotifyDeploy was not called within 2s")
	}
}

// TestRecordDeployNotifiesExactlyOnceOnClose (w3/m9) pins two things at once:
// DeployNotifier fires with the right (tenant, app, status) the pass a deploy
// actually closes, and it does NOT fire again on a later pass over the same
// already-closed deploy — recordDeploy gates the call on CloseDeploy's own ok
// return, the same idempotency guard that protects a Cancel race.
func TestRecordDeployNotifiesExactlyOnceOnClose(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	notifier := newFakeDeployNotifier()
	rec.DeployNotifier = notifier
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	_, _ = store.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	if err := rec.ReconcileOnce(ctx); err != nil { // pass 1: creates the CR, no status yet — no notify
		t.Fatalf("reconcile: %v", err)
	}
	if calls := notifier.snapshot(); len(calls) != 0 {
		t.Fatalf("calls after create = %+v, want none (deploy still open)", calls)
	}

	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseRunning
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil { // pass 2: closes live — notify fires once
		t.Fatalf("reconcile: %v", err)
	}
	notifier.awaitCall(t)
	if calls := notifier.snapshot(); len(calls) != 1 || calls[0].TenantID != ten.ID || calls[0].AppName != "web" || calls[0].Status != DeployLive {
		t.Fatalf("calls after close = %+v, want exactly one (tenant=%s app=web status=%s)", calls, ten.ID, DeployLive)
	}
	// The notification carries the closing deploy's id so the email can build a
	// "View Logs" deep link (w7/m44); it's threaded from the same open row that
	// supplies the (here empty, image-backed) commit message.
	if calls := notifier.snapshot(); calls[0].DeployID == "" {
		t.Errorf("DeployNotification.DeployID = %q, want the closed deploy's id", calls[0].DeployID)
	}

	if err := rec.ReconcileOnce(ctx); err != nil { // pass 3: nothing left open — no re-notify
		t.Fatalf("reconcile: %v", err)
	}
	if calls := notifier.snapshot(); len(calls) != 1 {
		t.Fatalf("calls after a third pass = %d, want still 1 (no re-notify of an already-closed deploy)", len(calls))
	}
}

// fakeCloneSecreter records calls and returns a fixed secret name.
type fakeCloneSecreter struct {
	calls []cloneSecretCall
}

type cloneSecretCall struct {
	namespace, appName, workspaceID, repo string
	repoID                                int64
}

func (f *fakeCloneSecreter) EnsureCloneSecret(_ context.Context, namespace, appName, workspaceID, repo string, repoID int64) (string, error) {
	f.calls = append(f.calls, cloneSecretCall{namespace, appName, workspaceID, repo, repoID})
	return appName + "-clone", nil
}

type fakeCloneRefresher struct {
	fakeCloneSecreter
	client.Client
	now       time.Time
	refreshes int
	err       error
}

func (f *fakeCloneRefresher) RefreshCloneSecret(ctx context.Context, secret *corev1.Secret, _, _ string) error {
	f.refreshes++
	if f.err != nil {
		return f.err
	}
	secret.Data["token"] = []byte("refreshed")
	metav1.SetMetaDataAnnotation(&secret.ObjectMeta, CloneTokenMintedAtAnnotation, f.now.Format(time.RFC3339))
	return f.Update(ctx, secret)
}

func TestReconcilerRefreshesOnlyAgedCloneCredentialsForOpenRepoDeploys(t *testing.T) {
	now := time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)
	const repo = "https://github.com/bex-co/private-build-fixture"
	for _, tc := range []struct {
		name, status                                            string
		age                                                     time.Duration
		legacy, public, anonymous, otherRepo, fail, wantRefresh bool
	}{
		{name: "fresh", status: DeployQueued, age: 30 * time.Minute},
		{name: "created", status: DeployCreated, age: 45 * time.Minute, wantRefresh: true},
		{name: "queued legacy", status: DeployQueued, age: 50 * time.Minute, legacy: true, wantRefresh: true},
		{name: "building", status: DeployBuildInProgress, age: time.Hour, wantRefresh: true},
		{name: "finished", status: DeployLive, age: time.Hour},
		{name: "image", status: DeployCreated, age: time.Hour, otherRepo: true},
		{name: "anonymous", status: DeployQueued, age: time.Hour, anonymous: true},
		{name: "authenticated public", status: DeployQueued, age: time.Hour, public: true},
		{name: "provider error", status: DeployQueued, age: time.Hour, fail: true, wantRefresh: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			rec, _, cl := newTestReconciler(t)
			refresher := &fakeCloneRefresher{Client: cl, now: now}
			if tc.fail {
				refresher.err = errors.New("provider temporarily unavailable")
			}
			rec.CloneSecrets = refresher
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "web", Labels: map[string]string{LabelTenant: "tea-fixture"}},
				Spec:       appv1alpha1.AppSpec{Repo: repo, CloneSecret: "web-clone"},
			}
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: app.Namespace, Name: app.Spec.CloneSecret, Labels: map[string]string{
					"app.kubernetes.io/managed-by": "bex-api", appv1alpha1.LabelApp: app.Name,
					appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount,
				}},
				Data: map[string][]byte{"token": []byte("old")},
			}
			if tc.anonymous {
				delete(secret.Data, "token")
			}
			if tc.public {
				metav1.SetMetaDataAnnotation(&secret.ObjectMeta, ClonePublicRepoAnnotation, "true")
			}
			if !tc.legacy {
				metav1.SetMetaDataAnnotation(&secret.ObjectMeta, CloneTokenMintedAtAnnotation, now.Add(-tc.age).Format(time.RFC3339))
			}
			if err := cl.Create(ctx, secret); err != nil {
				t.Fatal(err)
			}
			d := DesiredApp{App: App{TenantID: "tea-fixture", Repo: repo}}
			deploy := Deploy{Repo: repo, Status: tc.status, CreatedAt: now.Add(-tc.age)}
			if tc.otherRepo {
				deploy.Repo = ""
			}
			rec.refreshOpenDeployCloneSecret(ctx, d, app, []Deploy{deploy}, now)
			if (refresher.refreshes == 1) != tc.wantRefresh {
				t.Fatalf("refresh calls = %d, expected refresh %v", refresher.refreshes, tc.wantRefresh)
			}
			if tc.wantRefresh && !tc.fail {
				if err := cl.Get(ctx, client.ObjectKeyFromObject(secret), secret); err != nil {
					t.Fatal(err)
				}
				if secret.Annotations[CloneTokenMintedAtAnnotation] != now.Format(time.RFC3339) {
					t.Fatal("successful rotation left the old timestamp")
				}
				rec.refreshOpenDeployCloneSecret(ctx, d, app, []Deploy{deploy}, now.Add(time.Minute))
				if refresher.refreshes != 1 {
					t.Fatal("a subsequent pass rotated the fresh credential again")
				}
			}
		})
	}
}

func TestProjectAppCallsCloneSecreterForRepoApp(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	cs := &fakeCloneSecreter{}
	rec.CloneSecrets = cs

	ten, _ := st.CreateTenant(ctx, "acme", "free")
	_, _ = st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://github.com/acme/web", Branch: "main",
		Port: 3000, Replicas: 1, Tier: "free", GitHubRepoID: 4242,
	})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	app := getApp(t, cl)
	if app.Spec.CloneSecret != app.Name+"-clone" {
		t.Errorf("CloneSecret = %q, want %q", app.Spec.CloneSecret, app.Name+"-clone")
	}
	if len(cs.calls) != 1 {
		t.Fatalf("CloneSecreter called %d times, want 1", len(cs.calls))
	}
	// The recorded repository id rides along, so a grant the installation
	// lost reads as lost rather than as a never-connected repo (w6/m771).
	if cs.calls[0].repo != "https://github.com/acme/web" || cs.calls[0].repoID != 4242 {
		t.Errorf("mint = %+v, want the row's repo and its GitHub id 4242", cs.calls[0])
	}
}

func TestProjectAppSkipsCloneSecreterForImageApp(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	cs := &fakeCloneSecreter{}
	rec.CloneSecrets = cs

	ten, _ := st.CreateTenant(ctx, "acme", "free")
	_, _ = st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Image: "nginx:1", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
	})

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	_ = getApp(t, cl)
	if len(cs.calls) != 0 {
		t.Errorf("CloneSecreter called for an image-backed App; should be skipped")
	}
}

// TestQueuedBuildDoesNotSpendTheBuildBudget is the control-plane half of the
// build-gate start-point fix (the operator half reports BuildQueued while the
// build pod is unplaced).
//
// A build requests 2 CPU + 7Gi and is node-exclusive by design, so it can wait
// many minutes for capacity. That wait used to be charged to the build's own
// 35-minute budget, because a dispatched build reported Building immediately:
// on 2026-08-11 a build sat Pending 22 minutes, the gate closed its deploy
// build_failed while the build was still running, and the build then succeeded
// and shipped — leaving the deploy record contradicting the live revision.
//
// The fix rides machinery that already existed on both sides: queued is a
// distinct row status, and phase budgets are measured from UpdatedAt, which
// only moves on a real transition. What this pins is that the pieces line up.
func TestQueuedBuildDoesNotSpendTheBuildBudget(t *testing.T) {
	gen := int64(82)
	buildingApp := func(reason string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Generation: gen},
			Status: appv1alpha1.AppStatus{
				Phase:             appv1alpha1.PhaseBuilding,
				ReleaseGeneration: gen,
				Conditions: []metav1.Condition{{
					Type: "Ready", Status: metav1.ConditionFalse,
					Reason: reason, ObservedGeneration: gen,
				}},
			},
		}
	}

	// 1. Waiting for capacity is reported as queued, not as a running build.
	open := Deploy{Generation: gen, Status: DeployCreated}
	if got := observedDeployStatus(open, buildingApp("BuildQueued"), false); got != DeployQueued {
		t.Fatalf("unplaced build => %q, want %q", got, DeployQueued)
	}

	// 2. Once a pod is placed, the row advances — and this edge is a REAL
	//    transition, which is what restarts the budget (deployTimedOut measures
	//    from UpdatedAt, and TransitionDeploy rejects same->same so only a
	//    genuine change moves it).
	queued := Deploy{Generation: gen, Status: DeployQueued}
	if got := observedDeployStatus(queued, buildingApp("Building"), false); got != DeployBuildInProgress {
		t.Fatalf("placed build => %q, want %q", got, DeployBuildInProgress)
	}
	if !CanTransitionDeploy(DeployQueued, DeployBuildInProgress) {
		t.Fatal("queued -> build_in_progress must be legal; it is the edge that resets the clock")
	}
	if CanTransitionDeploy(DeployBuildInProgress, DeployBuildInProgress) {
		t.Fatal("same->same must be rejected, or UpdatedAt would move every poll and the gate could never fire")
	}

	// 3. The concrete regression: a build that queued a long time and has only
	//    just started must get its full budget, not the queue's leftovers.
	rec := NewReconciler(nil, nil)
	justStarted := Deploy{
		Generation: gen,
		Status:     DeployBuildInProgress,
		CreatedAt:  time.Now().Add(-34 * time.Minute), // 34 min ago: queued nearly the whole budget
		UpdatedAt:  time.Now().Add(-1 * time.Minute),  // but only started building a minute ago
	}
	if rec.deployTimedOut(DesiredApp{App: App{Repo: "https://github.com/acme/web"}}, justStarted, nil) {
		t.Error("a build one minute into its run must not be failed for time spent queued before it")
	}

	// And the budget is still enforced once the build itself overruns.
	overrun := justStarted
	overrun.UpdatedAt = time.Now().Add(-rec.BuildGateTimeout - time.Minute)
	if !rec.deployTimedOut(DesiredApp{App: App{Repo: "https://github.com/acme/web"}}, overrun, nil) {
		t.Error("a build past its own budget must still time out")
	}
}

// --- Control-plane identity on the App projector (w6/m39) ------------------

// projectorOn builds a second App projector sharing cl but with its own store
// and control-plane identity — two dev-N harnesses on one cluster.
func projectorOn(cl client.Client, identity string) (*Reconciler, *memStore) {
	store := newMemStore()
	r := NewReconciler(cl, store)
	r.Identity = identity
	return r, store
}

// The App-side half of the w3/017 bug, found by w6/m39's own review: the
// projector's delete-by-absence pass lists CLUSTER-wide and app ids are
// per-database xids, so another control plane's Apps are never in `seen`.
// Before the ownership filter, two dev-N harnesses deleted and recreated each
// other's App CRs every 30s resync — flapping the tenant Deployments behind
// them, which is worse than the namespace bug it accompanies.
func TestTwoProjectorsOnOneClusterDeleteOnlyTheirOwnApps(t *testing.T) {
	ctx := context.Background()
	_, _, cl := newTestReconciler(t)
	five, storeFive := projectorOn(cl, "dev-5")
	six, storeSix := projectorOn(cl, "dev-6")

	tenFive, _ := storeFive.CreateTenant(ctx, "five", "free")
	rowFive, _ := storeFive.CreateApp(ctx, App{TenantID: tenFive.ID, Name: "web", Image: "img", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	tenSix, _ := storeSix.CreateTenant(ctx, "six", "free")
	rowSix, _ := storeSix.CreateApp(ctx, App{TenantID: tenSix.ID, Name: "web", Image: "img", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})

	for pass := 0; pass < 2; pass++ {
		if err := five.ReconcileOnce(ctx); err != nil {
			t.Fatalf("dev-5 reconcile: %v", err)
		}
		if err := six.ReconcileOnce(ctx); err != nil {
			t.Fatalf("dev-6 reconcile: %v", err)
		}
	}

	var apps appv1alpha1.AppList
	if err := cl.List(ctx, &apps, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	owners := map[string]string{}
	for i := range apps.Items {
		owners[apps.Items[i].Labels[LabelAppID]] = apps.Items[i].Labels[ControlPlaneLabel]
	}
	if got, ok := owners[rowFive.ID]; !ok || got != "dev-5" {
		t.Errorf("dev-5's App missing or mis-owned: present=%v owner=%q", ok, got)
	}
	if got, ok := owners[rowSix.ID]; !ok || got != "dev-6" {
		t.Errorf("dev-6's App missing or mis-owned: present=%v owner=%q", ok, got)
	}
}

// The identity narrows the delete pass; it must not disable it. A projector
// still reaps its OWN App when the row leaves its database — and production
// still reaps a pre-m39 App carrying no identity label at all.
func TestProjectorStillDeletesOwnAndLegacyApps(t *testing.T) {
	ctx := context.Background()
	prod, storeProd, cl := newTestReconciler(t)
	ten, _ := storeProd.CreateTenant(ctx, "acme", "free")
	row, _ := storeProd.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err := prod.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}

	// A pre-m39 projected App: managed, but with no identity label.
	legacy := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "legacy-web", Namespace: "default",
			Labels: map[string]string{LabelManagedBy: ManagedByValue, LabelAppID: "srv-legacy0000000000000"},
		},
		Spec: appv1alpha1.AppSpec{Image: "img"},
	}
	if err := cl.Create(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	// Its row was deleted after migration 0364, so the database recorded it.
	storeProd.recordDeletion(tombstoneApp, "srv-legacy0000000000000")

	if err := storeProd.DeleteApp(ctx, row.ID); err != nil {
		t.Fatal(err)
	}
	if err := prod.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}

	var apps appv1alpha1.AppList
	if err := cl.List(ctx, &apps, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	for i := range apps.Items {
		t.Errorf("production failed to reap %s (owner %q)", apps.Items[i].Name, apps.Items[i].Labels[ControlPlaneLabel])
	}
}

// A dev harness must leave a pre-m39 unlabeled App alone — the mirror of the
// namespace rule, and the reason `ownedBy` is asymmetric.
func TestDevProjectorLeavesLegacyUnlabeledAppAlone(t *testing.T) {
	ctx := context.Background()
	_, _, cl := newTestReconciler(t)
	six, _ := projectorOn(cl, "dev-6")
	legacy := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "legacy-web", Namespace: "default",
			Labels: map[string]string{LabelManagedBy: ManagedByValue, LabelAppID: "srv-legacy0000000000000"},
		},
		Spec: appv1alpha1.AppSpec{Image: "img"},
	}
	if err := cl.Create(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if err := six.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var got appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "legacy-web"}, &got); err != nil {
		t.Errorf("dev-6 deleted a pre-m39 App it did not create: %v", err)
	}
}

// TestClassifiedBuildFailureReasonsStayBuildFailures guards the coupling
// w7/m82 t003 exposed: the operator's build-failure condition reason gained two
// classified variants, and both of bex-api's switches matched only the flat
// "BuildFailed" literal. A classified build failure therefore fell through to
// the default arm and was recorded as a generic UPDATE failure — wrong status,
// wrong notification path, and it would have been invisible until someone
// wondered why build failures stopped appearing.
func TestClassifiedBuildFailureReasonsStayBuildFailures(t *testing.T) {
	gen := int64(7)
	app := func(reason string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Generation: gen},
			Status: appv1alpha1.AppStatus{
				Phase: appv1alpha1.PhaseFailed,
				Conditions: []metav1.Condition{{
					Type: "Ready", Status: metav1.ConditionFalse, Reason: reason,
					Message: "the build said why", ObservedGeneration: gen,
				}},
			},
		}
	}
	open := Deploy{Generation: gen, Status: DeployBuildInProgress}

	for _, reason := range []string{
		appv1alpha1.ReasonBuildFailed,
		appv1alpha1.ReasonBuildFailedUserError,
		appv1alpha1.ReasonBuildFailedInfrastructure,
	} {
		if got := observedDeployStatus(open, app(reason), false); got != DeployBuildFailed {
			t.Errorf("reason %q => deploy status %q, want %q", reason, got, DeployBuildFailed)
		}
		// The operator's message must survive too: it is the only place the
		// tenant learns which class it was and what actually broke.
		if msg, _ := failureReasonFor(app(reason), DeployBuildFailed); msg != "the build said why" {
			t.Errorf("reason %q => failure_reason %q, want the operator's message", reason, msg)
		}
	}

	// Anti-tautology: a genuinely non-build failure must NOT be swept into the
	// build bucket by an over-broad predicate.
	if got := observedDeployStatus(open, app("IngressFailed"), false); got == DeployBuildFailed {
		t.Error("IngressFailed must not be classified as a build failure")
	}
}

// seedApp writes one app row of the given service type — the shared fixture for
// the w6/m46 exposure tests, which differ only in that type.
func seedApp(t *testing.T, store *memStore, tenantID, serviceType string) App {
	t.Helper()
	row, err := store.CreateApp(context.Background(), App{
		TenantID: tenantID, Name: "web", Type: serviceType,
		Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create app (type %q): %v", serviceType, err)
	}
	return row
}

// TestReconcileNeverExposesNonPublicServiceTypes is the w6/m46 t001 regression.
// The projector had no service type to read, so it stamped Expose=true on every
// App it projected — publishing private services at their platform subdomain
// with a real, unauthenticated Ingress. Pre-fix this fails for all three
// non-public types.
func TestReconcileNeverExposesNonPublicServiceTypes(t *testing.T) {
	for _, serviceType := range []string{
		appv1alpha1.TypePrivateService,
		appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob,
	} {
		t.Run(serviceType, func(t *testing.T) {
			ctx := context.Background()
			rec, store, cl := newTestReconciler(t)
			ten, _ := store.CreateTenant(ctx, "acme", "free")
			seedApp(t, store, ten.ID, serviceType)
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("reconcile: %v", err)
			}

			app := getApp(t, cl)
			if app.Spec.Expose {
				t.Errorf("%s projected with spec.expose=true; it must never carry a platform host", serviceType)
			}
			if app.Spec.Type != serviceType {
				t.Errorf("projected type = %q, want %q", app.Spec.Type, serviceType)
			}
			if hosts := app.Spec.EffectiveHosts(app.Name, "onbex.co"); len(hosts) != 0 {
				t.Errorf("effective hosts = %v, want none for %s", hosts, serviceType)
			}
		})
	}
}

// TestReconcileKeepsPublicServiceTypesExposed is the other half of the same
// rule: the fix must not quietly unpublish the types that ARE public.
func TestReconcileKeepsPublicServiceTypesExposed(t *testing.T) {
	// "" is a pre-migration-0095 row, which the CRD contract reads as
	// web_service — it must keep serving exactly as it did before the column.
	for _, serviceType := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite, ""} {
		t.Run(serviceType, func(t *testing.T) {
			ctx := context.Background()
			rec, store, cl := newTestReconciler(t)
			ten, _ := store.CreateTenant(ctx, "acme", "free")
			seedApp(t, store, ten.ID, serviceType)
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("reconcile: %v", err)
			}
			if app := getApp(t, cl); !app.Spec.Expose {
				t.Errorf("type %q projected with spec.expose=false; it must serve at its platform host", serviceType)
			}
		})
	}
}

// TestReconcileDoesNotOverwriteExposeOnResync is the durable half of the t001
// fix: even when the row and the CR disagree about exposure — a pre-0095 row
// whose type is still empty resyncing a live private service — the projector must
// leave the CR's own value alone. Owning a field it cannot derive is what
// published private services in the first place.
func TestReconcileDoesNotOverwriteExposeOnResync(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row := seedApp(t, store, ten.ID, "") // a pre-0095 row: no type recorded
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	// bex-api's create path is the authority on exposure; simulate the CR it
	// wrote for a private service while the row predates the type column.
	app := getApp(t, cl)
	app.Spec.Type = appv1alpha1.TypePrivateService
	app.Spec.Expose = false
	if err := cl.Update(ctx, app); err != nil {
		t.Fatalf("seed private CR: %v", err)
	}
	// Count spec writes, not metadata.generation: the fake client does not
	// maintain generation, and the write itself is the causal step — every
	// projector Update is a generation bump on a real API server (t004).
	writes := &updateCountingClient{Client: cl}
	rec.Client = writes

	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("resync: %v", err)
	}

	after := getApp(t, cl)
	if after.Spec.Expose {
		t.Fatalf("resync re-exposed a private service (spec.expose=true)")
	}
	// And the row healed itself from the CR, so the next projector-create is right.
	healed, err := store.GetApp(ctx, row.ID)
	if err != nil {
		t.Fatalf("get app: %v", err)
	}
	if healed.Type != appv1alpha1.TypePrivateService {
		t.Errorf("row type = %q after resync, want it backfilled to %q", healed.Type, appv1alpha1.TypePrivateService)
	}
	// The backfill write is the row's, not the CR's: converging an App that
	// already matches must touch the CR zero times.
	if writes.updates != 0 {
		t.Errorf("resync issued %d App CR update(s); an already-converged app must not be written at all "+
			"(every write bumps metadata.generation, which reads as a supersede — w6/m46 t004)", writes.updates)
	}
}

// updateCountingClient records how many times the projector writes an App CR.
// A resync that changes nothing must write nothing: on a real API server each
// Update bumps metadata.generation, and a bump between a deploy row opening and
// the operator stamping status.releaseGeneration closes that deploy canceled.
type updateCountingClient struct {
	client.Client
	updates int
}

func (c *updateCountingClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	if _, ok := obj.(*appv1alpha1.App); ok {
		c.updates++
	}
	return c.Client.Update(ctx, obj, opts...)
}

// TestReconcileFirstDeploySurvivesResync is the w6/m46 t004 regression. The
// projector's Expose overwrite was a spec-mutating Update, so a brand-new App's
// metadata.generation moved past the generation CreateApp stamped on the deploy
// row it opened — which supersededDeployStatus reads as "something replaced
// this release" and closes the app's first-ever deploy canceled. Nothing was
// ever triggered against this app.
//
// The fake client does not maintain metadata.generation, so the App's real
// generation is modelled from the projector's own writes: a created object
// starts at 1 and each spec Update adds one. That is exactly what the operator
// then snapshots as status.releaseGeneration on its first reconcile
// (release_identity.go), which is where the two numbers diverge.
func TestReconcileFirstDeploySurvivesResync(t *testing.T) {
	ctx := context.Background()
	rec, store, cl := newTestReconciler(t)
	writes := &updateCountingClient{Client: cl}
	rec.Client = writes
	ten, _ := store.CreateTenant(ctx, "acme", "free")
	row := seedApp(t, store, ten.ID, appv1alpha1.TypeBackgroundWorker)
	// bex-api's create path writes the CR before the projector ever sees the
	// row, so the projector's first pass is an UPDATE, not a create — which is
	// the pass whose write bumped the generation. Land the CR first.
	// It carries the update time every bex-api write stamps.
	if err := cl.Create(ctx, rec.projectApp(ctx, DesiredApp{App: row, TenantName: ten.Name, ChangedAt: row.CreatedAt})); err != nil {
		t.Fatalf("seed created CR: %v", err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	// The operator's first pass adopts the App's current generation as its
	// release generation. Every projector write so far has moved that number.
	app := getApp(t, cl)
	app.Status.ReleaseGeneration = int64(1 + writes.updates)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatalf("seed status: %v", err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("resync: %v", err)
	}

	deploys, err := store.ListDeploys(ctx, row.ID, DeployFilter{})
	if err != nil {
		t.Fatalf("list deploys: %v", err)
	}
	if len(deploys) != 1 {
		t.Fatalf("deploy count = %d, want the single create deploy", len(deploys))
	}
	if deploys[0].Status == DeployCanceled {
		t.Fatalf("first-ever deploy closed %q with nothing to supersede it "+
			"(release generation %d vs deploy row generation %d)",
			deploys[0].Status, app.Status.ReleaseGeneration, deploys[0].Generation)
	}
}

// TestBuildFactsForTerminalSkip (w6/m123): a deploy observed straight from
// queued at build_failed was never seen executing. With the operator's
// recorded build window the facts ride the real dispatch time; without it the
// honest answer is no build facts at all — never a start fabricated from the
// failure's observation time.
func TestBuildFactsForTerminalSkip(t *testing.T) {
	created := time.Date(2026, 8, 27, 19, 56, 7, 0, time.UTC)
	queued := Deploy{ID: "dep-1", AppID: "srv-1", Status: DeployQueued, CreatedAt: created}

	if facts := buildLifecycleFacts(queued, DeployBuildFailed, nil, nil); facts != nil {
		t.Fatalf("skip without evidence emitted %+v, want none", facts)
	}

	start := time.Date(2026, 8, 27, 19, 57, 15, 0, time.UTC)
	facts := buildLifecycleFacts(queued, DeployBuildFailed, &buildWindow{start: start, finish: start.Add(time.Minute)}, nil)
	if len(facts) != 2 || facts[0].Type != EventFactBuildStarted || !facts[0].At.Equal(start) {
		t.Fatalf("facts = %+v, want build_started at the recorded window's start", facts)
	}
	if facts[1].Type != EventFactBuildEnded || facts[1].Status != EventStatusFailed {
		t.Fatalf("facts = %+v, want build_ended(failed)", facts)
	}
}

// TestBuildFactsForSuccessfulSkip (w4/m156): a build first observed already
// live was never seen executing, so neither the row's creation nor the live
// observation dates it — only the operator's recorded build window does, and
// without one the build facts stay silent exactly as the row's start stays
// unknown. An observed start and the never-queued failure path (w6/035,
// w6/m123) are unchanged.
func TestBuildFactsForSuccessfulSkip(t *testing.T) {
	created := time.Date(2026, 10, 3, 3, 32, 38, 0, time.UTC)
	window := time.Date(2026, 10, 3, 3, 33, 54, 0, time.UTC)
	for _, status := range []string{DeployCreated, DeployQueued} {
		open := Deploy{ID: "dep-1", AppID: "srv-1", Status: status, CreatedAt: created}
		if facts := buildLifecycleFacts(open, DeployLive, nil, nil); facts != nil {
			t.Errorf("%s→live without evidence emitted %+v, want none", status, facts)
		}
		facts := buildLifecycleFacts(open, DeployLive, &buildWindow{start: window, finish: window.Add(time.Minute)}, nil)
		if len(facts) != 2 || facts[0].Type != EventFactBuildStarted || !facts[0].At.Equal(window) ||
			facts[1].Type != EventFactBuildEnded || facts[1].Status != EventStatusSucceeded {
			t.Errorf("%s→live with evidence = %+v, want build_started at %v + build_ended(succeeded)", status, facts, window)
		}
	}

	// An in-progress observation already dated the build: live keeps it.
	observed := time.Date(2026, 10, 3, 3, 33, 50, 0, time.UTC)
	started := Deploy{ID: "dep-2", AppID: "srv-1", Status: DeployBuildInProgress, CreatedAt: created, StartedAt: &observed}
	if facts := buildLifecycleFacts(started, DeployLive, &buildWindow{start: window, finish: window.Add(time.Minute)}, nil); len(facts) != 2 || !facts[0].At.Equal(observed) {
		t.Errorf("observed build → live = %+v, want build_started at the observed %v", facts, observed)
	}

	// w4/535: a created row has not dispatched either (rows open created and
	// queue before dispatch), so one observed straight at a build failure is
	// dated by the operator's recorded build window, never by created_at.
	open := Deploy{ID: "dep-3", AppID: "srv-1", Status: DeployCreated, CreatedAt: created}
	if facts := buildLifecycleFacts(open, DeployBuildFailed, &buildWindow{start: window, finish: window.Add(time.Minute)}, nil); len(facts) != 2 || !facts[0].At.Equal(window) {
		t.Errorf("created→build_failed = %+v, want build_started at the recorded window %v", facts, window)
	}
	if facts := buildLifecycleFacts(open, DeployBuildFailed, nil, nil); facts != nil {
		t.Errorf("created→build_failed without evidence = %+v, want none", facts)
	}
}

// w4/535: a pass that sees a still-created row emits no build facts, and the
// pass that sees it leave for a dispatching status dates build_started now —
// the instant TransitionDeploy stamps started_at — never at row creation.
func TestBuildStartedWaitsForACreatedRowsDispatch(t *testing.T) {
	created := time.Now().UTC().Add(-2 * time.Minute)
	open := Deploy{ID: "dep-1", AppID: "srv-1", Status: DeployCreated, CreatedAt: created}
	for _, idle := range []string{"", DeployCreated, DeployQueued} {
		if facts := buildLifecycleFacts(open, idle, nil, nil); facts != nil {
			t.Errorf("created with newStatus %q emitted %+v, want none", idle, facts)
		}
	}
	before := time.Now().UTC()
	facts := buildLifecycleFacts(open, DeployBuildInProgress, nil, nil)
	if len(facts) != 1 || facts[0].Type != EventFactBuildStarted || facts[0].At.Before(before) {
		t.Fatalf("created→build_in_progress = %+v, want build_started at now (not %v)", facts, created)
	}
	if facts := CanceledBuildLifecycleFacts(open); facts != nil {
		t.Errorf("cancel while created emitted %+v, want none (no build ran)", facts)
	}
}

// liveStatus is the operator reporting generation gen as the active, serving
// release — what a fast rollout looks like when the very first pass to see it
// already finds it live.
func liveStatus(app *appv1alpha1.App, gen int64, image string) {
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.ReleaseGeneration = gen
	app.Status.ActiveRevision = fmt.Sprintf("rev-%d", gen)
	app.Status.Image = image
}

// TestReconcileImageDeployFirstSeenLiveHasUnknownStart is the w4/m156 repro
// through the reconciler: an image web service's create deploy and its
// Restart both converged between two passes. Each used to record the live
// observation as its start — a 0s duration whose "Deploying image" banner
// trailed the app's own startup log by 13 seconds. With no owned evidence the
// start is now unknown; the finish, status and deactivation are unchanged.
func TestReconcileImageDeployFirstSeenLiveHasUnknownStart(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	const image = "traefik/whoami:v1.10.1"
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Image: image, Port: 8080, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	first := onlyDeploy(t, st, row.ID)
	app := getApp(t, cl)
	liveStatus(app, first.Generation, image)
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe live: %v", err)
	}
	created, _ := st.GetDeploy(ctx, row.ID, first.ID)
	if created.Status != DeployLive || created.StartedAt != nil || created.FinishedAt == nil {
		t.Fatalf("create deploy = %+v, want live with an unknown start and a finish", created)
	}

	restart, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, image, first.Generation+1, CommitInfo{}, "")
	if err != nil {
		t.Fatalf("restart deploy: %v", err)
	}
	app = getApp(t, cl)
	liveStatus(app, restart.Generation, image)
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe restart live: %v", err)
	}
	restarted, _ := st.GetDeploy(ctx, row.ID, restart.ID)
	if restarted.Status != DeployLive || restarted.StartedAt != nil || restarted.FinishedAt == nil {
		t.Fatalf("restart deploy = %+v, want live with an unknown start and a finish", restarted)
	}
	prior, _ := st.GetDeploy(ctx, row.ID, first.ID)
	if prior.Status != DeployDeactivated || prior.StartedAt != nil || !prior.FinishedAt.Equal(*created.FinishedAt) {
		t.Fatalf("prior deploy = %+v, want deactivated with its unknown start and live finish kept", prior)
	}
}

// TestReconcileImageDeployFirstSeenLiveUsesReleaseDispatch is the w4/449
// repro: a prebuilt-image release that rolled out between two passes closes
// live with the operator's dispatch of its own release generation as its start.
// A dispatch record for another generation, or one with no parseable time, is
// not evidence and leaves the start unknown.
func TestReconcileImageDeployFirstSeenLiveUsesReleaseDispatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		genOff int64
		at     string // "" records a dispatch two seconds after the row was created
		want   bool
	}{
		{name: "own release dispatch", want: true},
		{name: "other generation's dispatch", genOff: -1},
		{name: "malformed dispatch time", at: "not-a-time"},
		{name: "zero dispatch time", at: "0001-01-01T00:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			rec, st, cl := newTestReconciler(t)
			ten, _ := st.CreateTenant(ctx, "acme", "free")
			const image = "busybox:1.36"
			row, _ := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "web", Image: image, Port: 8080, Replicas: 1, Tier: "free",
			})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			open := onlyDeploy(t, st, row.ID)
			dispatched := open.CreatedAt.Add(2 * time.Second).UTC().Truncate(time.Second)
			// Second precision, after the row's creation, as the operator records it.
			at := tc.at
			if at == "" {
				at = dispatched.Format(time.RFC3339)
			}
			app := getApp(t, cl)
			liveStatus(app, open.Generation, image)
			app.Status.ReleaseStart = &appv1alpha1.ReleaseStart{Generation: open.Generation + tc.genOff, StartedAt: at}
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("observe live: %v", err)
			}
			got, _ := st.GetDeploy(ctx, row.ID, open.ID)
			if got.Status != DeployLive || got.FinishedAt == nil {
				t.Fatalf("deploy = %+v, want live with a finish", got)
			}
			if !tc.want {
				if got.StartedAt != nil {
					t.Fatalf("started_at = %v, want unknown without owned evidence", got.StartedAt)
				}
				return
			}
			if got.StartedAt == nil || !got.StartedAt.Equal(dispatched) {
				t.Fatalf("started_at = %v, want the release dispatch %v", got.StartedAt, dispatched)
			}
		})
	}
}

// TestReconcileImageDeployFirstSeenRollingUsesReleaseDispatch is w4/609
// (w5/m369): a deploy with no build window first seen mid-rollout starts at
// the operator's dispatch of its own release, not at the pass that noticed it
// 7–10 s after its instance was running. A dispatch recorded in the second
// the row was created is held at the creation, so "==> Deploy queued" stays
// first; another generation's dispatch is not evidence and leaves the pass's
// clock.
func TestReconcileImageDeployFirstSeenRollingUsesReleaseDispatch(t *testing.T) {
	const (
		startIsDispatch = iota
		startIsCreation
		startIsPassClock
	)
	for _, tc := range []struct {
		name   string
		offset time.Duration // dispatch relative to the row's creation, before truncation to the second
		genOff int64
		want   int
	}{
		{name: "own release dispatch", offset: 3 * time.Second, want: startIsDispatch},
		{name: "dispatch in the creation second", offset: 0, want: startIsCreation},
		{name: "other generation's dispatch", offset: 3 * time.Second, genOff: -1, want: startIsPassClock},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			rec, st, cl := newTestReconciler(t)
			ten, _ := st.CreateTenant(ctx, "acme", "free")
			row, _ := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "web", Image: "busybox:1.36", Port: 8080, Replicas: 1, Tier: "starter",
			})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			open := onlyDeploy(t, st, row.ID)
			dispatched := open.CreatedAt.Add(tc.offset).UTC().Truncate(time.Second)
			app := getApp(t, cl)
			app.Status.Phase = appv1alpha1.PhaseDeploying
			app.Status.ReleaseGeneration = open.Generation
			app.Status.Conditions = []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "Deploying", ObservedGeneration: app.Generation,
			}}
			app.Status.ReleaseStart = &appv1alpha1.ReleaseStart{
				Generation: open.Generation + tc.genOff, StartedAt: dispatched.Format(time.RFC3339),
			}
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			observed := time.Now()
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("observe rollout: %v", err)
			}
			got, _ := st.GetDeploy(ctx, row.ID, open.ID)
			if got.Status != DeployUpdateInProgress || got.StartedAt == nil {
				t.Fatalf("deploy = %+v, want update_in_progress with a start", got)
			}
			switch tc.want {
			case startIsDispatch:
				if !got.StartedAt.Equal(dispatched) {
					t.Fatalf("started_at = %v, want the release dispatch %v", got.StartedAt, dispatched)
				}
			case startIsCreation:
				if !got.StartedAt.Equal(open.CreatedAt) {
					t.Fatalf("started_at = %v, want the row's creation %v (never before Deploy queued)", got.StartedAt, open.CreatedAt)
				}
			case startIsPassClock:
				if got.StartedAt.Before(observed) {
					t.Fatalf("started_at = %v, want this pass's clock (≥ %v): another generation's dispatch is not evidence", got.StartedAt, observed)
				}
			}
		})
	}
}

// TestReconcileRepoReleaseWithoutBuildDatesBuildStartedAtItsDispatch is w4/535's
// live residual: a settings save on a repo service reused its artifact, so the
// operator recorded no build window, and the first pass saw the row leave
// created straight into update_in_progress. started_at took the release's own
// dispatch (status.releaseStart) while build_started took the pass's clock, 2 s
// later. Both now read the dispatch, held at the row's creation.
func TestReconcileRepoReleaseWithoutBuildDatesBuildStartedAtItsDispatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset time.Duration // dispatch relative to the row's creation, before truncation to the second
	}{
		{name: "own release dispatch", offset: 3 * time.Second},
		{name: "dispatch in the creation second", offset: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			rec, st, cl := newTestReconciler(t)
			ten, _ := st.CreateTenant(ctx, "acme", "free")
			row, _ := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
				Branch: "main", Port: 80, Replicas: 1, Tier: "free",
			})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			open := onlyDeploy(t, st, row.ID)
			if open.Status != DeployCreated && open.Status != DeployQueued {
				t.Fatalf("open status = %q, want a row not yet dispatched", open.Status)
			}
			dispatched := open.CreatedAt.Add(tc.offset).UTC().Truncate(time.Second)
			app := getApp(t, cl)
			app.Status.Phase = appv1alpha1.PhaseDeploying
			app.Status.ReleaseGeneration = open.Generation
			app.Status.Conditions = []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "Deploying", ObservedGeneration: app.Generation,
			}}
			app.Status.ReleaseStart = &appv1alpha1.ReleaseStart{Generation: open.Generation, StartedAt: dispatched.Format(time.RFC3339)}
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("observe rollout: %v", err)
			}
			got := onlyDeploy(t, st, row.ID)
			if got.Status != DeployUpdateInProgress || got.StartedAt == nil {
				t.Fatalf("deploy = %+v, want update_in_progress with a start", got)
			}
			want := dispatched
			if want.Before(open.CreatedAt) {
				want = open.CreatedAt
			}
			if !got.StartedAt.Equal(want) {
				t.Fatalf("started_at = %v, want %v", got.StartedAt, want)
			}
			st.mu.Lock()
			defer st.mu.Unlock()
			started, ok := st.eventFacts["deploy:"+got.ID+":build_started"]
			if !ok || !started.At.Equal(*got.StartedAt) {
				t.Errorf("build_started = %+v (present %v), want it at the row's started_at %v", started, ok, *got.StartedAt)
			}
		})
	}
}

// TestReconcileBuildFirstSeenLiveUsesOwnBuildWindow: a repo build first seen
// already live takes its start from the operator's recorded build window when
// that window is attributed to the deploy's own release generation — on both
// the row and the build_started fact — and a window left over from another
// generation is not evidence for it.
func TestReconcileBuildFirstSeenLiveUsesOwnBuildWindow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		windowGen int64 // offset from the deploy's own generation
		owned     bool
	}{
		{name: "own generation", windowGen: 0, owned: true},
		{name: "stale generation", windowGen: -1, owned: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			rec, st, cl := newTestReconciler(t)
			ten, _ := st.CreateTenant(ctx, "acme", "free")
			row, _ := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
				Branch: "main", Port: 80, Replicas: 1, Tier: "free",
			})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			open := onlyDeploy(t, st, row.ID)
			// The build window is fixed in the past; the row must predate it.
			backdateDeploy(t, st, open.ID, time.Since(time.Date(2026, 10, 3, 3, 32, 38, 0, time.UTC)))
			app := getApp(t, cl)
			liveStatus(app, open.Generation, "reg/web:gen-1@sha256:c0dd")
			app.Status.BuildRun = &appv1alpha1.BuildRunStatus{
				Generation: open.Generation + tc.windowGen,
				StartedAt:  "2026-10-03T03:33:54Z",
				FinishedAt: "2026-10-03T03:35:10Z",
			}
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("observe live: %v", err)
			}
			got := onlyDeploy(t, st, row.ID)
			if got.Status != DeployLive || got.FinishedAt == nil {
				t.Fatalf("deploy = %+v, want live with a finish", got)
			}
			window := time.Date(2026, 10, 3, 3, 33, 54, 0, time.UTC)
			st.mu.Lock()
			defer st.mu.Unlock()
			started, hasStarted := st.eventFacts["deploy:"+got.ID+":build_started"]
			ended, hasEnded := st.eventFacts["deploy:"+got.ID+":build_ended"]
			if tc.owned {
				if got.StartedAt == nil || !got.StartedAt.Equal(window) {
					t.Errorf("started_at = %v, want the owned window's %v", got.StartedAt, window)
				}
				if !hasStarted || !started.At.Equal(window) || !hasEnded || ended.Status != EventStatusSucceeded {
					t.Errorf("build facts = %+v / %+v, want build_started at %v + build_ended(succeeded)", started, ended, window)
				}
				return
			}
			if got.StartedAt != nil {
				t.Errorf("started_at = %v from another generation's window, want unknown", got.StartedAt)
			}
			if hasStarted || hasEnded {
				t.Errorf("stale window produced build facts %+v / %+v, want none", started, ended)
			}
		})
	}
}

// TestBuildEndedFollowsTheImagePushNotTheObservation is w33/m569: the
// operator settles a build at its image push and records that end in
// status.buildRun with the artifact, while cache-save still runs and before
// the rollout's first status reaches bex-api. The deploy row leaves
// build_in_progress for update_in_progress, and build_ended carries the
// push's end, not the pass that saw the rollout.
func TestBuildEndedFollowsTheImagePushNotTheObservation(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	open := onlyDeploy(t, st, row.ID)
	backdateDeploy(t, st, open.ID, 5*time.Minute)
	app := getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ReleaseGeneration = open.Generation
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "Building", ObservedGeneration: app.Generation,
	}}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe building: %v", err)
	}
	if got := onlyDeploy(t, st, row.ID); got.Status != DeployBuildInProgress || got.StartedAt == nil {
		t.Fatalf("deploy = %+v, want build_in_progress with a start", got)
	}

	pushed := time.Now().Add(-70 * time.Second).UTC().Truncate(time.Second)
	app = getApp(t, cl)
	app.Status.Phase = appv1alpha1.PhaseDeploying
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "Deploying", ObservedGeneration: app.Generation,
	}}
	app.Status.BuildRun = &appv1alpha1.BuildRunStatus{
		Generation: open.Generation,
		StartedAt:  pushed.Add(-2 * time.Minute).Format(time.RFC3339),
		FinishedAt: pushed.Format(time.RFC3339),
	}
	if err := cl.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("observe the rollout: %v", err)
	}
	if got := onlyDeploy(t, st, row.ID); got.Status != DeployUpdateInProgress {
		t.Fatalf("deploy status = %q, want update_in_progress once the rollout begins", got.Status)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	ended, ok := st.eventFacts["deploy:"+open.ID+":build_ended"]
	if !ok || ended.Status != EventStatusSucceeded {
		t.Fatalf("build_ended = %+v (present %v), want succeeded", ended, ok)
	}
	if !ended.At.Equal(pushed) {
		t.Errorf("build_ended at %v, want the push's end %v (70 s before the rollout was seen)", ended.At, pushed)
	}
}

// TestRecordedBuildRun pins the generation attribution (w6/m123): only the
// row's own release generation may trust the window, and an unparsable window
// reads as absent rather than as garbage timestamps.
func TestRecordedBuildRun(t *testing.T) {
	app := &appv1alpha1.App{}
	app.Status.BuildRun = &appv1alpha1.BuildRunStatus{
		Generation: 3,
		StartedAt:  "2026-08-27T19:56:10Z",
		FinishedAt: "2026-08-27T19:57:18Z",
	}
	start, finish, ok := recordedBuildRun(app, 3)
	if !ok || !finish.After(start) {
		t.Fatalf("recordedBuildRun = %v..%v ok=%v, want a valid window", start, finish, ok)
	}
	if _, _, ok := recordedBuildRun(app, 4); ok {
		t.Fatal("another generation must not inherit the window")
	}
	if _, _, ok := recordedBuildRun(app, 0); ok {
		t.Fatal("a generation-less row must not match")
	}
	app.Status.BuildRun.StartedAt = "not-a-time"
	if _, _, ok := recordedBuildRun(app, 3); ok {
		t.Fatal("an unparsable window must read as absent")
	}
}

// --- w4/m112: the open deploy says why it is stalled ---
//
// failure_reason and cancel_reason are terminal by contract, so a rollout
// gated on a failing probe had nothing to say for itself. Live on 2026-09-17 a
// 404ing Health Check Path held a deploy at update_in_progress for the full
// 900s budget while the deploy page read a bare "In Progress".

func TestDeployStallReasonOnlyForActionableDiagnoses(t *testing.T) {
	appAt := func(reason, message string, status metav1.ConditionStatus, gen int64) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Generation: 5},
			Status: appv1alpha1.AppStatus{
				Conditions: []metav1.Condition{{
					Type: "Ready", Status: status, Reason: reason,
					Message: message, ObservedGeneration: gen,
				}},
			},
		}
	}
	const probeMsg = "The container is running but its readiness health check has not succeeded, " +
		"so the rollout is waiting: GET /qa-bogus-health on port 3000."

	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		want string
	}{
		{"probe stall", appAt("HealthCheckFailing", probeMsg, metav1.ConditionFalse, 5), probeMsg},
		{"HTTP listener discovery", appAt("HTTPPortDiscovery", "No port answers HTTP yet; continuing to scan", metav1.ConditionFalse, 5), "No port answers HTTP yet; continuing to scan"},
		{"stale HTTP discovery", appAt("HTTPPortDiscovery", "old scan", metav1.ConditionFalse, 4), ""},
		{"crash loop", appAt("CrashLoopBackOff", "container exited", metav1.ConditionFalse, 5), "container exited"},
		{"quota block", appAt("RolloutBlockedByQuota", "exceeded quota", metav1.ConditionFalse, 5), "exceeded quota"},
		{"unschedulable (w6/080)", appAt(appv1alpha1.ReasonUnschedulable, "no node currently has room", metav1.ConditionFalse, 5), "no node currently has room"},
		{"container creating (w6/080)", appAt(appv1alpha1.ReasonContainerCreating, "container has still not started", metav1.ConditionFalse, 5), "container has still not started"},
		{"served release cannot start", appAt(appv1alpha1.ReasonServedReleaseCannotStart, "cannot create its pods", metav1.ConditionFalse, 5), "cannot create its pods"},
		// A registry wait is retried, but never silent (w4/m243 t013).
		{"registry rate limited", appAt(appv1alpha1.ReasonImageRegistryRateLimited, "Waiting for the image registry: it rate-limited", metav1.ConditionFalse, 5), "Waiting for the image registry: it rate-limited"},
		{"registry unavailable", appAt(appv1alpha1.ReasonImageRegistryUnavailable, "Waiting for the image registry to answer", metav1.ConditionFalse, 5), "Waiting for the image registry to answer"},
		{"static publish blocked (w4/877)", appAt(appv1alpha1.ReasonPublishBlocked, "static publish credential Secret is unavailable", metav1.ConditionFalse, 5), "static publish credential Secret is unavailable"},
		// Ordinary progress must stay silent, or every healthy deploy reads
		// as stalled for its whole rollout.
		{"progressing", appAt("RolloutProgressing", "waiting for pods", metav1.ConditionFalse, 5), ""},
		{"settling", appAt("RolloutSettling", "converging", metav1.ConditionFalse, 5), ""},
		{"ready", appAt("Deployed", "1/1 replicas ready", metav1.ConditionTrue, 5), ""},
		// A condition about an older generation says nothing about this one.
		{"stale generation", appAt("HealthCheckFailing", probeMsg, metav1.ConditionFalse, 4), ""},
		{"no app", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := deployStallReason(tc.app); got != tc.want {
				t.Errorf("deployStallReason = %q, want %q", got, tc.want)
			}
		})
	}
}

// The stall signal must not become an outage. w3/m78's exclusion exists so an
// in-progress window mints no server_failed fact, page or push; a probe stall
// is squarely inside such a window.
func TestProbeStallIsNotAnOutageWhileTheDeployIsOpen(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 5},
		Status: appv1alpha1.AppStatus{
			Phase:          appv1alpha1.PhaseDeploying,
			ActiveRevision: "rev-3",
			Conditions: []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "HealthCheckFailing",
				Message:            "The container is running but its readiness health check has not succeeded",
				ObservedGeneration: 5,
			}},
		},
	}
	if obs := observedServiceStateFor("srv-stall", app, true); obs.AvailabilityObserved {
		t.Fatalf("probe stall with an open deploy = %+v, must not be an outage observation", obs)
	}
}

// Once the rollout budget expires, the terminal row inherits the operator's
// probe diagnosis instead of the generic health-gate line — the user gets the
// same sentence whether they read the row before or after it closed.
func TestFailedDeployInheritsTheProbeDiagnosis(t *testing.T) {
	const probeMsg = "The container is running but its readiness health check has not succeeded, " +
		"so the rollout is waiting: GET /qa-bogus-health on port 3000."
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 5},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseDeploying,
			Conditions: []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "HealthCheckFailing",
				Message: probeMsg, ObservedGeneration: 5,
			}},
		},
	}
	reason, _ := failureReasonFor(app, DeployUpdateFailed)
	if reason != probeMsg {
		t.Fatalf("failure reason = %q, want the probe diagnosis rather than the generic timeout line", reason)
	}
}

func TestFailedReplacementDoesNotEmitOutage(t *testing.T) {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Generation: 4}, Status: appv1alpha1.AppStatus{
		Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-old", Conditions: []metav1.Condition{
			{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: "ImagePullBackOff", ObservedGeneration: 4},
			{Type: appv1alpha1.ConditionServing, Status: metav1.ConditionTrue, Reason: appv1alpha1.ReasonPriorReleaseServing, ObservedGeneration: 4},
		}}}
	obs := observedServiceStateFor("srv-image", app, true)
	if obs.Availability != "healthy" || !obs.AvailabilityObserved {
		t.Fatalf("observation = %+v", obs)
	}
	if facts := observedStateFacts(obs, "Running", "healthy", false, time.Time{}); len(facts) != 0 {
		t.Fatalf("phantom outage: %+v", facts)
	}
	// A stale serving observation must not hide a real failure.
	app.Status.Conditions[1].ObservedGeneration = 3
	obs = observedServiceStateFor("srv-image", app, true)
	if obs.Availability != "unhealthy" {
		t.Fatalf("stale condition hid failure: %+v", obs)
	}
	if facts := observedStateFacts(obs, "Running", "healthy", false, time.Time{}); len(facts) != 1 || facts[0].Type != EventFactServerFailed {
		t.Fatalf("missing failure: %+v", facts)
	}
}

// w4/505: a static site's build_ended waits for the publish outcome, so a
// missing publish directory (build_failed after update_in_progress) reads
// `failed`, while every other service keeps its earlier `succeeded`.
func TestStaticSiteBuildEndedWaitsForThePublish(t *testing.T) {
	started := time.Date(2026, 7, 31, 10, 0, 5, 0, time.UTC)
	open := Deploy{ID: "dep-1", AppID: "srv-1", Status: DeployBuildInProgress, CreatedAt: time.Date(2026, 7, 31, 10, 0, 0, 0, time.UTC), StartedAt: &started}
	endedOf := func(facts []ServiceEventFact) []string {
		var out []string
		for _, f := range facts {
			if f.Type == EventFactBuildEnded {
				out = append(out, f.Status)
			}
		}
		return out
	}
	facts := func(static bool, current, next string) []string {
		o := open
		o.Status = current
		return endedOf(withholdBuildEndedWhilePublishing(buildLifecycleFacts(o, next, nil, nil), static, o, next))
	}
	// Entering and staying in the publish window: nothing yet for a static site.
	if got := facts(true, DeployBuildInProgress, DeployUpdateInProgress); len(got) != 0 {
		t.Errorf("static, entering update = %v, want no build_ended", got)
	}
	if got := facts(true, DeployUpdateInProgress, ""); len(got) != 0 {
		t.Errorf("static, still publishing = %v, want no build_ended", got)
	}
	// The publish outcome decides it.
	for next, want := range map[string]string{
		DeployLive:         EventStatusSucceeded,
		DeployUpdateFailed: EventStatusSucceeded,
		DeployBuildFailed:  EventStatusFailed,
	} {
		if got := facts(true, DeployUpdateInProgress, next); len(got) != 1 || got[0] != want {
			t.Errorf("static, update_in_progress -> %s = %v, want [%s]", next, got, want)
		}
	}
	// Every other service type keeps the earlier answer.
	if got := facts(false, DeployBuildInProgress, DeployUpdateInProgress); len(got) != 1 || got[0] != EventStatusSucceeded {
		t.Errorf("non-static, entering update = %v, want [succeeded]", got)
	}
}

// TestStaticSitePublishFailureClosesTheDeploy is w4/515, the w4/493 regression:
// a static site's missing publish directory fails after the row reached
// update_in_progress (the publish window), and build_failed had no edge from
// there, so the row stayed open forever while build_ended already said failed.
func TestStaticSitePublishFailureClosesTheDeploy(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Type: appv1alpha1.TypeStaticSite,
		Repo: "https://example.com/acme/site.git", Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	observe := func(phase appv1alpha1.AppPhase, reason string, status metav1.ConditionStatus, msg string) {
		t.Helper()
		app := getApp(t, cl)
		app.Status.Phase = phase
		app.Status.ReleaseGeneration = app.Generation
		app.Status.Conditions = []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: status,
			Reason: reason, Message: msg, ObservedGeneration: app.Generation,
		}}
		if err := cl.Status().Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		if err := rec.ReconcileOnce(ctx); err != nil {
			t.Fatalf("reconcile %s: %v", phase, err)
		}
	}
	buildEnded := func(id string) (ServiceEventFact, bool) {
		st.mu.Lock()
		defer st.mu.Unlock()
		f, ok := st.eventFacts["deploy:"+id+":build_ended"]
		return f, ok
	}

	observe(appv1alpha1.PhaseBuilding, "Building", metav1.ConditionFalse, "")
	observe(appv1alpha1.PhaseDeploying, "Deploying", metav1.ConditionFalse, "")
	history, _ := st.ListDeploys(ctx, row.ID, DeployFilter{})
	dep := history[0]
	if dep.Status != DeployUpdateInProgress {
		t.Fatalf("publishing status = %q, want update_in_progress", dep.Status)
	}
	if _, ok := buildEnded(dep.ID); ok {
		t.Fatal("build_ended emitted while still publishing")
	}

	const reason = `publish directory "does-not-exist" was not found`
	observe(appv1alpha1.PhaseFailed, appv1alpha1.ReasonBuildFailedUserError, metav1.ConditionFalse, reason)
	dep, _ = st.GetDeploy(ctx, row.ID, dep.ID)
	if dep.Status != DeployBuildFailed || dep.FailureReason != reason {
		t.Fatalf("after publish failure: status=%q reason=%q, want build_failed with %q", dep.Status, dep.FailureReason, reason)
	}
	if f, ok := buildEnded(dep.ID); !ok || f.Status != EventStatusFailed {
		t.Fatalf("build_ended = %+v (present %v), want failed", f, ok)
	}
}

// w4/515: a status the row refuses is not where the deploy has reached, so no
// terminal build_ended is minted for it while the row stays open.
func TestLifecycleFactsIgnoreARefusedTransition(t *testing.T) {
	ctx := context.Background()
	rec, st, _ := newTestReconciler(t)
	// A static site still publishing: build_ended waits for the outcome. A
	// computed pre_deploy_failed has no edge from update_in_progress, so the row
	// stays open and so must the build.
	started := time.Now()
	open := Deploy{ID: "dep-x", AppID: "srv-x", Status: DeployUpdateInProgress, CreatedAt: started, StartedAt: &started}
	d := DesiredApp{App: App{Repo: "https://example.com/r.git", Type: appv1alpha1.TypeStaticSite}}
	rec.recordLifecycleFacts(ctx, d, open, &appv1alpha1.App{}, DeployPreDeployFailed)
	st.mu.Lock()
	defer st.mu.Unlock()
	if f, ok := st.eventFacts["deploy:dep-x:build_ended"]; ok {
		t.Fatalf("refused transition minted build_ended: %+v", f)
	}
}

// w8/287: a deploy that waited behind a failed one built while its row still
// read queued, and the first pass after the build saw update_in_progress.
// Both build facts and the row's start come from the operator's recorded
// window, so the build reads as the 50 s it ran, before it ended. A row seen
// leaving the queue into build_in_progress keeps the observation's clock.
func TestBuildFactsForARowFirstSeenPastItsBuild(t *testing.T) {
	created := time.Date(2026, 11, 12, 8, 33, 0, 0, time.UTC)
	window := buildWindow{start: time.Date(2026, 11, 12, 8, 54, 16, 0, time.UTC), finish: time.Date(2026, 11, 12, 8, 55, 10, 0, time.UTC)}
	queued := Deploy{ID: "dep-1", AppID: "srv-1", Status: DeployQueued, CreatedAt: created}
	for _, past := range []string{DeployUpdateInProgress, DeployPreDeployInProgress} {
		facts := buildLifecycleFacts(queued, past, &window, nil)
		if len(facts) != 2 || !facts[0].At.Equal(window.start) || facts[1].Type != EventFactBuildEnded || !facts[1].At.Equal(window.finish) {
			t.Errorf("queued→%s = %+v, want build_started %v and build_ended %v", past, facts, window.start, window.finish)
		}
	}
	before := time.Now()
	facts := buildLifecycleFacts(queued, DeployBuildInProgress, nil, nil)
	if len(facts) != 1 || facts[0].At.Before(before) {
		t.Errorf("queued→build_in_progress = %+v, want build_started at the observation", facts)
	}

	ctx := context.Background()
	st := newMemStore()
	tenant, err := st.CreateTenant(ctx, "w8-287", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Repo: "https://example.invalid/acme/web.git", Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", 4, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := st.TransitionDeploy(ctx, d.ID, DeployUpdateInProgress, RanImage{}, "", "", "", &window.start); err != nil || !ok {
		t.Fatalf("transition: %v %v", ok, err)
	}
	if got, _ := st.GetDeploy(ctx, row.ID, d.ID); got.StartedAt == nil || !got.StartedAt.Equal(window.start) {
		t.Fatalf("started_at = %v, want the recorded build start %v", got.StartedAt, window.start)
	}
}

// w37/024: a repo deploy canceled mid-build on the reconciler's
// generation-mismatch path carries EventReasonSuperseded on build_ended only
// when a newer deploy superseded it — never when suspended, canceled along with
// a newer canceled deploy, user-canceled, or ended by a restart.
func TestRecordDeployNonSupersededCancelMidBuildOmitsSupersededReasonCode(t *testing.T) {
	ctx := context.Background()

	runCase := func(t *testing.T, name string, mutate func(t *testing.T, st *memStore, row App, app *appv1alpha1.App, open *Deploy), wantCancelSubstr, wantReasonCode string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			rec, st, cl := newTestReconciler(t)
			ten, _ := st.CreateTenant(ctx, "acme", "free")
			row, _ := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "web", Repo: "https://example.com/acme/web.git",
				Branch: "main", Port: 80, Replicas: 1, Tier: "free",
			})
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			// Move generation 1 live so generation 2 starts building on top of it.
			app := getApp(t, cl)
			app.Status.Phase = appv1alpha1.PhaseRunning
			app.Status.ReleaseGeneration = 1
			app.Status.ActiveRevision = "rev-1"
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("observe gen 1 live: %v", err)
			}
			gen2, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", 2, CommitInfo{}, "")
			if err != nil {
				t.Fatal(err)
			}
			started := time.Now().UTC()
			if ok, err := st.TransitionDeploy(ctx, gen2.ID, DeployBuildInProgress, RanImage{}, "", "", "", &started); err != nil || !ok {
				t.Fatalf("transition gen 2 building: ok=%v err=%v", ok, err)
			}

			app = getApp(t, cl)
			open, err := st.GetDeploy(ctx, row.ID, gen2.ID)
			if err != nil {
				t.Fatal(err)
			}
			mutate(t, st, row, app, &open)
			status := app.Status
			if err := cl.Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			app.Status = status
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			rec.recordDeploy(ctx, DesiredApp{App: row}, open, getApp(t, cl))

			got, err := st.GetDeploy(ctx, row.ID, gen2.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != DeployCanceled {
				t.Fatalf("deploy status = %q, want canceled", got.Status)
			}
			if wantCancelSubstr == "" {
				if got.CancelReason != "" {
					t.Errorf("cancel_reason = %q, want empty", got.CancelReason)
				}
			} else if !strings.Contains(got.CancelReason, wantCancelSubstr) {
				t.Errorf("cancel_reason = %q, want substring %q", got.CancelReason, wantCancelSubstr)
			}

			st.mu.Lock()
			ended, ok := st.eventFacts["deploy:"+gen2.ID+":build_ended"]
			st.mu.Unlock()
			if !ok || ended.Status != EventStatusCanceled {
				t.Fatalf("build_ended = %+v (ok=%v), want canceled", ended, ok)
			}
			if ended.ReasonCode != wantReasonCode {
				t.Errorf("build_ended reason_code = %q, want %q (cancel_reason=%q)", ended.ReasonCode, wantReasonCode, got.CancelReason)
			}
		})
	}

	runCase(t, "suspended while gen 1 observed", func(t *testing.T, st *memStore, row App, app *appv1alpha1.App, open *Deploy) {
		t.Helper()
		if err := st.SetAppSuspended(ctx, row.ID, true); err != nil {
			t.Fatal(err)
		}
		app.Spec.Suspended = true
		app.Status.ReleaseGeneration = 1
		past := time.Now().UTC().Add(-4 * time.Hour)
		open.CreatedAt = past
		open.UpdatedAt = past
		open.StartedAt = &past
	}, suspendCancelReason, "")

	runCase(t, "user cancel healed by reconciler", func(_ *testing.T, _ *memStore, _ App, app *appv1alpha1.App, _ *Deploy) {
		if app.Annotations == nil {
			app.Annotations = map[string]string{}
		}
		app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "2"
		app.Status.ReleaseGeneration = 1
	}, "", "")

	runCase(t, "canceled along with newer canceled deploy", func(t *testing.T, st *memStore, row App, app *appv1alpha1.App, _ *Deploy) {
		t.Helper()
		if _, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", 3, CommitInfo{}, ""); err != nil {
			t.Fatal(err)
		}
		if app.Annotations == nil {
			app.Annotations = map[string]string{}
		}
		app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "3"
		app.Status.ReleaseGeneration = 1
	}, "Canceled along with dep-", "")

	runCase(t, "ended by restart", func(t *testing.T, st *memStore, row App, app *appv1alpha1.App, _ *Deploy) {
		t.Helper()
		if _, err := st.CreateRestartDeploy(ctx, row.ID, "", 3, CommitInfo{}, ""); err != nil {
			t.Fatal(err)
		}
		app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 3, PreserveGroupValues: true}
		app.Status.ReleaseGeneration = 3
	}, "Canceled by restart dep-", "")

	runCase(t, "superseded by newer deploy", func(t *testing.T, st *memStore, row App, app *appv1alpha1.App, _ *Deploy) {
		t.Helper()
		if _, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", 3, CommitInfo{}, ""); err != nil {
			t.Fatal(err)
		}
		app.Status.ReleaseGeneration = 3
	}, "Superseded by dep-", EventReasonSuperseded)
}
