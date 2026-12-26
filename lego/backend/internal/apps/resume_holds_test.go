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

package apps

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w37/m977: suspend and resume keep Render's set-of-holds contract when calls
// interleave (render-oss/render-mcp-server@e293e857, #291, read from Render's
// API source).

// factsOf is facts' suspender facts, as "type:actor".
func factsOf(facts *branchFacts) []string {
	var out []string
	for _, f := range facts.facts {
		out = append(out, string(f.Type)+":"+f.ReasonCode)
	}
	return out
}

// Resuming a running service changes nothing on every surface, and answers so
// before the billing gate: a workspace whose invoices are overdue does not
// turn the no-op into a refusal.
func TestAResumeOfARunningServiceIsANoOpBeforeTheBillingGate(t *testing.T) {
	ctx := context.Background()
	running := heldApp("web", nil)
	running.Labels[core.LabelTenant] = "tea-held"
	rec := &recordingStore{}
	svc, cl := newService(rec, running)
	gate := &enforcingBillingGate{enforced: "tea-held"}
	svc.Billing = gate
	hook := &resumeHook{cl: cl, deployID: "dep-x"}
	svc.ResumeDeploy = hook.run

	// GraphQL resumeService and the dashboard.
	if v, err := svc.Resume(ctx, "web"); err != nil || v.Suspended || v.LatestDeployID != "" {
		t.Fatalf("Resume of a running service in a held workspace = suspended %v deploy %q, %v; want the service as it is", v.Suspended, v.LatestDeployID, err)
	}
	// MCP resume_service.
	if got := suspensionCall(t, svc, "resume_service", "srv-web"); got.Status != suspensionNotSuspended {
		t.Fatalf("resume_service = %+v, want not_suspended", got)
	}
	// REST answers Render's not-suspended 400, not the billing refusal.
	if got := post(t, svc, "/v1/services/web/resume"); got.Code != http.StatusBadRequest || !strings.Contains(got.Body.String(), ResumeErrorNotSuspended) {
		t.Fatalf("REST resume = %d %s, want 400 %s", got.Code, got.Body, ResumeErrorNotSuspended)
	}
	if len(gate.calls) != 0 || hook.calls != 0 || len(rec.calls) != 0 {
		t.Errorf("a resume of a running service asked the billing gate %v, the deploy verb %d times, wrote %v", gate.calls, hook.calls, rec.calls)
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Error("the no-op resume suspended the service")
	}
}

// resumeRows is sink's apps.Resume rows' SuspenderActor values.
func resumeRows(sink *captureAuditSink) []string {
	var out []string
	for _, ev := range sink.events {
		if ev.Verb == core.AuditVerbResume {
			out = append(out, ev.SuspenderActor)
		}
	}
	return out
}

// A crash loop's lift is logged once whenever it lands at once (a Free web
// service resumes without a deploy, and a billing hold that still applies
// keeps a service down while the resume lifts the rest). When only the crash
// loop held the service, the Resume's own audit row is that hold's
// suspender_removed, resumed by its caller, and no platform fact logs it
// again (w37/028, the user's ruling of 2026-12-25). When the user had
// suspended it too, the row is the user's suspender_removed and the lift the
// platform's fact beside it (w37/m977).
func TestAResumeRecordsTheCrashLoopsLiftOnce(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	crash := time.Now().UTC().Format(time.RFC3339)

	for _, tc := range []struct {
		name string
		user bool
		// actor is the Resume row's SuspenderActor, "" for the user's own.
		actor string
		facts []string
	}{
		{name: "a Free web service only a crash loop held", actor: core.SuspenderCrashLoop},
		{name: "a Free web service its user suspended too", user: true, facts: []string{"suspender_removed:" + core.SuspenderCrashLoop}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marks := map[string]string{core.AnnotCrashLoopSuspended: crash, core.AnnotCrashLoopObserved: "3@" + crash}
			if tc.user {
				marks[core.AnnotUserSuspended] = crash
			}
			looping := heldApp("web", marks)
			looping.Spec.Tier = "free"
			svc, cl := newService(&recordingStore{}, looping)
			facts, sink := &branchFacts{}, &captureAuditSink{}
			svc.EventFacts, svc.Audit = facts, sink
			svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-x"}).run

			if _, err := svc.Resume(ctx, "web"); err != nil {
				t.Fatal(err)
			}
			if a := getApp(t, cl, "web"); a.Spec.Suspended || len(holdMarks(a)) != 0 || a.Annotations[core.AnnotCrashLoopObserved] != "" {
				t.Fatalf("the resume left %v / %v, want running with no marks", a.Spec.Suspended, a.Annotations)
			}
			if got := factsOf(facts); !slices.Equal(got, tc.facts) {
				t.Errorf("facts = %v, want %v", got, tc.facts)
			}
			if got := resumeRows(sink); !slices.Equal(got, []string{tc.actor}) {
				t.Errorf("resume audit rows' suspender = %q, want one, %q", got, tc.actor)
			}
		})
	}

	t.Run("a billing hold that still applies keeps it down", func(t *testing.T) {
		held := heldApp("web", map[string]string{
			core.AnnotUserSuspended: crash, core.AnnotCrashLoopSuspended: crash, core.AnnotFreeHoursSuspended: month,
		})
		held.Spec.Tier = "free"
		svc, _ := newService(&recordingStore{}, held)
		facts := &branchFacts{}
		svc.EventFacts = facts

		if got := post(t, svc, "/v1/services/web/resume"); got.Code != http.StatusAccepted {
			t.Fatalf("REST resume = %d %s, want 202", got.Code, got.Body)
		}
		if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{core.SuspenderBilling}) {
			t.Fatalf("suspenders = %v, want billing alone", got)
		}
		if got := factsOf(facts); !slices.Equal(got, []string{"suspender_removed:" + core.SuspenderCrashLoop}) {
			t.Errorf("facts = %v, want the crash loop's suspender_removed and nothing for billing", got)
		}
	})
}

