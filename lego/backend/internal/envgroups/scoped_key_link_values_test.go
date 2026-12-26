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
	"errors"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestLinkEnvGroupDirectScopedKeyValuesGrant pins defense-in-depth inside
// envgroups.Service.authorizeGroupSensitiveFresh (w34-routine/083): direct Go
// calls through LinkService, LinkEnvGroup, WithInitialEnvGroups,
// WithInitialEnvGroupIDs, and CheckInitialEnvGroupIDs refuse scoped API keys
// lacking core.KeyEnvGroupsValues (envgroups.values.view) even on already-
// linked services, fail closed on KeyGrants outages, and succeed once granted
// or for All keys and human sessions.
func TestLinkEnvGroupDirectScopedKeyValuesGrant(t *testing.T) {
	st := newFakeStore()
	web := sampleApp("web")
	existing := sampleApp("already-linked")
	svc := newService(st, web, existing)

	seedCtx := testCtx()
	g, err := svc.CreateEnvGroup(seedCtx, CreateEnvGroupRequest{
		Name:    "secrets",
		EnvVars: []CreateEnvVarInput{{Key: "TOP_SECRET", Value: "shh", ValueSet: true}},
	})
	if err != nil {
		t.Fatalf("seed group: %v", err)
	}
	if _, err := svc.LinkService(seedCtx, g.ID, "already-linked", DeployModeNoDeploy); err != nil {
		t.Fatalf("seed existing link: %v", err)
	}

	grants := coretest.KeyGrants{
		"key-no-values": core.KeyGrantFromEntries([]string{"env_groups:read_write", "services:read_write", "deploys_run:run"}),
		"key-values":    core.KeyGrantFromEntries([]string{"env_groups:read_write", "services:read_write", "env_group_values:read", "deploys_run:run"}),
		"key-all":       core.AllKeyGrant(),
	}
	svc.KeyGrants = grants
	sink := &viewAuditSink{}
	svc.Audit = sink

	keyCtx := func(id string) context.Context {
		return core.WithIdentity(testCtx(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}
	wantValues := []string{string(core.KeyEnvGroupsValues)}

	// LinkService (unlinked and already-linked) refuses a scoped key without envgroups.values.view.
	if _, err := svc.LinkService(keyCtx("key-no-values"), g.ID, "web", DeployModeNoDeploy); !slices.Equal(missingGrantActions(t, err), wantValues) {
		t.Errorf("LinkService(web) missing = %v, want %v", err, wantValues)
	}
	if _, err := svc.LinkService(keyCtx("key-no-values"), g.ID, "already-linked", DeployModeNoDeploy); !slices.Equal(missingGrantActions(t, err), wantValues) {
		t.Errorf("LinkService(already-linked) missing = %v, want %v", err, wantValues)
	}
	// LinkEnvGroup (blueprint / CreateBuildSource seam) refuses too.
	if err := svc.LinkEnvGroup(keyCtx("key-no-values"), "secrets", "web"); !slices.Equal(missingGrantActions(t, err), wantValues) {
		t.Errorf("LinkEnvGroup(web) missing = %v, want %v", err, wantValues)
	}
	// Initial link seams (createService envGroups / Blueprint create fromGroup) refuse before calling create.
	createCalled := false
	freshApp := sampleApp("new-app")
	if err := svc.CheckInitialEnvGroupIDs(keyCtx("key-no-values"), []string{g.ID}, freshApp); !slices.Equal(missingGrantActions(t, err), wantValues) {
		t.Errorf("CheckInitialEnvGroupIDs missing = %v, want %v", err, wantValues)
	}
	if err := svc.WithInitialEnvGroupIDs(keyCtx("key-no-values"), []string{g.ID}, freshApp, func() error { createCalled = true; return nil }, nil); !slices.Equal(missingGrantActions(t, err), wantValues) {
		t.Errorf("WithInitialEnvGroupIDs missing = %v, want %v", err, wantValues)
	}
	if err := svc.WithInitialEnvGroups(keyCtx("key-no-values"), []string{"secrets"}, freshApp, func() error { createCalled = true; return nil }, nil); !slices.Equal(missingGrantActions(t, err), wantValues) {
		t.Errorf("WithInitialEnvGroups missing = %v, want %v", err, wantValues)
	}
	if createCalled {
		t.Fatal("initial group create callback ran despite missing envgroups.values.view")
	}

	// Refused calls must not mutate the group's links or record allowed audit events.
	gotGroup, err := svc.Groups.GetEnvGroup(seedCtx, g.ID)
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	if slices.Contains(gotGroup.ServiceLinks, "web") || slices.Contains(gotGroup.ServiceLinks, "new-app") {
		t.Fatalf("refused links mutated ServiceLinks: %v", gotGroup.ServiceLinks)
	}
	for _, ev := range sink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Errorf("refused link recorded allowed audit event: %+v", ev)
		}
	}

	// Fail closed (503 ErrAuthzUnavailable) when KeyGrants cannot be read.
	svc.KeyGrants = failingKeyGrants{err: errors.New("grant store down")}
	if _, err := svc.LinkService(keyCtx("key-values"), g.ID, "web", DeployModeNoDeploy); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("LinkService with KeyGrants outage = %v, want ErrAuthzUnavailable", err)
	}
	if err := svc.CheckInitialEnvGroupIDs(keyCtx("key-values"), []string{g.ID}, freshApp); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("CheckInitialEnvGroupIDs with KeyGrants outage = %v, want ErrAuthzUnavailable", err)
	}
	svc.KeyGrants = grants

	// Granting env_group_values:read allows LinkService and initial link checks.
	if _, err := svc.LinkService(keyCtx("key-values"), g.ID, "web", DeployModeNoDeploy); err != nil {
		t.Fatalf("LinkService with env_group_values:read failed: %v", err)
	}
	if err := svc.CheckInitialEnvGroupIDs(keyCtx("key-values"), []string{g.ID}, freshApp); err != nil {
		t.Fatalf("CheckInitialEnvGroupIDs with env_group_values:read failed: %v", err)
	}

	// UnlinkService still succeeds WITHOUT env_group_values:read.
	if _, err := svc.UnlinkService(keyCtx("key-no-values"), g.ID, "web", DeployModeNoDeploy); err != nil {
		t.Fatalf("UnlinkService without env_group_values:read failed: %v", err)
	}

	// All keys and human sessions remain unaffected.
	if _, err := svc.LinkService(keyCtx("key-all"), g.ID, "web", DeployModeNoDeploy); err != nil {
		t.Fatalf("All key LinkService failed: %v", err)
	}
	if err := svc.CheckInitialEnvGroupIDs(seedCtx, []string{g.ID}, &appv1alpha1.App{ObjectMeta: freshApp.ObjectMeta}); err != nil {
		t.Fatalf("human CheckInitialEnvGroupIDs failed: %v", err)
	}
}

