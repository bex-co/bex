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

package deploys

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// billingOrderGate refuses every mutation for the named workspace, standing
// in for a dunning lifecycle in the enforced/recovering state.
type billingOrderGate struct {
	enforced string
	calls    []string
}

func (g *billingOrderGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.calls = append(g.calls, workspaceID)
	if workspaceID == g.enforced {
		return core.ErrBillingEnforced
	}
	return nil
}

// A deploy request the service's own shape already refuses — a restart of a
// cron job, an unknown deployMode, a rebuild of a suspended service — is
// that refusal on its own merits, never masked by the dunning refusal:
// authorization ran first, so the pure validation answers before the billing
// gate, as an invalid scale increase does (apps #487). A request that would
// otherwise open a deploy still meets the gate.
func TestInvalidDeployRequestsMeetNoBillingGate(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T, app *appv1alpha1.App) (*Service, *billingOrderGate) {
		t.Helper()
		svc, _ := newService(newFakeStore(), app)
		gate := &billingOrderGate{enforced: "tea-acme"}
		svc.Billing = gate
		return svc, gate
	}

	t.Run("restart of a cron job", func(t *testing.T) {
		app := repoApp("nightly", "srv-1", "main")
		app.Spec.Type = appv1alpha1.TypeCronJob
		svc, gate := setup(t, app)

		_, err := svc.Restart(ctx, "nightly")
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "restart is not supported for cron jobs") {
			t.Fatalf("Restart cron job under enforcement = %v, want the 400 cron refusal, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("cron restart consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("trigger with an unknown deployMode", func(t *testing.T) {
		svc, gate := setup(t, repoApp("web", "srv-1", "main"))

		_, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "bogus"})
		if !errors.Is(err, errUnknownDeployMode) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Trigger with unknown deployMode under enforcement = %v, want the validation refusal, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid trigger consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("rebuild of a suspended service", func(t *testing.T) {
		app := repoApp("web", "srv-1", "main")
		app.Spec.Suspended = true
		svc, gate := setup(t, app)

		_, err := svc.Rebuild(ctx, "web")
		if !errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Rebuild suspended under enforcement = %v, want the suspended conflict, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid rebuild consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("rollback of a suspended service", func(t *testing.T) {
		app := repoApp("web", "srv-1", "main")
		app.Spec.Suspended = true
		svc, gate := setup(t, app)

		_, err := svc.Rollback(ctx, "web", "dep-1")
		if !errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Rollback suspended under enforcement = %v, want the suspended conflict, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid rollback consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("restart of a suspended service", func(t *testing.T) {
		app := repoApp("web", "srv-1", "main")
		app.Spec.Suspended = true
		svc, gate := setup(t, app)

		_, err := svc.Restart(ctx, "web")
		if !errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrBillingEnforced) || !strings.Contains(err.Error(), "is suspended") {
			t.Fatalf("Restart suspended under enforcement = %v, want the suspended conflict, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid restart consulted the billing gate: %v", gate.calls)
		}
	})

	valid := []struct {
		name string
		run  func(svc *Service) error
	}{
		{"restart", func(svc *Service) error { _, err := svc.Restart(context.Background(), "web"); return err }},
		{"trigger", func(svc *Service) error {
			_, err := svc.Trigger(context.Background(), "web", TriggerParams{})
			return err
		}},
		{"rebuild", func(svc *Service) error { _, err := svc.Rebuild(context.Background(), "web"); return err }},
		{"rollback", func(svc *Service) error { _, err := svc.Rollback(context.Background(), "web", "dep-1"); return err }},
	}
	for _, tc := range valid {
		t.Run("a valid "+tc.name+" still meets the gate", func(t *testing.T) {
			svc, gate := setup(t, repoApp("web", "srv-1", "main"))

			if err := tc.run(svc); !errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("valid %s under enforcement = %v, want BILLING_ENFORCED", tc.name, err)
			}
			if len(gate.calls) != 1 || gate.calls[0] != "tea-acme" {
				t.Fatalf("valid %s consulted the billing gate %v, want [tea-acme]", tc.name, gate.calls)
			}
		})
	}
}

// The deploy hook is a triggerFetched caller with its own billing gate, like
// Trigger: a hook naming a suspended service, a ref on a cron job, or an
// option-shaped ref is refused by validateTrigger — a pure read of the
// fetched App and the query params — on its own merits, in hook vocabulary,
// never masked by the billing refusal a valid hook meets. The token's
// resolution, account lock and service match still run first, exactly as
// triggerFetched's own ladder runs after them today.
func TestInvalidDeployHookMeetsNoBillingGate(t *testing.T) {
	setup := func(t *testing.T, app *appv1alpha1.App) (*Service, *billingOrderGate, string) {
		t.Helper()
		svc, _ := newService(newFakeStore(), app)
		gate := &billingOrderGate{enforced: "tea-acme"}
		svc.Billing = gate
		hook, err := svc.GetDeployHook(context.Background(), app.Name)
		if err != nil {
			t.Fatal(err)
		}
		return svc, gate, hook.URL
	}
	call := func(svc *Service, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		svc.DeployHookHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, target, nil))
		return rec
	}

	t.Run("suspended service", func(t *testing.T) {
		app := repoApp("web", "srv-1", "main")
		app.Spec.Suspended = true
		svc, gate, hookURL := setup(t, app)

		rec := call(svc, hookURL)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "is suspended") {
			t.Fatalf("hook on a suspended service under enforcement = %d %s, want the 409 suspended refusal, never the billing refusal", rec.Code, rec.Body.String())
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid hook consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("option-shaped ref", func(t *testing.T) {
		svc, gate, hookURL := setup(t, repoApp("web", "srv-1", "main"))

		rec := call(svc, hookURL+"&ref="+url.QueryEscape("--upload-pack=/bin/sh"))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "ref must be a git ref") {
			t.Fatalf("hook with an option-shaped ref under enforcement = %d %s, want the 400 ref refusal, never the billing refusal", rec.Code, rec.Body.String())
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid hook consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("ref on a cron job", func(t *testing.T) {
		app := repoApp("cron", "srv-2", "main")
		app.Spec.Type = appv1alpha1.TypeCronJob
		svc, gate, hookURL := setup(t, app)

		rec := call(svc, hookURL+"&ref=abc123")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "ref is not supported for cron_job") {
			t.Fatalf("hook ref on a cron job under enforcement = %d %s, want the 400 ref refusal, never the billing refusal", rec.Code, rec.Body.String())
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid hook consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("a valid hook still meets the gate exactly once", func(t *testing.T) {
		svc, gate, hookURL := setup(t, repoApp("web", "srv-1", "main"))

		rec := call(svc, hookURL)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), core.BillingEnforcedMessage) {
			t.Fatalf("valid hook under enforcement = %d %s, want the billing refusal", rec.Code, rec.Body.String())
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-acme" {
			t.Fatalf("valid hook consulted the billing gate %v, want [tea-acme]", gate.calls)
		}
	})
}

// TriggerBuild and the link-triggered build gate the carrier before
// triggerFetched re-judges validateTrigger on it: a suspended carrier, or a
// commit the source cannot build (an option-shaped ref), is that refusal on
// its own merits under enforcement, never the billing refusal. The
// lookup-bearing target resolution stays behind the gate with it.
func TestInvalidBuildSourceBuildMeetsNoBillingGate(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T, mutate func(*appv1alpha1.App)) (*Service, *billingOrderGate) {
		t.Helper()
		carrier := sampleBuildSource("bds-git", "https://github.com/acme/web")
		carrier.Labels[core.LabelTenant] = "tea-acme"
		if mutate != nil {
			mutate(carrier)
		}
		svc, _ := newService(newFakeStore(), carrier)
		gate := &billingOrderGate{enforced: "tea-acme"}
		svc.Billing = gate
		return svc, gate
	}

	t.Run("trigger build of a suspended carrier", func(t *testing.T) {
		svc, gate := setup(t, func(a *appv1alpha1.App) { a.Spec.Suspended = true })

		_, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{})
		if !errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrBillingEnforced) || !strings.Contains(err.Error(), "is suspended") {
			t.Fatalf("TriggerBuild suspended carrier under enforcement = %v, want the suspended conflict, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid TriggerBuild consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("trigger build of an option-shaped commit", func(t *testing.T) {
		svc, gate := setup(t, nil)

		_, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{CommitID: new("--upload-pack=touch /tmp/x")})
		if !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("TriggerBuild option-shaped commit under enforcement = %v, want the 400 refusal, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid TriggerBuild consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("linked build of a suspended carrier", func(t *testing.T) {
		svc, gate := setup(t, func(a *appv1alpha1.App) { a.Spec.Suspended = true })

		_, err := svc.buildLinked(ctx, "bds-git", nil)
		if !errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrBillingEnforced) || !strings.Contains(err.Error(), "is suspended") {
			t.Fatalf("buildLinked suspended carrier under enforcement = %v, want the suspended conflict, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid linked build consulted the billing gate: %v", gate.calls)
		}
	})

	// planOnOpenBuild plans a linked service's deploy onto the carrier's
	// still-running build: as its own comment says it needs what
	// buildLinked needs except the permission to build, so a suspended or
	// deleting carrier is refused on its own merits before the gate, and
	// plans nothing — where opening a new build would refuse it.
	setupOpen := func(t *testing.T, mutate func(*appv1alpha1.App), enforced string) (*Service, *billingOrderGate, store.Deploy, *fakeStore, *appv1alpha1.App) {
		t.Helper()
		carrier := sampleBuildSource("bds-git", "https://github.com/acme/web")
		carrier.Labels[core.LabelTenant] = "tea-acme"
		if mutate != nil {
			mutate(carrier)
		}
		target := sampleApp("tea-acme-auto", "srv-auto")
		target.Labels[core.LabelTenant] = "tea-acme"
		ds := newFakeStore()
		ds.mintIDs = true
		svc, _ := newService(ds, carrier, target)
		gate := &billingOrderGate{enforced: enforced}
		svc.Billing = gate
		open, err := ds.CreateDeploy(ctx, "bds-git", store.TriggerAPI, "", 1, store.CommitInfo{Hash: "c1"}, "")
		if err != nil {
			t.Fatalf("open build: %v", err)
		}
		return svc, gate, open, ds, target
	}
	targets := func(target *appv1alpha1.App) []linkTarget {
		return []linkTarget{{i: 0, app: target}}
	}

	t.Run("plan on an open build of a suspended carrier", func(t *testing.T) {
		svc, gate, open, _, target := setupOpen(t, func(a *appv1alpha1.App) { a.Spec.Suspended = true }, "tea-acme")

		_, err := svc.planOnOpenBuild(ctx, "bds-git", open, targets(target), make([]LinkedService, 1))
		if !errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrBillingEnforced) || !strings.Contains(err.Error(), "is suspended") {
			t.Fatalf("planOnOpenBuild suspended carrier under enforcement = %v, want the suspended conflict, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid plan on an open build consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("a suspended carrier plans nothing on its open build", func(t *testing.T) {
		svc, gate, open, ds, target := setupOpen(t, func(a *appv1alpha1.App) { a.Spec.Suspended = true }, "")
		out := make([]LinkedService, 1)

		_, err := svc.planOnOpenBuild(ctx, "bds-git", open, targets(target), out)
		if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "is suspended") {
			t.Fatalf("planOnOpenBuild suspended carrier = %v, want the suspended conflict", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid plan on an open build consulted the billing gate: %v", gate.calls)
		}
		if out[0].DeployID != "" || len(ds.byApp[appStoreID(target)]) != 0 {
			t.Fatalf("plan on a suspended carrier planned %+v (%d deploys), want nothing", out[0], len(ds.byApp[appStoreID(target)]))
		}
	})

	t.Run("plan on an open build of a deleting carrier", func(t *testing.T) {
		svc, gate, open, _, target := setupOpen(t, func(a *appv1alpha1.App) {
			a.SetFinalizers([]string{"bex-test"})
			a.SetDeletionTimestamp(&metav1.Time{Time: time.Unix(1, 0)})
		}, "tea-acme")

		_, err := svc.planOnOpenBuild(ctx, "bds-git", open, targets(target), make([]LinkedService, 1))
		if !errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("planOnOpenBuild deleting carrier under enforcement = %v, want the not-found refusal, never the billing refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid plan on an open build consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("a valid plan on an open build still meets the gate exactly once", func(t *testing.T) {
		svc, gate, open, _, target := setupOpen(t, nil, "tea-acme")

		_, err := svc.planOnOpenBuild(ctx, "bds-git", open, targets(target), make([]LinkedService, 1))
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("valid planOnOpenBuild under enforcement = %v, want BILLING_ENFORCED", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-acme" {
			t.Fatalf("valid planOnOpenBuild consulted the billing gate %v, want [tea-acme]", gate.calls)
		}
	})

	t.Run("a valid trigger build still meets the gate exactly once", func(t *testing.T) {
		svc, gate := setup(t, nil)
		svc.Commits = &fakeResolver{commit: store.CommitInfo{Hash: olderCommit}, ok: true}

		_, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{})
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("valid TriggerBuild under enforcement = %v, want BILLING_ENFORCED", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-acme" {
			t.Fatalf("valid TriggerBuild consulted the billing gate %v, want [tea-acme]", gate.calls)
		}
	})
}