// A resume that comes back through a deploy keeps the platform's holds it
// lifts until that deploy is live, recorded on the App beside the release
// mark, and records no platform fact yet: the control plane lifts them, and
// logs them, when the deploy is live (store.Reconciler.settleResume).
func TestAResumeDeployKeepsThePlatformsHoldsUntilLive(t *testing.T) {
	ctx := context.Background()
	crash := time.Now().UTC().Format(time.RFC3339)
	svc, cl := newService(&loggingStore{recordingStore: &recordingStore{}}, heldApp("web", map[string]string{
		core.AnnotUserSuspended: crash, core.AnnotCrashLoopSuspended: crash, core.AnnotCrashLoopObserved: "3@" + crash,
	}))
	facts := &branchFacts{}
	svc.EventFacts = facts
	svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run

	view, err := svc.Resume(ctx, "web")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{core.SuspenderUser, core.SuspenderCrashLoop}; !slices.Equal(view.Suspenders(), want) {
		t.Errorf("suspenders while the resume rolls = %v, want %v", view.Suspenders(), want)
	}
	a := getApp(t, cl, "web")
	if want := []string{core.AnnotCrashLoopSuspended, core.AnnotCrashLoopObserved}; !slices.Equal(a.ResumeLifts(), want) {
		t.Errorf("the resume records %v as its lifts, want %v", a.ResumeLifts(), want)
	}
	if len(facts.facts) != 0 {
		t.Errorf("facts = %v before the deploy is live, want none", factsOf(facts))
	}

	// A plain user suspension records no lifts.
	svc, cl = newService(&recordingStore{}, heldApp("paused", map[string]string{core.AnnotUserSuspended: crash}))
	svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run
	if _, err := svc.Resume(ctx, "paused"); err != nil {
		t.Fatal(err)
	}
	if a := getApp(t, cl, "paused"); !a.ResumeRolling() || a.Annotations[appv1alpha1.AnnotationResumeLifts] != "" {
		t.Errorf("a user's resume rolling %v recorded lifts %q, want none", a.ResumeRolling(), a.Annotations[appv1alpha1.AnnotationResumeLifts])
	}
}

// w37/028: a Resume of a service only a crash loop held logs that hold's
// suspender_removed on its own audit row when its deploy opens, as a user's
// Resume logs the user's (w5/203), while the hold stays until the deploy is
// live. A Suspend that ends that rolling resume logs the crash loop's hold
// back beside its own suspender_added, so the feed's last event for each hold
// agrees with the suspenders; after a Resume of the user's own hold, the
// Suspend's suspender_added is all there is to log.
func TestASuspendEndingACrashLoopsResumeLogsTheCrashLoopBack(t *testing.T) {
	ctx := context.Background()
	crash := time.Now().UTC().Format(time.RFC3339)
	for _, tc := range []struct {
		name   string
		user   bool
		actor  string
		logged []string
	}{
		{name: "only a crash loop held it", actor: core.SuspenderCrashLoop, logged: []string{"suspender_added:" + core.SuspenderCrashLoop}},
		{name: "its user suspended it too", user: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marks := map[string]string{core.AnnotCrashLoopSuspended: crash}
			if tc.user {
				marks[core.AnnotUserSuspended] = crash
			}
			svc, cl := newService(&loggingStore{recordingStore: &recordingStore{}}, heldApp("web", marks))
			facts, sink := &branchFacts{}, &captureAuditSink{}
			svc.EventFacts, svc.Audit = facts, sink
			svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run

			if _, err := svc.Resume(ctx, "web"); err != nil {
				t.Fatal(err)
			}
			if a := getApp(t, cl, "web"); !a.ResumeRolling() || a.Annotations[core.AnnotCrashLoopSuspended] == "" {
				t.Fatalf("rolling %v, annotations %v; want the resume rolling and the crash loop's hold kept", a.ResumeRolling(), a.Annotations)
			}
			if got := resumeRows(sink); !slices.Equal(got, []string{tc.actor}) {
				t.Errorf("resume audit rows' suspender = %q, want one, %q", got, tc.actor)
			}
			if len(facts.facts) != 0 {
				t.Fatalf("facts = %v while the resume rolls, want none", factsOf(facts))
			}

			if _, err := svc.Suspend(ctx, "web"); err != nil {
				t.Fatal(err)
			}
			if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{core.SuspenderUser, core.SuspenderCrashLoop}) {
				t.Errorf("suspenders = %v, want the user's and the crash loop's", got)
			}
			if n := sink.countVerb(core.AuditVerbSuspend); n != 1 {
				t.Errorf("suspend audit rows = %d, want the Suspend's own", n)
			}
			if got := factsOf(facts); !slices.Equal(got, tc.logged) {
				t.Errorf("facts = %v, want %v", got, tc.logged)
			}
			if len(facts.facts) == 1 && !strings.HasSuffix(facts.facts[0].SourceKey, ":resume-7") {
				t.Errorf("the crash loop's fact is keyed %q, want the resume's release", facts.facts[0].SourceKey)
			}
		})
	}
}

