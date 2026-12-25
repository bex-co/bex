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
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestProtectedServiceIPAllowListNeedsAnAdmin (w6/m815): Render's
// inbound-ip-rules table grants Developers service IP-rule changes in
// non-protected environments only. In a protected environment a Developer is
// refused with PROTECTED_ENVIRONMENT_ADMIN_REQUIRED across SetIPAllowList,
// ApplyServicePatch (single, mixed-field, and dry-run), leaving the CR and any
// sibling patched field untouched and recording no allowed write audit.
func TestProtectedServiceIPAllowListNeedsAnAdmin(t *testing.T) {
	newRules := []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24", Description: "vpn"}}
	initial := []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}}

	verbs := []struct {
		name string
		run  func(*Service, context.Context) error
	}{
		{"SetIPAllowList", func(s *Service, ctx context.Context) error {
			_, err := s.SetIPAllowList(ctx, "web", slices.Clone(newRules))
			return err
		}},
		{"ApplyServicePatch ipAllowList", func(s *Service, ctx context.Context) error {
			rules := slices.Clone(newRules)
			_, err := s.ApplyServicePatch(ctx, "web", ServicePatch{IPAllowList: &rules})
			return err
		}},
		{"ApplyServicePatch block all", func(s *Service, ctx context.Context) error {
			empty := []core.IPAllowListEntry{}
			_, err := s.ApplyServicePatch(ctx, "web", ServicePatch{IPAllowList: &empty})
			return err
		}},
		{"ApplyServicePatch mixed displayName + ipAllowList", func(s *Service, ctx context.Context) error {
			rules := slices.Clone(newRules)
			name := "renamed-web"
			_, err := s.ApplyServicePatch(ctx, "web", ServicePatch{DisplayName: &name, IPAllowList: &rules})
			return err
		}},
		{"ApplyServicePatchDryRun ipAllowList", func(s *Service, ctx context.Context) error {
			rules := slices.Clone(newRules)
			_, err := s.ApplyServicePatchDryRun(ctx, "web", ServicePatch{IPAllowList: &rules})
			return err
		}},
	}
	roles := []struct {
		name  string
		as    func(*Service)
		admin bool
	}{{"admin", asAdmin, true}, {"developer", asNonAdmin, false}}

	for _, svcType := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite} {
		for _, verb := range verbs {
			for _, role := range roles {
				for _, protected := range []bool{true, false} {
					t.Run(fmt.Sprintf("%s/%s/%s/protected=%t", svcType, verb.name, role.name, protected), func(t *testing.T) {
						status := core.ProtectedStatusUnprotected
						if protected {
							status = core.ProtectedStatusProtected
						}
						rec := &recordingStore{protectedStatus: map[string]string{"srv-1": status}}
						a := inProtectedEnvironment(managedApp("web", "srv-1"))
						a.Spec.Type = svcType
						a.Spec.SetIPAllowListEntries(slices.Clone(initial))
						svc, cl := newService(rec, a)
						role.as(svc)
						sink := &captureAuditSink{}
						svc.Audit = sink

						err := verb.run(svc, ctxAs("user-a"))
						if role.admin || !protected {
							if err != nil {
								t.Fatalf("%s by allowed caller: %v", verb.name, err)
							}
							return
						}
						if !adminOnlyRefusal(err) {
							t.Fatalf("%s by Developer on protected %s = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", verb.name, svcType, err)
						}
						got := getApp(t, cl, "web")
						if !slices.Equal(got.Spec.EffectiveIPAllowListEntries(), initial) {
							t.Errorf("refused %s changed ipAllowList to %+v", verb.name, got.Spec.EffectiveIPAllowListEntries())
						}
						if got.Spec.DisplayName != "" {
							t.Errorf("refused mixed patch wrote displayName %q", got.Spec.DisplayName)
						}
						for _, ev := range sink.events {
							if ev.Verb == core.AuditVerbSetIPAllowList && ev.Outcome == core.AuditAllowed {
								t.Errorf("refused %s recorded an allowed audit row: %+v", verb.name, ev)
							}
						}
					})
				}
			}
		}
	}
}

