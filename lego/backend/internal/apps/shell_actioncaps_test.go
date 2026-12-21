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
		// w5/m928: a plan saved for the next deploy (w6/m609) changes
		// nothing until that deploy: the instances' running plan decides.
		{"free running, starter saved", func(a *appv1alpha1.App) { a.Status.ServedTier = "free" }, string(core.PrecondPaidPlanRequired), "deploy the saved starter plan first", false},
		{"starter running, free saved", func(a *appv1alpha1.App) {
			a.Spec.Tier = "free"
			a.Status.ServedTier = "starter"
		}, "", "", true},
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

// TestActionCapabilities_CronShellReportsBillingPrecondition (w38/m1051): a
// cron job's shell opens a new temporary compute instance (startCronShell), so
// ActionShell reports billing_blocked (or unavailable) under billing
// enforcement — after suspended and paid-plan checks and before
// no_running_instance — while web/private/worker shells attach to an existing
// pod and stay unaffected.
func TestActionCapabilities_CronShellReportsBillingPrecondition(t *testing.T) {
	ctx := ctxAs("developer-1")
	makeSvc := func(typ string, mutate func(*appv1alpha1.App)) *Service {
		a := managedApp("svc", "srv-d5t5d4v8g3c73f5m9peg")
		a.Labels[core.LabelTenant] = "tea-billing"
		a.Spec.Type = typ
		a.Spec.Tier = "starter"
		a.Status.ActiveRevision = "rev-2"
		a.Status.Image = "example/svc:v2"
		if mutate != nil {
			mutate(a)
		}
		svc, _ := newService(&recordingStore{}, a)
		svc.Workspace = fakeWorkspace{"developer-1": "tea-billing"}
		asNonAdmin(svc)
		return svc
	}

	t.Run("cron job reports billing_blocked ahead of no_running_instance", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			mutate  func(*appv1alpha1.App)
			billErr error
			wantPre string
		}{
			{"deployed cron billing enforced", nil, core.ErrBillingEnforced, core.PrecondBillingBlocked},
			{"unserved cron billing beats no_running_instance", func(a *appv1alpha1.App) { a.Status.ActiveRevision = "" }, core.ErrBillingEnforced, core.PrecondBillingBlocked},
			{"deployed cron billing unavailable", nil, errors.New("billing down"), core.PrecondUnavailable},
			{"suspended cron beats billing", func(a *appv1alpha1.App) { a.Spec.Suspended = true }, core.ErrBillingEnforced, core.PrecondSuspended},
			{"free cron beats billing", func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, core.ErrBillingEnforced, core.PrecondPaidPlanRequired},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc := makeSvc(appv1alpha1.TypeCronJob, tc.mutate)
				svc.Billing = &cronBillingGate{err: tc.billErr}
				acts, err := svc.ActionCapabilities(ctx, "svc")
				if err != nil {
					t.Fatalf("ActionCapabilities: %v", err)
				}
				got := actionByID(t, acts, core.ActionShell)
				if got.Outcome != core.DecisionAllowed || got.Precondition != tc.wantPre {
					t.Fatalf("cron ActionShell = %+v, want allowed/%s", got, tc.wantPre)
				}
			})
		}
	})

	t.Run("web, private, and worker shells stay unaffected by billing enforcement", func(t *testing.T) {
		for _, typ := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker} {
			t.Run(typ, func(t *testing.T) {
				svc := makeSvc(typ, nil)
				svc.Billing = &cronBillingGate{err: core.ErrBillingEnforced}
				acts, err := svc.ActionCapabilities(ctx, "svc")
				if err != nil {
					t.Fatalf("ActionCapabilities: %v", err)
				}
				got := actionByID(t, acts, core.ActionShell)
				if got.Outcome != core.DecisionAllowed || got.Precondition != "" {
					t.Fatalf("%s ActionShell = %+v, want allowed/ready", typ, got)
				}
			})
		}
	})
}
