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
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m773: a Resume brings a service back through a new deploy, and the service
// serves again only once that deploy is live, as Render's does ("Such a service
// is not serving again until that deploy is live", render-oss/render-mcp-server
// @e293e857). The App stays suspended, marked with the deploy's release, while
// it rolls out; the control plane lifts the suspension when the deploy goes
// live and drops the mark, leaving the service suspended, when it fails.

// resumeFixture is a suspended service whose Resume opened the deploy of
// release 7, rolling out over release 6, with app as the operator reports it.
func resumeFixture(t *testing.T, app *appv1alpha1.App) (*Reconciler, *memStore, client.Client, App, Deploy) {
	t.Helper()
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	tenant, err := st.CreateTenant(ctx, "resume", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Image: "docker.io/library/app:2", Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetAppSuspended(ctx, row.ID, true); err != nil {
		t.Fatal(err)
	}
	open, err := st.CreateDeploy(ctx, row.ID, TriggerServiceResumed, row.Image, 7, CommitInfo{}, "user-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.TransitionDeploy(ctx, open.ID, DeployUpdateInProgress, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	app.ObjectMeta = metav1.ObjectMeta{Name: "web", Namespace: "tea-resume", Generation: 7, Annotations: map[string]string{
		appv1alpha1.AnnotationReleaseGeneration:       "7",
		appv1alpha1.AnnotationResumeReleaseGeneration: "7",
	}}
	app.Spec.Suspended = true
	app.Status.Image = row.Image
	app.Status.ObservedGeneration = 7
	if err := cl.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	open, err = st.GetDeploy(ctx, row.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	return rec, st, cl, row, open
}

func resumeReady(status metav1.ConditionStatus, reason string) []metav1.Condition {
	return []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: status, Reason: reason, ObservedGeneration: 7}}
}

// The resume's deploy rolls out while the App still reads suspended: the
// suspend that cancels any other rollout leaves it be.
func TestAResumeDeployRollsWhileTheServiceReadsSuspended(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
		Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 7, ActiveRevision: "rev-6",
		Conditions: resumeReady(metav1.ConditionFalse, "RolloutInProgress"),
	}}
	rec, st, cl, row, open := resumeFixture(t, app)
	rec.recordObservations(ctx, DesiredApp{App: row}, app, []Deploy{open})

	got, err := st.GetDeploy(ctx, row.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != DeployUpdateInProgress {
		t.Fatalf("the resume's deploy = %s, want still update_in_progress", got.Status)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.Spec.Suspended || !stored.ResumeRolling() || stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] != "" {
		t.Fatalf("App = suspended %v, resume rolling %v, canceled %q; want the resume rolling, nothing canceled",
			stored.Spec.Suspended, stored.ResumeRolling(), stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration])
	}
	if desired, _ := st.GetApp(ctx, row.ID); !desired.Suspended || len(st.suspensionChanges[row.ID]) != 0 {
		t.Fatalf("row suspended %v, suspension log %v; want nothing lifted before the deploy is live", desired.Suspended, st.suspensionChanges[row.ID])
	}
	if obs := observedServiceStateFor(row.ID, app, true); obs.ServicePhase != string(appv1alpha1.PhaseHibernated) || !obs.Suspended {
		t.Fatalf("observed %+v, want the service still parked and suspended", obs)
	}
}