// A billing hold that lands while a Resume's deploy rolls ends that rollout,
// as the user's Suspend does (w5/m773): the release mark goes, so the
// operator parks the service and the control plane cancels the deploy. The
// user's hold stays, and the feed logs it back, as a failed resume's is
// (w5/203), beside the billing suspender_added.
func TestABillingHoldEndsAResumeInFlight(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	crash := time.Now().UTC().Format(time.RFC3339)
	for _, annotation := range []string{core.AnnotBandwidthSuspended, core.AnnotFreeHoursSuspended} {
		t.Run(annotation, func(t *testing.T) {
			kicks := 0
			svc, cl := newService(&recordingStore{}, heldApp("web", map[string]string{core.AnnotUserSuspended: crash}))
			facts := &branchFacts{}
			svc.EventFacts = facts
			svc.Kick = func() { kicks++ }
			svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run
			if _, err := svc.Resume(ctx, "web"); err != nil {
				t.Fatal(err)
			}
			if !getApp(t, cl, "web").ResumeRolling() {
				t.Fatal("the resume is not rolling")
			}
			kicks = 0

			worker := BillingSuspensionWorker{Svc: svc, Annotation: annotation}
			if err := worker.Suspend(ctx, getApp(t, cl, "web"), month); err != nil {
				t.Fatal(err)
			}
			a := getApp(t, cl, "web")
			if a.ResumeRolling() || a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] != "" || !a.Spec.Suspended {
				t.Errorf("after the billing hold: suspended %v, annotations %v; want the resume ended", a.Spec.Suspended, a.Annotations)
			}
			if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{core.SuspenderBilling, core.SuspenderUser}) {
				t.Errorf("suspenders = %v, want [billing user]", got)
			}
			if got := factsOf(facts); !slices.Equal(got, []string{"suspender_added:" + core.SuspenderBilling, "suspender_added:" + core.SuspenderUser}) {
				t.Errorf("facts = %v, want billing added and the user's hold logged back", got)
			}
			if kicks == 0 {
				t.Error("the control plane was not kicked to cancel the resume's deploy")
			}
			if got := facts.facts[len(facts.facts)-1].SourceKey; !strings.HasSuffix(got, ":resume-7") {
				t.Errorf("the user's fact is keyed %q, want the resume's release", got)
			}
		})
	}

	// A spent allowance the resume is to lift once live, because a card
	// lifted it, applies again before then: the sweeper places it again,
	// which ends the resume.
	svc, cl := newService(&recordingStore{}, heldApp("carded", map[string]string{
		core.AnnotUserSuspended: crash, core.AnnotBandwidthSuspended: month,
	}))
	svc.Payment = &acceptingPaymentGate{}
	facts := &branchFacts{}
	svc.EventFacts = facts
	svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run
	if _, err := svc.Resume(ctx, "carded"); err != nil {
		t.Fatal(err)
	}
	if a := getApp(t, cl, "carded"); !a.ResumeRolling() || !slices.Equal(a.ResumeLifts(), []string{core.AnnotBandwidthSuspended}) {
		t.Fatalf("the resume rolls %v lifting %v, want the bandwidth hold lifted once live", a.ResumeRolling(), a.ResumeLifts())
	}
	worker := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	if err := worker.Suspend(ctx, getApp(t, cl, "carded"), month); err != nil {
		t.Fatal(err)
	}
	if a := getApp(t, cl, "carded"); a.ResumeRolling() || a.ResumeLifts() != nil || a.Annotations[core.AnnotBandwidthSuspended] != month {
		t.Fatalf("after the sweep: annotations %v, want the resume ended and the hold in place", a.Annotations)
	}
	if got := factsOf(facts); !slices.Equal(got, []string{"suspender_added:" + core.SuspenderUser}) {
		t.Errorf("facts = %v, want the user's hold logged back alone: billing never left", got)
	}

	// A billing hold on a service no resume rolls logs no user hold back.
	svc, cl = newService(&recordingStore{}, heldApp("paused", map[string]string{core.AnnotUserSuspended: crash}))
	facts = &branchFacts{}
	svc.EventFacts = facts
	worker = BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	if err := worker.Suspend(ctx, getApp(t, cl, "paused"), month); err != nil {
		t.Fatal(err)
	}
	if got := factsOf(facts); !slices.Equal(got, []string{"suspender_added:" + core.SuspenderBilling}) {
		t.Errorf("facts = %v, want billing alone", got)
	}

	// One that ends a Resume of a service only a crash loop held logs that
	// hold back, which the Resume's audit row logged lifted (w37/028).
	svc, cl = newService(&recordingStore{}, heldApp("looping", map[string]string{core.AnnotCrashLoopSuspended: crash}))
	facts = &branchFacts{}
	svc.EventFacts = facts
	svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run
	if _, err := svc.Resume(ctx, "looping"); err != nil {
		t.Fatal(err)
	}
	worker = BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	if err := worker.Suspend(ctx, getApp(t, cl, "looping"), month); err != nil {
		t.Fatal(err)
	}
	if got := suspendersOf(t, svc, "looping"); !slices.Equal(got, []string{core.SuspenderBilling, core.SuspenderCrashLoop}) {
		t.Errorf("suspenders = %v, want [billing stuck_crashlooping]", got)
	}
	if got := factsOf(facts); !slices.Equal(got, []string{"suspender_added:" + core.SuspenderBilling, "suspender_added:" + core.SuspenderCrashLoop}) {
		t.Errorf("facts = %v, want billing added and the crash loop's hold logged back", got)
	}
}

