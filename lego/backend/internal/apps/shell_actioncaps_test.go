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

package apps

import (
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestActionCapabilities_ShellNamesItsRuntimeBlockers: the serverActions shell
// row is CreateShellSession's own answer in every runtime state, so a permitted
// caller reads WHY the shell cannot open before the terminal attempts a ticket
// mint that would fail after the click. Before this test the row read allowed
// with no precondition in every state, while the verb refused a suspended
// service (409 suspended), a Free or untiered plan (409 ineligible) and a
// service whose release never went live (409 instance_gone) — an enabled
// terminal that failed with a generic error, and a Connect-menu ssh command
// that could never connect. The row still reads the permission alone (a denied
// caller carries no precondition), and sshAddress keeps advertising the dial
// string before the first release is live (TestSSHEligibilityFailsClosed).
func TestActionCapabilities_ShellNamesItsRuntimeBlockers(t *testing.T) {
	ctx := ctxAs("developer-1")
	seen := map[string]int{}
	defer func() {
		for _, want := range []string{"", string(core.PrecondSuspended), string(core.PrecondPaidPlanRequired), string(core.PrecondNoRunningInstance)} {
			if seen[want] == 0 {
				t.Errorf("precondition %q was never exercised: every claimed gate branch must run", want)
			}
		}
	}()
	for _, tc := range []struct {
		name string
		// mutate shapes the App from a paid, non-suspended web service
		// whose release went live.
		mutate func(a *appv1alpha1.App)
		// wantPre is the projected precondition; "" means ready.
		wantPre string
		// wantVerb names the verb's 409; "" means the mint succeeds.
		wantVerb string
		// wantAddr reports whether Get still advertises the sshAddress.
		wantAddr bool
	}{
		{"ready", func(a *appv1alpha1.App) {}, "", "", true},
		{"suspended", func(a *appv1alpha1.App) { a.Spec.Suspended = true }, string(core.PrecondSuspended), "resume it first", false},
		{"free plan", func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, string(core.PrecondPaidPlanRequired), "paid compute plan", false},
		// An empty tier never reaches the read: creation defaults it to the
		// paid tier (rendertest.Stamped mirrors the API server). A spelling
		// the catalog does not know (a hand-applied CR, a removed tier) does.
		{"unknown plan", func(a *appv1alpha1.App) { a.Spec.Tier = "mystery" }, string(core.PrecondPaidPlanRequired), "paid compute plan", false},
		{"no revision yet", func(a *appv1alpha1.App) { a.Status.ActiveRevision = "" }, string(core.PrecondNoRunningInstance), "no running instance yet", true},
		{"no image yet", func(a *appv1alpha1.App) { a.Status.Image = "" }, string(core.PrecondNoRunningInstance), "no running instance yet", true},
		{"suspended and free and unreleased names the state first", func(a *appv1alpha1.App) {
			a.Spec.Suspended = true
			a.Spec.Tier = "free"
			a.Status.ActiveRevision = ""
		}, string(core.PrecondSuspended), "resume it first", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := managedApp("web", "srv-d5t5d4v8g3c73f5m9peg")
			a.Labels[core.LabelTenant] = "tea-a"
			a.Spec.Tier = "starter"
			a.Status.ActiveRevision = "rev-2"
			a.Status.Image = "example/web:v2"
			tc.mutate(a)
			svc, _ := newService(&recordingStore{}, a)
			svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
			asNonAdmin(svc)
			svc.SSHHost = "ssh.bex.co"
			svc.ShellTicketSecret = []byte("test-shell-ticket-secret-32bytes!")
			svc.ShellWSURL = "wss://ssh.bex.co/shell"

			acts, err := svc.ActionCapabilities(ctx, "web")
			if err != nil {
				t.Fatalf("ActionCapabilities: %v", err)
			}
			got := actionByID(t, acts, core.ActionShell)
			if got.Outcome != core.DecisionAllowed {
				t.Fatalf("shell = %+v, want allowed (the developer holds can_view_sensitive)", got)
			}
			if got.Precondition != tc.wantPre {
				t.Errorf("shell precondition = %q, want %q", got.Precondition, tc.wantPre)
			}
			seen[got.Precondition]++

			view, err := svc.Get(ctx, "web")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if has := view.SSHAddress != ""; has != tc.wantAddr {
				t.Errorf("sshAddress advertised = %t (%q), want %t", has, view.SSHAddress, tc.wantAddr)
			}

			session, verbErr := svc.CreateShellSession(ctx, "web", "")
			if tc.wantVerb == "" {
				if verbErr != nil {
					t.Fatalf("CreateShellSession = %v, want a minted ticket", verbErr)
				}
				if session.Ticket == "" {
					t.Error("CreateShellSession minted an empty ticket")
				}
				return
			}
			if !errors.Is(verbErr, core.ErrConflict) || !strings.Contains(verbErr.Error(), tc.wantVerb) {
				t.Fatalf("CreateShellSession = %v, want a 409 naming %q", verbErr, tc.wantVerb)
			}
			if errors.Is(verbErr, core.ErrShellUnavailable) {
				t.Fatalf("CreateShellSession = %v, want the runtime gate, not the gateway-config guard", verbErr)
			}
		})
	}
}
