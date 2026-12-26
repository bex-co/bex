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
	"errors"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// memberSettler gives an environment's services its saved settings as
// environments.Service does, when a stamp differs from them.
type memberSettler struct {
	*blueprintGroupingTestStore
	client client.Client
}

func (m memberSettler) SettleMember(ctx context.Context, _, environmentID string, isolated bool, _ []string) error {
	for _, e := range m.environments {
		if e.ID != environmentID || e.NetworkIsolationEnabled == isolated {
			continue
		}
		var list appv1alpha1.AppList
		if err := m.client.List(ctx, &list, client.MatchingLabels{core.LabelEnvironment: environmentID}); err != nil {
			return err
		}
		for i := range list.Items {
			before := list.Items[i].DeepCopy()
			e.MemberRules().Stamp(&list.Items[i], environmentID)
			if err := m.client.Patch(ctx, &list.Items[i], client.MergeFrom(before)); err != nil {
				return err
			}
		}
	}
	return nil
}

// A sync applies the environment settings that restrict more than the ones
// there before anything else it writes, and those that restrict less after it,
// each setting by itself. A sync that fails in between keeps the stricter of
// both, and the next one applies the rest.
func TestASyncAppliesLessStrictSettingsLast(t *testing.T) {
	const protected, open = core.ProtectedStatusProtected, core.ProtectedStatusUnprotected
	type settings struct {
		status   string
		isolated bool
	}
	for name, tc := range map[string]struct{ from, during, to settings }{
		"both less strict":           {settings{protected, true}, settings{protected, true}, settings{open, false}},
		"both stricter":              {settings{open, false}, settings{protected, true}, settings{protected, true}},
		"isolated, not protected":    {settings{protected, false}, settings{protected, true}, settings{open, true}},
		"protected, not isolated":    {settings{open, true}, settings{protected, true}, settings{protected, false}},
		"the same settings as today": {settings{protected, true}, settings{protected, true}, settings{protected, true}},
	} {
		t.Run(name, func(t *testing.T) {
			svc, base, _, ctx, st := groupingStackService(t)
			svc.Environments = memberSettler{st, base}
			manifest := func(s settings, image string) string {
				onOff := map[bool]string{true: "enabled", false: "disabled"}
				block := "        permissions: {protection: " + onOff[s.status == protected] + "}\n        networking: {isolation: " + onOff[s.isolated] + "}\n"
				return strings.Replace(declaringEnvironment(t, groupedImageService("shop", "production"), "shop", "production", block), "nginx:1}", image+"}", 1)
			}
			saved := func() settings {
				e := storedEnvironment(t, st, "shop", "production")
				return settings{e.ProtectedStatus, e.NetworkIsolationEnabled}
			}
			sync := func(manifest string) error {
				_, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
				return err
			}
			if err := sync(manifest(tc.from, "nginx:1.27")); err != nil || saved() != tc.from {
				t.Fatalf("the first sync = %v and saved %+v", err, saved())
			}
			second := manifest(tc.to, "nginx:1.28")

			svc.Client = refusingAppPatches(base)
			if err := sync(second); err == nil {
				t.Fatal("a sync whose service was refused succeeded")
			}
			if got := saved(); got != tc.during {
				t.Errorf("a refused sync leaves %+v, want %+v", got, tc.during)
			}
			svc.Client = base
			if err := sync(second); err != nil {
				t.Fatal(err)
			}
			if got := saved(); got != tc.to {
				t.Errorf("the next sync leaves %+v, want %+v", got, tc.to)
			}
			if got := core.HasNetworkIsolation(getTenantApp(t, base, "tea-a", "web").Labels); got != tc.to.isolated {
				t.Errorf("the next sync leaves the service isolated: %v", got)
			}
		})
	}
}

// heldEnvironment is shop/production as a sync's first write left it, whose
// protection and isolation the file ends.
func heldEnvironment(t *testing.T, st *blueprintGroupingTestStore) []heldControls {
	t.Helper()
	environment := storedEnvironment(t, st, "shop", "production")
	_, last := environmentControls{protectedStatus: core.ProtectedStatusUnprotected}.patches(environment)
	return []heldControls{{
		grouping: parsedGrouping{projectName: "shop", environmentName: "production"}, environment: environment, patch: last,
	}}
}

