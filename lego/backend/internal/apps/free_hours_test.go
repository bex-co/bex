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
	"strings"
	"testing"
	"time"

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
	if err != nil || !v.Suspended || strings.Join(core.SuspendersFor(v.Suspended, v.BillingSuspension != "", false), ",") != "billing" {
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
	if !core.DeployLiftsFreeHoursSuspension(stored) {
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
