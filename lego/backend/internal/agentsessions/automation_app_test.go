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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// appCaller is subject acting through the OAuth app clientID.
func appCaller(subject, clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject, Method: core.MethodOAuth2, Human: true, ClientID: clientID,
		CanonicalScopes: core.ScopeCloudAgents, CloudAgentsToolset: true,
	})
}

// adminAppCaller is appCaller with bex.write, which a workspace-admin verb
// needs beside the admin's role.
func adminAppCaller(subject, clientID string) context.Context {
	ctx := appCaller(subject, clientID)
	id, _ := core.IdentityFrom(ctx)
	id.CanonicalScopes += " " + core.ScopeWrite
	return core.WithIdentity(ctx, id)
}

func wantApp(t *testing.T, step string, got *store.AutomationApp, subject, clientID string) {
	t.Helper()
	if clientID == "" {
		if got != nil {
			t.Fatalf("%s: recorded app = %+v, want none", step, got)
		}
		return
	}
	if got == nil || got.Subject != subject || got.ClientID != clientID || !got.AuthorizedAt.Equal(automationTestNow) {
		t.Fatalf("%s: recorded app = %+v, want %s for %s at %s", step, got, clientID, subject, automationTestNow)
	}
}

// Each write that changes what runs records the app it came through, under the
// member who consented to it, and a person's own write clears the record.
func TestAutomationRecordsTheAppThatSetItUp(t *testing.T) {
	st := newFakeAutomations()
	svc, _ := automationTestService("tea-a", st)
	const app, bexCLI = "app-one", "bex-cli"
	svc.PlatformClients = coretest.PlatformClients{bexCLI: true}
	ctx := context.Background()
	stored := func(id string) *store.AutomationApp {
		t.Helper()
		row, err := st.GetAgentAutomation(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return row.App
	}
	rename := func(ctx context.Context, id, name string) {
		t.Helper()
		if _, err := svc.UpdateAgentAutomation(ctx, "tea-a", id, AgentAutomationInput{Name: &name}); err != nil {
			t.Fatal(err)
		}
	}
	resume := func(who context.Context, id string) {
		t.Helper()
		if _, err := st.SetAgentAutomationPaused(ctx, id, true, AutomationPausedAppDisconnected); err != nil {
			t.Fatal(err)
		}
		if a, err := svc.ResumeAgentAutomation(who, "tea-a", id); err != nil || !a.Enabled || a.PausedReason != "" {
			t.Fatalf("resume = %+v, %v", a, err)
		}
	}

	created, err := svc.CreateAgentAutomation(appCaller("dev", app), "tea-a", automationInput("nightly"))
	if err != nil {
		t.Fatal(err)
	}
	wantApp(t, "create through an app", stored(created.ID), "dev", app)
	rename(caller("dev"), created.ID, "by-hand")
	wantApp(t, "a person's edit", stored(created.ID), "", "")
	rename(appCaller("dev", app), created.ID, "by-app")
	wantApp(t, "edit through an app", stored(created.ID), "dev", app)
	rename(appCaller("dev", app), created.ID, "by-app")
	wantApp(t, "an edit that changes nothing", stored(created.ID), "dev", app)
	rename(appCaller("dev", bexCLI), created.ID, "by-cli")
	wantApp(t, "edit through the bex CLI", stored(created.ID), "", "")

	// An admin's app may resume another member's automation: the consent that
	// counts is the admin's.
	resume(adminAppCaller("admin", app), created.ID)
	wantApp(t, "an admin's app resumes", stored(created.ID), "admin", app)
	resume(caller("dev"), created.ID)
	wantApp(t, "a person resumes", stored(created.ID), "", "")

	// A take-over, with and without the resume it carries.
	if _, err := svc.TakeOverAgentAutomation(adminAppCaller("admin", app), "tea-a", created.ID); err != nil {
		t.Fatal(err)
	}
	wantApp(t, "take-over through an app", stored(created.ID), "admin", app)
	if _, err := st.SetAgentAutomationPaused(ctx, created.ID, true, AutomationPausedCreatorLostAccess); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.TakeOverAgentAutomation(caller("admin"), "tea-a", created.ID); err != nil {
		t.Fatal(err)
	}
	wantApp(t, "a person takes over", stored(created.ID), "", "")
}

// An admin's token that holds only bex.cloud_agents runs automations as any
// member's does. What only an admin may do, managing another member's
// automation or choosing its gh, needs bex.write and changes nothing without it.
func TestCloudAgentsScopeLeavesAdminAutomationWritesToWriteScope(t *testing.T) {
	st := newFakeAutomations()
	svc, _ := automationTestService("tea-a", st)
	admin, ctx := appCaller("admin", "app-one"), context.Background()
	theirs, err := svc.CreateAgentAutomation(caller("dev"), "tea-a", automationInput("theirs"))
	if err != nil {
		t.Fatal(err)
	}
	paused, err := svc.CreateAgentAutomation(caller("dev"), "tea-a", automationInput("paused"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PauseAgentAutomation(caller("dev"), "tea-a", paused.ID); err != nil {
		t.Fatal(err)
	}
	own, err := svc.CreateAgentAutomation(admin, "tea-a", automationInput("own"))
	if err != nil {
		t.Fatal(err)
	}
	createWithGH := func(ctx context.Context, name string, on bool) error {
		in := automationInput(name)
		in.Template.AgentConfig.GitHubCLI = ptr(on)
		_, err := svc.CreateAgentAutomation(ctx, "tea-a", in)
		return err
	}

	for name, call := range map[string]func(context.Context) error{
		"take over": func(ctx context.Context) error {
			_, err := svc.TakeOverAgentAutomation(ctx, "tea-a", theirs.ID)
			return err
		},
		"pause another's": func(ctx context.Context) error {
			_, err := svc.PauseAgentAutomation(ctx, "tea-a", theirs.ID)
			return err
		},
		"resume another's": func(ctx context.Context) error {
			_, err := svc.ResumeAgentAutomation(ctx, "tea-a", paused.ID)
			return err
		},
		"delete another's": func(ctx context.Context) error { return svc.DeleteAgentAutomation(ctx, "tea-a", theirs.ID) },
		"turn gh on":       func(ctx context.Context) error { return createWithGH(ctx, "gh-on", true) },
		"turn gh off":      func(ctx context.Context) error { return createWithGH(ctx, "gh-off", false) },
	} {
		if err := call(admin); !core.IsInsufficientScope(err) || !strings.Contains(err.Error(), core.ScopeWrite) {
			t.Errorf("%s = %v, want a refusal requiring bex.write", name, err)
		}
	}
	if row, err := st.GetAgentAutomation(ctx, theirs.ID); err != nil || row.CreatedBy != "dev" || !row.Enabled {
		t.Fatalf("a refused write changed the automation: %+v, %v", row, err)
	}
	if row, err := st.GetAgentAutomation(ctx, paused.ID); err != nil || row.CreatedBy != "dev" || row.Enabled {
		t.Fatalf("a refused resume changed the automation: %+v, %v", row, err)
	}
	if _, err := svc.PauseAgentAutomation(admin, "tea-a", own.ID); err != nil {
		t.Errorf("pausing the caller's own automation = %v, want it allowed", err)
	}
	for name, on := range map[string]bool{"gh-on": true, "gh-off": false} {
		if err := createWithGH(adminAppCaller("admin", "app-one"), name, on); err != nil {
			t.Errorf("%s with bex.write = %v, want it allowed", name, err)
		}
	}
}

func (e *schedEnv) endConsent(subject, clientID string) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), `
		INSERT INTO oauth_revocations (subject, client_id, revoked_at) VALUES ($1, $2, $3)
		ON CONFLICT (subject, client_id) DO UPDATE SET revoked_at = excluded.revoked_at`,
		subject, clientID, e.clock.Now()); err != nil {
		e.t.Fatal(err)
	}
}

