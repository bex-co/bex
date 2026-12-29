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
	"strings"
	"testing"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// gateOrderPatch is one service under two refusing gates: no card on file and
// dunning enforcement. A patch that consults either counts it.
func gateOrderPatch(t *testing.T, shape func(*appv1alpha1.App)) (*Service, *rejectingPaymentGate, *enforcingBillingGate, *appv1alpha1.App) {
	t.Helper()
	app := managedRepoApp("web")
	app.Namespace = "tea-a"
	app.Labels[core.LabelTenant], app.Labels[core.LabelServiceName] = "tea-a", "web"
	if shape != nil {
		shape(app)
	}
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
	payment, billing := &rejectingPaymentGate{}, &enforcingBillingGate{enforced: "tea-a"}
	svc.Payment, svc.Billing = payment, billing
	return svc, payment, billing, app
}

// imageBacked turns the repo-backed fixture into a prebuilt-image service.
func imageBacked(a *appv1alpha1.App) {
	a.Spec.Repo, a.Spec.Branch, a.Spec.Runtime, a.Spec.BuildCommand = "", "", "", ""
	a.Spec.Image = "docker.io/library/nginx:1.27"
}

// applyOrPreview runs p as the real patch or as its dry-run.
func applyOrPreview(svc *Service, dryRun bool, p ServicePatch) (AppView, error) {
	if dryRun {
		return svc.ApplyServicePatchDryRun(paidGateContext(), "web", p)
	}
	return svc.ApplyServicePatch(paidGateContext(), "web", p)
}

// cronJob turns the fixture into an hourly cron job.
func cronJob(a *appv1alpha1.App) {
	a.Spec.Type, a.Spec.Schedule = appv1alpha1.TypeCronJob, "0 * * * *"
}

