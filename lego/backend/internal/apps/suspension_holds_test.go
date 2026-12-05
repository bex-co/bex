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
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w5/m776: a service's suspension is a set of holds, as Render's suspenders
// are (render-oss/render-mcp-server#291, read from Render's API source).

// heldApp is a store-managed Starter web service suspended by the holds
// annotations mark.
func heldApp(name string, annotations map[string]string) *appv1alpha1.App {
	a := managedApp(name, "srv-"+name)
	a.Spec.Tier = "starter"
	a.Spec.Type = appv1alpha1.TypeWebService
	a.Spec.Suspended = len(annotations) > 0
	a.Annotations = annotations
	return a
}

// post answers a REST lifecycle call on the bare service mux. Render's
// OpenAPI lists only 202 for suspend while its API answers 200 for a repeat,
// so these calls are not run through the schema validator.
func post(t *testing.T, svc *Service, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
	return rec
}

// holdMarks is the suspension marks a carries, sorted.
func holdMarks(a *appv1alpha1.App) []string {
	var out []string
	for _, key := range []string{core.AnnotUserSuspended, core.AnnotFreeHoursSuspended, core.AnnotBandwidthSuspended,
		core.AnnotHighEgressSuspended, core.AnnotCrashLoopSuspended, core.AnnotBillingEnforcement} {
		if a.Annotations[key] != "" {
			out = append(out, key)
		}
	}
	return out
}