// An automation an app set up runs while the consent lasts, pauses with its
// reason at the first fire after it ends, and runs again once resumed.
func TestAutomationPausesWhenItsAppsConsentEndsPG(t *testing.T) {
	e := newSchedEnv(t, "aut-app")
	client := "app-" + e.ws
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM oauth_revocations WHERE client_id=$1`, client)
	})
	next := func() { e.clock.Advance(5 * time.Minute); e.tick() }
	create := func(ctx context.Context, name string) AgentAutomation {
		t.Helper()
		tpl := e.template()
		a, err := e.svc.CreateAgentAutomation(ctx, e.ws, AgentAutomationInput{Name: &name, Template: &tpl,
			Triggers: []AutomationTrigger{{Type: automationTriggerSchedule,
				Schedule: &AutomationSchedule{Frequency: "custom", Cron: "*/5 * * * *", Timezone: "UTC"}}}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	// A consent that ended before the app was connected again does not count.
	e.endConsent("alice", client)
	e.clock.Advance(time.Second)
	a := create(appCaller("alice", client), "through-app")
	person := create(caller("alice"), "by-hand")
	other := create(appCaller("bob", client), "bobs-app")
	next()
	if e.sessions(a.ID) != 1 {
		t.Fatalf("a live consent started %d sessions, want 1", e.sessions(a.ID))
	}

	// The previous session is still working: the pause does not wait for it.
	e.endConsent("alice", client)
	next()
	row, run := e.reload(a.ID), e.latestRun(a.ID)
	if e.sessions(a.ID) != 1 || run.Outcome != store.AutomationRunDenied || run.Error == "" ||
		row.Enabled || row.PausedReason != AutomationPausedAppDisconnected || row.PausedAt == nil {
		t.Fatalf("after the consent ended: sessions=%d run=%+v automation=%+v", e.sessions(a.ID), run, row)
	}
	for _, id := range []string{person.ID, other.ID} {
		if row := e.reload(id); !row.Enabled || row.PausedReason != "" {
			t.Fatalf("an automation of another consent paused: %+v", row)
		}
	}
	if _, err := e.svc.RunAgentAutomationNow(caller("alice"), e.ws, a.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("run now while paused = %v, want a conflict", err)
	}

	e.finishSessions(a.ID)
	if got, err := e.svc.ResumeAgentAutomation(caller("alice"), e.ws, a.ID); err != nil || !got.Enabled || got.PausedReason != "" {
		t.Fatalf("a person's resume = %+v, %v", got, err)
	}
	next()
	if run := e.latestRun(a.ID); run.Outcome != store.AutomationRunStarted || e.sessions(a.ID) != 2 {
		t.Fatalf("fire after the resume = %+v, sessions=%d", run, e.sessions(a.ID))
	}

	// Resumed through the reconnected app, it follows that consent; connecting
	// again after it ends does not restart it.
	e.finishSessions(a.ID)
	if _, err := e.svc.PauseAgentAutomation(caller("alice"), e.ws, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ResumeAgentAutomation(appCaller("alice", client), e.ws, a.ID); err != nil {
		t.Fatal(err)
	}
	e.endConsent("alice", client)
	create(appCaller("alice", client), "after-reconnect")
	if got, err := e.svc.RunAgentAutomationNow(caller("alice"), e.ws, a.ID); err != nil || got.Outcome != store.AutomationRunDenied {
		t.Fatalf("run now after the consent ended = %+v, %v", got, err)
	}
	if row := e.reload(a.ID); row.PausedReason != AutomationPausedAppDisconnected || e.sessions(a.ID) != 2 {
		t.Fatalf("automation = %+v, sessions=%d", row, e.sessions(a.ID))
	}
}

// revocationsDown is an automation store whose consent read fails.
type revocationsDown struct{ AutomationStore }

func (revocationsDown) OAuthRevokedAt(context.Context, string, string) (time.Time, bool, error) {
	return time.Time{}, false, errors.New("database unavailable")
}

// A consent that cannot be read decides nothing: the run stays claimed for the
// recovery pass and no session starts.
func TestAutomationRunWaitsWhenConsentCannotBeReadPG(t *testing.T) {
	e := newSchedEnv(t, "aut-app-outage")
	row := e.automation("nightly", "alice", e.clock.Now().Add(-time.Minute))
	row.App = &store.AutomationApp{Subject: "alice", ClientID: "app-one", AuthorizedAt: e.clock.Now()}
	if _, err := e.pg.UpdateAgentAutomation(context.Background(), row, row.Version); err != nil {
		t.Fatal(err)
	}
	e.svc.Automations = revocationsDown{e.pg}
	e.tick()
	if got := e.reload(row.ID); e.latestRun(row.ID).Outcome != store.AutomationRunClaimed || e.sessions(row.ID) != 0 || !got.Enabled {
		t.Fatalf("run=%+v sessions=%d automation=%+v", e.latestRun(row.ID), e.sessions(row.ID), got)
	}
	e.svc.Automations = e.pg
	e.clock.Advance(2 * time.Minute)
	e.tick()
	if run := e.latestRun(row.ID); run.Outcome != store.AutomationRunStarted || e.sessions(row.ID) != 1 {
		t.Fatalf("recovery = %+v, sessions=%d", run, e.sessions(row.ID))
	}
}
