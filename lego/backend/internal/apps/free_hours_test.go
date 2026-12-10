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
	"fmt"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func freeHoursSuspendedApp(name, month string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Spec.Tier = "free"
	a.Spec.Type = appv1alpha1.TypeWebService
	a.Spec.Suspended = true
	a.Annotations = map[string]string{core.AnnotFreeHoursSuspended: month}
	return a
}

// w8/m139: a service suspended by the monthly Free instance hours reports the
// billing suspender, cannot be resumed by hand that month, and runs again when
// it moves to a paid plan or the month ends.
func TestFreeHoursSuspensionRules(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())

	svc, _ := newService(nil, freeHoursSuspendedApp("capped", month))
	v, err := svc.Get(ctx, "capped")
	if err != nil || !v.Suspended || strings.Join(v.Suspenders(), ",") != "billing" {
		t.Fatalf("view = %+v err=%v, want suspended by billing", v, err)
	}
	if _, err := svc.Resume(ctx, "capped"); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "Free instance hours") {
		t.Fatalf("manual resume: want the exhausted-hours refusal, got %v", err)
	}

	if _, err := svc.SetPlan(ctx, "capped", "starter"); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	after, err := svc.Get(ctx, "capped")
	if err != nil || after.Suspended || after.BillingSuspension != "" {
		t.Fatalf("an upgraded service must run at once: %+v err=%v", after, err)
	}

	stale, _ := newService(nil, freeHoursSuspendedApp("lastmonth", "2020-01"))
	if _, err := stale.Resume(ctx, "lastmonth"); err != nil {
		t.Fatalf("a previous month's marker must not block resume: %v", err)
	}
}

// w8/225: the refusal names the service the caller knows, never the internal
// App object name ("tea-<workspace>-<slug>") no API surface issues.
func TestFreeHoursRefusalNamesThePublicService(t *testing.T) {
	const publicName = "customer-api"
	const month = "2026-10"
	app := freeHoursSuspendedApp("tea-example-"+publicName, month)
	serviceID := id.New(id.Service)
	app.Labels = map[string]string{core.LabelServiceName: publicName, core.LabelAppID: serviceID}
	svc, cl := newService(nil, app)
	svc.Clock = func() time.Time { return time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC) }

	_, err := svc.Resume(context.Background(), serviceID)
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != FreeHoursErrorCode {
		t.Fatalf("resume: want the coded exhausted-hours refusal, got %v", err)
	}
	const want = "this workspace has used its monthly Free instance hours; Free web services resume at the start of next month, or upgrade \"customer-api\" to a paid plan to run it now"
	if coded.Error() != want {
		t.Errorf("resume refusal = %q, want public service name: %q", coded.Error(), want)
	}
	if len(coded.Params) != 1 || coded.Params["month"] != month {
		t.Errorf("refusal params = %v, want only the exhausted month", coded.Params)
	}
	stored := getApp(t, cl, app.Name)
	if !stored.Spec.Suspended || stored.Annotations[core.AnnotFreeHoursSuspended] != month {
		t.Fatal("refused resume changed the billing suspension")
	}
}

