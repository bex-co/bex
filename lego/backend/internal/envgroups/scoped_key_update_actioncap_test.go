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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// TestEnvGroupUpdateActionCapSplitMirrorsRollGrant (#665 redo): the shared
// update_env_vars row gates the save_only editor save and the NO_DEPLOY
// link/unlink controls, which need no deploys.run, so it must not carry that
// grant. The always-rolling writes (authorizeItemWrite's single-item and
// replace-all verbs) read their own update_env_vars_deploy row, which does;
// a deploying PatchEnvironment asks for deploys.run with or without a link,
// so it is not that row's. Every cell runs the real verbs: a
// key with env_groups:read_write + env_group_values:read_write and no
// deploys_run:run saves only and writes an unlinked group, but its
// single-item write and deploying patch on a linked group are refused.
func TestEnvGroupUpdateActionCapSplitMirrorsRollGrant(t *testing.T) {
	svc := newService(newFakeStore(), sampleApp("web"))
	seedCtx := testCtx()
	linked, err := svc.CreateEnvGroup(seedCtx, CreateEnvGroupRequest{
		Name:    "linked",
		EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}},
	})
	if err != nil {
		t.Fatalf("seed linked group: %v", err)
	}
	if _, err := svc.LinkService(seedCtx, linked.ID, "web", DeployModeNoDeploy); err != nil {
		t.Fatalf("seed link: %v", err)
	}
	unlinked, err := svc.CreateEnvGroup(seedCtx, CreateEnvGroupRequest{
		Name:    "unlinked",
		EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}},
	})
	if err != nil {
		t.Fatalf("seed unlinked group: %v", err)
	}
	svc.KeyGrants = coretest.KeyGrants{
		"key-no-deploy": core.KeyGrantFromEntries([]string{"env_groups:read_write", "env_group_values:read_write"}),
	}
	keyCtx := core.WithIdentity(testCtx(), core.Identity{Subject: "key-no-deploy", ClientID: "key-no-deploy", Method: core.MethodOAuth2})
	wantDeploy := []string{string(core.KeyDeploysRun)}

	row := func(t *testing.T, gid, action string) core.ActionDecision {
		t.Helper()
		acts, err := svc.ActionCapabilities(keyCtx, gid)
		if err != nil {
			t.Fatalf("ActionCapabilities(%s): %v", gid, err)
		}
		for _, a := range acts {
			if a.Action == action {
				return a
			}
		}
		t.Fatalf("no %s row in %+v", action, acts)
		return core.ActionDecision{}
	}

	// Linked group: the shared row allows (save_only works), its own row
	// denies, and the always-rolling verbs refuse naming deploys.run only.
	if got := row(t, linked.ID, core.ActionUpdateEnvVars); got.Outcome != core.DecisionAllowed {
		t.Errorf("linked update_env_vars = %+v, want allowed (save_only needs no deploys.run)", got)
	}
	if got := row(t, linked.ID, core.ActionUpdateEnvVarsDeploy); got.Outcome != core.DecisionDenied || got.Reason != core.ReasonInsufficientPermission {
		t.Errorf("linked update_env_vars_deploy = %+v, want denied/insufficient_permission", got)
	}
	if _, err := svc.SetEnvGroupVar(keyCtx, linked.ID, "K", "changed"); !slices.Equal(missingGrantActions(t, err), wantDeploy) {
		t.Errorf("linked SetEnvGroupVar missing = %v, want %v", err, wantDeploy)
	}
	if _, err := svc.PatchEnvironment(keyCtx, linked.ID, EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "K", Value: "changed", ValueSet: true}}, SaveMode: SaveModeDeploy,
	}); !slices.Equal(missingGrantActions(t, err), wantDeploy) {
		t.Errorf("linked PatchEnvironment(deploy) missing = %v, want %v", err, wantDeploy)
	}
	if _, err := svc.PatchEnvironment(keyCtx, linked.ID, EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "K", Value: "saved", ValueSet: true}}, SaveMode: SaveModeOnly,
	}); err != nil {
		t.Errorf("linked PatchEnvironment(save_only) = %v, want saved (no deploys.run needed)", err)
	}

	// Unlinked group: nothing rolls, so both rows allow and the single-item
	// write succeeds on env_group_values alone.
	if got := row(t, unlinked.ID, core.ActionUpdateEnvVarsDeploy); got.Outcome != core.DecisionAllowed {
		t.Errorf("unlinked update_env_vars_deploy = %+v, want allowed", got)
	}
	if _, err := svc.SetEnvGroupVar(keyCtx, unlinked.ID, "K", "changed"); err != nil {
		t.Errorf("unlinked SetEnvGroupVar = %v, want allowed", err)
	}
}

// A link that lands after an API key's write passed its check, and before the
// write has the group's lock, makes it a write that rolls a service: a key
// without deploys_run is refused, but for a save that rolls nothing.
func TestAKeysWriteIsJudgedOnTheLinksUnderTheLock(t *testing.T) {
	for _, verb := range contentWrites {
		if verb.name == "save and deploy the editor's draft" {
			continue // refused before it reads the group
		}
		t.Run(verb.name, func(t *testing.T) {
			svc, group := protectedGroup(t, "", false, nil)
			if _, err := svc.UnlinkService(testCtx(), group.ID, "web", ""); err != nil {
				t.Fatal(err)
			}
			svc.KeyGrants = coretest.KeyGrants{
				"key-no-deploy": core.KeyGrantFromEntries([]string{"env_groups:read_write", "env_group_values:read_write"}),
			}
			groups := svc.Groups
			svc.Groups = &beforeContentLockStore{GroupStore: groups, before: func() {
				svc.Groups = groups
				if _, err := svc.LinkService(testCtx(), group.ID, "web", ""); err != nil {
					t.Fatal(err)
				}
			}}
			keyCtx := core.WithIdentity(testCtx(), core.Identity{Subject: "key-no-deploy", ClientID: "key-no-deploy", Method: core.MethodOAuth2})
			err := verb.run(svc, keyCtx, group.ID)
			if verb.name == "save the editor's draft" {
				if err != nil {
					t.Fatalf("a save that rolls nothing = %v", err)
				}
				return
			}
			if got := missingGrantActions(t, err); !slices.Equal(got, []string{string(core.KeyDeploysRun)}) {
				t.Fatalf("missing = %v (%v), want deploys.run", got, err)
			}
			wantContentsUnchanged(t, svc, group.ID)
		})
	}
}
