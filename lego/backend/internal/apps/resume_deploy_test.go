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
	"slices"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w3/m643, w5/m773: with the deploys verb wired, Resume brings a paid service
// back through the deploy it opens (Render's service_resumed) and answers it as
// LatestDeployID, which GraphQL resumeService reads as latestDeployId. The
// service reads suspended until that deploy is live; a Free web service
// resumes at once without one.

// resumeHook stands in for deploys.Service.ResumeDeploy: it applies the resume's own
// App change in the release write, marks the release as the resume's, and
// answers deployID. pending answers deployID as a resume already in flight,
// writing nothing.
type resumeHook struct {
	cl       client.Client
	deployID string
	pending  bool
	err      error
	calls    int
}

func (h *resumeHook) run(ctx context.Context, _ string, a *appv1alpha1.App, resume func(*appv1alpha1.App)) (string, bool, error) {
	h.calls++
	if h.err != nil || h.deployID == "" || h.pending {
		return h.deployID, false, h.err
	}
	base := client.MergeFrom(a.DeepCopy())
	resume(a)
	a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "7"
	a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "7"
	if err := h.cl.Patch(ctx, a, base); err != nil {
		return "", false, err
	}
	return h.deployID, true, nil
}

// suspendedManagedApp is a paid web service its crash loop suspended.
func suspendedManagedApp() *appv1alpha1.App {
	a := managedApp("web", "srv-1")
	a.Spec.Tier = "starter"
	a.Spec.Suspended = true
	a.Annotations = map[string]string{core.AnnotCrashLoopSuspended: "true"}
	return a
}

func TestResumeAnswersTheDeployItOpened(t *testing.T) {
	st := &loggingStore{recordingStore: &recordingStore{}}
	svc, cl := newService(st, suspendedManagedApp())
	sink := &captureAuditSink{}
	svc.Audit = sink
	hook := &resumeHook{cl: cl, deployID: "dep-resumed"}
	svc.ResumeDeploy = hook.run

	view, err := svc.Resume(context.Background(), "web")
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if view.LatestDeployID != "dep-resumed" || hook.calls != 1 {
		t.Errorf("LatestDeployID = %q after %d hook calls, want the deploy the resume opened", view.LatestDeployID, hook.calls)
	}
	// Render: "Such a service is not serving again until that deploy is
	// live", so it reads suspended and nothing lifted the row yet.
	if !view.Suspended {
		t.Error("the answer reads resumed before its deploy is live")
	}
	if len(st.calls) != 0 || len(st.changes) != 0 {
		t.Errorf("row writes %v and suspension log %v, want none until the deploy is live", st.calls, st.changes)
	}
	// The crash loop's hold stays until the deploy is live, recorded as one
	// the resume lifts then (w37/m977).
	got := getApp(t, cl, "web")
	if !got.Spec.Suspended || !got.ResumeRolling() || got.Annotations[core.AnnotCrashLoopSuspended] == "" ||
		!slices.Equal(got.ResumeLifts(), []string{core.AnnotCrashLoopSuspended}) {
		t.Errorf("App = suspended %v resume rolling %v annotations %v, want suspended, rolling the resume, the crash loop's hold kept and recorded as the resume's to lift",
			got.Spec.Suspended, got.ResumeRolling(), got.Annotations)
	}
	if want := []string{core.SuspenderCrashLoop}; !slices.Equal(view.Suspenders(), want) {
		t.Errorf("suspenders while the resume rolls = %v, want %v", view.Suspenders(), want)
	}
	if n := sink.countVerb(core.AuditVerbResume); n != 1 {
		t.Errorf("resume audit rows = %d, want 1: the user's Resume is recorded when it is made", n)
	}

	// A Resume repeated while that deploy is in flight answers it again and
	// records nothing.
	hook.pending = true
	view, err = svc.Resume(context.Background(), "web")
	if err != nil || view.LatestDeployID != "dep-resumed" {
		t.Fatalf("repeated Resume = %q, %v; want the deploy in flight", view.LatestDeployID, err)
	}
	if n := sink.countVerb(core.AuditVerbResume); n != 1 || len(st.calls) != 0 {
		t.Errorf("a repeated Resume recorded %d resumes and wrote %v", n, st.calls)
	}

	// GraphQL resumeService answers it as latestDeployId, still suspended.
	hook.pending, hook.deployID = false, "dep-resumed-2"
	if err := cl.Delete(context.Background(), got); err != nil {
		t.Fatal(err)
	}
	fresh := suspendedManagedApp()
	if err := cl.Create(context.Background(), fresh); err != nil {
		t.Fatal(err)
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{"ok": &graphql.Field{Type: graphql.Boolean}}}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	out := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `mutation { resumeService(id: "web") { suspended latestDeployId } }`})
	if len(out.Errors) > 0 {
		t.Fatalf("resumeService: %v", out.Errors)
	}
	answered := out.Data.(map[string]any)["resumeService"].(map[string]any)
	if answered["latestDeployId"] != "dep-resumed-2" || answered["suspended"] != "suspended" {
		t.Errorf("resumeService = %v, want latestDeployId dep-resumed-2, still suspended", answered)
	}
}