// w6/m609: through Render's Update Service a plan "does not change until the
// first successful deploy after you update it" (render.com/docs/compute-plans),
// so a paid plan saved on a service the Free instance hours suspended leaves it
// on Free and suspended. A manual resume is still refused, and the refusal
// names the deploy that applies the saved plan instead of the upgrade already
// made.
func TestASavedUpgradeLeavesTheFreeHoursSuspension(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	app := freeHoursSuspendedApp("capped", month)
	app.Status.ServedTier = "free"
	svc, cl := newService(nil, app)
	plan := "starter"
	if _, err := svc.ApplyServicePatch(ctx, "capped", ServicePatch{Plan: &plan}); err != nil {
		t.Fatalf("saved upgrade: %v", err)
	}
	stored := getApp(t, cl, "capped")
	if stored.Spec.Tier != "starter" || !stored.Spec.Suspended || stored.Annotations[core.AnnotFreeHoursSuspended] != month {
		t.Fatalf("tier %q suspended %v annotations %v; want starter saved and the Free hours suspension kept",
			stored.Spec.Tier, stored.Spec.Suspended, stored.Annotations)
	}
	if !core.DeployLiftsFreePlanSuspension(stored) {
		t.Fatal("the deploy that applies the saved plan must lift the suspension")
	}
	_, err := svc.Resume(ctx, "capped")
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), `deploy "capped" to apply its saved starter plan`) {
		t.Fatalf("manual resume: want the refusal naming the deploy, got %v", err)
	}

	// The dashboard's Compute page deploys the plan at once, so it lifts the
	// suspension at once, as before.
	if _, err := svc.SetPlan(ctx, "capped", "standard"); err != nil {
		t.Fatalf("dashboard upgrade: %v", err)
	}
	if after := getApp(t, cl, "capped"); after.Spec.Suspended || after.Annotations[core.AnnotFreeHoursSuspended] != "" {
		t.Fatalf("suspended %v annotations %v; want a dashboard upgrade to run at once", after.Spec.Suspended, after.Annotations)
	}
}

// freeHoursNow is the clock of the w4/m725 tests: late in November 2026.
var freeHoursNow = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// meterFreeHours gives svc a one-hour monthly Free instance-hours budget of
// which workspace tea-a has used usedSeconds in November 2026, and nothing in
// any other month or workspace.
func meterFreeHours(svc *Service, usedSeconds int64) {
	svc.Clock = func() time.Time { return freeHoursNow }
	svc.FreeInstanceHours = 1
	svc.FreeInstanceSeconds = func(_ context.Context, workspaceID string, monthStart, _ time.Time) (int64, error) {
		if workspaceID == "tea-a" && monthStart.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
			return usedSeconds, nil
		}
		return 0, nil
	}
}

func wantFreeHoursExhausted(t *testing.T, what string, err error) {
	t.Helper()
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != FreeHoursErrorCode ||
		!strings.Contains(err.Error(), "free tier usage quota has been exhausted") || !strings.Contains(err.Error(), "select a paid compute plan") ||
		coded.Params["month"] != "2026-11" {
		t.Fatalf("%s = %v, want %s carrying Render's \"free tier usage quota has been exhausted\" for 2026-11", what, err, FreeHoursErrorCode)
	}
}

