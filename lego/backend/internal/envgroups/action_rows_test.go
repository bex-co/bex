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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// Each env-group action's row says what its verb answers, as the service,
// deploy, Postgres and Key Value rows do (w27/m1143; the plan-gate rows of
// #628, #635, #640, #655 and #656 restored line by line). The verbs are the
// real ones: a save_only patch behind update_env_vars, a single-item write
// behind update_env_vars_deploy.

// envGroupCase is one group, its caller and its linked service.
type envGroupCase struct {
	svc *Service
	ctx context.Context
	gid string
}

var envGroupVerbs = map[string]func(envGroupCase) error{
	core.ActionViewEnvVars: func(c envGroupCase) error {
		_, err := c.svc.GetEnvGroupVar(c.ctx, c.gid, "K")
		return err
	},
	core.ActionUpdateEnvVars: func(c envGroupCase) error {
		_, err := c.svc.PatchEnvironment(c.ctx, c.gid, EnvironmentPatch{
			EnvVars:  []EnvVarPatch{{Key: "K", Value: "changed", ValueSet: true}},
			SaveMode: SaveModeOnly,
		})
		return err
	},
	core.ActionUpdateEnvVarsDeploy: func(c envGroupCase) error {
		_, err := c.svc.SetEnvGroupVar(c.ctx, c.gid, "K", "changed")
		return err
	},
	core.ActionDelete: func(c envGroupCase) error { return c.svc.DeleteEnvGroup(c.ctx, c.gid) },
}

type envGroupState struct {
	name      string
	scope     string // "" workspace group, prodEnv environment group
	link      bool
	linkMode  DeployMode
	protected bool
	authz     core.Checker
	protect   core.EnvironmentProtectionStore
}

func newEnvGroupCase(t *testing.T, st envGroupState) envGroupCase {
	t.Helper()
	web, staging := sampleApp("web"), sampleApp("staging")
	web.Labels[core.LabelEnvironment] = prodEnv
	staging.Labels[core.LabelEnvironment] = "env-staging"
	svc := newService(newFakeStore(), web, staging)
	svc.EnvironmentWorkspace = environmentResolver(prodEnv, "env-staging")
	seed := testCtx()
	req := CreateEnvGroupRequest{Name: "g", EnvironmentID: st.scope,
		EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}}}
	if st.link && st.linkMode != DeployModeNoDeploy {
		req.ServiceIDs = []string{"web"}
	}
	group, err := svc.CreateEnvGroup(seed, req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if st.link && st.linkMode == DeployModeNoDeploy {
		if _, err := svc.LinkService(seed, group.ID, "web", DeployModeNoDeploy); err != nil {
			t.Fatalf("link: %v", err)
		}
	}
	status := core.ProtectedStatusUnprotected
	if st.protected {
		status = core.ProtectedStatusProtected
	}
	if st.protect != nil {
		svc.Protection = st.protect
	} else {
		svc.Protection = protectionStatuses{prodEnv: status}
	}
	if st.authz != nil {
		svc.Authz = st.authz
	}
	return envGroupCase{svc: svc, ctx: testCtx(), gid: group.ID}
}

func TestEnvGroupActionRowsSayWhatTheVerbsDo(t *testing.T) {
	table := coretest.ActionTable[envGroupCase]{
		Rows:  func(c envGroupCase) ([]core.ActionDecision, error) { return c.svc.ActionCapabilities(c.ctx, c.gid) },
		Verbs: envGroupVerbs,
	}
	states := []envGroupState{
		{name: "unlinked, unprotected, Admin"},
		{name: "linked deploy, unprotected, Admin", link: true, linkMode: DeployModeDeployOnly},
		{name: "linked NO_DEPLOY, unprotected, Admin", link: true, linkMode: DeployModeNoDeploy},
		{name: "unlinked, own environment protected, Admin", scope: prodEnv, protected: true},
		{name: "own environment protected, for a Developer", scope: prodEnv, protected: true, authz: developer},
		{name: "workspace group linked to a protected service, for a Developer", link: true, linkMode: DeployModeDeployOnly, protected: true, authz: developer},
		{name: "unlinked, for a Viewer", authz: viewer{}},
		{name: "linked, for a Viewer", link: true, linkMode: DeployModeDeployOnly, authz: viewer{}},
		{name: "protection unreadable", link: true, linkMode: DeployModeDeployOnly, protect: failingProtection{}},
		{name: "own environment protection unreadable, Admin", scope: prodEnv, protect: failingProtection{}},
		{name: "linked protection unreadable, for a Developer", link: true, linkMode: DeployModeDeployOnly, protect: failingProtection{}, authz: developer},
	}
	for _, st := range states {
		st := st
		table.States = append(table.States, coretest.ActionState[envGroupCase]{
			Name: st.name, New: func(t *testing.T) envGroupCase { return newEnvGroupCase(t, st) },
		})
	}
	table.Run(t)
}
