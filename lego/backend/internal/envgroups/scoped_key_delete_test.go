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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestDeleteEnvGroupDirectScopedKeyGrants pins defense-in-depth inside
// envgroups.Service.DeleteEnvGroup and ActionCapabilities (w34-routine/080):
// unlinked groups and stale-only links delete with env_groups:read_write alone,
// whereas live linked services require services.manage (plus deploys.run when
// the service is not suspended and auto-deploys on delete), live linked build
// sources require buildsources.manage, refused calls leave the group and links
// untouched with zero allowed audit rows, and KeyGrants failures fail closed.
func TestDeleteEnvGroupDirectScopedKeyGrants(t *testing.T) {
	noAutoID := ids.New(ids.Service)
	autoID := ids.New(ids.Service)
	suspID := ids.New(ids.Service)
	bdsID := ids.New(ids.BuildSource)

	makeApp := func(pubID, name string, spec appv1alpha1.AppSpec) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:      pubID,
				Namespace: "default",
				UID:       types.UID("uid-" + pubID),
				Labels: map[string]string{
					core.LabelTenant:      "tea-test",
					core.LabelAppID:       pubID,
					core.LabelServiceName: name,
				},
			},
			Spec: spec,
		}
	}

	apps := []client.Object{
		makeApp(noAutoID, "web-noauto", appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, Repo: "https://github.com/acme/noauto", AutoDeploy: false,
		}),
		makeApp(autoID, "web-auto", appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, Repo: "https://github.com/acme/auto", AutoDeploy: true,
		}),
		makeApp(suspID, "web-susp", appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, Repo: "https://github.com/acme/susp", AutoDeploy: true, Suspended: true,
		}),
		makeApp(bdsID, "bds-git", appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/acme/bds", AutoDeploy: true,
		}),
	}

	st := newFakeStore()
	svc := newService(st, apps...)
	svc.Workspace = coretest.Members{
		"tester":          {"tea-test"},
		"key-none":        {"tea-test"},
		"key-evg-only":    {"tea-test"},
		"key-evg-svc":     {"tea-test"},
		"key-evg-svc-dep": {"tea-test"},
		"key-evg-bds":     {"tea-test"},
		"key-evg-all":     {"tea-test"},
	}
	seedCtx := testCtx()

	seedGroup := func(name string, linkIDs ...string) string {
		t.Helper()
		g, err := svc.CreateEnvGroup(seedCtx, CreateEnvGroupRequest{
			Name:    name,
			EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}},
		})
		if err != nil {
			t.Fatalf("seed group %s: %v", name, err)
		}
		for _, lid := range linkIDs {
			linkCtx := seedCtx
			if k, ok := ids.KindOf(lid); ok && k == ids.BuildSource {
				linkCtx = core.WithBuildSources(seedCtx)
			}
			if _, err := svc.LinkService(linkCtx, g.ID, lid, DeployModeNoDeploy); err != nil {
				t.Fatalf("seed link %s -> %s: %v", g.ID, lid, err)
			}
		}
		return g.ID
	}

	gUnlinked := seedGroup("eg-unlinked")
	gNoAuto := seedGroup("eg-noauto", noAutoID)
	gAuto := seedGroup("eg-auto", autoID)
	gSusp := seedGroup("eg-susp", suspID)
	gBDS := seedGroup("eg-bds", bdsID)
	gBoth := seedGroup("eg-both", autoID, bdsID)

	// Stale link pointing to a deleted service ID (not in fake k8s client).
	gStale := seedGroup("eg-stale")
	staleID := ids.New(ids.Service)
	if _, err := svc.mutateGroup(seedCtx, gStale, func(cur *store.EnvGroup) error {
		cur.ServiceLinks = []string{staleID}
		return nil
	}); err != nil {
		t.Fatalf("seed stale link: %v", err)
	}

	svc.KeyGrants = coretest.KeyGrants{
		"key-none":        core.KeyGrantFromEntries([]string{}),
		"key-evg-only":    core.KeyGrantFromEntries([]string{"env_groups:read_write"}),
		"key-evg-svc":     core.KeyGrantFromEntries([]string{"env_groups:read_write", "services:read_write"}),
		"key-evg-svc-dep": core.KeyGrantFromEntries([]string{"env_groups:read_write", "services:read_write", "deploys_run:run"}),
		"key-evg-bds":     core.KeyGrantFromEntries([]string{"env_groups:read_write", "build_sources:read_write"}),
		"key-evg-all":     core.KeyGrantFromEntries([]string{"env_groups:read_write", "services:read_write", "build_sources:read_write", "deploys_run:run"}),
	}
	sink := &viewAuditSink{}
	svc.Audit = sink

	keyCtx := func(id string) context.Context {
		return core.WithIdentity(testCtx(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}

	assertIntact := func(gid string, wantLinks []string) {
		t.Helper()
		got, err := svc.GetEnvGroup(seedCtx, gid)
		if err != nil {
			t.Fatalf("group %s should remain intact after refusal, got err=%v", gid, err)
		}
		if !slices.Equal(got.ServiceLinks, wantLinks) {
			t.Fatalf("group %s ServiceLinks = %v, want %v", gid, got.ServiceLinks, wantLinks)
		}
	}

	assertDeleteCap := func(keyID, gid string, wantAllowed bool) {
		t.Helper()
		decs, err := svc.ActionCapabilities(keyCtx(keyID), gid)
		if err != nil {
			t.Fatalf("ActionCapabilities(%s, %s): %v", keyID, gid, err)
		}
		for _, d := range decs {
			if d.Action != core.ActionDelete {
				continue
			}
			if wantAllowed && d.Outcome != core.DecisionAllowed {
				t.Errorf("ActionCapabilities(%s, %s) delete = %+v, want allowed", keyID, gid, d)
			}
			if !wantAllowed && (d.Outcome != core.DecisionDenied || d.Reason != core.ReasonInsufficientPermission) {
				t.Errorf("ActionCapabilities(%s, %s) delete = %+v, want denied/insufficient_permission", keyID, gid, d)
			}
			return
		}
		t.Fatalf("ActionCapabilities(%s, %s) missing delete action", keyID, gid)
	}

	// Refusals: missing grants must name only the missing actions and leave groups intact.
	if err := svc.DeleteEnvGroup(keyCtx("key-none"), gUnlinked); !slices.Equal(missingGrantActions(t, err), []string{"envgroups.manage"}) {
		t.Errorf("key-none unlinked missing = %v", err)
	}
	assertIntact(gUnlinked, []string{})

	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gNoAuto); !slices.Equal(missingGrantActions(t, err), []string{"services.manage"}) {
		t.Errorf("key-evg-only noauto missing = %v", err)
	}
	assertIntact(gNoAuto, []string{noAutoID})
	assertDeleteCap("key-evg-only", gNoAuto, false)
	assertDeleteCap("key-evg-svc", gNoAuto, true)

	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gAuto); !slices.Equal(missingGrantActions(t, err), []string{"deploys.run", "services.manage"}) {
		t.Errorf("key-evg-only auto missing = %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-svc"), gAuto); !slices.Equal(missingGrantActions(t, err), []string{"deploys.run"}) {
		t.Errorf("key-evg-svc auto missing = %v", err)
	}
	assertIntact(gAuto, []string{autoID})
	assertDeleteCap("key-evg-only", gAuto, false)
	assertDeleteCap("key-evg-svc", gAuto, false)
	assertDeleteCap("key-evg-svc-dep", gAuto, true)

	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gSusp); !slices.Equal(missingGrantActions(t, err), []string{"services.manage"}) {
		t.Errorf("key-evg-only suspended missing = %v", err)
	}
	assertIntact(gSusp, []string{suspID})
	assertDeleteCap("key-evg-svc", gSusp, true)

	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gBDS); !slices.Equal(missingGrantActions(t, err), []string{"buildsources.manage"}) {
		t.Errorf("key-evg-only bds missing = %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-svc"), gBDS); !slices.Equal(missingGrantActions(t, err), []string{"buildsources.manage"}) {
		t.Errorf("key-evg-svc bds missing = %v", err)
	}
	assertIntact(gBDS, []string{bdsID})
	assertDeleteCap("key-evg-only", gBDS, false)
	assertDeleteCap("key-evg-bds", gBDS, true)

	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gBoth); !slices.Equal(missingGrantActions(t, err), []string{"buildsources.manage", "deploys.run", "services.manage"}) {
		t.Errorf("key-evg-only both missing = %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-svc-dep"), gBoth); !slices.Equal(missingGrantActions(t, err), []string{"buildsources.manage"}) {
		t.Errorf("key-evg-svc-dep both missing = %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-bds"), gBoth); !slices.Equal(missingGrantActions(t, err), []string{"deploys.run", "services.manage"}) {
		t.Errorf("key-evg-bds both missing = %v", err)
	}
	assertIntact(gBoth, []string{autoID, bdsID})

	// Zero allowed audit rows were emitted by any of the refused deletes.
	for _, ev := range sink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Errorf("refused delete recorded allowed audit event: %+v", ev)
		}
	}

	// Fail closed (503 ErrAuthzUnavailable) when KeyGrants lookup fails.
	savedGrants := svc.KeyGrants
	svc.KeyGrants = failingKeyGrants{err: errors.New("db down")}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gUnlinked); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("unlinked DeleteEnvGroup with failing KeyGrants = %v, want ErrAuthzUnavailable", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-all"), gAuto); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("linked DeleteEnvGroup with failing KeyGrants = %v, want ErrAuthzUnavailable", err)
	}
	svc.KeyGrants = savedGrants

	// Permitted deletes succeed once matching grants are held.
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gUnlinked); err != nil {
		t.Fatalf("key-evg-only unlinked delete: %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-only"), gStale); err != nil {
		t.Fatalf("key-evg-only stale-link delete: %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-svc"), gNoAuto); err != nil {
		t.Fatalf("key-evg-svc noauto delete: %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-svc"), gSusp); err != nil {
		t.Fatalf("key-evg-svc suspended delete: %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-bds"), gBDS); err != nil {
		t.Fatalf("key-evg-bds build-source delete: %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-svc-dep"), gAuto); err != nil {
		t.Fatalf("key-evg-svc-dep auto delete: %v", err)
	}
	if err := svc.DeleteEnvGroup(keyCtx("key-evg-all"), gBoth); err != nil {
		t.Fatalf("key-evg-all both delete: %v", err)
	}
}