// TestLinkAndUnlinkAskTheResolvedAppsKeyPermission: linking and unlinking need a
// scoped API key's permission to manage what the App is, a service or a build
// source, whatever it is called. A refusal names that permission and leaves the
// link as it was.
func TestLinkAndUnlinkAskTheResolvedAppsKeyPermission(t *testing.T) {
	group := []string{"env_groups:read_write", "env_group_values:read"}
	grants := coretest.KeyGrants{
		"services":      core.KeyGrantFromEntries(append([]string{"services:read_write"}, group...)),
		"build-sources": core.KeyGrantFromEntries(append([]string{"build_sources:read_write"}, group...)),
	}
	idShaped, bds := ids.New(ids.BuildSource), ids.New(ids.BuildSource)
	shown := sampleApp("payments")
	shown.Spec.DisplayName = "bds-x"
	shownAsID := sampleApp("ledger")
	shownAsID.Spec.DisplayName = idShaped
	carrier := buildSourceCarrier(bds, "https://github.com/acme/mono", "")
	carrier.Labels[core.LabelTenant] = core.DefaultTenant
	for name, tc := range map[string]struct {
		app             *appv1alpha1.App
		target          string
		allowed, denied string
		want            core.KeyAction
	}{
		"service by name":           {sampleApp("bds-api"), "bds-api", "services", "build-sources", core.KeyServicesManage},
		"service by displayed name": {shown, "bds-x", "services", "build-sources", core.KeyServicesManage},
		"service by id-shaped name": {shownAsID, idShaped, "services", "build-sources", core.KeyServicesManage},
		"build source by id":        {carrier, bds, "build-sources", "services", core.KeyBuildSourcesManage},
	} {
		t.Run(name, func(t *testing.T) {
			svc := newService(newFakeStore(), tc.app)
			svc.Workspace = coretest.Members{"tester": {core.DefaultTenant}, "services": {core.DefaultTenant}, "build-sources": {core.DefaultTenant}}
			g, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}}})
			if err != nil {
				t.Fatal(err)
			}
			svc.KeyGrants = grants
			keyCtx := func(id string) context.Context {
				ctx := core.WithIdentity(context.Background(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
				if core.IsBuildSource(tc.app) {
					ctx = core.WithBuildSources(ctx)
				}
				return ctx
			}
			linked := func() bool {
				t.Helper()
				row, err := svc.Groups.GetEnvGroup(testCtx(), g.ID)
				if err != nil {
					t.Fatal(err)
				}
				return len(row.ServiceLinks) == 1
			}
			want := []string{string(tc.want)}

			if _, err := svc.LinkService(keyCtx(tc.denied), g.ID, tc.target, DeployModeNoDeploy); !slices.Equal(missingGrantActions(t, err), want) {
				t.Errorf("LinkService with the %s key = %v, want %v refused", tc.denied, err, want)
			}
			if linked() {
				t.Fatal("a refused link was recorded")
			}
			if _, err := svc.LinkService(keyCtx(tc.allowed), g.ID, tc.target, DeployModeNoDeploy); err != nil || !linked() {
				t.Fatalf("LinkService with the %s key = %v, linked %v", tc.allowed, err, linked())
			}
			if _, err := svc.UnlinkService(keyCtx(tc.denied), g.ID, tc.target, DeployModeNoDeploy); !slices.Equal(missingGrantActions(t, err), want) {
				t.Errorf("UnlinkService with the %s key = %v, want %v refused", tc.denied, err, want)
			}
			if !linked() {
				t.Fatal("a refused unlink was recorded")
			}
			if _, err := svc.UnlinkService(keyCtx(tc.allowed), g.ID, tc.target, DeployModeNoDeploy); err != nil || linked() {
				t.Fatalf("UnlinkService with the %s key = %v, linked %v", tc.allowed, err, linked())
			}
		})
	}
}
