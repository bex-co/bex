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
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// secretGuessBlueprint is a build source and a linked service whose literal
// values stand for the secrets a caller might guess.
func secretGuessBlueprint(sourceValue, serviceValue string) string {
	return `
buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: node
      buildCommand: npm ci
      envVars:
        - key: NPM_TOKEN
          value: ` + sourceValue + `
services:
  - type: web
    name: api
    buildSource: mono
    startCommand: node api.js
    envVars:
      - key: API_TOKEN
        value: ` + serviceValue + `
`
}

// A plan compares a file's literal with the stored value only for a caller
// who may read it (w34-routine/219): a right and a wrong guess plan alike for
// anyone else, each literal listed as a possible change, while a reader still
// sees exactly which differ.
func TestBlueprintPlanOfAGuessedLiteralTellsANonReaderNothing(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	stored := secretGuessBlueprint("npm-right", "api-right")
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: stored}); err != nil {
		t.Fatal(err)
	}
	plan := func(manifest string) (map[string]BlueprintPlanAction, string) {
		t.Helper()
		v, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, "")
		if err != nil || !v.Valid || v.Plan == nil {
			t.Fatalf("validate = %+v, %v", v, err)
		}
		raw, err := json.Marshal(v.Plan)
		if err != nil {
			t.Fatal(err)
		}
		actions := map[string]BlueprintPlanAction{}
		for _, a := range v.Plan.Actions {
			actions[a.Name] = a
		}
		return actions, string(raw)
	}
	wrong := secretGuessBlueprint("npm-wrong", "api-wrong")

	right, _ := plan(stored)
	if right["api"].Operation != BlueprintPlanNoop || right["mono"].Operation != BlueprintPlanNoop {
		t.Fatalf("a reader's plan of the stored values = %+v, want no change", right)
	}
	guessed, _ := plan(wrong)
	if guessed["api"].Operation != BlueprintPlanUpdate || guessed["mono"].Operation != BlueprintPlanUpdate {
		t.Fatalf("a reader's plan of other values = %+v, want both updated", guessed)
	}

	for _, tc := range []struct {
		name string
		deny string
	}{
		{"no can_view_sensitive", core.RelCanViewSensitive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc.Authz = denyRelationChecker{deny: tc.deny}
			defer func() { svc.Authz = nil }()
			rightActions, rightRaw := plan(stored)
			_, wrongRaw := plan(wrong)
			if rightRaw != wrongRaw {
				t.Fatalf("the plan tells a right guess from a wrong one:\nright %s\nwrong %s", rightRaw, wrongRaw)
			}
			if api := rightActions["api"]; api.Operation != BlueprintPlanUpdate || !hasChangedField(api, "envVars") ||
				!strings.Contains(api.Message, "may change environment variable API_TOKEN (this plan cannot read its value)") {
				t.Fatalf("service action = %+v, want envVars listed as a possible change", api)
			}
			if mono := rightActions["mono"]; mono.Operation != BlueprintPlanUpdate || !hasChangedField(mono, "git.envVars") ||
				!strings.Contains(mono.Message, "may change environment variable NPM_TOKEN") {
				t.Fatalf("build source action = %+v, want git.envVars listed as a possible change", mono)
			}
			for _, secret := range []string{"npm-right", "api-right", "npm-wrong", "api-wrong"} {
				if strings.Contains(rightRaw+wrongRaw, secret) {
					t.Fatalf("the plan carries %q", secret)
				}
			}
		})
	}
}

func hasChangedField(action BlueprintPlanAction, path string) bool {
	for _, c := range action.ChangedFields {
		if c.Path == path {
			return true
		}
	}
	return false
}