// A web service on the Free plan resumes without a new deploy, as Render's
// does (w5/m773): the plain write, logged at once.
func TestAFreeWebServiceResumesWithoutADeploy(t *testing.T) {
	a := suspendedManagedApp()
	a.Spec.Tier = "free"
	st := &loggingStore{recordingStore: &recordingStore{}}
	svc, cl := newService(st, a)
	hook := &resumeHook{cl: cl, deployID: "dep-x"}
	svc.ResumeDeploy = hook.run

	view, err := svc.Resume(context.Background(), "web")
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if hook.calls != 0 || view.LatestDeployID != "" || view.Suspended {
		t.Errorf("Free resume asked the deploy verb %d times, answered deploy %q suspended %v; want no deploy, resumed", hook.calls, view.LatestDeployID, view.Suspended)
	}
	if got := getApp(t, cl, "web"); got.Spec.Suspended {
		t.Error("the Free web service is still suspended")
	}
	if want := []suspensionChange{{"srv-1", false}}; !slices.Equal(st.changes, want) || len(st.calls) != 1 {
		t.Errorf("row writes %v, suspension log %v; want one resume each", st.calls, st.changes)
	}
}

// A Suspend while a Resume's deploy is in flight ends the resume: the mark
// goes, which cancels that deploy and parks the service again, and the service,
// never lifted, stays suspended with no suspension change logged (w5/m773).
func TestASuspendEndsAResumeInFlight(t *testing.T) {
	st := &loggingStore{recordingStore: &recordingStore{}}
	svc, cl := newService(st, suspendedManagedApp())
	sink := &captureAuditSink{}
	svc.Audit = sink
	svc.ResumeDeploy = (&resumeHook{cl: cl, deployID: "dep-resumed"}).run
	if _, err := svc.Resume(context.Background(), "web"); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	view, err := svc.Suspend(context.Background(), "web")
	if err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	got := getApp(t, cl, "web")
	if !view.Suspended || !got.Spec.Suspended || got.ResumeRolling() {
		t.Errorf("after the Suspend: suspended %v, resume rolling %v; want suspended with the resume ended", got.Spec.Suspended, got.ResumeRolling())
	}
	if _, marked := got.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration]; marked {
		t.Error("the resume's mark is still on the App")
	}
	if n := sink.countVerb(core.AuditVerbSuspend); n != 1 || len(st.changes) != 0 || slices.ContainsFunc(st.calls, func(c struct {
		id        string
		suspended bool
	}) bool {
		return !c.suspended
	}) {
		t.Errorf("suspend audit rows %d, row writes %v, log %v; want one audit row, the row left suspended, nothing logged", n, st.calls, st.changes)
	}

	// Once ended, a second Suspend changes nothing.
	if _, err := svc.Suspend(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if n := sink.countVerb(core.AuditVerbSuspend); n != 1 {
		t.Errorf("a Suspend of a suspended service recorded %d suspends", n)
	}
}

// Where the deploys verb opens nothing, Resume resumes without a deploy, as it
// always has; a failure of its writes is the resume's. Suspend never asks it.
func TestResumeWithoutADeployStillResumes(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, suspendedManagedApp())
	svc.ResumeDeploy = (&resumeHook{cl: cl}).run

	view, err := svc.Resume(context.Background(), "web")
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if view.LatestDeployID != "" || view.Suspended {
		t.Errorf("LatestDeployID = %q suspended %v, want none, resumed", view.LatestDeployID, view.Suspended)
	}
	got := getApp(t, cl, "web")
	if got.Spec.Suspended || got.Annotations[core.AnnotCrashLoopSuspended] != "" {
		t.Errorf("not resumed: suspended %v, annotations %v", got.Spec.Suspended, got.Annotations)
	}
	if len(rec.calls) != 1 || rec.calls[0].suspended {
		t.Errorf("row writes = %v, want one resume", rec.calls)
	}

	failing := &recordingStore{}
	svc, cl = newService(failing, suspendedManagedApp())
	failed := errors.New("patch refused")
	svc.ResumeDeploy = (&resumeHook{cl: cl, err: failed}).run
	if _, err := svc.Resume(context.Background(), "web"); !errors.Is(err, failed) {
		t.Errorf("Resume = %v, want the deploy's failure", err)
	}
	if len(failing.calls) != 0 || !getApp(t, cl, "web").Spec.Suspended {
		t.Errorf("a failed resume was written again without its deploy: %v", failing.calls)
	}

	hook := &resumeHook{deployID: "dep-x"}
	svc, cl = newService(&recordingStore{}, managedApp("web", "srv-1"))
	hook.cl = cl
	svc.ResumeDeploy = hook.run
	if _, err := svc.Suspend(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if hook.calls != 0 {
		t.Errorf("Suspend asked the resume deploy verb %d times", hook.calls)
	}
}