// TestProtectedServiceIPAllowListUnchangedRulesStayOpen (w6/m815): re-sending
// the effective rules a read returned (default allow-all, custom rules, or
// blocked []) changes nothing and stays open to a Developer in a protected
// environment; changing only a description is a change and is refused.
func TestProtectedServiceIPAllowListUnchangedRulesStayOpen(t *testing.T) {
	ctx := ctxAs("user-a")

	t.Run("default allow-all", func(t *testing.T) {
		rec := &recordingStore{protectedStatus: map[string]string{"srv-1": core.ProtectedStatusProtected}}
		svc, _ := newService(rec, inProtectedEnvironment(managedApp("web", "srv-1")))
		asNonAdmin(svc)
		if _, err := svc.SetIPAllowList(ctx, "web", core.ServiceDefaultAllowList()); err != nil {
			t.Fatalf("re-sending default allow-all: %v", err)
		}
		if _, err := svc.SetIPAllowList(ctx, "web", core.UnrestrictedAllowList()); err != nil {
			t.Fatalf("re-sending unrestricted allow-all: %v", err)
		}
	})

	t.Run("custom rules and description edit", func(t *testing.T) {
		rec := &recordingStore{protectedStatus: map[string]string{"srv-1": core.ProtectedStatusProtected}}
		a := inProtectedEnvironment(managedApp("web", "srv-1"))
		a.Spec.SetIPAllowListEntries([]appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}})
		svc, _ := newService(rec, a)
		asNonAdmin(svc)

		same := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
		if _, err := svc.SetIPAllowList(ctx, "web", same); err != nil {
			t.Fatalf("re-sending stored rules: %v", err)
		}
		edited := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "home"}}
		if _, err := svc.SetIPAllowList(ctx, "web", edited); !adminOnlyRefusal(err) {
			t.Fatalf("description-only change = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
	})

	t.Run("blocked empty list", func(t *testing.T) {
		rec := &recordingStore{protectedStatus: map[string]string{"srv-1": core.ProtectedStatusProtected}}
		a := inProtectedEnvironment(managedApp("web", "srv-1"))
		a.Spec.SetIPAllowListEntries(core.ServiceAllowListToSpec([]core.IPAllowListEntry{}))
		svc, _ := newService(rec, a)
		asNonAdmin(svc)

		if _, err := svc.SetIPAllowList(ctx, "web", []core.IPAllowListEntry{}); err != nil {
			t.Fatalf("re-sending blocked empty list: %v", err)
		}
		if _, err := svc.SetIPAllowList(ctx, "web", core.ServiceDefaultAllowList()); !adminOnlyRefusal(err) {
			t.Fatalf("opening a blocked protected service = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
	})
}

// TestBlueprintSyncChangesAProtectedServicesRulesForADeveloper (w6/m815,
// reconciled by w31/220): Render's Blueprint exception applies to automated
// push/auto-sync workers marked with core.WithBlueprintSync (no member
// identity); member-authenticated manual SyncBlueprint / DeployStack refuses a
// non-Admin Developer changing a protected service's ipAllowList.
func TestBlueprintSyncChangesAProtectedServicesRulesForADeveloper(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": core.ProtectedStatusProtected}}
	existing := inProtectedEnvironment(managedApp("web", "srv-1"))
	existing.Labels[core.LabelBlueprint] = "blp-1"
	existing.Spec.Image = "nginx:1"
	initial := []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}}
	existing.Spec.SetIPAllowListEntries(initial)
	svc, cl := newService(rec, existing)
	asNonAdmin(svc)
	bp := store.Blueprint{
		ID: "blp-1",
		Manifest: `services:
  - name: web
    type: web
    runtime: image
    image:
      url: nginx:1
    ipAllowList:
      - source: 198.51.100.0/24
        description: vpn
`,
		Status: "active",
	}
	svc.Blueprints = newFakeBlueprintStore(bp)

	if _, err := svc.SyncBlueprint(ctxAs("user-a"), "blp-1", "", "", "", nil); !adminOnlyRefusal(err) {
		t.Fatalf("Developer's manual SyncBlueprint updating protected ipAllowList = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	if got := getApp(t, cl, "web").Spec.EffectiveIPAllowListEntries(); !slices.Equal(got, initial) {
		t.Fatalf("refused manual SyncBlueprint mutated ipAllowList = %+v, want %+v", got, initial)
	}

	// Automated push auto-sync (core.WithBlueprintSync, no member identity) succeeds.
	syncCtx := core.WithBlueprintSync(core.WithActingTenant(context.Background(), core.DefaultTenant))
	if _, err := svc.runSync(syncCtx, bp, "", "", nil, nil); err != nil {
		t.Fatalf("automated Blueprint sync updating a protected service's ipAllowList: %v", err)
	}
	want := []appv1alpha1.IPAllowEntry{{CIDR: "198.51.100.0/24", Description: "vpn"}}
	if got := getApp(t, cl, "web").Spec.EffectiveIPAllowListEntries(); !slices.Equal(got, want) {
		t.Fatalf("ipAllowList after automated Blueprint sync = %+v, want %+v", got, want)
	}
}