// w5/m929: Render suspends "all Free web services until next month" once the
// Free hours are spent (render.com/docs/free), while the sweeper holds each
// one only at its next pass. So a resume of a Free web service its owner
// suspended reads the month's meter itself: while the hours are spent it is
// refused in every surface's mode (the dashboard's and GraphQL's, REST's and
// MCP's) with nothing written, and serverActions reads Resume blocked for the
// same reason. A meter that cannot be read refuses too, and reads
// unavailable. With hours left, or with a paid plan saved that the resume's
// deploy applies, it resumes as before.
func TestAResumeOntoFreeReadsTheMonthsMeter(t *testing.T) {
	ctx := ctxAs("developer-1")
	setup := func(t *testing.T, saved string, used int64) (*Service, client.Client) {
		t.Helper()
		a := managedApp("web", "srv-1")
		a.Labels[core.LabelTenant] = "tea-a"
		a.Spec.Type, a.Spec.Tier = appv1alpha1.TypeWebService, saved
		a.Spec.Suspended = true
		a.Status.ServedTier = "free"
		a.Annotations = map[string]string{core.AnnotUserSuspended: "2026-11-29T00:00:00Z"}
		svc, cl := newService(&recordingStore{}, a)
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		meterFreeHours(svc, used)
		return svc, cl
	}
	resumePre := func(t *testing.T, svc *Service) string {
		t.Helper()
		acts, err := svc.ActionCapabilities(ctx, "web")
		if err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		return actionByID(t, acts, core.ActionResume).Precondition
	}

	for name, mode := range map[string]resumeMode{"dashboard and GraphQL": resumeDefault, "REST": resumeREST, "MCP": resumeMCP} {
		t.Run("hours spent: "+name, func(t *testing.T) {
			svc, cl := setup(t, "free", 3600)
			before := getApp(t, cl, "web")
			_, _, err := svc.resumeService(ctx, "web", mode)
			var coded *core.CodedError
			if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != FreeHoursErrorCode ||
				coded.Params["month"] != "2026-11" || !strings.Contains(err.Error(), `upgrade "web" to a paid plan to run it now`) {
				t.Fatalf("resume = %v, want %s for 2026-11 naming the upgrade", err, FreeHoursErrorCode)
			}
			if after := getApp(t, cl, "web"); after.ResourceVersion != before.ResourceVersion || !after.Spec.Suspended {
				t.Fatalf("a refused resume changed the App: suspended %v annotations %v", after.Spec.Suspended, after.Annotations)
			}
			if pre := resumePre(t, svc); pre != core.PrecondFreeHoursExhausted {
				t.Fatalf("serverActions resume = %q, want %s as the verb refuses", pre, core.PrecondFreeHoursExhausted)
			}
		})
	}

	t.Run("meter unreadable", func(t *testing.T) {
		svc, cl := setup(t, "free", 0)
		svc.FreeInstanceSeconds = func(context.Context, string, time.Time, time.Time) (int64, error) {
			return 0, errors.New("usage store down")
		}
		if _, err := svc.Resume(ctx, "web"); err == nil || errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("resume on an unreadable meter = %v, want the read's failure", err)
		}
		if !getApp(t, cl, "web").Spec.Suspended {
			t.Fatal("a resume that could not read the meter brought the service back")
		}
		if pre := resumePre(t, svc); pre != core.PrecondUnavailable {
			t.Fatalf("serverActions resume = %q, want %s", pre, core.PrecondUnavailable)
		}
	})

	for _, tc := range []struct {
		name  string
		saved string
		used  int64
	}{
		{"hours left", "free", 3599},
		{"a paid plan saved for the resume's deploy", "starter", 3600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := setup(t, tc.saved, tc.used)
			if pre := resumePre(t, svc); pre != "" {
				t.Fatalf("serverActions resume = %q, want ready", pre)
			}
			if _, err := svc.Resume(ctx, "web"); err != nil {
				t.Fatalf("resume = %v, want it to go ahead as the projection says", err)
			}
			if getApp(t, cl, "web").Spec.Suspended {
				t.Fatal("the resume left the service suspended")
			}
		})
	}
}

func appCount(t *testing.T, cl client.Client) int {
	t.Helper()
	var list appv1alpha1.AppList
	if err := cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	return len(list.Items)
}

// w4/m725: a workspace whose Free instance hours for the month are spent
// cannot create a Free web service, as Render refuses it ("free tier usage
// quota has been exhausted"), instead of getting one that builds and is
// suspended minutes later. The refusal comes before any write, so no App,
// store row or deploy exists, and a dry run answers it too.
func TestAFreeWebServiceCreateIsRefusedOnceTheFreeHoursAreSpent(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
	meterFreeHours(svc, 3600)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	for _, dryRun := range []bool{true, false} {
		_, err := svc.Create(ctx, CreateRequest{Name: "web", Image: "nginx:1", Plan: "free", DryRun: dryRun})
		wantFreeHoursExhausted(t, fmt.Sprintf("create (dryRun %v)", dryRun), err)
	}
	if n := appCount(t, cl); n != 0 || len(rec.appCreates) != 0 || len(rec.deployCalls) != 0 {
		t.Fatalf("a refused create left %d Apps, %d store rows, %d deploys; want none", n, len(rec.appCreates), len(rec.deployCalls))
	}
}

