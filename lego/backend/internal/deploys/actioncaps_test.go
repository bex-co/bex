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
	"reflect"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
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

// TestActionCapabilities_BeforeTheFirstDeploy: with no deploy there is nothing
// to cancel and nothing to roll back to, and no verb to compare that with.
func TestActionCapabilities_BeforeTheFirstDeploy(t *testing.T) {
	svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
	acts, err := svc.ActionCapabilities(context.Background(), "web")
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if c := actionByID(t, acts, core.ActionCancelDeploy); c.Precondition != core.PrecondNoActiveDeploy {
		t.Errorf("cancel = %+v, want no_active_deploy", c)
	}
	if r := actionByID(t, acts, core.ActionRollback); r.Precondition != core.PrecondNoEligibleRollbackTarget {
		t.Errorf("rollback = %+v, want no_eligible_rollback_target", r)
	}
}

// roleRelations answers a check with whether the role holds the relation, as
// ADR012's matrix grants it.
type roleRelations map[string]bool

func (r roleRelations) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return r[relation], nil
}

// TestActionCapabilities_RollbackPerRoleAgreesWithTheVerb (w9/m622): Render's
// role table gives "Trigger rollbacks" to an Admin, a Developer and a
// Contributor and denies it a Viewer and a Billing member. For each role the
// projection's rollback decision is the verb's own answer, a refused rollback
// writes nothing, and the deploy decision answers alike. Before w9/m622 both
// read can_create, so a Contributor was shown no Rollback and refused it.
func TestActionCapabilities_RollbackPerRoleAgreesWithTheVerb(t *testing.T) {
	roles := []struct {
		name string
		rels []string
		may  bool
	}{
		{"developer", []string{core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs, core.RelCanOperate, core.RelCanCreate}, true},
		{"contributor", []string{core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs, core.RelCanOperate}, true},
		{"viewer", []string{core.RelCanView, core.RelCanViewActivity}, false},
		{"billing", []string{core.RelCanView, core.RelCanViewBilling}, false},
	}
	for _, role := range roles {
		t.Run(role.name, func(t *testing.T) {
			ds := newFakeStore()
			now := fixedNow()
			ds.byApp["srv-1"] = []store.Deploy{{
				ID: "dep-prior", AppID: "srv-1", Status: store.DeployDeactivated, ResolvedImage: "web@sha256:" + strings.Repeat("a", 64),
				Generation: 1, CreatedAt: now, UpdatedAt: now, FinishedAt: &now,
			}}
			svc, cl := newService(ds, sampleApp("web", "srv-1"))
			recordLiveReleases(t, svc)
			grants := roleRelations{}
			for _, rel := range role.rels {
				grants[rel] = true
			}
			svc.Base.Authz = grants
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: role.name, Method: "session"})
			before := getApp(t, cl, "web").Spec

			acts, err := svc.ActionCapabilities(ctx, "web")
			if err != nil {
				t.Fatalf("ActionCapabilities: %v", err)
			}
			for _, action := range []string{core.ActionDeploy, core.ActionRollback} {
				got := actionByID(t, acts, action)
				if allowed := got.Outcome == core.DecisionAllowed; allowed != role.may || (allowed && got.Precondition != "") {
					t.Errorf("%s's %s = %+v, want allowed=%t and ready", role.name, action, got, role.may)
				}
			}

			_, err = svc.Rollback(ctx, "web", "dep-prior")
			if role.may {
				if err != nil {
					t.Fatalf("%s's rollback = %v, want accepted", role.name, err)
				}
				return
			}
			if !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("%s's rollback = %v, want ErrForbidden", role.name, err)
			}
			if _, err := svc.Trigger(ctx, "web", TriggerParams{ImageURL: "web:v2"}); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("%s's deploy of another tag = %v, want ErrForbidden", role.name, err)
			}
			if len(ds.byApp["srv-1"]) != 1 {
				t.Errorf("a refused rollback or deploy opened a deploy: %+v", ds.byApp["srv-1"])
			}
			if after := getApp(t, cl, "web").Spec; !reflect.DeepEqual(after, before) {
				t.Errorf("a refused rollback or deploy changed the service:\n  before %+v\n  after  %+v", before, after)
			}
		})
	}
}
