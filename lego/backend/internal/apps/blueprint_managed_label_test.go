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

// A Blueprint manages a live resource that carries its label
// (docs/ADR032-environments.md § Blueprint syncs and protected environments).
// Its claim reserves the declared name against other Blueprints.

const (
	ordersFile   = "databases:\n  - {name: orders, plan: basic-256mb, ipAllowList: []}\n"
	sessionsFile = "services:\n  - {name: sessions, type: keyvalue, plan: starter, ipAllowList: []}\n"
)

// claims has pushTestBlueprint hold the claim on kind/name, and no more.
func (w *pushWorkspace) claims(t *testing.T, kind store.BlueprintClaimKind, name string) {
	t.Helper()
	if err := w.blueprints.ClaimBlueprintResource(context.Background(), "tea-a", kind, name, pushTestBlueprint, ""); err != nil {
		t.Fatal(err)
	}
}

func (w *pushWorkspace) claimID(kind store.BlueprintClaimKind, name string) string {
	return w.blueprints.claimIDs[claimKey("tea-a", kind, name)]
}

// keyValue is the Key Value displayed as name.
func (w *pushWorkspace) keyValue(t *testing.T, name string) appv1alpha1.KeyValue {
	t.Helper()
	var list appv1alpha1.KeyValueList
	if err := w.svc.Client.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Items, func(kv appv1alpha1.KeyValue) bool { return kv.Spec.Name == name })
	if i < 0 {
		t.Fatalf("no Key Value %q", name)
	}
	return list.Items[i]
}

// buildSource is the carrier of the build source displayed as name.
func (w *pushWorkspace) buildSource(t *testing.T, name string) *appv1alpha1.App {
	t.Helper()
	carriers, err := (&workspaceSnapshot{s: w.svc, tenantID: "tea-a"}).buildSources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if carriers[name] == nil {
		t.Fatalf("no build source %q", name)
	}
	return carriers[name]
}