// A service PATCH carrying a paid plan change and one bad field answers that
// field's 400 and consults neither the payment nor the billing gate (w22/160):
// a caller told to add a card would add it only to learn the field was wrong.
// Every row of servicePatchTable sends its bad value beside the plan change,
// on the real patch and on its dry-run. A row with no bad value says why, and
// a row added with neither fails here.
func TestPatchBadFieldAnswersBeforeTheGates(t *testing.T) {
	badValues := map[string]struct {
		shape func(*appv1alpha1.App)
		patch ServicePatch
		want  string
	}{
		"DisplayName": {patch: ServicePatch{DisplayName: ptr.To("bad\nname")}, want: "displayName must not contain control characters"},
		"Repo":        {patch: ServicePatch{Repo: ptr.To("not a repository")}, want: "repo must be an https URL"},
		// The plan row's own bad value is its plan, which no gate judges.
		"Plan":                    {patch: ServicePatch{Plan: ptr.To("gold")}, want: "plan must be one of"},
		"IdleTTLSeconds":          {patch: ServicePatch{IdleTTLSeconds: ptr.To(int32(60))}, want: "idleTTLSeconds must be 0"},
		"MaxShutdownDelaySeconds": {patch: ServicePatch{MaxShutdownDelaySeconds: ptr.To(int32(10_000))}, want: "maxShutdownDelaySeconds must be"},
		"CacheProfile":            {patch: ServicePatch{CacheProfile: ptr.To("everything")}, want: "cacheProfile must be one of"},
		"RootDir":                 {patch: ServicePatch{RootDir: ptr.To("../outside")}, want: "rootDir must not contain"},
		"BuildFilter":             {patch: ServicePatch{BuildFilter: &BuildFilterView{Paths: []string{"src/[unclosed"}}}, want: "not a valid glob"},
		"AutoDeploy":              {shape: imageBacked, patch: ServicePatch{AutoDeploy: ptr.To(true)}, want: "cannot declare autoDeploy"},
		"Schedule":                {shape: cronJob, patch: ServicePatch{Schedule: ptr.To("every tuesday")}, want: "5-field cron"},
		"HealthCheckPath":         {patch: ServicePatch{HealthCheckPath: ptr.To("healthz")}, want: "healthCheckPath must start with /"},
		"PreDeployCommand":        {shape: cronJob, patch: ServicePatch{PreDeployCommand: ptr.To("./migrate")}, want: "preDeployCommand does not apply"},
		"PublishPath":             {patch: ServicePatch{PublishPath: ptr.To("public")}, want: "publishPath applies only to a static site"},
		"BuildCommand":            {shape: imageBacked, patch: ServicePatch{BuildCommand: ptr.To("make")}, want: "cannot declare buildCommand"},
		"Runtime":                 {patch: ServicePatch{Runtime: ptr.To("cobol")}, want: "runtime must be one of"},
		"DockerfilePath":          {patch: ServicePatch{DockerfilePath: ptr.To("./Dockerfile.web")}, want: "dockerfilePath only applies"},
		"DockerContext":           {patch: ServicePatch{DockerContext: ptr.To("./web")}, want: "dockerContext only applies"},
		"Port":                    {patch: ServicePatch{Port: ptr.To(int32(1234))}, want: "no port setting"},
		"NotifyOnFail":            {patch: ServicePatch{NotifyOnFail: ptr.To("sometimes")}, want: "notifyOnFail must be one of"},
		"NotificationsToSend": {
			patch: ServicePatch{NotificationsToSend: ptr.To("sometimes")}, want: "notificationsToSend must be one of",
		},
		"PreviewNotificationsEnabled": {
			patch: ServicePatch{PreviewNotificationsEnabled: ptr.To("sometimes")}, want: "previewNotificationsEnabled must be one of",
		},
		"RenderSubdomainPolicy": {patch: ServicePatch{RenderSubdomainPolicy: ptr.To("sometimes")}, want: "renderSubdomainPolicy must be"},
		"IPAllowList": {
			patch: ServicePatch{IPAllowList: &[]core.IPAllowListEntry{{CIDRBlock: "not-a-range"}}}, want: "not a valid CIDR",
		},
		"MaintenanceMode": {
			patch: ServicePatch{MaintenanceMode: &MaintenanceModeView{Enabled: true, URI: "not a url"}}, want: "maintenanceMode.uri must be",
		},
		"Autoscaling": {
			patch: ServicePatch{Autoscaling: &SetAutoscalingRequest{MinInstances: 5, MaxInstances: 2, TargetCPUPercent: ptr.To(int32(70))}},
			want:  "minInstances must be",
		},
	}
	noBadValue := map[string]string{
		"MaintenanceBeforeFreeDowngrade": "it queues only for maintenance turned off with no page beside a move to Free: no value of it is refused, and the plan beside it is not paid",
		"PreDeployBeforeFreeDowngrade":   "it queues only for a cleared pre-deploy command beside a move to Free: no value of it is refused, and the plan beside it is not paid",
	}

	for _, row := range servicePatchTable {
		name := row.fields[0]
		tc, bad := badValues[name]
		reason, exempt := noBadValue[name]
		switch {
		case bad && exempt:
			t.Errorf("row %v has both a bad value and a reason it has none", row.fields)
			continue
		case !bad && !exempt:
			t.Errorf("row %v has no bad value here and no written reason it has none: add one, so a paid plan beside its refusal is pinned to answer the refusal before any gate (w22/160)", row.fields)
			continue
		case exempt:
			t.Logf("row %v: no bad value, because %s", row.fields, reason)
			continue
		}
		t.Run(name, func(t *testing.T) {
			p := tc.patch
			if p.Plan == nil {
				p.Plan = ptr.To("standard") // starter → standard: a paid change both gates judge
			}
			if !row.present(p) {
				t.Fatalf("the bad value does not queue row %v", row.fields)
			}
			for _, dryRun := range []bool{false, true} {
				svc, payment, billing, app := gateOrderPatch(t, tc.shape)
				var before appv1alpha1.App
				if err := svc.Client.Get(context.Background(), client.ObjectKeyFromObject(app), &before); err != nil {
					t.Fatal(err)
				}
				_, err := applyOrPreview(svc, dryRun, p)
				if core.ErrorStatus(err) != http.StatusBadRequest || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("dryRun=%v: a paid plan beside a bad %s = %v (status %d), want the field's own refusal naming %q",
						dryRun, name, err, core.ErrorStatus(err), tc.want)
				}
				if len(payment.calls) != 0 || len(billing.calls) != 0 {
					t.Fatalf("dryRun=%v: the bad %s consulted the payment gate %d times and the billing gate %d times, want neither",
						dryRun, name, len(payment.calls), len(billing.calls))
				}
				var after appv1alpha1.App
				if err := svc.Client.Get(context.Background(), client.ObjectKeyFromObject(app), &after); err != nil {
					t.Fatal(err)
				}
				if after.ResourceVersion != before.ResourceVersion {
					t.Fatalf("dryRun=%v: the refused patch wrote the App", dryRun)
				}
			}
		})
	}
}