// Live, the suspension lifts: the row, the event log and the App, which hands
// the host to the release that went live, and the feed reports one
// service_resumed. A static site or cron job reports its live release on
// Hibernated, since it still reads suspended.
func TestAResumeDeployGoingLiveLiftsTheSuspension(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status appv1alpha1.AppStatus
		kind   string
	}{
		{"web service", appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseRunning, ReleaseGeneration: 7, ActiveRevision: "rev-7",
			Conditions: resumeReady(metav1.ConditionTrue, "Ready"),
		}, appv1alpha1.TypeWebService},
		{"static site", appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseHibernated, ReleaseGeneration: 7, ActiveRevision: "rev-7",
			Conditions: resumeReady(metav1.ConditionFalse, appv1alpha1.ReasonSuspended),
		}, appv1alpha1.TypeStaticSite},
		{"cron job", appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseHibernated, ReleaseGeneration: 7, ActiveRevision: "rev-7",
			Conditions: resumeReady(metav1.ConditionFalse, appv1alpha1.ReasonSuspended),
		}, appv1alpha1.TypeCronJob},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: tc.kind}, Status: tc.status}
			rec, st, cl, row, open := resumeFixture(t, app)
			// The feed's baseline: an earlier pass saw the service suspended.
			if _, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(row.ID, app, true)); err != nil {
				t.Fatal(err)
			}
			rec.recordObservations(ctx, DesiredApp{App: row}, app, []Deploy{open})

			got, err := st.GetDeploy(ctx, row.ID, open.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != DeployLive {
				t.Fatalf("the resume's deploy = %s, want live", got.Status)
			}
			desired, err := st.GetApp(ctx, row.ID)
			if err != nil {
				t.Fatal(err)
			}
			// The next pass sees the service the lift brought back: the feed
			// has reported its resume once, on the pass that saw it come up.
			after := app.DeepCopy()
			after.Status.Phase = appv1alpha1.PhaseRunning
			after.Status.Conditions = resumeReady(metav1.ConditionTrue, "Ready")
			rec.recordObservations(ctx, DesiredApp{App: row}, after, nil)
			resumed := 0
			for _, fact := range st.eventFacts {
				if fact.AppID == row.ID && fact.Type == EventFactServiceResumed {
					resumed++
				}
			}
			if desired.Suspended || resumed != 1 {
				t.Fatalf("row suspended %v, %d service_resumed facts; want lifted and reported once", desired.Suspended, resumed)
			}
			if added := suspenderFacts(st, row.ID); len(added) != 0 {
				t.Fatalf("suspender facts = %+v, want none: the Resume's audit row already logged the user's removal", added)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if _, marked := stored.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration]; stored.Spec.Suspended || marked {
				t.Fatalf("App = suspended %v, marked %v; want lifted with the mark gone", stored.Spec.Suspended, marked)
			}
		})
	}
}

// w5/m776: a live resume deploy lifts its user's hold and its mark with it,
// and a platform hold added while the deploy rolled keeps the service
// suspended by the platform alone.
func TestAResumeDeployGoingLiveLiftsOnlyTheUsersHold(t *testing.T) {
	for _, tc := range []struct {
		name      string
		platform  map[string]string
		suspended bool
	}{
		{"the user's hold alone", nil, false},
		{"a billing hold added while it rolled", map[string]string{appv1alpha1.AnnotationFreeHoursSuspended: "2026-12"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService}, Status: appv1alpha1.AppStatus{
				Phase: appv1alpha1.PhaseRunning, ReleaseGeneration: 7, ActiveRevision: "rev-7",
				Conditions: resumeReady(metav1.ConditionTrue, "Ready"),
			}}
			rec, st, cl, row, open := resumeFixture(t, app)
			before := app.DeepCopy()
			app.Annotations[appv1alpha1.AnnotationUserSuspended] = "2026-12-04T00:00:00Z"
			for key, value := range tc.platform {
				app.Annotations[key] = value
			}
			if err := cl.Patch(ctx, app, client.MergeFrom(before)); err != nil {
				t.Fatal(err)
			}
			rec.recordObservations(ctx, DesiredApp{App: row}, app, []Deploy{open})

			desired, err := st.GetApp(ctx, row.ID)
			if err != nil {
				t.Fatal(err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Spec.Suspended != tc.suspended || desired.Suspended != tc.suspended {
				t.Fatalf("App suspended %v, row %v; want %v", stored.Spec.Suspended, desired.Suspended, tc.suspended)
			}
			if stored.Annotations[appv1alpha1.AnnotationUserSuspended] != "" || stored.UserSuspended() {
				t.Fatalf("the live resume left the user's hold: %v", stored.Annotations)
			}
			for key := range tc.platform {
				if stored.Annotations[key] == "" {
					t.Fatalf("the live resume lifted the platform's %s", key)
				}
			}
		})
	}
}