func suspendersOf(t *testing.T, svc *Service, name string) []string {
	t.Helper()
	v, err := svc.Get(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return v.Suspenders()
}

// Render's REST suspend answers 202 once it adds the user's suspension, 200
// when a user already held it, and adds the user's hold beside a platform's.
func TestRESTSuspendAnswersRendersCodes(t *testing.T) {
	month := FreeHoursMonth(time.Now())
	rec := &recordingStore{}
	sink := &captureAuditSink{}
	svc, cl := newService(rec, heldApp("web", nil), heldApp("capped", map[string]string{core.AnnotFreeHoursSuspended: month}))
	svc.Audit = sink

	if got := post(t, svc, "/v1/services/web/suspend"); got.Code != http.StatusAccepted || got.Body.Len() != 0 {
		t.Fatalf("suspend a running service = %d %q, want 202 and no body", got.Code, got.Body)
	}
	if a := getApp(t, cl, "web"); !a.Spec.Suspended || a.Annotations[core.AnnotUserSuspended] == "" {
		t.Fatalf("the suspend left %v / %v, want the user's hold", a.Spec.Suspended, a.Annotations)
	}
	writes := len(rec.calls)
	if got := post(t, svc, "/v1/services/web/suspend"); got.Code != http.StatusOK || got.Body.Len() != 0 {
		t.Fatalf("suspend again = %d %q, want 200 and no body", got.Code, got.Body)
	}
	if len(rec.calls) != writes || sink.countVerb(core.AuditVerbSuspend) != 1 {
		t.Fatalf("the repeat wrote %v and recorded %d suspends, want nothing more", rec.calls[writes:], sink.countVerb(core.AuditVerbSuspend))
	}

	if got := post(t, svc, "/v1/services/capped/suspend"); got.Code != http.StatusAccepted {
		t.Fatalf("suspend a billing-held service = %d, want 202", got.Code)
	}
	if got := suspendersOf(t, svc, "capped"); !slices.Equal(got, []string{"billing", "user"}) {
		t.Fatalf("suspenders = %v, want [billing user]", got)
	}
	if got := post(t, svc, "/v1/services/capped/suspend"); got.Code != http.StatusOK {
		t.Fatalf("suspend a service a user and billing hold = %d, want 200", got.Code)
	}

	// GraphQL and MCP keep answering the service.
	if v, err := svc.Suspend(context.Background(), "web"); err != nil || !v.Suspended {
		t.Fatalf("Suspend = %+v, %v", v.Suspended, err)
	}
}

// Render's REST resume answers 400 unless a user is one of its suspenders,
// lifts the user's hold and a crash loop's, and leaves a billing hold in
// place, accepting the call while the service stays suspended.
func TestRESTResumeAnswersRendersCodes(t *testing.T) {
	month := FreeHoursMonth(time.Now())
	crash := time.Now().UTC().Format(time.RFC3339)
	svc, cl := newService(&recordingStore{},
		heldApp("running", nil),
		heldApp("looping", map[string]string{core.AnnotCrashLoopSuspended: crash}),
		heldApp("capped", map[string]string{core.AnnotFreeHoursSuspended: month}),
		heldApp("paused", map[string]string{core.AnnotUserSuspended: crash}),
		heldApp("both", map[string]string{core.AnnotUserSuspended: crash, core.AnnotCrashLoopSuspended: crash}),
		heldApp("billed", map[string]string{core.AnnotUserSuspended: crash, core.AnnotFreeHoursSuspended: month}),
	)
	for _, name := range []string{"capped", "billed"} {
		a := getApp(t, cl, name)
		a.Spec.Tier = "free"
		if err := cl.Update(context.Background(), a); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name, code string
	}{
		{"running", ResumeErrorNotSuspended},
		{"looping", ResumeErrorNotUserSuspended},
		{"capped", ResumeErrorNotUserSuspended},
	} {
		before := getApp(t, cl, tc.name)
		got := post(t, svc, "/v1/services/"+tc.name+"/resume")
		if got.Code != http.StatusBadRequest || !strings.Contains(got.Body.String(), tc.code) {
			t.Errorf("resume %s = %d %s, want 400 %s", tc.name, got.Code, got.Body, tc.code)
		}
		if after := getApp(t, cl, tc.name); after.Spec.Suspended != before.Spec.Suspended || !slices.Equal(holdMarks(after), holdMarks(before)) {
			t.Errorf("the refused resume of %s changed it: %v / %v", tc.name, after.Spec.Suspended, holdMarks(after))
		}
	}

	for _, name := range []string{"paused", "both"} {
		if got := post(t, svc, "/v1/services/"+name+"/resume"); got.Code != http.StatusAccepted {
			t.Fatalf("resume %s = %d %s, want 202", name, got.Code, got.Body)
		}
		if a := getApp(t, cl, name); a.Spec.Suspended || len(holdMarks(a)) != 0 {
			t.Errorf("resume %s left %v / %v, want running with no holds", name, a.Spec.Suspended, holdMarks(a))
		}
	}

	if got := post(t, svc, "/v1/services/billed/resume"); got.Code != http.StatusAccepted {
		t.Fatalf("resume user + billing = %d %s, want 202", got.Code, got.Body)
	}
	if got := suspendersOf(t, svc, "billed"); !slices.Equal(got, []string{"billing"}) {
		t.Fatalf("after the resume suspenders = %v, want [billing]: still suspended by billing alone", got)
	}
	if a := getApp(t, cl, "billed"); !a.Spec.Suspended || a.Annotations[core.AnnotFreeHoursSuspended] != month {
		t.Fatalf("the resume lifted the billing hold: %v / %v", a.Spec.Suspended, a.Annotations)
	}
	// And now no user holds it, so a second resume is refused.
	if got := post(t, svc, "/v1/services/billed/resume"); got.Code != http.StatusBadRequest {
		t.Fatalf("resume billing alone = %d, want 400", got.Code)
	}
}

// GraphQL, MCP and the dashboard keep resuming a crash-looped service, as
// Render's dashboard does, and keep refusing while a billing hold applies.
func TestGraphQLResumeLiftsACrashLoopAndRefusesABillingHold(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	crash := time.Now().UTC().Format(time.RFC3339)
	billed := heldApp("billed", map[string]string{core.AnnotUserSuspended: crash, core.AnnotFreeHoursSuspended: month})
	billed.Spec.Tier = "free"
	svc, cl := newService(nil, heldApp("looping", map[string]string{core.AnnotCrashLoopSuspended: crash}), billed)

	if _, err := svc.Resume(ctx, "looping"); err != nil {
		t.Fatalf("resume a crash loop: %v", err)
	}
	if a := getApp(t, cl, "looping"); a.Spec.Suspended || a.Annotations[core.AnnotCrashLoopSuspended] != "" {
		t.Fatalf("the crash loop's resume left %v / %v", a.Spec.Suspended, a.Annotations)
	}
	var coded *core.CodedError
	if _, err := svc.Resume(ctx, "billed"); !errors.As(err, &coded) || coded.Code != FreeHoursErrorCode {
		t.Fatalf("resume user + spent Free hours = %v, want %s", err, FreeHoursErrorCode)
	}
	if got := suspendersOf(t, svc, "billed"); !slices.Equal(got, []string{"billing", "user"}) {
		t.Fatalf("the refused resume changed the holders: %v", got)
	}
}

// A suspension only the platform holds projects Suspend ready, because the
// verb adds the user's hold beside the platform's: Render's service row menu
// offers Suspend there, not Resume (w5/206). Once a user holds it, Suspend
// reads suspended again, and the projection and the verb agree in each state.
func TestSuspendIsReadyWhileOnlyThePlatformHoldsTheService(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	crash := time.Now().UTC().Format(time.RFC3339)
	svc, _ := newService(&recordingStore{},
		heldApp("looping", map[string]string{core.AnnotCrashLoopSuspended: crash}),
		heldApp("capped", map[string]string{core.AnnotFreeHoursSuspended: month}),
	)
	suspendRow := func(name string) core.ActionDecision {
		t.Helper()
		acts, err := svc.ActionCapabilities(ctx, name)
		if err != nil {
			t.Fatalf("ActionCapabilities(%s): %v", name, err)
		}
		return actionByID(t, acts, core.ActionSuspend)
	}
	for name, want := range map[string][]string{
		"looping": {"user", "stuck_crashlooping"},
		"capped":  {"billing", "user"},
	} {
		if got := suspendRow(name); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
			t.Fatalf("%s: suspend = %+v, want allowed and ready", name, got)
		}
		if _, err := svc.Suspend(ctx, name); err != nil {
			t.Fatalf("%s: Suspend: %v", name, err)
		}
		if got := suspendersOf(t, svc, name); !slices.Equal(got, want) {
			t.Fatalf("%s: suspenders = %v, want %v", name, got, want)
		}
		if got := suspendRow(name); got.Precondition != core.PrecondSuspended {
			t.Fatalf("%s: suspend once a user holds it = %+v, want the suspended precondition", name, got)
		}
	}
}

