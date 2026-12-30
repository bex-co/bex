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

package sandbox

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// shell_test.go: the sandbox drawer's Shell (w8-routine/m991):
// createSandboxShellSession and SandboxGroup.permissions.accessShell.

var testShellSecret = []byte("shell-secret")

func withShell(f *idleFixture) *idleFixture {
	f.svc.ShellTicketSecret, f.svc.ShellWSURL = testShellSecret, "wss://ssh.bex.co/shell"
	return f
}

// The mint runs the exec's gate, resumes a suspended sandbox, and signs a
// ticket naming the sandbox in its workspace for the caller, held to the
// actions a key's sandbox shell is.
func TestCreateShellSessionResumesTheSandboxAndNamesIt(t *testing.T) {
	f, sbx := newSSHFixture(t, "Paused", "900")
	withShell(f)
	view, err := f.svc.CreateShellSession(callerCtx(), sbx)
	if err != nil || view.URL != "wss://ssh.bex.co/shell" || view.ExpiresAt == "" {
		t.Fatalf("CreateShellSession = %+v, %v", view, err)
	}
	if calls := f.os.lifecycleCalls(); !slices.Equal(calls, []string{"resume os-1"}) {
		t.Fatalf("lifecycle calls = %v, want the sandbox resumed at mint", calls)
	}
	claims, err := shellticket.Verify(testShellSecret, view.Ticket, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "id-a" || claims.SandboxID != sbx || claims.WorkspaceID != "tea-a" || claims.ServiceID != "" || claims.Username() != sbx {
		t.Fatalf("ticket claims = %+v", claims)
	}
}

// A member who may not open a shell is refused before the sandbox is read,
// so the mint never resumes it; so is any mint on a deployment without the
// browser shell.
func TestCreateShellSessionRefusesBeforeItReads(t *testing.T) {
	f, sbx := newSSHFixture(t, "Paused", "900")
	withShell(f).svc.Authz = denyChecker{}
	if _, err := f.svc.CreateShellSession(callerCtx(), sbx); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a member without the relations = %v, want forbidden", err)
	}
	f.svc.Authz = nil
	f.svc.ShellWSURL = ""
	if _, err := f.svc.CreateShellSession(callerCtx(), sbx); !errors.Is(err, core.ErrShellUnavailable) {
		t.Fatalf("an unconfigured shell = %v, want unavailable", err)
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 {
		t.Fatalf("a refused mint drove the lifecycle: %v", calls)
	}
}

// An agent session's sandbox has no public id for a ticket to name, so its
// mint answers a conflict that points to the session's Terminal, and no ticket.
func TestCreateShellSessionPointsToAnAgentSessionsTerminal(t *testing.T) {
	f := withShell(newIdleFixture(t))
	f.os.add("os-agent", "Running", f.now.Add(-time.Hour), "", map[string]string{metadataAgentSession: "ags-one"})
	view, err := f.svc.CreateShellSession(callerCtx(), "os-agent")
	wantCode(t, err, core.CodeAgentSessionNotAttachable)
	if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "agent session ags-one; open the session's Terminal") {
		t.Fatalf("refusal = %v, want a conflict that points to the session's Terminal", err)
	}
	if view != (ShellSessionView{}) {
		t.Fatalf("a refused mint answered %+v", view)
	}
}

// accessShell answers the mint's own gate: ALLOWED for a member who holds
// can_create and can_view_sensitive on the group's workspace, Render's
// insufficient-role denial with its message otherwise.
func TestShellAccessAnswersTheMintsGate(t *testing.T) {
	f := newIdleFixture(t)
	g := Group{ID: "sbg-1", OwnerID: "tea-a"}
	if got := f.svc.shellAccess(callerCtx(), g); got != (ShellPermission{PermissionLevel: PermissionAllowed}) {
		t.Fatalf("a member's access = %+v, want ALLOWED", got)
	}
	f.svc.Authz = sensitiveDenyChecker{}
	if got := f.svc.shellAccess(callerCtx(), g); got.PermissionLevel != PermissionDenyRole || got.Message == nil || *got.Message != "You don't have permission to open a shell in this sandbox." {
		t.Fatalf("a member without can_view_sensitive = %+v, want Render's denial", got)
	}
	if !slices.Equal(sshgateway.SandboxShellKeyActions, []core.KeyAction{core.KeySandboxesExec}) {
		t.Fatalf("a key's shell is held to %v, want Sandbox execution alone", sshgateway.SandboxShellKeyActions)
	}
}

// sensitiveDenyChecker allows every relation but can_view_sensitive.
type sensitiveDenyChecker struct{}

func (sensitiveDenyChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanViewSensitive, nil
}

// The mint takes the export class (ADR012 §7) before it reads the sandbox: an
// app a person connected over OAuth opens no shell and resumes nothing,
// whatever its scopes, and accessShell answers it the denial. The person's
// session, their API key and the bex CLI open one as before. The app's exec is
// another operation, which this does not change.
func TestASandboxShellTakesTheExportClass(t *testing.T) {
	token := func(client string, scopes ...string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "id-a", Method: core.MethodOAuth2, Human: true, ClientID: client, CanonicalScopes: strings.Join(scopes, " "),
		})
	}
	every := []string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents}
	for name, tc := range map[string]struct {
		ctx  context.Context
		says string // "" opens the shell
	}{
		"a connected app with every scope": {token("claude", every...), "apps connected with OAuth cannot do this"},
		"a connected app with bex.write":   {token("claude", core.ScopeWrite), "apps connected with OAuth cannot do this"},
		"a key with no recorded creator":   {keyIdentityCtx("key-old"), "no recorded creator"},
		"the person's session":             {callerCtx(), ""},
		"the person's API key":             {keyIdentityCtx("key-1"), ""},
		"the bex CLI":                      {token("cli", core.ScopeRead, core.ScopeWrite, core.ScopeSensitive), ""},
	} {
		t.Run(name, func(t *testing.T) {
			f, sbx := newSSHFixture(t, "Paused", "900")
			withShell(f)
			f.svc.Workspace = fakeWorkspace{"id-a": "tea-a", "key-1": "tea-a", "key-old": "tea-a"}
			f.svc.PlatformClients = coretest.PlatformClients{"cli": true}
			f.svc.KeyCreators = coretest.KeyCreators{"key-1": "id-a", "key-old": ""}
			access := f.svc.shellAccess(tc.ctx, Group{ID: "sbg-1", OwnerID: "tea-a"})
			res := graphql.Do(graphql.Params{Schema: newGQLDriver(t, f.svc).schema, Context: tc.ctx,
				RequestString: `mutation { createSandboxShellSession(sandboxId: "` + sbx + `") { ticket } }`})
			if tc.says == "" {
				if len(res.Errors) != 0 || !slices.Equal(f.os.lifecycleCalls(), []string{"resume os-1"}) || access.PermissionLevel != PermissionAllowed {
					t.Fatalf("mint errors = %v, lifecycle %v, accessShell %+v; want a ticket on the resumed sandbox and ALLOWED", res.Errors, f.os.lifecycleCalls(), access)
				}
				return
			}
			if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, tc.says) {
				t.Errorf("mint errors = %v, want one saying %q", res.Errors, tc.says)
			}
			if calls := f.os.lifecycleCalls(); len(calls) != 0 {
				t.Errorf("a refused mint drove the lifecycle: %v", calls)
			}
			if access != deniedShell {
				t.Errorf("accessShell = %+v, want the denial", access)
			}
		})
	}
}