// A resume its guards refuse opens no deploy.
func TestARefusedResumeOpensNoDeploy(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	stopped := inProtectedEnvironment(suspendedManagedApp())
	svc, cl := newService(rec, stopped)
	asNonAdmin(svc)
	hook := &resumeHook{cl: cl, deployID: "dep-x"}
	svc.ResumeDeploy = hook.run

	if _, err := svc.Resume(ctxAs("user-a"), "web"); !adminOnlyRefusal(err) {
		t.Fatalf("Resume = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	if hook.calls != 0 || len(rec.calls) != 0 || !getApp(t, cl, "web").Spec.Suspended {
		t.Errorf("a refused resume reached the deploy verb %d times and wrote %v", hook.calls, rec.calls)
	}
}

// Only a member's Resume opens a deploy. The month's allowance lifting its own
// suspension (Free instance hours, included bandwidth) brings a served service
// back without one, and an idle wake never reaches bex-api: the activator scales
// the Deployment up itself. A service that never served has no kept template
// to rescale, so its allowance lift opens its first deploy instead
// (billing_resume_never_served_test.go).
func TestAPlatformResumeOpensNoDeploy(t *testing.T) {
	a := suspendedManagedApp()
	a.Status.ActiveRevision = "rev-1"
	a.Annotations = map[string]string{core.AnnotFreeHoursSuspended: "2026-10"}
	svc, cl := newService(&recordingStore{}, a)
	hook := &resumeHook{cl: cl, deployID: "dep-x"}
	svc.ResumeDeploy = hook.run

	worker := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotFreeHoursSuspended}
	if err := worker.Resume(context.Background(), getApp(t, cl, "web")); err != nil {
		t.Fatalf("worker Resume: %v", err)
	}
	if hook.calls != 0 {
		t.Errorf("the allowance's resume asked the resume deploy verb %d times", hook.calls)
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Error("the allowance's resume did not resume")
	}
}

// A suspend of a service its user already suspended and a resume of a
// running one change nothing: no deploy, no row write, no App patch. The
// projection already
// disables both (PrecondSuspended / PrecondNotSuspended), and the sibling
// Postgres and KeyValue verbs answer the current state the same way —
// in particular a resume must not open a service_resumed deploy for a
// service that never stopped.
func TestSuspendResumeOnMatchingStateIsANoOp(t *testing.T) {
	ctx := context.Background()

	t.Run("resume a running service opens no deploy", func(t *testing.T) {
		rec := &recordingStore{}
		svc, cl := newService(rec, managedApp("web", "srv-1"))
		hook := &resumeHook{cl: cl, deployID: "dep-resumed"}
		svc.ResumeDeploy = hook.run

		view, err := svc.Resume(ctx, "web")
		if err != nil {
			t.Fatalf("Resume: %v", err)
		}
		if view.Suspended || view.LatestDeployID != "" {
			t.Errorf("view = suspended %v latestDeploy %q, want running with no deploy", view.Suspended, view.LatestDeployID)
		}
		if hook.calls != 0 {
			t.Errorf("the resume asked the resume deploy verb %d times, want none", hook.calls)
		}
		if len(rec.calls) != 0 {
			t.Errorf("row writes = %v, want none", rec.calls)
		}
		if got := getApp(t, cl, "web"); got.Spec.Suspended {
			t.Error("the no-op resume suspended the App")
		}
	})

	t.Run("suspend a service its user suspended writes nothing", func(t *testing.T) {
		rec := &recordingStore{}
		a := suspendedManagedApp()
		a.Annotations = map[string]string{core.AnnotUserSuspended: "2026-12-04T10:00:00Z"}
		svc, _ := newService(rec, a)
		svc.ResumeDeploy = (&resumeHook{deployID: "dep-x"}).run

		view, err := svc.Suspend(ctx, "web")
		if err != nil {
			t.Fatalf("Suspend: %v", err)
		}
		if !view.Suspended {
			t.Error("the no-op suspend reads running")
		}
		if len(rec.calls) != 0 {
			t.Errorf("row writes = %v, want none", rec.calls)
		}
	})
}
