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

package secrets

import (
	"context"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// syncSpecEnv is what a Blueprint sync does to a service's variables
// (apps.mergeBlueprintEnv): it writes the manifest's literals to spec.Env, and
// it never writes the store.
func syncSpecEnv(t *testing.T, cl client.Client, name string, edit func(env []appv1alpha1.EnvVar) []appv1alpha1.EnvVar) {
	t.Helper()
	a := getApp(t, cl, name)
	a.Spec.Env = edit(a.Spec.Env)
	if err := cl.Update(context.Background(), a); err != nil {
		t.Fatalf("the sync's App write: %v", err)
	}
}

// setSpecEnv sets one spec.Env literal, appending it when absent.
func setSpecEnv(name, value string) func([]appv1alpha1.EnvVar) []appv1alpha1.EnvVar {
	return func(env []appv1alpha1.EnvVar) []appv1alpha1.EnvVar {
		for i := range env {
			if env[i].Name == name {
				env[i].Value = value
				return env
			}
		}
		return append(env, appv1alpha1.EnvVar{Name: name, Value: value})
	}
}

// casPatch is one revision-checked value edit.
func casPatch(svc *Service, revision, key, value string) (EnvironmentPatchResult, error) {
	return svc.PatchEnvironment(context.Background(), "bp", EnvironmentPatch{
		SaveMode: SaveModeDeploy, ExpectedEnvRevision: &revision,
		EnvVars: []EnvVarPatch{{Key: key, Value: value, ValueSet: true}},
	})
}

// A Blueprint sync writes a declared variable to spec.Env, never to the store,
// so a revision that numbered only the store's writes did not move when a sync
// changed what the service lists and runs. A revision-checked save holding
// the revision listed before the sync then passed its compare-and-set and
// replaced the sync's value with one decided on the old listing: a lost update
// (w8/425). The revision now covers the variables spec.Env carries too.
func TestARevisionListedBeforeABlueprintSyncIsRefused(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		// key is the variable the save edits.
		key  string
		sync func([]appv1alpha1.EnvVar) []appv1alpha1.EnvVar
	}{
		{"the sync rewrote the declared variable the save names", "KEEPME", setSpecEnv("KEEPME", "from the sync")},
		{"the sync rewrote another declared variable", "STORED", setSpecEnv("KEEPME", "from the sync")},
		{"the sync declared a new variable", "STORED", setSpecEnv("ADDED", "from the sync")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kv := newVersionedFakeSecretStore()
			kv.m[envPath("bp")] = map[string]string{"STORED": "in the store"}
			svc := newService(kv, retainedApp("bp"))
			listed, err := svc.EnvVarValue(ctx, "bp", tc.key)
			if err != nil {
				t.Fatal(err)
			}
			syncSpecEnv(t, svc.Client, "bp", tc.sync)
			before := getApp(t, svc.Client, "bp")

			_, err = casPatch(svc, listed.Revision, tc.key, "decided on the old listing")
			if code := conflictCode(t, err); code != "ENVIRONMENT_REVISION_CONFLICT" {
				t.Fatalf("the save against the pre-sync revision answered %s, want ENVIRONMENT_REVISION_CONFLICT", code)
			}
			if kv.casCalls != 0 {
				t.Errorf("the refused save wrote the store %d times, want none", kv.casCalls)
			}
			after := getApp(t, svc.Client, "bp")
			if after.ResourceVersion != before.ResourceVersion {
				t.Errorf("the refused save wrote the App: spec.Env %v -> %v", specEnvNames(before), specEnvNames(after))
			}
			if got, err := svc.GetEnvVar(ctx, "bp", "KEEPME"); err != nil || got.Value != specEnvNames(after)["KEEPME"] {
				t.Errorf("after the refused save KEEPME = %+v (err %v), want spec.Env's %q", got, err, specEnvNames(after)["KEEPME"])
			}

			// A save against the revision the listing reports now lands, and
			// the revision it answers is the one the next listing reports.
			refreshed, err := svc.EnvVarValue(ctx, "bp", tc.key)
			if err != nil {
				t.Fatal(err)
			}
			if refreshed.Revision == listed.Revision {
				t.Fatalf("the listing after the sync reports the revision from before it, %q", listed.Revision)
			}
			result, err := casPatch(svc, refreshed.Revision, tc.key, "decided on the new listing")
			if err != nil {
				t.Fatalf("the save against the refreshed revision: %v", err)
			}
			if got, err := svc.GetEnvVar(ctx, "bp", tc.key); err != nil || got.Value != "decided on the new listing" {
				t.Errorf("after the refreshed save %s = %+v (err %v)", tc.key, got, err)
			}
			next, err := svc.EnvVarValue(ctx, "bp", tc.key)
			if err != nil {
				t.Fatal(err)
			}
			if result.Revision == nil || *result.Revision != next.Revision {
				t.Errorf("the save answered revision %v, the next listing reports %q", result.Revision, next.Revision)
			}
			if _, err := casPatch(svc, *result.Revision, tc.key, "chained"); err != nil {
				t.Errorf("a save chained on the returned revision: %v", err)
			}
		})
	}
}