// The held settings are an Admin's to change when they are applied, too, and
// the environment is judged as it is then: a setting another call changed is
// recorded as that call's, and an environment that is gone is no failure.
func TestHeldSettingsAreJudgedWhenTheyAreApplied(t *testing.T) {
	start := func(t *testing.T) (*Service, *captureAuditSink, context.Context, *blueprintGroupingTestStore) {
		t.Helper()
		svc, _, sink, ctx, st := groupingStackService(t)
		manifest := declaringEnvironment(t, groupedImageService("shop", "production"), "shop", "production",
			"        permissions: {protection: enabled}\n        networking: {isolation: enabled}\n")
		if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
			t.Fatal(err)
		}
		sink.events = nil
		return svc, sink, ctx, st
	}
	t.Run("a caller who is no Admin by then", func(t *testing.T) {
		svc, _, ctx, st := start(t)
		held := heldEnvironment(t, st)
		svc.Authz = denyWorkspaceManage{}
		if err := svc.applyHeldControls(ctx, held); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("applyHeldControls = %v, want a refusal", err)
		}
		if e := storedEnvironment(t, st, "shop", "production"); e.ProtectedStatus != core.ProtectedStatusProtected || !e.NetworkIsolationEnabled {
			t.Errorf("the environment is left %s, isolated %v", e.ProtectedStatus, e.NetworkIsolationEnabled)
		}
	})
	t.Run("a setting another call changed", func(t *testing.T) {
		svc, sink, ctx, st := start(t)
		held := heldEnvironment(t, st)
		status := core.ProtectedStatusUnprotected
		if _, _, err := st.UpdateEnvironmentACL(ctx, held[0].environment.ID, store.EnvironmentACLPatch{ProtectedStatus: &status}); err != nil {
			t.Fatal(err)
		}
		if err := svc.applyHeldControls(ctx, held); err != nil {
			t.Fatal(err)
		}
		if rows := controlRows(t, sink); len(rows) != 1 || !strings.Contains(rows[0], core.AuditVerbSetEnvironmentIsolation) {
			t.Errorf("the sync recorded %v, want the isolation it ended", rows)
		}
	})
	t.Run("an environment that is gone", func(t *testing.T) {
		svc, sink, ctx, st := start(t)
		held := heldEnvironment(t, st)
		st.environments = slices.DeleteFunc(st.environments, func(e store.Environment) bool { return e.ID == held[0].environment.ID })
		if err := svc.applyHeldControls(ctx, held); err != nil {
			t.Fatal(err)
		}
		if rows := controlRows(t, sink); len(rows) != 0 {
			t.Errorf("the sync recorded %v", rows)
		}
	})
}

// overtakenGroups runs meanwhile before the first settings write, after the
// sync has read the environment.
type overtakenGroups struct {
	*blueprintGroupingTestStore
	meanwhile func()
}

func (g *overtakenGroups) UpdateEnvironmentACL(ctx context.Context, id string, patch store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	if run := g.meanwhile; run != nil {
		g.meanwhile = nil
		run()
	}
	return g.blueprintGroupingTestStore.UpdateEnvironmentACL(ctx, id, patch)
}

// A sync changes only what the file changes of the environment it read, first
// and last (w34-routine/632): a setting another call turned on since stays.
func TestASyncKeepsASettingTurnedOnSinceItReadTheEnvironment(t *testing.T) {
	svc, _, _, ctx, st := groupingStackService(t)
	base := groupedImageService("shop", "production")
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: base}); err != nil {
		t.Fatal(err)
	}
	svc.BlueprintGroups = &overtakenGroups{st, func() {
		on := true
		if _, _, err := st.UpdateEnvironmentACL(ctx, storedEnvironment(t, st, "shop", "production").ID, store.EnvironmentACLPatch{NetworkIsolationEnabled: &on}); err != nil {
			t.Error(err)
		}
	}}
	block := "        permissions: {protection: enabled}\n        networking: {isolation: disabled}\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: declaringEnvironment(t, base, "shop", "production", block)}); err != nil {
		t.Fatal(err)
	}
	if e := storedEnvironment(t, st, "shop", "production"); e.ProtectedStatus != core.ProtectedStatusProtected || !e.NetworkIsolationEnabled {
		t.Errorf("the sync leaves the environment %s, isolated %v, want both on", e.ProtectedStatus, e.NetworkIsolationEnabled)
	}
}

// A sync's page shows an environment as applied once all of its settings are,
// and as planned while some wait for the rest of the sync.
func TestASyncsPageShowsAnEnvironmentWhoseSettingsWaitAsPlanned(t *testing.T) {
	const staging, production = "#/projects/0/environments/0", "#/projects/0/environments/1"
	rec := &actionStateRecorder{}
	svc := &Service{Base: &core.Base{}, Blueprints: struct {
		BlueprintStore
		*actionStateRecorder
	}{nil, rec}}
	tracker := svc.newBlueprintSyncActionTracker("bsr-1", []BlueprintPlanAction{
		{Kind: BlueprintResourceEnvironment, Name: "production", SourcePath: staging},
		{Kind: BlueprintResourceEnvironment, Name: "production", SourcePath: production},
		{Kind: BlueprintResourceService, Name: "web"},
	})
	held := []heldControls{{grouping: parsedGrouping{environmentName: "production", pointer: production}}}
	const created, running, success, failed = store.BlueprintSyncStateCreated, store.BlueprintSyncStateRunning, store.BlueprintSyncStateSuccess, store.BlueprintSyncStateError
	for _, step := range []struct {
		name string
		do   func(context.Context)
		want [3]string
	}{
		{"the first write", func(ctx context.Context) { tracker.startEnvironments(ctx) }, [3]string{running, running, created}},
		{"its end", func(ctx context.Context) { tracker.succeedEnvironments(ctx, held) }, [3]string{success, created, created}},
		{"the last write", func(ctx context.Context) { tracker.startHeldEnvironments(ctx, held) }, [3]string{success, running, created}},
		{"its refusal", func(ctx context.Context) { tracker.finish(ctx, errors.New("refused")) }, [3]string{success, failed, created}},
	} {
		step.do(context.Background())
		if got := [3]string{tracker.states[0].State, tracker.states[1].State, tracker.states[2].State}; got != step.want {
			t.Errorf("after %s: %v, want %v", step.name, got, step.want)
		}
	}
}
