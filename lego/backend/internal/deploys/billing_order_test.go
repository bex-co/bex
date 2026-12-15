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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