// The cache row's own gate, dunning enforcement, waited for a later bad
// field the same way: a valid profile beside a bad health check path met the
// billing gate first (w22/160).
func TestPatchCacheProfileBesideABadFieldMeetsNoBillingGate(t *testing.T) {
	p := ServicePatch{CacheProfile: ptr.To(appv1alpha1.CacheProfileStatic), HealthCheckPath: ptr.To("healthz")}
	for _, dryRun := range []bool{false, true} {
		svc, payment, billing, _ := gateOrderPatch(t, nil)
		_, err := applyOrPreview(svc, dryRun, p)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "healthCheckPath") {
			t.Fatalf("dryRun=%v: a cache profile beside a bad healthCheckPath = %v, want the path's 400", dryRun, err)
		}
		if len(payment.calls) != 0 || len(billing.calls) != 0 {
			t.Fatalf("dryRun=%v: consulted the payment gate %d times and the billing gate %d times, want neither",
				dryRun, len(payment.calls), len(billing.calls))
		}
	}
}

// Moving the gates after the rows keeps them: a valid paid request still meets
// each gate it owes, once, on the real patch (whose apply pass does not judge
// them again) and on its dry-run.
func TestPatchValidPaidRequestMeetsEachGateOnce(t *testing.T) {
	plan := ServicePatch{Plan: ptr.To("standard"), HealthCheckPath: ptr.To("/healthz")}
	cache := ServicePatch{CacheProfile: ptr.To(appv1alpha1.CacheProfileStatic), HealthCheckPath: ptr.To("/healthz")}
	for _, tc := range []struct {
		name                 string
		patch                ServicePatch
		cardOnFile, enforced bool
		want                 error
		payment, billing     int // each gate's consults
	}{
		{"a plan change with no card on file", plan, false, true, core.ErrPaymentRequired, 1, 0},
		{"a plan change under enforcement", plan, true, true, core.ErrBillingEnforced, 1, 1},
		{"a cache profile under enforcement", cache, true, true, core.ErrBillingEnforced, 0, 1},
		// One billing consult for the plan, one for the cache profile.
		{"an allowed plan and cache profile", ServicePatch{Plan: plan.Plan, CacheProfile: cache.CacheProfile}, true, false, nil, 1, 2},
	} {
		for _, dryRun := range []bool{false, true} {
			svc, refusing, billing, _ := gateOrderPatch(t, nil)
			accepting := &acceptingPaymentGate{}
			if tc.cardOnFile {
				svc.Payment = accepting
			}
			if !tc.enforced {
				billing.enforced = ""
			}
			v, err := applyOrPreview(svc, dryRun, tc.patch)
			if !errors.Is(err, tc.want) {
				t.Fatalf("%s, dryRun=%v = %v, want %v", tc.name, dryRun, err, tc.want)
			}
			if err == nil && v.Plan != "standard" {
				t.Fatalf("%s, dryRun=%v answers plan %q, want standard", tc.name, dryRun, v.Plan)
			}
			// Only one of the two payment gates is wired.
			if payment := len(refusing.calls) + accepting.calls; payment != tc.payment || len(billing.calls) != tc.billing {
				t.Fatalf("%s, dryRun=%v consulted the payment gate %d times and the billing gate %d, want %d and %d",
					tc.name, dryRun, payment, len(billing.calls), tc.payment, tc.billing)
			}
		}
	}
}