// A protected resource without the Blueprint's label waits for an Admin,
// whether the file declares it or reads its secret, and is the Blueprint's
// after one Admin sync.
func TestABlueprintManagesAProtectedResourceByItsLabel(t *testing.T) {
	const (
		service, database   = store.BlueprintClaimService, store.BlueprintClaimDatabase
		keyValue, buildFrom = store.BlueprintClaimKeyValue, store.BlueprintClaimBuildSource
	)
	for name, tc := range map[string]struct {
		setup func(t *testing.T, w *pushWorkspace)
		kind  store.BlueprintClaimKind
		claim string
		file  string
		names string
	}{
		"reading a Postgres":                  {kind: database, claim: "orders", file: webFile("web", "a:1", ordersURL), names: `database "orders"`},
		"reading a Key Value":                 {kind: keyValue, claim: "sessions", file: webFile("web", "a:1", sessionsURL), names: `key value "sessions"`},
		"declaring a Postgres":                {kind: database, claim: "orders", file: ordersFile + webFile("web", "a:1"), names: `database "orders"`},
		"declaring a Postgres and reading it": {kind: database, claim: "orders", file: ordersFile + webFile("web", "a:1", ordersURL), names: `database "orders"`},
		"declaring a Key Value": {
			kind: keyValue, claim: "sessions", file: sessionsFile + webEntry("  ", "web", "a:1"), names: `key value "sessions"`,
		},
		"declaring a service": {kind: service, claim: "legacy", file: webFile("legacy", "a:1"), names: `service "legacy"`},
		"copying a service's variable": {
			kind: service, claim: "legacy", file: webFile("web", "a:1", legacyToken), names: `service "legacy"`,
		},
		"reading what a claimed service reads": {
			setup: helperRuns(ordersURL), kind: service, claim: "helper", file: webFile("web", "a:1", ordersURL), names: `database "orders"`,
		},
		"declaring a build source that reads a Postgres": {
			setup: adminDeploys(monoFile("make", ordersURL)), kind: buildFrom, claim: "mono",
			file: monoFile("make all") + webFile("web", "a:1"), names: `build source "mono", which runs with the secrets of database "orders"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			if tc.setup != nil {
				tc.setup(t, w)
			}
			w.claims(t, tc.kind, tc.claim)
			w.pushWaitsForAnAdmin(t, tc.file, tc.names)
			w.refused(t, "a Developer's Manual sync", func() error { return w.manualSync("dev", tc.file) })
			w.mustSyncAsAdmin(t, tc.file)
			w.mustPush(t, strings.ReplaceAll(tc.file, "a:1", "a:2"))
		})
	}
}

// The refusal of a read is the same on every surface, whatever claim the
// Blueprint holds.
func TestAClaimChangesNoRefusalOnAnySurface(t *testing.T) {
	for _, surface := range blueprintSurfaceNames {
		w := newPushWorkspace(t)
		w.svc.GitFetcher = fakeBlueprintFetcher{contents: webFile("web", "a:1", ordersURL)}
		sync := func() string {
			return syncSurfaces.call(t, w.svc, asMember("dev"), surface, pushTestBlueprint, nil)
		}
		want := sync()
		w.claims(t, store.BlueprintClaimDatabase, "orders")
		if got := sync(); got != want || !strings.Contains(got, "only workspace Admins can view credentials") {
			t.Errorf("%s = %q with the claim, %q without it; want the same refusal", surface, got, want)
		}
	}
}

// haltingClaims is a Blueprint store that runs halt before the claim on the
// service name, whose error stops the sync there: after its datastores and
// build sources, and before its ownership stamp.
type haltingClaims struct {
	*fakeBlueprintStore
	name string
	halt func() error
}

func (h *haltingClaims) ClaimBlueprintResource(ctx context.Context, tenantID string, kind store.BlueprintClaimKind, name, blueprintID, expectedOwner string) error {
	if h.halt != nil && kind == store.BlueprintClaimService && name == h.name {
		halt := h.halt
		h.halt = nil
		if err := halt(); err != nil {
			return err
		}
	}
	return h.fakeBlueprintStore.ClaimBlueprintResource(ctx, tenantID, kind, name, blueprintID, expectedOwner)
}

// What a sync creates carries its Blueprint's label from the first write, so a
// push that stops halfway applies when it runs again, in a protected
// environment too.
func TestWhatASyncCreatesIsItsBlueprintsWhenItStopsHalfway(t *testing.T) {
	const file = `projects:
  - name: shop
    environments:
      - name: production
        databases:
          - {name: fresh, plan: basic-256mb, ipAllowList: []}
        services:
          - {name: store, type: keyvalue, plan: starter, ipAllowList: []}
          - {name: api, type: web, runtime: image, image: {url: "a:1"}, plan: starter, envVars: [{key: DATABASE_URL, fromDatabase: {name: fresh, property: connectionString}}]}
          - {name: worker, type: web, runtime: image, image: {url: "a:1"}, plan: starter, envVars: [{key: CACHE_URL, fromService: {type: keyvalue, name: store, property: connectionString}}]}
`
	w := newPushWorkspace(t)
	managesInProduction(t, w)
	stopped := errors.New("the store is unavailable")
	w.svc.Blueprints = &haltingClaims{fakeBlueprintStore: w.blueprints, name: "worker", halt: func() error { return stopped }}
	mono := monoFile("make", `{key: MODE, value: ci}`)
	if err := w.pushError(file + mono); !errors.Is(err, stopped) {
		t.Fatalf("the first push = %v, want it stopped at worker", err)
	}
	fresh, cache := w.database(t, "fresh"), w.keyValue(t, "store")
	for _, obj := range []client.Object{&fresh, &cache, w.app(t, "api"), w.buildSource(t, "mono")} {
		if got := obj.GetLabels()[core.LabelBlueprint]; got != pushTestBlueprint {
			t.Errorf("%T %s is managed by %q, want %s", obj, obj.GetName(), got, pushTestBlueprint)
		}
	}
	if got := w.buildSource(t, "mono").Annotations[annotationBlueprintBuildSourceName]; got != "mono" {
		t.Errorf("the build source records the declared name %q, want mono", got)
	}
	w.mustPush(t, file+mono)
	w.mustPush(t, strings.ReplaceAll(file, "a:1", "a:2")+mono)
	if again := w.database(t, "fresh"); again.Name != fresh.Name || w.claimID(store.BlueprintClaimDatabase, "fresh") != fresh.Name {
		t.Errorf("the retry has fresh as %s with the claim on %s, want %s", again.Name, w.claimID(store.BlueprintClaimDatabase, "fresh"), fresh.Name)
	}
}

// What a deploy under no Blueprint creates carries no Blueprint's label.
func TestADeployUnderNoBlueprintLabelsNothing(t *testing.T) {
	w := newPushWorkspace(t)
	plain, cache := w.database(t, "plain"), w.keyValue(t, "cache")
	for _, obj := range []client.Object{&plain, &cache, w.app(t, "helper")} {
		if got, labelled := obj.GetLabels()[core.LabelBlueprint]; labelled {
			t.Errorf("%T %s is managed by %q, want no Blueprint", obj, obj.GetName(), got)
		}
	}
}

// The ownership stamp follows the ids the apply wrote: only that comes under
// the Blueprint, whatever name each resource has when the stamp runs.
func TestTheOwnershipStampFollowsTheIDsTheApplyWrote(t *testing.T) {
	label := func(obj client.Object) string { return obj.GetLabels()[core.LabelBlueprint] }
	t.Run("a Postgres", func(t *testing.T) {
		w := newPushWorkspace(t)
		file := ordersFileNamed("reports") + webFile("web", "a:1")
		w.mustPush(t, file)
		written, other := w.database(t, "reports"), w.database(t, "orders")
		w.svc.Blueprints = &haltingClaims{fakeBlueprintStore: w.blueprints, name: "web", halt: func() error {
			renameOutside(t, w.svc, &written, "reports-old")
			renameOutside(t, w.svc, &other, "reports")
			return nil
		}}
		w.mustPush(t, strings.ReplaceAll(file, "a:1", "a:2"))
		if got := w.database(t, "reports"); got.Name != other.Name || label(&got) != "" {
			t.Errorf("the Postgres the sync did not write is managed by %q", label(&got))
		}
		if got := w.database(t, "reports-old"); label(&got) != pushTestBlueprint || w.claimID(store.BlueprintClaimDatabase, "reports") != written.Name {
			t.Errorf("the Postgres it wrote is managed by %q with the claim on %s, want %s", label(&got), w.claimID(store.BlueprintClaimDatabase, "reports"), written.Name)
		}
	})
	t.Run("a Key Value", func(t *testing.T) {
		w := newPushWorkspace(t)
		file := strings.ReplaceAll(sessionsFile, "sessions", "queue") + webEntry("  ", "web", "a:1")
		w.mustPush(t, file)
		written, other := w.keyValue(t, "queue"), w.keyValue(t, "sessions")
		w.svc.Blueprints = &haltingClaims{fakeBlueprintStore: w.blueprints, name: "web", halt: func() error {
			renameOutside(t, w.svc, &written, "queue-old")
			renameOutside(t, w.svc, &other, "queue")
			return nil
		}}
		w.mustPush(t, strings.ReplaceAll(file, "a:1", "a:2"))
		if got := w.keyValue(t, "queue"); got.Name != other.Name || label(&got) != "" {
			t.Errorf("the Key Value the sync did not write is managed by %q", label(&got))
		}
		if got := w.keyValue(t, "queue-old"); label(&got) != pushTestBlueprint || w.claimID(store.BlueprintClaimKeyValue, "queue") != written.Name {
			t.Errorf("the Key Value it wrote is managed by %q with the claim on %s, want %s", label(&got), w.claimID(store.BlueprintClaimKeyValue, "queue"), written.Name)
		}
	})
	t.Run("a build source", func(t *testing.T) {
		w := newPushWorkspace(t)
		adminDeploys(monoFile("make", ordersURL))(t, w)
		file := strings.ReplaceAll(monoFile("make", `{key: MODE, value: ci}`), "mono", "tools") + webFile("web", "a:1")
		w.mustPush(t, file)
		written, other := w.buildSource(t, "tools"), w.buildSource(t, "mono")
		rename := func(carrier *appv1alpha1.App, name string) error {
			carrier.Spec.DisplayName = name
			return w.svc.Client.Update(context.Background(), carrier)
		}
		w.svc.Blueprints = &haltingClaims{fakeBlueprintStore: w.blueprints, name: "web", halt: func() error {
			return errors.Join(rename(written, "tools-old"), rename(other, "tools"))
		}}
		w.mustPush(t, strings.ReplaceAll(file, "a:1", "a:2"))
		if got := w.buildSource(t, "tools"); got.Name != other.Name || label(got) != "" {
			t.Errorf("the build source the sync did not write is managed by %q", label(got))
		}
		if got := w.buildSource(t, "tools-old"); label(got) != pushTestBlueprint || got.Annotations[annotationBlueprintBuildSourceName] != "tools" {
			t.Errorf("the build source it wrote is managed by %q as %q", label(got), got.Annotations[annotationBlueprintBuildSourceName])
		}
	})
}

func ordersFileNamed(name string) string { return strings.ReplaceAll(ordersFile, "orders", name) }

// A plan records a datastore's id on a claim that has none only for one its
// Blueprint manages.
func TestAPlanRecordsNoIDOfADatastoreItsBlueprintDoesNotManage(t *testing.T) {
	w := newPushWorkspace(t)
	w.claims(t, store.BlueprintClaimDatabase, "orders")
	w.claims(t, store.BlueprintClaimKeyValue, "sessions")
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: productionDatastores}
	ids := func() [2]string {
		return [2]string{w.claimID(store.BlueprintClaimDatabase, "orders"), w.claimID(store.BlueprintClaimKeyValue, "sessions")}
	}
	plan, err := w.svc.PlanBlueprint(asMember("dev"), pushTestBlueprint, "tea-a")
	if err != nil || plan.PlanningOutcome != PlanningPlanned {
		t.Fatalf("plan = %+v, %v; want one that associates both", plan, err)
	}
	for _, name := range []string{"orders", "sessions"} {
		if a := planAction(t, syncActions(t, plan), name); a.Operation != BlueprintPlanAssociate {
			t.Errorf("%s planned %q, want associate", name, a.Operation)
		}
	}
	if got := ids(); got != [2]string{} {
		t.Errorf("the plan recorded %q", got)
	}
	manageAs(t, w.svc, pushTestBlueprint, store.BlueprintClaimDatabase, "orders")
	manageAs(t, w.svc, pushTestBlueprint, store.BlueprintClaimKeyValue, "sessions")
	if _, err := w.svc.PlanBlueprint(asMember("dev"), pushTestBlueprint, "tea-a"); err != nil {
		t.Fatal(err)
	}
	if got, want := ids(), [2]string{w.database(t, "orders").Name, w.keyValue(t, "sessions").Name}; got != want {
		t.Errorf("the plan of what the Blueprint manages recorded %q, want %q", got, want)
	}
}

// A Blueprint lists what it manages: a resource it only claims is not there,
// in a protected environment or outside one.
func TestABlueprintListsTheResourcesThatCarryItsLabel(t *testing.T) {
	w := newPushWorkspace(t)
	adminDeploys(monoFile("make"))(t, w)
	claims := map[store.BlueprintClaimKind]string{
		store.BlueprintClaimService: "helper", store.BlueprintClaimDatabase: "plain", store.BlueprintClaimKeyValue: "cache", store.BlueprintClaimBuildSource: "mono",
	}
	for kind, name := range claims {
		w.claims(t, kind, name)
	}
	b := w.blueprints.blueprints[pushTestBlueprint]
	b.Manifest = monoFile("make") + ordersFileNamed("plain") + strings.ReplaceAll(sessionsFile, "sessions", "cache") + webEntry("  ", "helper", "nginx:1")
	w.blueprints.blueprints[pushTestBlueprint] = b
	listed := func() []string {
		view, err := w.svc.GetBlueprintByID(asMember("dev"), pushTestBlueprint, "tea-a")
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, r := range view.Resources {
			names = append(names, r.Name)
		}
		slices.Sort(names)
		return names
	}
	if got := listed(); len(got) != 0 {
		t.Errorf("the Blueprint lists %v, which it only claims", got)
	}
	for kind, name := range claims {
		manageAs(t, w.svc, pushTestBlueprint, kind, name)
	}
	if got := listed(); !slices.Equal(got, []string{"cache", "helper", "mono", "plain"}) {
		t.Errorf("the Blueprint lists %v, want everything it manages", got)
	}
}

// A service's App made again from its row has no Blueprint label, so in a
// protected environment one Admin sync puts it back under its Blueprint.
func TestAnAppMadeAgainTakesOneAdminSync(t *testing.T) {
	w := newPushWorkspace(t)
	managesInProduction(t, w)
	w.mustPush(t, productionFile("web", "a:1"))
	web := w.app(t, "web")
	again := &appv1alpha1.App{ObjectMeta: *web.ObjectMeta.DeepCopy(), Spec: *web.Spec.DeepCopy()}
	again.ResourceVersion, again.UID, again.Annotations = "", "", nil
	delete(again.Labels, core.LabelBlueprint)
	if err := errors.Join(w.svc.Client.Delete(context.Background(), web), w.svc.Client.Create(context.Background(), again)); err != nil {
		t.Fatal(err)
	}
	w.pushWaitsForAnAdmin(t, productionFile("web", "a:2"), `service "web"`)
	w.mustSyncAsAdmin(t, productionFile("web", "a:2"))
	w.mustPush(t, productionFile("web", "a:3"))
}