// The resume's lifts are store.Reconciler.settleResume's to read: the marks
// recorded are the platform's, never the user's own (which the settle lifts
// anyway), and only marks the App carries.
func TestMarkResumeLiftsRecordsThePlatformsMarksItCarries(t *testing.T) {
	a := heldApp("web", map[string]string{core.AnnotUserSuspended: "x", core.AnnotBillingEnforcement: "tea-1:2"})
	markResumeLifts(a, []string{core.AnnotUserSuspended, core.AnnotCrashLoopSuspended, core.AnnotBillingEnforcement, core.AnnotFreeHoursSuspended})
	if got := a.ResumeLifts(); !slices.Equal(got, []string{core.AnnotBillingEnforcement}) {
		t.Errorf("lifts = %v, want the billing enforcement mark alone", got)
	}
	a.Annotations = map[string]string{core.AnnotUserSuspended: "x", appv1alpha1.AnnotationResumeLifts: "stale"}
	markResumeLifts(a, []string{core.AnnotUserSuspended})
	if _, ok := a.Annotations[appv1alpha1.AnnotationResumeLifts]; ok {
		t.Errorf("annotations = %v, want no lifts recorded", a.Annotations)
	}
}

// A billing hold the platform lifts itself while a Resume's deploy rolls (the
// month's turn) goes, logged as the platform's, and the user's stays: the
// service keeps rolling its resume behind the suspension.
func TestAPlatformLiftDuringAResumeLeavesTheUsersHold(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	svc, cl := newService(&recordingStore{}, heldApp("web", map[string]string{
		core.AnnotUserSuspended: time.Now().UTC().Format(time.RFC3339), core.AnnotBandwidthSuspended: month,
	}))
	svc.Payment = &acceptingPaymentGate{}
	facts := &branchFacts{}
	svc.EventFacts = facts
	svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run
	if _, err := svc.Resume(ctx, "web"); err != nil {
		t.Fatal(err)
	}
	worker := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	if err := worker.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatal(err)
	}
	a := getApp(t, cl, "web")
	if !a.Spec.Suspended || !a.ResumeRolling() || a.Annotations[core.AnnotBandwidthSuspended] != "" {
		t.Fatalf("after the platform's lift: suspended %v rolling %v annotations %v; want the user's hold and the resume left", a.Spec.Suspended, a.ResumeRolling(), a.Annotations)
	}
	if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{core.SuspenderUser}) {
		t.Errorf("suspenders = %v, want [user]", got)
	}
	if got := factsOf(facts); !slices.Equal(got, []string{"suspender_removed:" + core.SuspenderBilling}) {
		t.Errorf("facts = %v, want the billing hold's removal alone", got)
	}
}