// A sync that writes back the values the service already has changes nothing
// a caller listed, so it refuses no save.
func TestASyncThatChangesNoValueRefusesNoSave(t *testing.T) {
	ctx := context.Background()
	svc := newService(newVersionedFakeSecretStore(), retainedApp("bp"))
	listed, err := svc.EnvVarValue(ctx, "bp", "KEEPME")
	if err != nil {
		t.Fatal(err)
	}
	syncSpecEnv(t, svc.Client, "bp", setSpecEnv("KEEPME", "1"))
	if _, err := casPatch(svc, listed.Revision, "KEEPME", "edited"); err != nil {
		t.Fatalf("the save after a sync that changed no value: %v", err)
	}
}

// A sync that lands while the save is in flight, after the save read the App
// and before its App patch, is caught by that patch: the store write is taken
// back, the save answers that it was restored, and the sync's value stays.
func TestASyncDuringTheSaveTakesTheSaveBack(t *testing.T) {
	ctx := context.Background()
	kv := newVersionedFakeSecretStore()
	svc := newService(kv, retainedApp("bp"))
	listed, err := svc.EnvVarValue(ctx, "bp", "KEEPME")
	if err != nil {
		t.Fatal(err)
	}
	kv.afterGet = func() { syncSpecEnv(t, svc.Client, "bp", setSpecEnv("KEEPME", "from the sync")) }
	_, err = casPatch(svc, listed.Revision, "KEEPME", "decided on the old listing")
	if code := conflictCode(t, err); code != "ENVIRONMENT_UPDATE_RESTORED" {
		t.Fatalf("the save a sync overtook answered %s, want ENVIRONMENT_UPDATE_RESTORED", code)
	}
	if got := kv.m[envPath("bp")]; len(got) != 0 {
		t.Errorf("the store keeps %v, want the save taken back", got)
	}
	if got := specEnvNames(getApp(t, svc.Client, "bp"))["KEEPME"]; got != "from the sync" {
		t.Errorf("spec.Env KEEPME = %q, want the sync's value", got)
	}
	if got, err := svc.GetEnvVar(ctx, "bp", "KEEPME"); err != nil || got.Value != "from the sync" {
		t.Errorf("KEEPME = %+v (err %v), want the sync's value", got, err)
	}
}

// GraphQL's and MCP's patchServiceEnvironment, and REST's PATCH, refuse a save
// holding the revision listed before a sync with the revision conflict.
func TestARevisionListedBeforeABlueprintSyncIsRefusedOnEverySurface(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			ctx := context.Background()
			svc := newService(newVersionedFakeSecretStore(), retainedApp("web"))
			listed, err := svc.EnvVarValue(ctx, "web", "KEEPME")
			if err != nil {
				t.Fatal(err)
			}
			syncSpecEnv(t, svc.Client, "web", setSpecEnv("KEEPME", "from the sync"))
			requireRevisionConflict(t, svc, surface, listed.Revision, "KEEPME")
			if got, err := svc.GetEnvVar(ctx, "web", "KEEPME"); err != nil || got.Value != "from the sync" {
				t.Errorf("KEEPME = %+v (err %v), want the sync's value", got, err)
			}
		})
	}
}