// Blueprint create, update and sync answer with the Blueprint as Get does:
// its stored manifest, which carries the file's literal values, only to a
// caller who may read it (w34-routine/255).
func TestBlueprintWritesAnswerTheManifestOnlyToItsReaders(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, `services:
  - type: web
    name: api
    runtime: image
    image:
      url: nginx:1.27
    envVars:
      - {key: API_TOKEN, value: manifest-secret}
`)
	checker := &relationChecker{allow: map[string]bool{
		core.RelCanView: true, core.RelCanCreate: true, core.RelCanViewSensitive: true,
	}}
	svc.Authz = checker
	created, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if created.Manifest == "" {
		t.Fatal("a reader's create answered no manifest")
	}
	checker.allow[core.RelCanViewSensitive] = false
	name := "renamed"
	updated, err := svc.UpdateBlueprint(ctx, created.ID, "tea-a", UpdateBlueprintRequest{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Manifest != "" || updated.Name != name {
		t.Fatalf("a non-reader's update = name %q manifest %q, want the new name and no manifest", updated.Name, updated.Manifest)
	}
	synced, err := svc.SyncBlueprint(ctx, created.ID, "tea-a", "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if synced.Blueprint.Manifest != "" || synced.Blueprint.ID != created.ID {
		t.Fatalf("a non-reader's sync answered %+v, want the Blueprint without its manifest", synced.Blueprint)
	}
	second, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/copy", Branch: "main", ExistingResources: store.BlueprintExistingCreateNew})
	if err != nil {
		t.Fatal(err)
	}
	if second.Manifest != "" {
		t.Fatal("a non-reader's create answered the manifest")
	}
	checker.allow[core.RelCanViewSensitive] = true
	if synced, err = svc.SyncBlueprint(ctx, created.ID, "tea-a", "", "", nil); err != nil || synced.Blueprint.Manifest == "" {
		t.Fatalf("a reader's sync = %+v, %v; want the manifest", synced.Blueprint, err)
	}
}

// externalDatastoreStack is a service wiring the connection of a Postgres and
// a Key Value this file does not declare.
const externalDatastoreStack = `
services:
  - type: web
    name: thief
    runtime: image
    image:
      url: nginx:1.27
    envVars:
      - key: DB_URL
        fromDatabase:
          name: ext-db
          property: connectionString
      - key: KV_URL
        fromService:
          type: keyvalue
          name: ext-kv
          property: connectionString
`

// newExternalDatastoreService has a Postgres and a Key Value no Blueprint
// manages, made by an earlier deploy of their own file.
func newExternalDatastoreService(t *testing.T) (*Service, client.Client, context.Context) {
	t.Helper()
	svc, cl := newService(nil)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: `databases:
  - name: ext-db
    plan: free
services:
  - type: keyvalue
    name: ext-kv
    plan: starter
    ipAllowList: []
`}); err != nil {
		t.Fatal(err)
	}
	return svc, cl, ctx
}

func thiefExists(t *testing.T, cl client.Client) bool {
	t.Helper()
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil {
		t.Fatal(err)
	}
	for _, a := range apps.Items {
		if a.Labels[core.LabelServiceName] == "thief" || a.Name == "thief" || a.Spec.Subdomain == "thief" {
			return true
		}
	}
	return false
}

// An interactive apply that wires the connection of a Postgres or Key Value
// it does not manage reads it, so it needs what reading it needs: the
// datastore's can_view_sensitive, and in a protected environment the Admin
// role (w34-routine/346). It is refused before anything is written; a reader
// and a Blueprint's own Git-triggered sync are not.
func TestBlueprintApplyWiresAnUnmanagedDatastoreOnlyForItsReaders(t *testing.T) {
	t.Run("a caller without can_view_sensitive", func(t *testing.T) {
		svc, cl, ctx := newExternalDatastoreService(t)
		svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: externalDatastoreStack}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("DeployStack = %v, want forbidden", err)
		}
		if thiefExists(t, cl) {
			t.Fatal("the refused apply created its service")
		}
		svc.Authz = nil
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: externalDatastoreStack}); err != nil {
			t.Fatalf("a reader's DeployStack = %v", err)
		}
		if !thiefExists(t, cl) {
			t.Fatal("a reader's apply did not create its service")
		}
	})
	for _, kind := range []string{"database", "key value"} {
		t.Run("a non-Admin with a "+kind+" in a protected environment", func(t *testing.T) {
			svc, cl, ctx := newExternalDatastoreService(t)
			var obj client.Object
			if kind == "database" {
				var list appv1alpha1.DatabaseList
				if err := cl.List(ctx, &list); err != nil || len(list.Items) != 1 {
					t.Fatalf("databases = %d, %v", len(list.Items), err)
				}
				obj = &list.Items[0]
			} else {
				var list appv1alpha1.KeyValueList
				if err := cl.List(ctx, &list); err != nil || len(list.Items) != 1 {
					t.Fatalf("key values = %d, %v", len(list.Items), err)
				}
				obj = &list.Items[0]
			}
			labels := obj.GetLabels()
			if labels == nil {
				labels = map[string]string{}
			}
			labels[core.LabelEnvironment] = "env-production"
			obj.SetLabels(labels)
			if err := cl.Update(ctx, obj); err != nil {
				t.Fatal(err)
			}
			svc.EnvironmentProtection = fakeEnvProtection{"env-production": core.ProtectedStatusProtected}
			svc.Authz = denyWorkspaceManage{}
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: externalDatastoreStack}); !adminOnlyRefusal(err) {
				t.Fatalf("a Developer's DeployStack = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
			}
			if thiefExists(t, cl) {
				t.Fatal("the refused apply created its service")
			}
			// A push has no member to ask, so an Admin's sync goes first
			// (blueprint_auto_sync_protected_test.go).
			syncCtx := core.WithBlueprintSync(core.WithActingTenant(context.Background(), core.DefaultTenant))
			if _, err := svc.DeployStack(syncCtx, DeployRequest{Manifest: externalDatastoreStack}); !adminOnlyRefusal(err) {
				t.Fatalf("a push's sync = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
			}
			if thiefExists(t, cl) {
				t.Fatal("the refused sync created its service")
			}
		})
	}
}

