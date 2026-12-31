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

package agentsession

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// bindingStore is the real store with a workspace of its own, removed with
// the test.
func bindingStore(t *testing.T, name string) (*store.PGStore, store.Tenant) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	pg := store.NewPGStore(pool)
	tenant, err := pg.CreateTenant(ctx, name+"-"+time.Now().Format("150405.000000000"), store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(ctx, tenant.ID) })
	return pg, tenant
}

// w10/m561 against the real store: the `gh` mints resolve the binding chain
// live, so an automation edited to turn gh off refuses its running session's
// next mint naming the automation, a mandatory flag saved while a session
// that turned gh on runs refuses its next mint naming the workspace, and a
// child of a session with gh off is refused naming the session.
func TestPGMintFollowsLiveBindingEdits(t *testing.T) {
	ctx := context.Background()
	pg, tenant := bindingStore(t, "gh-bindings")

	running := func(t *testing.T, in store.AgentSession, sandbox string) store.AgentSession {
		t.Helper()
		in.WorkspaceID, in.Repo, in.InitialPrompt = tenant.ID, "octo/repo", "t"
		created, err := pg.CreateAgentSession(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if created, err = pg.SetAgentSessionLifecycle(ctx, created.ID, sandbox, "running", "running", false); err != nil {
			t.Fatal(err)
		}
		return created
	}
	minter := &Minter{
		GitHub: &fakeSessionGitHub{}, Sessions: pg, Environments: pg, Automations: pg,
		Connections: fakeConnections{row: store.GitConnection{WorkspaceID: tenant.ID, InstallationID: 42, AccountLogin: "octo"}},
	}
	mint := func(session store.AgentSession, sandbox string) error {
		_, err := minter.MintGitHubRead(ctx, MintRequest{SessionID: session.ID, Workspace: tenant.ID, Repository: "octo/repo",
			Branch: session.Branch, PodName: sandbox + "-0", PodUID: "uid-" + sandbox})
		return err
	}
	expectOff := func(t *testing.T, when string, err error, want GitHubCLILevel) {
		t.Helper()
		if level, ok := GitHubCLIOffLevel(err); !ok || level != want {
			t.Fatalf("%s: err=%v level=%q, want gh off at %q", when, err, level, want)
		}
	}

	// An automation's session: on, then refused once the automation is edited.
	automation, err := pg.CreateAgentAutomation(ctx, store.AgentAutomation{
		ID: ids.New(ids.AgentAutomation), WorkspaceID: tenant.ID, Name: "nightly", Enabled: true, CreatedBy: "alice",
		Triggers: json.RawMessage(`[{"type":"schedule","cron":"*/5 * * * *"}]`), Template: automationTemplate(nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	fired := running(t, store.AgentSession{AgentConfig: sessionConfig(nil), AutomationID: automation.ID}, "sbx-auto")
	if err := mint(fired, "sbx-auto"); err != nil {
		t.Fatalf("an automation's session with nothing bound: %v", err)
	}
	automation.Template = automationTemplate(off)
	if automation, err = pg.UpdateAgentAutomation(ctx, automation, automation.Version); err != nil {
		t.Fatal(err)
	}
	expectOff(t, "after the automation turned gh off", mint(fired, "sbx-auto"), GitHubCLIAutomation)
	// Its child follows the automation too.
	child := running(t, store.AgentSession{AgentConfig: sessionConfig(on), ParentSessionID: fired.ID}, "sbx-auto-child")
	expectOff(t, "the child of the automation's session", mint(child, "sbx-auto-child"), GitHubCLIAutomation)
	// Deleting the automation binds nothing: the automations default applies.
	if err := pg.DeleteAgentAutomation(ctx, automation.ID); err != nil {
		t.Fatal(err)
	}
	if err := mint(fired, "sbx-auto"); err != nil {
		t.Fatalf("after the automation was deleted: %v", err)
	}
	if _, err := pg.UpsertAgentEnvironment(ctx, tenant.ID, store.AgentEnvironmentPatch{SetAutomationsGitHubCLI: true, AutomationsGitHubCLI: off}); err != nil {
		t.Fatal(err)
	}
	expectOff(t, "the automations default's off", mint(fired, "sbx-auto"), GitHubCLIAutomationsDefault)

	// A session that turned gh on under a workspace off keeps it until the
	// off is made mandatory.
	pinned := running(t, store.AgentSession{AgentConfig: sessionConfig(on)}, "sbx-pinned")
	yes := true
	if _, err := pg.UpsertAgentEnvironment(ctx, tenant.ID, store.AgentEnvironmentPatch{GitHubCLIDisabled: &yes}); err != nil {
		t.Fatal(err)
	}
	if err := mint(pinned, "sbx-pinned"); err != nil {
		t.Fatalf("a session's on under a workspace off: %v", err)
	}
	if _, err := pg.UpsertAgentEnvironment(ctx, tenant.ID, store.AgentEnvironmentPatch{GitHubCLIMandatory: &yes}); err != nil {
		t.Fatal(err)
	}
	expectOff(t, "after the off was made mandatory", mint(pinned, "sbx-pinned"), GitHubCLIWorkspace)

	// A child of a session with gh off is refused naming the session.
	no := false
	if _, err := pg.UpsertAgentEnvironment(ctx, tenant.ID, store.AgentEnvironmentPatch{GitHubCLIDisabled: &no, GitHubCLIMandatory: &no}); err != nil {
		t.Fatal(err)
	}
	parent := running(t, store.AgentSession{AgentConfig: sessionConfig(off)}, "sbx-parent")
	kid := running(t, store.AgentSession{AgentConfig: sessionConfig(nil), ParentSessionID: parent.ID}, "sbx-kid")
	expectOff(t, "a child of a session with gh off", mint(kid, "sbx-kid"), GitHubCLISession)
	if err := mint(pinned, "sbx-pinned"); err != nil {
		t.Fatalf("with everything back on: %v", err)
	}
}

// w10/m599 against the real store: a session's own binding changed after
// create is what its next `gh` mint resolves. An off refuses the next mint
// naming the session level, and its child's; a child's own on stays refused
// under its root's off; inherit gives both `gh` back at the next mint.
func TestPGMintFollowsAChangedSessionBinding(t *testing.T) {
	ctx := context.Background()
	pg, tenant := bindingStore(t, "gh-session-change")

	running := func(t *testing.T, in store.AgentSession, sandbox string) store.AgentSession {
		t.Helper()
		in.WorkspaceID, in.Repo, in.InitialPrompt = tenant.ID, "octo/repo", "t"
		created, err := pg.CreateAgentSession(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if created, err = pg.SetAgentSessionLifecycle(ctx, created.ID, sandbox, "running", "running", false); err != nil {
			t.Fatal(err)
		}
		return created
	}
	minter := &Minter{
		GitHub: &fakeSessionGitHub{}, Sessions: pg, Environments: pg, Automations: pg,
		Connections: fakeConnections{row: store.GitConnection{WorkspaceID: tenant.ID, InstallationID: 42, AccountLogin: "octo"}},
	}
	mint := func(session store.AgentSession, sandbox string) error {
		_, err := minter.MintGitHubRead(ctx, MintRequest{SessionID: session.ID, Workspace: tenant.ID, Repository: "octo/repo",
			Branch: session.Branch, PodName: sandbox + "-0", PodUID: "uid-" + sandbox})
		return err
	}
	change := func(t *testing.T, session store.AgentSession, binding *bool) {
		t.Helper()
		if _, err := pg.SetAgentSessionGitHubCLI(ctx, session.ID, binding); err != nil {
			t.Fatal(err)
		}
	}
	expectOff := func(t *testing.T, when string, err error) {
		t.Helper()
		if level, ok := GitHubCLIOffLevel(err); !ok || level != GitHubCLISession {
			t.Fatalf("%s: err=%v level=%q, want gh off at the session", when, err, level)
		}
	}

	root := running(t, store.AgentSession{AgentConfig: sessionConfig(nil)}, "sbx-root")
	child := running(t, store.AgentSession{AgentConfig: sessionConfig(nil), ParentSessionID: root.ID}, "sbx-child")
	if err := mint(root, "sbx-root"); err != nil {
		t.Fatalf("a session with nothing bound: %v", err)
	}
	change(t, root, off)
	expectOff(t, "the root after an admin turned it off", mint(root, "sbx-root"))
	expectOff(t, "its child", mint(child, "sbx-child"))
	change(t, child, on)
	expectOff(t, "a child's own on under its root's off", mint(child, "sbx-child"))
	change(t, root, nil)
	if err := mint(root, "sbx-root"); err != nil {
		t.Fatalf("the root after an admin returned it to inherit: %v", err)
	}
	if err := mint(child, "sbx-child"); err != nil {
		t.Fatalf("its child after the root returned to inherit: %v", err)
	}
}

// Deleting a session leaves `gh` off for every child that had it off, however
// the workspace's setting changes later, and turns it off for none that had it
// under a workspace whose `gh` is on. It holds the store's reading of the
// chain to Resolve over every binding above and on the child.
func TestPGDeletingASessionKeepsItsChildrensGitHubCLIOff(t *testing.T) {
	ctx := context.Background()
	pg, tenant := bindingStore(t, "gh-delete")

	create := func(parentID, automationID string, binding *bool) string {
		t.Helper()
		row, err := pg.CreateAgentSession(ctx, store.AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "t",
			AgentConfig: sessionConfig(binding), ParentSessionID: parentID, AutomationID: automationID})
		if err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	level := func(id string, env store.AgentEnvironment) GitHubCLILevel {
		t.Helper()
		row, err := pg.GetAgentSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ResolveGitHubCLI(ctx, pg, pg, env, row)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	bindings := []*bool{nil, on, off}
	name := func(b *bool) string {
		if b == nil {
			return "inherit"
		}
		return map[bool]string{true: "on", false: "off"}[*b]
	}

	// "" is a tree a person started; the others one an automation did.
	automations := map[string]string{"none": ""}
	for _, binding := range bindings {
		row, err := pg.CreateAgentAutomation(ctx, store.AgentAutomation{
			ID: ids.New(ids.AgentAutomation), WorkspaceID: tenant.ID, Name: "gh-" + name(binding), Enabled: true, CreatedBy: "alice",
			Triggers: json.RawMessage(`[{"type":"schedule","cron":"*/5 * * * *"}]`), Template: automationTemplate(binding),
		})
		if err != nil {
			t.Fatal(err)
		}
		automations[name(binding)] = row.ID
	}
	// The bindings of the sessions above the children, root first; the last is
	// the session deleted.
	var above [][]*bool
	for _, a := range bindings {
		above = append(above, []*bool{a})
		for _, b := range bindings {
			above = append(above, []*bool{a, b})
			for _, c := range bindings {
				above = append(above, []*bool{a, b, c})
			}
		}
	}

	for _, automationsDefault := range bindings {
		if _, err := pg.UpsertAgentEnvironment(ctx, tenant.ID, store.AgentEnvironmentPatch{SetAutomationsGitHubCLI: true, AutomationsGitHubCLI: automationsDefault}); err != nil {
			t.Fatal(err)
		}
		environments := map[string]store.AgentEnvironment{
			"on":            {AutomationsGitHubCLI: automationsDefault},
			"off":           {AutomationsGitHubCLI: automationsDefault, GitHubCLIDisabled: true},
			"mandatory off": {AutomationsGitHubCLI: automationsDefault, GitHubCLIDisabled: true, GitHubCLIMandatory: true},
		}
		for automation, automationID := range automations {
			for _, chain := range above {
				// The longest chains once: they add only a second step up.
				if len(chain) == 3 && (automationID != "" || automationsDefault != nil) {
					continue
				}
				what := "automations default " + name(automationsDefault) + ", automation " + automation + ", above"
				parent := ""
				for i, binding := range chain {
					if i == 0 {
						parent = create("", automationID, binding)
					} else {
						parent = create(parent, "", binding)
					}
					what += " " + name(binding)
				}
				type key struct{ child, env string }
				children, before := map[string]string{}, map[key]GitHubCLILevel{}
				for _, own := range bindings {
					children[name(own)] = create(parent, "", own)
					for env, row := range environments {
						before[key{name(own), env}] = level(children[name(own)], row)
					}
				}
				if err := pg.DeleteAgentSession(ctx, parent); err != nil {
					t.Fatal(err)
				}
				for at, was := range before {
					got := level(children[at.child], environments[at.env])
					// An on from above, under a workspace off, goes with the
					// session that gave it: a delete never writes an on.
					wantOn := was == "" && (at.env == "on" || at.child == "on")
					if (got == "") != wantOn {
						t.Errorf("%s, child %s, workspace %s: gh off at %q before the delete and at %q after, want on=%t",
							what, at.child, at.env, was, got, wantOn)
					}
				}
			}
		}
	}
}

// A child keeps the off of the automation above its deleted parent while it
// works, after it finished and a message woke it, and for the sessions it then
// starts; the rest of its settings stay.
func TestPGAChildWokenAfterItsParentsDeleteKeepsGitHubCLIOff(t *testing.T) {
	ctx := context.Background()
	pg, tenant := bindingStore(t, "gh-woken")
	automation, err := pg.CreateAgentAutomation(ctx, store.AgentAutomation{
		ID: ids.New(ids.AgentAutomation), WorkspaceID: tenant.ID, Name: "nightly", Enabled: true, CreatedBy: "alice",
		Triggers: json.RawMessage(`[{"type":"schedule","cron":"*/5 * * * *"}]`), Template: automationTemplate(off),
	})
	if err != nil {
		t.Fatal(err)
	}
	create := func(in store.AgentSession) store.AgentSession {
		t.Helper()
		in.WorkspaceID, in.InitialPrompt, in.AgentConfig = tenant.ID, "t", sessionConfig(nil)
		row, err := pg.CreateAgentSession(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	expectOff := func(when, id string) {
		t.Helper()
		row, err := pg.GetAgentSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if level, err := ResolveGitHubCLI(ctx, pg, pg, store.AgentEnvironment{}, row); err != nil || level == "" {
			t.Fatalf("%s: gh off at %q / %v, want off", when, level, err)
		}
		var config struct{ Agent, Task string }
		if err := json.Unmarshal(row.AgentConfig, &config); err != nil || config.Agent != "claude" || config.Task != "t" {
			t.Fatalf("%s: agent config = %s / %v", when, row.AgentConfig, err)
		}
	}

	parent := create(store.AgentSession{AutomationID: automation.ID})
	child := create(store.AgentSession{ParentSessionID: parent.ID})
	expectOff("before the delete", child.ID)
	if _, _, err := pg.FinalizeAgentSession(ctx, parent.ID, parent.Turns, "completed", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := pg.DeleteAgentSession(ctx, parent.ID); err != nil {
		t.Fatal(err)
	}
	expectOff("while it works", child.ID)
	if _, _, err := pg.FinalizeAgentSession(ctx, child.ID, child.Turns, "completed", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.BeginAgentSessionTurn(ctx, child.ID, "go on", "redispatch", "redispatching", "redispatching", store.AgentAttachmentBinding{}, store.AgentTurnOutput{}, nil, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	expectOff("woken by a message", child.ID)
	expectOff("the session it starts", create(store.AgentSession{ParentSessionID: child.ID}).ID)
}