// A resume deploy that fails or is canceled leaves the service suspended, as
// its user left it, so Resume is what retries: the mark goes, nothing lifts.
func TestAFailedResumeDeployLeavesTheServiceSuspended(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status appv1alpha1.AppStatus
		cancel bool
		want   string
	}{
		{"build failed", appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseFailed, ReleaseGeneration: 7, ActiveRevision: "rev-6",
			Conditions: resumeReady(metav1.ConditionFalse, appv1alpha1.ReasonBuildFailed),
		}, false, DeployBuildFailed},
		{"canceled", appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 7, ActiveRevision: "rev-6",
			Conditions: resumeReady(metav1.ConditionFalse, "RolloutInProgress"),
		}, true, DeployCanceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{Status: tc.status}
			rec, st, cl, row, open := resumeFixture(t, app)
			if tc.cancel {
				if _, err := st.CloseDeploy(ctx, open.ID, DeployCanceled, ""); err != nil {
					t.Fatal(err)
				}
				app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "7"
				if err := cl.Update(ctx, app); err != nil {
					t.Fatal(err)
				}
				rec.recordObservations(ctx, DesiredApp{App: row}, app, nil)
			} else {
				rec.recordObservations(ctx, DesiredApp{App: row}, app, []Deploy{open})
			}

			got, err := st.GetDeploy(ctx, row.ID, open.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tc.want {
				t.Fatalf("the resume's deploy = %s, want %s", got.Status, tc.want)
			}
			if desired, _ := st.GetApp(ctx, row.ID); !desired.Suspended || len(st.suspensionChanges[row.ID]) != 0 {
				t.Fatalf("row suspended %v, log %v; want still suspended, nothing logged", desired.Suspended, st.suspensionChanges[row.ID])
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if _, marked := stored.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration]; !stored.Spec.Suspended || marked {
				t.Fatalf("App = suspended %v, marked %v; want suspended with the mark gone", stored.Spec.Suspended, marked)
			}
			// w5/203: the Resume logged suspender_removed when its deploy
			// opened; the hold it leaves is logged back, once, after the
			// deploy's end.
			rec.recordObservations(ctx, DesiredApp{App: row}, &stored, nil)
			added := suspenderFacts(st, row.ID)
			if len(added) != 1 || added[0].Type != EventFactSuspenderAdded || added[0].ReasonCode != core.SuspenderUser {
				t.Fatalf("suspender facts = %+v, want one suspender_added with the user as its actor", added)
			}
			if err := validateServiceEventFact(added[0]); err != nil {
				t.Fatalf("the user's suspender fact is refused: %v", err)
			}
			if got.FinishedAt == nil || added[0].At.Before(*got.FinishedAt) {
				t.Fatalf("suspender_added at %v, deploy ended at %v; want the hold after the deploy's end", added[0].At, got.FinishedAt)
			}
		})
	}
}

// suspenderFacts are the suspender_added / suspender_removed facts recorded
// for appID.
func suspenderFacts(st *memStore, appID string) []ServiceEventFact {
	var out []ServiceEventFact
	for _, fact := range st.eventFacts {
		if fact.AppID == appID && (fact.Type == EventFactSuspenderAdded || fact.Type == EventFactSuspenderRemoved) {
			out = append(out, fact)
		}
	}
	return out
}

// w5/203: a Suspend that ended the resume first (its write dropped the mark
// and logged its own suspender_added) wins the settle's optimistic patch, so
// the settle, reading the App from before it, logs nothing.
func TestASettleThatLosesToASuspendLogsNoSuspender(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
		Phase: appv1alpha1.PhaseFailed, ReleaseGeneration: 7, ActiveRevision: "rev-6",
		Conditions: resumeReady(metav1.ConditionFalse, appv1alpha1.ReasonBuildFailed),
	}}
	rec, st, cl, row, open := resumeFixture(t, app)
	stale := app.DeepCopy()
	suspended := app.DeepCopy()
	delete(suspended.Annotations, appv1alpha1.AnnotationResumeReleaseGeneration)
	suspended.Annotations[appv1alpha1.AnnotationUserSuspended] = "2026-12-05T00:00:00Z"
	if err := cl.Update(ctx, suspended); err != nil {
		t.Fatal(err)
	}
	rec.recordObservations(ctx, DesiredApp{App: row}, stale, []Deploy{open})
	if added := suspenderFacts(st, row.ID); len(added) != 0 {
		t.Fatalf("suspender facts = %+v, want none beside the Suspend's own", added)
	}
}