// A user's suspension survives the platform lifting its own hold, whichever
// came first and whatever lifts it: the month's turn, an upgrade, a card.
func TestAUserHoldSurvivesThePlatformsLift(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	stamp := time.Now().UTC().Format(time.RFC3339)
	freeHours := func(svc *Service) BillingSuspensionWorker {
		return BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotFreeHoursSuspended}
	}
	freeApp := func(name string, annotations map[string]string) *appv1alpha1.App {
		a := heldApp(name, annotations)
		a.Spec.Tier = "free"
		return a
	}

	t.Run("user then platform, lifted at the month's turn", func(t *testing.T) {
		svc, cl := newService(&recordingStore{}, freeApp("web", nil))
		if _, err := svc.Suspend(ctx, "web"); err != nil {
			t.Fatal(err)
		}
		if err := freeHours(svc).Suspend(ctx, getApp(t, cl, "web"), month); err != nil {
			t.Fatal(err)
		}
		if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{"billing", "user"}) {
			t.Fatalf("suspenders = %v, want [billing user]", got)
		}
		if err := freeHours(svc).Resume(ctx, getApp(t, cl, "web")); err != nil {
			t.Fatal(err)
		}
		if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{"user"}) {
			t.Fatalf("after the month's turn suspenders = %v, want [user]", got)
		}
	})

	t.Run("a legacy suspension takes the platform's hold on top", func(t *testing.T) {
		legacy := freeApp("old", nil)
		legacy.Spec.Suspended = true // suspended before the user's mark existed
		svc, cl := newService(&recordingStore{}, legacy)
		if err := freeHours(svc).Suspend(ctx, getApp(t, cl, "old"), month); err != nil {
			t.Fatal(err)
		}
		if got := suspendersOf(t, svc, "old"); !slices.Equal(got, []string{"billing", "user"}) {
			t.Fatalf("suspenders = %v, want [billing user]", got)
		}
		if err := freeHours(svc).Resume(ctx, getApp(t, cl, "old")); err != nil {
			t.Fatal(err)
		}
		if a := getApp(t, cl, "old"); !a.Spec.Suspended || !a.UserSuspended() {
			t.Fatalf("the month's turn resumed a user's legacy suspension: %v / %v", a.Spec.Suspended, a.Annotations)
		}
	})

	t.Run("platform then user, lifted by an upgrade", func(t *testing.T) {
		rec := &recordingStore{}
		svc, cl := newService(rec, freeApp("web", map[string]string{core.AnnotFreeHoursSuspended: month}))
		if _, err := svc.Suspend(ctx, "web"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetPlan(ctx, "web", "starter"); err != nil {
			t.Fatal(err)
		}
		if a := getApp(t, cl, "web"); !a.Spec.Suspended || a.Annotations[core.AnnotFreeHoursSuspended] != "" || !a.UserSuspended() {
			t.Fatalf("the upgrade left %v / %v, want suspended by the user alone", a.Spec.Suspended, a.Annotations)
		}
		if last := rec.calls[len(rec.calls)-1]; !last.suspended {
			t.Fatalf("the upgrade wrote the row %+v, want it still suspended", last)
		}
	})

	t.Run("bandwidth, lifted by a card", func(t *testing.T) {
		svc, cl := newService(&recordingStore{}, heldApp("web", map[string]string{
			core.AnnotUserSuspended: stamp, core.AnnotBandwidthSuspended: month,
		}))
		svc.Payment = &acceptingPaymentGate{}
		w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
		if err := w.Resume(ctx, getApp(t, cl, "web")); err != nil {
			t.Fatal(err)
		}
		if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{"user"}) {
			t.Fatalf("suspenders = %v, want [user]", got)
		}
	})

	t.Run("a platform hold alone lifts back to running", func(t *testing.T) {
		svc, cl := newService(&recordingStore{}, freeApp("web", nil))
		if err := freeHours(svc).Suspend(ctx, getApp(t, cl, "web"), month); err != nil {
			t.Fatal(err)
		}
		if a := getApp(t, cl, "web"); a.Annotations[core.AnnotUserSuspended] != "" {
			t.Fatalf("a platform suspension recorded a user's hold: %v", a.Annotations)
		}
		if err := freeHours(svc).Resume(ctx, getApp(t, cl, "web")); err != nil {
			t.Fatal(err)
		}
		if a := getApp(t, cl, "web"); a.Spec.Suspended || len(holdMarks(a)) != 0 {
			t.Fatalf("the lift left %v / %v, want running", a.Spec.Suspended, holdMarks(a))
		}
	})
}

