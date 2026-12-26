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

package envgroups

import (
	"context"
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestEnvGroupUpdateActionMirrorsRollGrant pins the update_env_vars row
// against the real content-write verb: SetEnvGroupVar (like every
// authorizeItemWrite verb) requires deploys.run when the group links a
// service, because the write rolls it. A scoped key holding only
// env_groups:read_write therefore meets deploys.run at the verb on a
// linked group — the projection must say so before the click, as the
// delete row already does for DeleteEnvGroup. On an unlinked group the
// same key writes with env_groups:read_write alone, and the row stays
// allowed there.
func TestEnvGroupUpdateActionMirrorsRollGrant(t *testing.T) {
	svcID := ids.New(ids.Service)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      svcID,
			Namespace: "default",
			UID:       types.UID("uid-" + svcID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-test",
				core.LabelAppID:       svcID,
				core.LabelServiceName: "web",
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, Repo: "https://github.com/acme/web", AutoDeploy: true,
		},
	}

	st := newFakeStore()
	svc := newService(st, app)
	svc.Workspace = coretest.Members{
		"tester":          {"tea-test"},
		"key-evg-only":    {"tea-test"},
		"key-evg-vals":    {"tea-test"},
		"key-evg-valsrun": {"tea-test"},
	}
	svc.KeyGrants = coretest.KeyGrants{
		"key-evg-only":    core.KeyGrantFromEntries([]string{"env_groups:read_write"}),
		"key-evg-vals":    core.KeyGrantFromEntries([]string{"env_groups:read_write", "env_group_values:read_write"}),
		"key-evg-valsrun": core.KeyGrantFromEntries([]string{"env_groups:read_write", "env_group_values:read_write", "deploys_run:run"}),
	}

	seedCtx := testCtx()
	seedGroup := func(name, link string) string {
		t.Helper()
		g, err := svc.CreateEnvGroup(seedCtx, CreateEnvGroupRequest{
			Name:    name,
			EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}},
		})
		if err != nil {
			t.Fatalf("seed group %s: %v", name, err)
		}
		if link != "" {
			if _, err := svc.LinkService(seedCtx, g.ID, link, DeployModeNoDeploy); err != nil {
				t.Fatalf("seed link %s -> %s: %v", g.ID, link, err)
			}
		}
		return g.ID
	}
	gLinked := seedGroup("eg-linked", svcID)
	gUnlinked := seedGroup("eg-unlinked", "")

	keyCtx := func(id string) context.Context {
		return core.WithIdentity(testCtx(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}

	// The real verb: linked group refuses the key without deploys.run,
	// naming only that missing grant.
	if _, err := svc.SetEnvGroupVar(keyCtx("key-evg-vals"), gLinked, "K2", "v2"); !slices.Equal(missingGrantActions(t, err), []string{"deploys.run"}) {
		t.Errorf("SetEnvGroupVar linked missing = %v (err %v), want [deploys.run]", missingGrantActions(t, err), err)
	}
	// Unlinked group: the same key writes.
	if _, err := svc.SetEnvGroupVar(keyCtx("key-evg-vals"), gUnlinked, "K2", "v2"); err != nil {
		t.Errorf("SetEnvGroupVar unlinked: %v", err)
	}

	assertUpdateCap := func(keyID, gid string, wantAllowed bool) {
		t.Helper()
		decs, err := svc.ActionCapabilities(keyCtx(keyID), gid)
		if err != nil {
			t.Fatalf("ActionCapabilities(%s, %s): %v", keyID, gid, err)
		}
		for _, d := range decs {
			if d.Action != core.ActionUpdateEnvVars {
				continue
			}
			if wantAllowed && d.Outcome != core.DecisionAllowed {
				t.Errorf("ActionCapabilities(%s, %s) update_env_vars = %+v, want allowed", keyID, gid, d)
			}
			if !wantAllowed && (d.Outcome != core.DecisionDenied || d.Reason != core.ReasonInsufficientPermission) {
				t.Errorf("ActionCapabilities(%s, %s) update_env_vars = %+v, want denied/insufficient_permission", keyID, gid, d)
			}
			return
		}
		t.Fatalf("ActionCapabilities(%s, %s) missing update_env_vars action", keyID, gid)
	}

	assertUpdateCap("key-evg-vals", gLinked, false)
	assertUpdateCap("key-evg-valsrun", gLinked, true)
	assertUpdateCap("key-evg-vals", gUnlinked, true)
}