// A pass that read the App before the Resume's release write, and the deploy
// row after it, says nothing about that row: the App it read has not adopted
// that release (supersededDeployStatus waits), so the suspension it still
// shows does not cancel the deploy that ends it.
func TestASuspendedSnapshotOlderThanTheRowCancelsNothing(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
		Phase: appv1alpha1.PhaseHibernated, ReleaseGeneration: 6, ActiveRevision: "rev-6",
		Conditions: resumeReady(metav1.ConditionFalse, appv1alpha1.ReasonSuspended),
	}}
	rec, st, cl, row, open := resumeFixture(t, app)
	stale := app.DeepCopy()
	stale.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "6"}
	rec.recordDeploy(ctx, DesiredApp{App: row}, open, stale)

	got, err := st.GetDeploy(ctx, row.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != DeployUpdateInProgress {
		t.Fatalf("the resume's deploy = %s, want left open", got.Status)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if marker := stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]; marker != "" {
		t.Fatalf("canceled release generation = %q, want none", marker)
	}
}

// The resume's release write lands before its deploy row: a pass between the
// two waits for the row instead of ending the resume.
func TestAResumeWaitsForItsDeployRow(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
		Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 7, ActiveRevision: "rev-6",
		Conditions: resumeReady(metav1.ConditionFalse, "RolloutInProgress"),
	}}
	rec, _, cl, row, _ := resumeFixture(t, app)
	// Release 8 is requested, and its row not written yet.
	app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "8"
	app.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "8"
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	rec.settleResume(ctx, row.ID, app)
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.ResumeRolling() {
		t.Fatalf("the resume ended before its deploy row was written: annotations %v", stored.Annotations)
	}
}