// One suspender_added / suspender_removed per holder that changes: the
// user's on the audit arm, a platform's as a fact, and none for a call that
// changes nothing.
func TestSuspenderEventsFollowTheHolderSet(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	app := heldApp("web", nil)
	app.Spec.Tier = "free"
	svc, cl := newService(&recordingStore{}, app)
	sink := &captureAuditSink{}
	svc.Audit = sink
	facts := &branchFacts{}
	svc.EventFacts = facts
	freeHours := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotFreeHoursSuspended}
	bandwidth := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	svc.Payment = &acceptingPaymentGate{}
	recorded := func() []string {
		var out []string
		for _, f := range facts.facts {
			out = append(out, string(f.Type)+":"+f.ReasonCode)
		}
		return out
	}

	for range 2 {
		if _, err := svc.Suspend(ctx, "web"); err != nil {
			t.Fatal(err)
		}
	}
	if n := sink.countVerb(core.AuditVerbSuspend); n != 1 {
		t.Fatalf("suspend twice recorded %d suspender_added, want 1", n)
	}
	if err := freeHours.Suspend(ctx, getApp(t, cl, "web"), month); err != nil {
		t.Fatal(err)
	}
	// A second allowance adds no holder: billing already holds it.
	if err := bandwidth.Suspend(ctx, getApp(t, cl, "web"), month); err != nil {
		t.Fatal(err)
	}
	if err := freeHours.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatal(err)
	}
	if got := recorded(); !slices.Equal(got, []string{"suspender_added:billing"}) {
		t.Fatalf("facts = %v, want one billing suspender_added", got)
	}
	if err := bandwidth.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatal(err)
	}
	if got := recorded(); !slices.Equal(got, []string{"suspender_added:billing", "suspender_removed:billing"}) {
		t.Fatalf("facts = %v, want billing added then removed", got)
	}
	if got := suspendersOf(t, svc, "web"); !slices.Equal(got, []string{"user"}) {
		t.Fatalf("suspenders = %v, want [user]", got)
	}
	for _, f := range facts.facts {
		if f.AppID != "srv-web" || f.At.IsZero() || !strings.HasPrefix(f.SourceKey, "suspender:srv-web:") {
			t.Errorf("fact %+v: want the service's id, a time and a suspender source key", f)
		}
	}

	if _, err := svc.Resume(ctx, "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resume(ctx, "web"); err != nil {
		t.Fatal(err)
	}
	if n := sink.countVerb(core.AuditVerbResume); n != 1 {
		t.Fatalf("resume twice recorded %d suspender_removed, want 1", n)
	}
	if len(facts.facts) != 2 {
		t.Fatalf("the user's resume recorded platform facts: %v", recorded())
	}
}

// A crash loop's hold records its own suspender_added.
func TestACrashLoopRecordsItsSuspender(t *testing.T) {
	svc, cl := newService(&recordingStore{}, heldApp("web", nil))
	facts := &branchFacts{}
	svc.EventFacts = facts
	if err := svc.suspendForCrashLoop(context.Background(), getApp(t, cl, "web"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(facts.facts) != 1 || facts.facts[0].Type != store.EventFactSuspenderAdded || facts.facts[0].ReasonCode != core.SuspenderCrashLoop {
		t.Fatalf("facts = %+v, want one stuck_crashlooping suspender_added", facts.facts)
	}
}
