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

package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rulesMemStore is memStore plus the workspaces' rules. A pass reads them all at
// its start, and one workspace's again for each resource it has given rules.
type rulesMemStore struct {
	*memStore
	rules  map[string][]core.IPAllowListEntry
	broken bool
	reads  int // of all of them
	again  int // of one workspace's
}

func (s *rulesMemStore) AllWorkspaceIPAllowLists(context.Context) (map[string][]core.IPAllowListEntry, error) {
	s.reads++
	if s.broken {
		return nil, errors.New("db down")
	}
	return s.rules, nil
}

func (s *rulesMemStore) WorkspaceIPAllowList(_ context.Context, id string) ([]core.IPAllowListEntry, bool, error) {
	s.again++
	entries, ok := s.rules[id]
	return entries, ok, nil
}

// w9/m388: the projector stamps a CR it creates with its workspace's layer —
// web services and static sites only, the saved CIDRs or nothing for a
// workspace that never saved rules. A pass that could not read the rules
// creates no such CR rather than one outside them; the next pass creates it.
func TestProjectorCreatesAppsInsideTheirWorkspaceLayer(t *testing.T) {
	ctx := context.Background()
	rec, mem, cl := newTestReconciler(t)
	st := &rulesMemStore{memStore: mem, broken: true}
	rec.Store = st
	ruled, _ := mem.CreateTenant(ctx, "ruled", "scale")
	open, _ := mem.CreateTenant(ctx, "open", "scale")
	st.rules = map[string][]core.IPAllowListEntry{ruled.ID: {{CIDRBlock: "203.0.113.0/24"}}}
	create := func(tenant, name, typ string) App {
		t.Helper()
		row, err := mem.CreateApp(ctx, App{TenantID: tenant, Name: name, Type: typ, Image: "traefik/whoami", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	web := create(ruled.ID, "web", appv1alpha1.TypeWebService)
	site := create(ruled.ID, "site", appv1alpha1.TypeStaticSite)
	private := create(ruled.ID, "private", appv1alpha1.TypePrivateService)
	unruled := create(open.ID, "web", appv1alpha1.TypeWebService)
	layers := func() map[string][]string {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := cl.List(ctx, &apps); err != nil {
			t.Fatal(err)
		}
		out := map[string][]string{}
		for _, a := range apps.Items {
			out[a.Labels[core.LabelAppID]] = a.Spec.WorkspaceIPAllowList
		}
		return out
	}

	if err := rec.ReconcileOnce(ctx); err == nil {
		t.Fatal("a failed rules read was not reported")
	}
	got := layers()
	if layer, ok := got[private.ID]; len(got) != 1 || !ok || layer != nil {
		t.Errorf("with the rules unknown, created %v; want the private service alone, with no layer", got)
	}

	st.broken = false
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	got = layers()
	want := []string{"203.0.113.0/24"}
	if !slices.Equal(got[web.ID], want) || !slices.Equal(got[site.ID], want) {
		t.Errorf("web %v / static %v, want %v", got[web.ID], got[site.ID], want)
	}
	if layer, ok := got[unruled.ID]; !ok || layer != nil {
		t.Errorf("unruled workspace: created=%v layer=%v; want created with no layer", ok, layer)
	}

	// Once every CR enforces its rules, a pass reads them once, for all.
	st.reads, st.again = 0, 0
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if st.reads != 1 || st.again != 0 {
		t.Errorf("a resync read all rules %d times and one workspace's %d times, want once and never", st.reads, st.again)
	}
}