// A Blueprint that manages its own database keeps wiring it for any caller
// who may sync it, or every scoped re-sync of a service beside its database
// would break; the same reference to a database it does not manage is the
// gated read.
func TestBlueprintSyncKeepsWiringTheDatabaseItManages(t *testing.T) {
	const owned = `databases:
  - name: app-db
    plan: free
services:
  - type: web
    name: app
    runtime: image
    image:
      url: nginx:1.27
    envVars:
      - key: DATABASE_URL
        fromDatabase:
          name: app-db
          property: connectionString
`
	svc, st, ctx := newOnboardingService(t, owned)
	created, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
	if _, err := svc.SyncBlueprint(ctx, created.ID, "tea-a", "", "", nil); err != nil {
		t.Fatalf("a non-reader's re-sync of the Blueprint's own database = %v", err)
	}
	// A second Blueprint of the same repository does not manage app-db: its
	// file only references it.
	svc.GitFetcher = fakeBlueprintFetcher{contents: `services:
  - type: web
    name: thief
    runtime: image
    image:
      url: nginx:1.27
    envVars:
      - key: DB_URL
        fromDatabase:
          name: app-db
          property: connectionString
`}
	_, err = svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/other", Branch: "main"})
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a non-reader's create wiring another Blueprint's database = %v, want forbidden", err)
	}
	for _, b := range st.blueprints {
		if b.Repo == "https://github.com/a/other" {
			t.Fatalf("the refused create left Blueprint %+v", b)
		}
	}
}

// A sync refused for wiring a datastore the caller may not read leaves the
// Blueprint's stored file as it was, as its other preflight refusals do: the
// refused file never becomes the stored one, whether the caller supplied it
// or Git did. On production a refused bexYaml sync had replaced the stored
// manifest, so the Blueprint listed none of its resources (w33/m976 t006).
func TestARefusedDatastoreWiringLeavesTheStoredManifest(t *testing.T) {
	const plain = `services:
  - type: web
    name: app
    runtime: image
    image:
      url: nginx:1.27
`
	const wiring = plain + `    envVars:
      - key: DB_URL
        fromDatabase:
          name: ext-db
          property: connectionString
`
	svc, st, ctx := newOnboardingService(t, plain)
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: "databases:\n  - name: ext-db\n    plan: free\n"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	stored := func() string { return st.blueprints[ids.BlueprintStorageID(created.ID)].Manifest }
	svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
	if _, err := svc.SyncBlueprint(ctx, created.ID, "tea-a", wiring, "", nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a non-reader's bexYaml sync = %v, want forbidden", err)
	}
	if got := stored(); got != plain {
		t.Fatalf("the refused bexYaml sync stored %q, want the file it had", got)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: wiring}
	if _, err := svc.SyncBlueprint(ctx, created.ID, "tea-a", "", "", nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a non-reader's sync of a pushed file = %v, want forbidden", err)
	}
	if got := stored(); got != plain {
		t.Fatalf("the refused sync of a pushed file stored %q, want the file it had", got)
	}
	svc.Authz = nil
	if _, err := svc.SyncBlueprint(ctx, created.ID, "tea-a", "", "", nil); err != nil {
		t.Fatalf("a reader's sync = %v", err)
	}
	if got := stored(); got != wiring {
		t.Fatalf("a reader's sync stored %q, want the pushed file", got)
	}
}