// w4/m725: the refusal is for a new Free web service only. A paid plan, a
// static site (no instance) and a Free web service with hours left are
// created as before, and the next month starts with the budget unspent.
func TestOnlyANewFreeWebServiceMeetsTheSpentFreeHours(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	for _, tc := range []struct {
		name  string
		used  int64
		clock time.Time
		req   CreateRequest
	}{
		{"a paid web service", 3600, freeHoursNow, CreateRequest{Name: "web", Image: "nginx:1", Plan: "starter"}},
		{"a static site", 3600, freeHoursNow, CreateRequest{Name: "site", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/acme/site", PublishPath: "dist", BuildCommand: "make"}},
		{"a Free web service with hours left", 3599, freeHoursNow, CreateRequest{Name: "web", Image: "nginx:1", Plan: "free"}},
		{"a Free web service in the next month", 3600, time.Date(2026, 12, 1, 0, 5, 0, 0, time.UTC), CreateRequest{Name: "web", Image: "nginx:1", Plan: "free"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingStore{}
			svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
			meterFreeHours(svc, tc.used)
			svc.Clock = func() time.Time { return tc.clock }
			if _, err := svc.Create(ctx, tc.req); err != nil {
				t.Fatalf("create: %v", err)
			}
			if n := appCount(t, cl); n != 1 || len(rec.appCreates) != 1 {
				t.Fatalf("%d Apps, %d store rows; want the service created", n, len(rec.appCreates))
			}
		})
	}
}

// w4/m725 t002: moving a paid web service to Free is refused the same way
// while the hours are spent, on SetPlan (the dashboard's Compute page), its
// dry run and Update Service's saved plan change alike. A service already on
// Free, whether it runs Free or only has Free saved, starts nothing new and
// is left alone, and with hours left the move goes through.
func TestAPlanChangeToFreeIsRefusedOnceTheFreeHoursAreSpent(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	webOn := func(name, tier, served string) *appv1alpha1.App {
		a := tenantApp(name, "tea-a")
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.Tier = tier
		a.Spec.Replicas = 1
		a.Status.ServedTier = served
		return a
	}
	svc, cl := newTenantService(fakeWorkspace{"id-a": "tea-a"},
		webOn("paid", "starter", ""), webOn("hobby", "free", ""),
		webOn("upgrading", "starter", "free"), webOn("downgrading", "free", "starter"))
	meterFreeHours(svc, 3600)

	free := "free"
	for what, call := range map[string]func() error{
		"SetPlan":           func() error { _, err := svc.SetPlan(ctx, "paid", "free"); return err },
		"SetPlanDryRun":     func() error { _, err := svc.SetPlanDryRun(ctx, "paid", "free"); return err },
		"ApplyServicePatch": func() error { _, err := svc.ApplyServicePatch(ctx, "paid", ServicePatch{Plan: &free}); return err },
		"ApplyServicePatchDR": func() error {
			_, err := svc.ApplyServicePatchDryRun(ctx, "paid", ServicePatch{Plan: &free})
			return err
		},
	} {
		wantFreeHoursExhausted(t, what, call())
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "paid"}, &stored); err != nil || stored.Spec.Tier != "starter" {
		t.Fatalf("a refused plan change left tier %q (%v), want starter", stored.Spec.Tier, err)
	}
	for _, name := range []string{"hobby", "upgrading", "downgrading"} {
		if _, err := svc.SetPlan(ctx, name, "free"); err != nil {
			t.Fatalf("SetPlan(%s, free) on a service already on Free: %v", name, err)
		}
	}
	meterFreeHours(svc, 3599)
	if _, err := svc.SetPlan(ctx, "paid", "free"); err != nil {
		t.Fatalf("SetPlan to free with hours left: %v", err)
	}
}

// w4/m725: a dry run by a caller who could not make the plan change (a
// viewer's preview, core.PreviewOf) does not learn that the workspace's Free
// instance hours are spent, as it does not learn its payment state; the
// caller who may make it gets the real call's refusal.
func TestAViewersPreviewDoesNotShowTheSpentFreeHours(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	paid := tenantApp("paid", "tea-a")
	paid.Spec.Type, paid.Spec.Tier, paid.Spec.Replicas = appv1alpha1.TypeWebService, "starter", 1
	svc, _ := newTenantService(fakeWorkspace{"id-a": "tea-a"}, paid)
	meterFreeHours(svc, 3600)
	svc.Authz = denyRelationChecker{deny: core.RelCanCreate}
	if _, err := svc.SetPlanDryRun(ctx, "paid", "free"); err != nil {
		t.Fatalf("viewer preview = %v, want the preview", err)
	}
	svc.Authz = nil
	_, err := svc.SetPlanDryRun(ctx, "paid", "free")
	wantFreeHoursExhausted(t, "operator preview", err)
}

// w4/m725 t002: a Blueprint that would start a Free web service, moving a
// paid one onto Free or creating one, is refused while the hours are spent,
// in validate (located at the service's plan), the plan, the sync and a
// deploy alike, before anything is written. With hours left it applies, and
// a re-sync of a service already on Free is never refused.
func TestABlueprintCannotStartAFreeWebServiceOnceTheFreeHoursAreSpent(t *testing.T) {
	svc, _ := ownershipService(t)
	ctx := ownershipCtx()
	const paid = "services:\n  - name: web\n    type: web\n    runtime: image\n    image: {url: nginx:1}\n    plan: starter\n"
	moved := strings.Replace(paid, "plan: starter", "plan: free", 1)
	added := paid + "  - name: api\n    type: web\n    runtime: image\n    image: {url: nginx:1}\n    plan: free\n"
	svc.GitFetcher = fakeBlueprintFetcher{contents: paid}
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/free-hours", Branch: "main"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	meterFreeHours(svc, 3600)
	webTier := func() string {
		t.Helper()
		var list appv1alpha1.AppList
		if err := svc.Client.List(context.Background(), &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Items) != 1 {
			t.Fatalf("%d Apps, want web alone", len(list.Items))
		}
		return list.Items[0].Spec.Tier
	}

	for manifest, path := range map[string]string{moved: "services[0].plan", added: "services[1].plan"} {
		v, err := svc.ValidateBlueprint(ctx, "", manifest, bp.ID)
		if err != nil || v.Valid || len(v.Errors) != 1 || v.Errors[0].Code != FreeHoursErrorCode || ptrValue(v.Errors[0].Path) != path ||
			!strings.Contains(v.Errors[0].Error, "free tier usage quota has been exhausted") {
			t.Fatalf("validate = %+v, %v; want one %s refusal at %s", v, err, FreeHoursErrorCode, path)
		}
		svc.GitFetcher = fakeBlueprintFetcher{contents: manifest}
		planned, err := svc.PlanBlueprint(ctx, bp.ID, "tea-a")
		if err != nil || planned.PlanningOutcome != PlanningFailed || len(planned.Notices) != 1 ||
			!strings.Contains(planned.Notices[0].Message, "free tier usage quota has been exhausted") {
			t.Fatalf("plan = %+v, %v; want failed with the Free hours refusal", planned, err)
		}
		_, err = svc.SyncBlueprint(ctx, bp.ID, "tea-a", "", "", nil)
		wantFreeHoursExhausted(t, "sync", err)
		_, err = svc.DeployStack(ctx, DeployRequest{Manifest: manifest})
		wantFreeHoursExhausted(t, "deploy", err)
		if tier := webTier(); tier != "starter" {
			t.Fatalf("a refused apply left web on %q, want starter", tier)
		}
	}

	meterFreeHours(svc, 3599)
	svc.GitFetcher = fakeBlueprintFetcher{contents: moved}
	if _, err := svc.SyncBlueprint(ctx, bp.ID, "tea-a", "", "", nil); err != nil {
		t.Fatalf("sync with hours left: %v", err)
	}
	if tier := webTier(); tier != "free" {
		t.Fatalf("web on %q after a sync with hours left, want free", tier)
	}
	meterFreeHours(svc, 3600)
	if _, err := svc.SyncBlueprint(ctx, bp.ID, "tea-a", "", "", nil); err != nil {
		t.Fatalf("re-sync of a service already on Free with the hours spent: %v", err)
	}
}
