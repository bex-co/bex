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

package agentsessions

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Scoped API keys cannot bypass workspace.settings.manage on admin-only
// githubCli bindings, UpdateSession, TakeOverAgentAutomation, or cross-owner
// automation management (w34-routine/069).
func TestGitHubCLIAndAutomationAdminVerbsEnforceKeyGrantsDirectly(t *testing.T) {
	const (
		ws               = "tea-a"
		adminUser        = "admin"
		otherMember      = "alice"
		keyAgentsOnly    = "key-agents-rw"
		keyWorkspaceOnly = "key-workspace-rw"
		keyBoth          = "key-agents-workspace-rw"
		keyAll           = "key-all"
	)

	svc, st, _ := adminAndMembers(t, &store.AgentEnvironment{NetworkTier: NetworkTierRegistries})
	autos := newFakeAutomations()
	svc.Automations = autos
	audit := &auditCapture{}
	svc.Audit = audit

	grants := &stubKeyGrants{
		grants: map[string]core.KeyGrant{
			keyAgentsOnly:    core.KeyGrantFromEntries([]string{"agents:read_write"}),
			keyWorkspaceOnly: core.KeyGrantFromEntries([]string{"workspaces:read_write"}),
			keyBoth:          core.KeyGrantFromEntries([]string{"agents:read_write", "workspaces:read_write"}),
			keyAll:           core.AllKeyGrant(),
		},
	}
	svc.KeyGrants = grants
	svc.KeyCreators = coretest.KeyCreators{
		keyAgentsOnly:    adminUser,
		keyWorkspaceOnly: adminUser,
		keyBoth:          adminUser,
		keyAll:           adminUser,
	}
	res := svc.Workspace.(resolver)
	for _, k := range []string{keyAgentsOnly, keyWorkspaceOnly, keyBoth, keyAll} {
		res.members[k] = ws
	}
	origAuthz := svc.Authz
	svc.Authz = authzFunc(func(ctx context.Context, subject, relation, object string) (bool, error) {
		switch strings.TrimPrefix(subject, "user:") {
		case keyAgentsOnly, keyWorkspaceOnly, keyBoth, keyAll:
			return origAuthz.Check(ctx, "user:"+adminUser, relation, object)
		}
		return origAuthz.Check(ctx, subject, relation, object)
	})

	triggers := []AutomationTrigger{{
		Type:     automationTriggerSchedule,
		Schedule: &AutomationSchedule{Frequency: "day", At: "09:00", Timezone: "UTC"},
	}}
	tplWithGH := func(gh *bool) *AutomationTemplate {
		tpl := validAutomationTemplate()
		tpl.AgentConfig.GitHubCLI = gh
		return tpl
	}
	disabled := false

	t.Run("Create refuses explicit githubCli without workspaces:read_write, allows omitted", func(t *testing.T) {
		ctx := apiKeyCaller(keyAgentsOnly)
		auditBefore := len(audit.events)
		for _, binding := range []bool{false, true} {
			_, err := svc.Create(ctx, CreateRequest{
				OwnerID:     ws,
				Repo:        str("bex-co/example"),
				AgentConfig: AgentConfig{Agent: "codex", Task: "t", GitHubCLI: ptr(binding)},
			})
			requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		}
		if len(st.rows) != 0 {
			t.Fatalf("refused Create created session rows: %+v", st.rows)
		}
		if len(audit.events) != auditBefore {
			t.Fatalf("refused Create wrote audit rows: %+v", audit.events[auditBefore:])
		}

		// Omitting githubCli continues to work with agents:read_write alone.
		created, err := svc.Create(ctx, CreateRequest{
			OwnerID:     ws,
			Repo:        str("bex-co/example"),
			AgentConfig: AgentConfig{Agent: "codex", Task: "t"},
		})
		if err != nil {
			t.Fatalf("Create with omitted githubCli failed: %v", err)
		}
		if created.AgentConfig.GitHubCLI != nil {
			t.Fatalf("omitted githubCli stored %v, want nil", *created.AgentConfig.GitHubCLI)
		}

		// Adding workspaces:read_write allows setting explicit githubCli.
		withGH, err := svc.Create(apiKeyCaller(keyBoth), CreateRequest{
			OwnerID:     ws,
			Repo:        str("bex-co/example"),
			AgentConfig: AgentConfig{Agent: "codex", Task: "t", GitHubCLI: ptr(false)},
		})
		if err != nil || withGH.AgentConfig.GitHubCLI == nil || *withGH.AgentConfig.GitHubCLI {
			t.Fatalf("Create with both grants = (%+v, %v), want githubCli=false", withGH, err)
		}
	})

	t.Run("UpdateSession requires both agents:read_write and workspaces:read_write", func(t *testing.T) {
		sess, err := svc.Create(caller(adminUser), CreateRequest{
			OwnerID:     ws,
			Repo:        str("bex-co/example"),
			AgentConfig: AgentConfig{Agent: "codex", Task: "t"},
		})
		if err != nil {
			t.Fatal(err)
		}
		auditBefore := len(audit.events)

		// agents:read_write-only is refused workspace.settings.manage even on a nonexistent session.
		_, err = svc.UpdateSession(apiKeyCaller(keyAgentsOnly), "ags-00000000000000000000", SessionUpdate{
			AgentConfig: &SessionConfigUpdate{GitHubCLI: ptr(false), GitHubCLISet: true},
		})
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)

		_, err = svc.UpdateSession(apiKeyCaller(keyAgentsOnly), sess.ID, SessionUpdate{
			AgentConfig: &SessionConfigUpdate{GitHubCLI: ptr(false), GitHubCLISet: true},
		})
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)

		// workspaces:read_write-only is refused agents.manage.
		_, err = svc.UpdateSession(apiKeyCaller(keyWorkspaceOnly), sess.ID, SessionUpdate{})
		requireDeniedActions(t, err, core.KeyAgentsManage)

		if len(audit.events) != auditBefore {
			t.Fatalf("grant-refused UpdateSession wrote audit rows: %+v", audit.events[auditBefore:])
		}

		// Both grants, All key, and human admin succeed.
		got, err := svc.UpdateSession(apiKeyCaller(keyBoth), sess.ID, SessionUpdate{
			AgentConfig: &SessionConfigUpdate{GitHubCLI: ptr(false), GitHubCLISet: true},
		})
		if err != nil || got.AgentConfig.GitHubCLI == nil || *got.AgentConfig.GitHubCLI {
			t.Fatalf("UpdateSession(both) = (%+v, %v), want githubCli=false", got, err)
		}
		got, err = svc.UpdateSession(apiKeyCaller(keyAll), sess.ID, SessionUpdate{
			AgentConfig: &SessionConfigUpdate{GitHubCLI: ptr(true), GitHubCLISet: true},
		})
		if err != nil || got.AgentConfig.GitHubCLI == nil || !*got.AgentConfig.GitHubCLI {
			t.Fatalf("UpdateSession(all) = (%+v, %v), want githubCli=true", got, err)
		}
		got, err = svc.UpdateSession(caller(adminUser), sess.ID, SessionUpdate{ResetGitHubCLI: true})
		if err != nil || got.AgentConfig.GitHubCLI != nil {
			t.Fatalf("UpdateSession(human admin) = (%+v, %v), want githubCli=nil", got, err)
		}
	})

	t.Run("CreateAgentAutomation and UpdateAgentAutomation gate githubCli changes on workspaces:read_write", func(t *testing.T) {
		ctxAgents := apiKeyCaller(keyAgentsOnly)
		ctxBoth := apiKeyCaller(keyBoth)

		// Create with explicit githubCli is refused for agents-only key.
		auditBefore := len(audit.events)
		for _, binding := range []bool{false, true} {
			name := "denied-gh"
			_, err := svc.CreateAgentAutomation(ctxAgents, ws, AgentAutomationInput{
				Name: &name, Enabled: &disabled, Triggers: triggers, Template: tplWithGH(ptr(binding)),
			})
			requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		}
		if len(audit.events) != auditBefore {
			t.Fatalf("refused CreateAgentAutomation wrote audit rows: %+v", audit.events[auditBefore:])
		}

		// Create omitting githubCli succeeds for agents-only key.
		name := "agent-plain"
		plain, err := svc.CreateAgentAutomation(ctxAgents, ws, AgentAutomationInput{
			Name: &name, Enabled: &disabled, Triggers: triggers, Template: tplWithGH(nil),
		})
		if err != nil || plain.Template.AgentConfig.GitHubCLI != nil {
			t.Fatalf("CreateAgentAutomation(nil gh) = (%+v, %v)", plain, err)
		}

		// Update changing nil -> false or nil -> true is refused for agents-only key.
		for _, binding := range []bool{false, true} {
			_, err := svc.UpdateAgentAutomation(ctxAgents, ws, plain.ID, AgentAutomationInput{
				Template: tplWithGH(ptr(binding)),
			})
			requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		}

		// Update preserving nil succeeds for agents-only key.
		renamed := "agent-plain-renamed"
		keptNil, err := svc.UpdateAgentAutomation(ctxAgents, ws, plain.ID, AgentAutomationInput{
			Name:     &renamed,
			Template: tplWithGH(nil),
		})
		if err != nil || keptNil.Name != renamed || keptNil.Template.AgentConfig.GitHubCLI != nil {
			t.Fatalf("UpdateAgentAutomation keeping nil = (%+v, %v)", keptNil, err)
		}

		// With workspaces:read_write, setting githubCli=false on update succeeds.
		setFalse, err := svc.UpdateAgentAutomation(ctxBoth, ws, plain.ID, AgentAutomationInput{
			Template: tplWithGH(ptr(false)),
		})
		if err != nil || setFalse.Template.AgentConfig.GitHubCLI == nil || *setFalse.Template.AgentConfig.GitHubCLI {
			t.Fatalf("UpdateAgentAutomation(both, false) = (%+v, %v)", setFalse, err)
		}

		// agents-only key can still update non-githubCli fields while keeping githubCli=false.
		keptFalseTpl := tplWithGH(ptr(false))
		keptFalseTpl.Task = "updated task keeping false"
		keptFalse, err := svc.UpdateAgentAutomation(ctxAgents, ws, plain.ID, AgentAutomationInput{
			Template: keptFalseTpl,
		})
		if err != nil || keptFalse.Template.Task != "updated task keeping false" || keptFalse.Template.AgentConfig.GitHubCLI == nil || *keptFalse.Template.AgentConfig.GitHubCLI {
			t.Fatalf("UpdateAgentAutomation(agents-only keeping false) = (%+v, %v)", keptFalse, err)
		}

		// agents-only key cannot flip false -> true or reset false -> nil.
		_, err = svc.UpdateAgentAutomation(ctxAgents, ws, plain.ID, AgentAutomationInput{
			Template: tplWithGH(ptr(true)),
		})
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		_, err = svc.UpdateAgentAutomation(ctxAgents, ws, plain.ID, AgentAutomationInput{
			Template: tplWithGH(nil),
		})
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)

		// Key with both grants can flip false -> true and back to nil.
		setTrue, err := svc.UpdateAgentAutomation(ctxBoth, ws, plain.ID, AgentAutomationInput{
			Template: tplWithGH(ptr(true)),
		})
		if err != nil || setTrue.Template.AgentConfig.GitHubCLI == nil || !*setTrue.Template.AgentConfig.GitHubCLI {
			t.Fatalf("UpdateAgentAutomation(both, true) = (%+v, %v)", setTrue, err)
		}
		resetNil, err := svc.UpdateAgentAutomation(ctxBoth, ws, plain.ID, AgentAutomationInput{
			Template: tplWithGH(nil),
		})
		if err != nil || resetNil.Template.AgentConfig.GitHubCLI != nil {
			t.Fatalf("UpdateAgentAutomation(both, nil) = (%+v, %v)", resetNil, err)
		}
	})

	t.Run("TakeOverAgentAutomation requires both grants; cross-owner pause/resume/delete requires workspaces:read_write", func(t *testing.T) {
		aliceName := "alice-auto"
		aliceAuto, err := svc.CreateAgentAutomation(caller(otherMember), ws, AgentAutomationInput{
			Name: &aliceName, Enabled: &disabled, Triggers: triggers, Template: tplWithGH(nil),
		})
		if err != nil {
			t.Fatal(err)
		}
		adminName := "admin-own-auto"
		adminAuto, err := svc.CreateAgentAutomation(caller(adminUser), ws, AgentAutomationInput{
			Name: &adminName, Enabled: &disabled, Triggers: triggers, Template: tplWithGH(nil),
		})
		if err != nil {
			t.Fatal(err)
		}

		// TakeOverAgentAutomation refuses agents-only (workspace.settings.manage) and workspace-only (agents.manage).
		auditBefore := len(audit.events)
		_, err = svc.TakeOverAgentAutomation(apiKeyCaller(keyAgentsOnly), ws, aliceAuto.ID)
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		_, err = svc.TakeOverAgentAutomation(apiKeyCaller(keyWorkspaceOnly), ws, aliceAuto.ID)
		requireDeniedActions(t, err, core.KeyAgentsManage)
		if len(audit.events) != auditBefore {
			t.Fatalf("grant-refused TakeOverAgentAutomation wrote audit rows: %+v", audit.events[auditBefore:])
		}

		// agents-only key can manage its creator's OWN automation (pause/resume/delete).
		if _, err := svc.PauseAgentAutomation(apiKeyCaller(keyAgentsOnly), ws, adminAuto.ID); err != nil {
			t.Fatalf("agents-only pause own automation: %v", err)
		}
		if _, err := svc.ResumeAgentAutomation(apiKeyCaller(keyAgentsOnly), ws, adminAuto.ID); err != nil {
			t.Fatalf("agents-only resume own automation: %v", err)
		}
		if err := svc.DeleteAgentAutomation(apiKeyCaller(keyAgentsOnly), ws, adminAuto.ID); err != nil {
			t.Fatalf("agents-only delete own automation: %v", err)
		}

		// agents-only key CANNOT exercise admin cross-owner override on alice's automation.
		_, err = svc.PauseAgentAutomation(apiKeyCaller(keyAgentsOnly), ws, aliceAuto.ID)
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		_, err = svc.ResumeAgentAutomation(apiKeyCaller(keyAgentsOnly), ws, aliceAuto.ID)
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		_, err = svc.RunAgentAutomationNow(apiKeyCaller(keyAgentsOnly), ws, aliceAuto.ID)
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		err = svc.DeleteAgentAutomation(apiKeyCaller(keyAgentsOnly), ws, aliceAuto.ID)
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)

		// Key with both grants succeeds on cross-owner pause/resume, take-over, and delete.
		if _, err := svc.PauseAgentAutomation(apiKeyCaller(keyBoth), ws, aliceAuto.ID); err != nil {
			t.Fatalf("both-grants cross-owner pause: %v", err)
		}
		if _, err := svc.ResumeAgentAutomation(apiKeyCaller(keyBoth), ws, aliceAuto.ID); err != nil {
			t.Fatalf("both-grants cross-owner resume: %v", err)
		}
		taken, err := svc.TakeOverAgentAutomation(apiKeyCaller(keyBoth), ws, aliceAuto.ID)
		if err != nil || taken.CreatedBy != adminUser {
			t.Fatalf("both-grants TakeOverAgentAutomation = (%+v, %v), want createdBy=%s", taken, err, adminUser)
		}
		if err := svc.DeleteAgentAutomation(apiKeyCaller(keyBoth), ws, aliceAuto.ID); err != nil {
			t.Fatalf("both-grants delete: %v", err)
		}
	})

	t.Run("grant-store outage fails closed on every check", func(t *testing.T) {
		otherName := "outage-other-auto"
		otherAuto, err := svc.CreateAgentAutomation(caller(otherMember), ws, AgentAutomationInput{
			Name: &otherName, Enabled: &disabled, Triggers: triggers, Template: tplWithGH(nil),
		})
		if err != nil {
			t.Fatal(err)
		}
		grants.err = errors.New("grant store down")
		defer func() { grants.err = nil }()

		if _, err := svc.Create(apiKeyCaller(keyBoth), CreateRequest{
			OwnerID: ws, Repo: str("bex-co/example"), AgentConfig: AgentConfig{Agent: "codex", Task: "t", GitHubCLI: ptr(false)},
		}); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("Create outage err = %v, want ErrAuthzUnavailable", err)
		}
		if _, err := svc.UpdateSession(apiKeyCaller(keyBoth), "ags-00000000000000000000", SessionUpdate{}); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("UpdateSession outage err = %v, want ErrAuthzUnavailable", err)
		}
		name := "outage-create"
		if _, err := svc.CreateAgentAutomation(apiKeyCaller(keyBoth), ws, AgentAutomationInput{
			Name: &name, Enabled: &disabled, Triggers: triggers, Template: tplWithGH(ptr(false)),
		}); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("CreateAgentAutomation outage err = %v, want ErrAuthzUnavailable", err)
		}
		if _, err := svc.TakeOverAgentAutomation(apiKeyCaller(keyBoth), ws, otherAuto.ID); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("TakeOverAgentAutomation outage err = %v, want ErrAuthzUnavailable", err)
		}
		if _, err := svc.PauseAgentAutomation(apiKeyCaller(keyBoth), ws, otherAuto.ID); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("PauseAgentAutomation cross-owner outage err = %v, want ErrAuthzUnavailable", err)
		}
	})
}
