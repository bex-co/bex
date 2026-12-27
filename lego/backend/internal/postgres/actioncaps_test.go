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

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
)

func actionByID(t *testing.T, acts []core.ActionDecision, id string) core.ActionDecision {
	t.Helper()
	for _, a := range acts {
		if a.Action == id {
			return a
		}
	}
	t.Fatalf("no %q action in %+v", id, acts)
	return core.ActionDecision{}
}

// operateOnlyDenier grants exactly can_view — the viewer shape.
type operateOnlyDenier struct{}

func (operateOnlyDenier) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation == core.RelCanView, nil
}

// TestActionCapabilities_ReadsProtectionOnce: every restricted row shares one
// protection read, and an Admin's protected suspend keeps the confirmation
// hint, which no verb asks for (w8/187).
func TestActionCapabilities_ReadsProtectionOnce(t *testing.T) {
	svc, _, prot := protectedPostgresService(databaseForProtection("dpg-locked", "locked", true))
	svc.Authz = allowAllRelations{}
	acts, err := svc.ActionCapabilities(ctxAsCaller(), "dpg-locked")
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if prot.calls != 1 {
		t.Errorf("projection read protection %d times, want once", prot.calls)
	}
	if got := actionByID(t, acts, core.ActionSuspend); got.Precondition != core.PrecondProtectedConfirmation {
		t.Errorf("an Admin's protected suspend = %+v, want the confirmation hint", got)
	}
}

// TestActionCapabilities_LeavesTheBearerAlone: clients poll the projection, so
// it does not introspect the bearer again as the credential verbs do.
func TestActionCapabilities_LeavesTheBearerAlone(t *testing.T) {
	svc, _, _ := protectedPostgresService(databaseForProtection("dpg-orders", "orders", false))
	asked := 0
	ctx := core.WithFreshBearerValidator(ctxAsCaller(), func(context.Context) error { asked++; return nil })
	acts, err := svc.ActionCapabilities(ctx, "dpg-orders")
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionManageCredentials); got.Outcome != core.DecisionAllowed || asked != 0 {
		t.Errorf("manage_credentials = %+v after %d introspections, want allowed after none", got, asked)
	}
}

// TestActionCapabilities_ViewerDeniedWithoutGuardReads: a viewer is denied
// every action without preconditions, and without the projection reading the
// protection store or asking the admin check (readiness detail on a forbidden
// action would leak). Restart is not a restricted verb, so a Developer keeps
// it on a protected database.
func TestActionCapabilities_ViewerDeniedWithoutGuardReads(t *testing.T) {
	svc, _, prot := protectedPostgresService(databaseForProtection("dpg-locked", "locked", true))
	svc.Base.Authz = operateOnlyDenier{}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "viewer-1", Method: "session"})
	acts, err := svc.ActionCapabilities(ctx, "dpg-locked")
	if err != nil {
		t.Fatalf("viewer ActionCapabilities: %v", err)
	}
	for _, id := range []string{core.ActionRestart, core.ActionSuspend, core.ActionResume} {
		a := actionByID(t, acts, id)
		if a.Outcome != core.DecisionDenied || a.Reason != core.ReasonInsufficientPermission || a.Precondition != "" {
			t.Errorf("viewer %s = %+v, want denied/insufficient_permission with no precondition", id, a)
		}
	}
	if prot.calls != 0 {
		t.Errorf("viewer projection read the protection store %d times — a denied caller must not pay or observe guard reads", prot.calls)
	}

	svc2, _, _ := protectedPostgresService(databaseForProtection("dpg-orders", "orders", true))
	svc2.Authz = denyWorkspaceManage{}
	acts2, err := svc2.ActionCapabilities(ctxAsCaller(), "dpg-orders")
	if err != nil {
		t.Fatalf("developer ActionCapabilities: %v", err)
	}
	if r := actionByID(t, acts2, core.ActionRestart); r.Outcome != core.DecisionAllowed || r.Precondition != "" {
		t.Errorf("a Developer's restart on a protected database = %+v, want allowed and ready", r)
	}
}

// TestActionCapabilities_SuspendResumeReadTheResourceState is w4/132, the
// Postgres half — the one the note read in code but did not drive live,
// judging the two datastore projections near-identical. "Identical in shape"
// is an argument, not an observation, so it is asserted here.
func TestActionCapabilities_SuspendResumeReadTheResourceState(t *testing.T) {
	running := databaseForProtection("dpg-scratch", "scratch", false)
	svc, _, _ := protectedPostgresService(running)
	acts, err := svc.ActionCapabilities(context.Background(), running.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities (running): %v", err)
	}
	if s := actionByID(t, acts, core.ActionSuspend); s.Precondition != "" {
		t.Errorf("running suspend precondition = %q, want none", s.Precondition)
	}
	if r := actionByID(t, acts, core.ActionResume); r.Precondition != core.PrecondNotSuspended {
		t.Errorf("running resume = %+v, want the not_suspended precondition", r)
	}
	if rs := actionByID(t, acts, core.ActionRestart); rs.Outcome != core.DecisionAllowed || rs.Precondition != "" {
		t.Errorf("running restart = %+v, want allowed with no precondition", rs)
	}

	asleep := databaseForProtection("dpg-asleep", "asleep", true)
	asleep.Spec.Suspended = true
	svc2, _, _ := protectedPostgresService(asleep)
	acts2, err := svc2.ActionCapabilities(context.Background(), asleep.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities (suspended): %v", err)
	}
	if s := actionByID(t, acts2, core.ActionSuspend); s.Precondition != core.PrecondSuspended {
		t.Errorf("suspended suspend = %+v, want the suspended precondition", s)
	}
	if r := actionByID(t, acts2, core.ActionResume); r.Precondition != "" {
		t.Errorf("suspended resume precondition = %q, want none", r.Precondition)
	}
	if rs := actionByID(t, acts2, core.ActionRestart); rs.Outcome != core.DecisionAllowed || rs.Precondition != core.PrecondSuspended {
		t.Errorf("suspended restart = %+v, want allowed with suspended precondition", rs)
	}
}

// TestActionCapabilities_BillingReads: the rows of a running database share one
// billing read, and a viewer pays none.
func TestActionCapabilities_BillingReads(t *testing.T) {
	for _, tc := range []struct {
		caller string
		authz  core.Checker
		want   int
	}{{"user-a", allowAllRelations{}, 1}, {"viewer-1", operateOnlyDenier{}, 0}} {
		db := databaseForProtection("dpg-run-bill", "run-bill", false)
		db.Labels[core.LabelTenant] = "tea-a"
		svc, _, _ := protectedPostgresService(db)
		svc.Workspace, svc.Authz = fakeWorkspace{tc.caller: "tea-a"}, tc.authz
		gate := &refusingBillingGate{}
		svc.Billing = gate
		if _, err := svc.ActionCapabilities(ctxAs(tc.caller), db.Name); err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		if len(gate.calls) != tc.want {
			t.Errorf("%s: %d billing reads, want %d", tc.caller, len(gate.calls), tc.want)
		}
	}
}

// TestActionCapabilities_MissingReadReplica: a replica the primary does not
// declare is not found, as every other replica-addressed read answers.
func TestActionCapabilities_MissingReadReplica(t *testing.T) {
	obj := databaseForProtection(id.New(id.Postgres), "orders", false)
	svc, _, _ := protectedPostgresService(obj)
	svc.Authz = allowAllRelations{}
	if _, err := svc.ActionCapabilities(ctxAsCaller(), core.ReadReplicaID(obj.Name, "missing")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("ActionCapabilities(missing replica) = %v, want ErrNotFound", err)
	}
}