// w37/m977: a Resume leaves the platform's holds it lifts (a crash loop's, a
// billing cause's) on the App while its deploy rolls, recorded beside its
// release mark. Live, they go with the user's, each logged as the platform's
// suspender_removed beside the Resume's own audit row; any other close leaves
// them, and the service suspended by them. A crash loop's hold on a service
// its user never suspended is the Resume's audit row's to log (w37/028): live,
// no fact logs it again, and any other close logs it back, as the user's.
func TestAResumeLiftsThePlatformsHoldsOnlyOnceLive(t *testing.T) {
	crash := "2026-12-04T00:00:00Z"
	for _, tc := range []struct {
		name   string
		status appv1alpha1.AppStatus
		cancel bool
		// supersede moves the App to release 8, which another deploy
		// opened, so the resume's release no longer rolls.
		supersede bool
		user      bool
		marks     map[string]string
		// lifted is a hold the resume recorded that the platform lifted
		// itself while the deploy rolled, already logged then.
		lifted  string
		live    bool
		removed []string
	}{
		{name: "an allowance the platform lifted while it rolled, live", live: true, user: true,
			lifted: appv1alpha1.AnnotationFreeHoursSuspended, marks: map[string]string{
				appv1alpha1.AnnotationCrashLoopSuspended: crash,
			}, removed: []string{core.SuspenderCrashLoop}},
		{name: "a crash loop's hold, live", live: true, marks: map[string]string{
			appv1alpha1.AnnotationCrashLoopSuspended: crash, core.AnnotCrashLoopObserved: "6@" + crash,
		}},
		{name: "a crash loop's and a billing cause's, live", live: true, marks: map[string]string{
			appv1alpha1.AnnotationCrashLoopSuspended: crash, appv1alpha1.AnnotationBillingEnforcement: "tea-1:2",
		}, removed: []string{core.SuspenderBilling}},
		{name: "the user's and a crash loop's, live", live: true, user: true, marks: map[string]string{
			appv1alpha1.AnnotationCrashLoopSuspended: crash,
		}, removed: []string{core.SuspenderCrashLoop}},
		{name: "an allowance that no longer applies, live", live: true, user: true, marks: map[string]string{
			appv1alpha1.AnnotationBandwidthSuspended: "2026-11",
		}, removed: []string{core.SuspenderBilling}},
		{name: "a crash loop's hold, build failed", status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseFailed, ReleaseGeneration: 7, ActiveRevision: "rev-6",
			Conditions: resumeReady(metav1.ConditionFalse, appv1alpha1.ReasonBuildFailed),
		}, marks: map[string]string{appv1alpha1.AnnotationCrashLoopSuspended: crash}},
		{name: "the user's and a crash loop's, canceled", cancel: true, user: true, status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 7, ActiveRevision: "rev-6",
			Conditions: resumeReady(metav1.ConditionFalse, "RolloutInProgress"),
		}, marks: map[string]string{appv1alpha1.AnnotationCrashLoopSuspended: crash}},
		{name: "a billing enforcement hold, superseded", supersede: true, user: true, status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 7, ActiveRevision: "rev-6",
			Conditions: resumeReady(metav1.ConditionFalse, "RolloutInProgress"),
		}, marks: map[string]string{appv1alpha1.AnnotationBillingEnforcement: "tea-1:2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			status := tc.status
			if tc.live {
				status = appv1alpha1.AppStatus{
					Phase: appv1alpha1.PhaseRunning, ReleaseGeneration: 7, ActiveRevision: "rev-7",
					Conditions: resumeReady(metav1.ConditionTrue, "Ready"),
				}
			}
			app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService}, Status: status}
			rec, st, cl, row, open := resumeFixture(t, app)
			before := app.DeepCopy()
			var lifts []string
			for key, value := range tc.marks {
				app.Annotations[key] = value
				lifts = append(lifts, key)
			}
			if tc.lifted != "" {
				lifts = append(lifts, tc.lifted)
			}
			slices.Sort(lifts)
			app.Annotations[appv1alpha1.AnnotationResumeLifts] = strings.Join(lifts, ",")
			if tc.user {
				app.Annotations[appv1alpha1.AnnotationUserSuspended] = crash
			}
			if tc.cancel {
				app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "7"
			}
			if tc.supersede {
				app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "8"
			}
			if err := cl.Patch(ctx, app, client.MergeFrom(before)); err != nil {
				t.Fatal(err)
			}
			held := core.AppSuspenders(app)
			if tc.cancel {
				if _, err := st.CloseDeploy(ctx, open.ID, DeployCanceled, ""); err != nil {
					t.Fatal(err)
				}
				rec.recordObservations(ctx, DesiredApp{App: row}, app, nil)
			} else if tc.supersede {
				rec.settleResume(ctx, row.ID, app)
			} else {
				rec.recordObservations(ctx, DesiredApp{App: row}, app, []Deploy{open})
			}

			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] != "" || stored.Annotations[appv1alpha1.AnnotationResumeLifts] != "" {
				t.Fatalf("the settle left the resume's marks: %v", stored.Annotations)
			}
			desired, err := st.GetApp(ctx, row.ID)
			if err != nil {
				t.Fatal(err)
			}
			var gotRemoved, gotAdded []string
			for _, fact := range suspenderFacts(st, row.ID) {
				if fact.Type == EventFactSuspenderRemoved {
					gotRemoved = append(gotRemoved, fact.ReasonCode)
				} else {
					gotAdded = append(gotAdded, fact.ReasonCode)
				}
			}
			if tc.live {
				for key := range tc.marks {
					if stored.Annotations[key] != "" {
						t.Errorf("the live resume left the platform's %s", key)
					}
				}
				if stored.Spec.Suspended || desired.Suspended || len(core.AppSuspenders(&stored)) != 0 {
					t.Fatalf("App suspended %v (%v), row %v; want resumed", stored.Spec.Suspended, core.AppSuspenders(&stored), desired.Suspended)
				}
				if !slices.Equal(gotRemoved, tc.removed) || len(gotAdded) != 0 {
					t.Fatalf("suspender_removed %v, suspender_added %v; want %v as the platform's, nothing added", gotRemoved, gotAdded, tc.removed)
				}
				return
			}
			for key, value := range tc.marks {
				if stored.Annotations[key] != value {
					t.Errorf("the resume that never went live lifted the platform's %s: %v", key, stored.Annotations)
				}
			}
			if got := core.AppSuspenders(&stored); !stored.Spec.Suspended || !desired.Suspended || !slices.Equal(got, held) {
				t.Fatalf("App suspended %v by %v, row %v; want still suspended by %v", stored.Spec.Suspended, got, desired.Suspended, held)
			}
			// Only the hold the Resume's audit row logged removed, the
			// user's or a crash loop's alone, is logged back.
			wantAdded := []string(nil)
			if tc.user {
				wantAdded = []string{core.SuspenderUser}
			} else if tc.marks[appv1alpha1.AnnotationCrashLoopSuspended] != "" {
				wantAdded = []string{core.SuspenderCrashLoop}
			}
			if len(gotRemoved) != 0 || !slices.Equal(gotAdded, wantAdded) {
				t.Fatalf("suspender_removed %v, suspender_added %v; want nothing removed, %v added", gotRemoved, gotAdded, wantAdded)
			}
		})
	}
}
