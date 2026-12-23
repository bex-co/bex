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
	"errors"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blueprintApp is a service created from a render.yaml whose manifest declares
// MESSAGE as a plain literal. Blueprint literals deliberately stay on spec.Env
// rather than moving into the mutable store (the w6/m45 carve-out), and the
// operator feeds spec.Env straight to the container.
//
// Its last sync predates core.AnnotationBlueprintEnv, so spec.Env alone says
// what the manifest declares; trackedBlueprintApp carries the record.
func blueprintApp(name string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Labels = map[string]string{core.LabelBlueprint: "bp-1"}
	a.Spec.Env = []appv1alpha1.EnvVar{
		{Name: "MESSAGE", Value: "hello from bex"},
	}
	return a
}

// TestManifestEnvIsVisibleOnEveryRead is w4/m120's read half. Live on
// 2026-09-21 a blueprint service whose manifest declared MESSAGE answered
// GET env-vars with [] (twice, five minutes after a successful sync) and
// GET env-vars/MESSAGE with 404 — while its process was running the manifest's
// value the whole time, because Kubernetes `env` beats the `envFrom`
// projection the store materializes into.
func TestManifestEnvIsVisibleOnEveryRead(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, blueprintApp("bp"))
	ctx := context.Background()

	// A store-owned variable alongside it: both must show, and only the
	// manifest one may be flagged.
	if _, err := svc.SetEnvVar(ctx, "bp", "TOKEN", EnvVarWrite{Value: "t0ken"}); err != nil {
		t.Fatalf("SetEnvVar: %v", err)
	}

	list, err := svc.ListEnvVars(ctx, "bp")
	if err != nil {
		t.Fatalf("ListEnvVars: %v", err)
	}
	byKey := map[string]EnvVarView{}
	for _, v := range list {
		if _, dup := byKey[v.Key]; dup {
			t.Fatalf("%s appears twice in one list: %+v", v.Key, list)
		}
		byKey[v.Key] = v
	}
	if len(byKey) != 2 {
		t.Fatalf("list = %+v, want MESSAGE (manifest) and TOKEN (store)", list)
	}
	if got := byKey["MESSAGE"]; got.Value != "hello from bex" || got.ManagedBy != core.ManagedByBlueprint {
		t.Errorf("manifest var = %+v, want the manifest value flagged blueprint", got)
	}
	if got := byKey["TOKEN"]; got.Value != "t0ken" || got.ManagedBy != "" {
		t.Errorf("store var = %+v, want an unflagged editable variable", got)
	}

	// The single-key read agreed with the list only by 404ing before this fix.
	one, err := svc.GetEnvVar(ctx, "bp", "MESSAGE")
	if err != nil {
		t.Fatalf("GetEnvVar(MESSAGE): %v", err)
	}
	if one.Value != "hello from bex" || one.ManagedBy != core.ManagedByBlueprint {
		t.Errorf("GetEnvVar = %+v, want the manifest value flagged blueprint", one)
	}

	// The dashboard says a row is the Blueprint's (its next sync writes the
	// file's value back) before anyone reveals its value, so the flag rides
	// the key list too.
	keys, err := svc.EnvVarKeys(ctx, "bp")
	if err != nil {
		t.Fatalf("EnvVarKeys: %v", err)
	}
	flags := map[string]string{}
	for _, k := range keys {
		flags[k.Key] = k.ManagedBy
		if k.Value != "" {
			t.Errorf("key list must not carry values: %+v", k)
		}
	}
	if flags["MESSAGE"] != core.ManagedByBlueprint || flags["TOKEN"] != "" {
		t.Errorf("key-list flags = %+v", flags)
	}
	value, err := svc.EnvVarValue(ctx, "bp", "MESSAGE")
	if err != nil || value.Value != "hello from bex" || value.ManagedBy != core.ManagedByBlueprint {
		t.Errorf("EnvVarValue = %+v (err %v)", value, err)
	}
}

// TestNonBlueprintServiceReadsAreUnchanged is the regression target: an
// ordinary service's spec.Env is empty after w6/m45, so the merge must be a
// no-op — same keys, same values, and no managedBy on the wire at all.
func TestNonBlueprintServiceReadsAreUnchanged(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()
	if _, err := svc.SetEnvVars(ctx, "web", []EnvVarView{{Key: "FOO", Value: "bar"}}); err != nil {
		t.Fatalf("SetEnvVars: %v", err)
	}
	list, err := svc.ListEnvVars(ctx, "web")
	if err != nil {
		t.Fatalf("ListEnvVars: %v", err)
	}
	if len(list) != 1 || list[0].Key != "FOO" || list[0].Value != "bar" || list[0].ManagedBy != "" {
		t.Fatalf("ordinary service list = %+v, want one unflagged FOO=bar", list)
	}
	if _, err := svc.GetEnvVar(ctx, "web", "NOPE"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown key on an ordinary service = %v, want ErrNotFound", err)
	}
}

// TestDeclaredKeyWritesTakeEffect is w4/m741: a variable a render.yaml
// declares can be changed or deleted outside the Blueprint, as on Render, and
// the write must reach the process. w4/m120 refused these writes because a
// store value beside the manifest's literal changed nothing the container saw
// (Kubernetes `env` beats `envFrom`). Each write now moves the variable off
// spec.Env into the store, so the store's value is the one the process gets.
func TestDeclaredKeyWritesTakeEffect(t *testing.T) {
	ctx := context.Background()
	// A literal (w4/m120) and a Blueprint reference (w8/299).
	for _, tc := range []struct {
		name, key, value string
		objs             func() []client.Object
	}{
		{"literal", "MESSAGE", "hello from bex", func() []client.Object { return []client.Object{blueprintApp("bp")} }},
		{"reference", "PGRST_DB_URI", "postgresql://app:pw@dpg-x-rw.default:5432/app", func() []client.Object {
			return []client.Object{referencingApp("bp"), databaseSecret()}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// moved reports whether spec.Env lost the variable, so nothing shadows
			// the store's value.
			moved := func(t *testing.T, svc *Service) {
				t.Helper()
				if _, still := specEnvNames(getApp(t, svc.Client, "bp"))[tc.key]; still {
					t.Errorf("spec.Env still carries %s, which would shadow the store", tc.key)
				}
			}
			t.Run("SetEnvVar", func(t *testing.T) {
				store := newFakeSecretStore()
				svc := newService(store, tc.objs()...)
				if _, err := svc.SetEnvVar(ctx, "bp", tc.key, EnvVarWrite{Value: "overwritten"}); err != nil {
					t.Fatalf("SetEnvVar(%s): %v", tc.key, err)
				}
				if got := store.m[envPath("bp")][tc.key]; got != "overwritten" {
					t.Errorf("store %s = %q, want the written value", tc.key, got)
				}
				moved(t, svc)
				got, err := svc.GetEnvVar(ctx, "bp", tc.key)
				if err != nil || got.Value != "overwritten" {
					t.Errorf("after the write %s = %+v (err %v), want the written value", tc.key, got, err)
				}
			})

			t.Run("DeleteEnvVar", func(t *testing.T) {
				svc := newService(newFakeSecretStore(), tc.objs()...)
				if err := svc.DeleteEnvVar(ctx, "bp", tc.key); err != nil {
					t.Fatalf("DeleteEnvVar(%s): %v", tc.key, err)
				}
				moved(t, svc)
				if _, err := svc.GetEnvVar(ctx, "bp", tc.key); !errors.Is(err, core.ErrNotFound) {
					t.Errorf("after the delete GetEnvVar(%s) = %v, want ErrNotFound", tc.key, err)
				}
			})

			t.Run("SetEnvVars replaces it with the rest of the set", func(t *testing.T) {
				for _, named := range []bool{true, false} {
					store := newFakeSecretStore()
					svc := newService(store, tc.objs()...)
					writes := []EnvVarView{{Key: "INNOCENT", Value: "fine"}}
					if named {
						writes = append(writes, EnvVarView{Key: tc.key, Value: "overwritten"})
					}
					got, err := svc.SetEnvVars(ctx, "bp", writes)
					if err != nil {
						t.Fatalf("SetEnvVars (naming %s: %v): %v", tc.key, named, err)
					}
					moved(t, svc)
					// Render's whole-set PUT: a declared variable the request leaves
					// out is gone until the next sync, and the response is the set.
					want := map[string]string{"INNOCENT": "fine"}
					if named {
						want[tc.key] = "overwritten"
					}
					if len(got) != len(want) {
						t.Errorf("SetEnvVars answered %+v, want %v", got, want)
					}
					for _, v := range got {
						if want[v.Key] != v.Value {
							t.Errorf("SetEnvVars answered %s=%q, want %v", v.Key, v.Value, want)
						}
					}
				}
			})

			t.Run("PatchEnvironment", func(t *testing.T) {
				store := newFakeSecretStore()
				svc := newService(store, tc.objs()...)
				if _, err := svc.PatchEnvironment(ctx, "bp", EnvironmentPatch{
					SaveMode: SaveModeOnly,
					EnvVars:  []EnvVarPatch{{Key: tc.key, Value: "overwritten", ValueSet: true}},
				}); err != nil {
					t.Fatalf("PatchEnvironment(%s): %v", tc.key, err)
				}
				if got := store.m[envPath("bp")][tc.key]; got != "overwritten" {
					t.Errorf("store %s = %q, want the patched value", tc.key, got)
				}
				moved(t, svc)
			})

			t.Run("PatchEnvironment renames it with its value", func(t *testing.T) {
				store := newFakeSecretStore()
				svc := newService(store, tc.objs()...)
				if _, err := svc.PatchEnvironment(ctx, "bp", EnvironmentPatch{
					SaveMode: SaveModeOnly,
					EnvVars:  []EnvVarPatch{{Key: "RENAMED", FromKey: tc.key}},
				}); err != nil {
					t.Fatalf("PatchEnvironment rename from %s: %v", tc.key, err)
				}
				moved(t, svc)
				if got := store.m[envPath("bp")]["RENAMED"]; got != tc.value {
					t.Errorf("RENAMED = %q, want %s's value %q", got, tc.key, tc.value)
				}
			})
		})
	}
}

// TestNonManifestKeysStayWritable: a blueprint service keeps its ordinary
// env-var editing, which is how a `sync: false` or generateValue variable is
// managed.
func TestNonManifestKeysStayWritable(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, blueprintApp("bp"))
	ctx := context.Background()

	if _, err := svc.SetEnvVar(ctx, "bp", "TOKEN", EnvVarWrite{Value: "t0ken"}); err != nil {
		t.Fatalf("a key absent from the manifest must stay writable: %v", err)
	}
	// SetEnvVars is Render's whole-set REPLACE, so this drops TOKEN, and the
	// manifest's MESSAGE too until the next sync writes it back (w4/m741).
	if _, err := svc.SetEnvVars(ctx, "bp", []EnvVarView{{Key: "A", Value: "1"}, {Key: "B", Value: "2"}}); err != nil {
		t.Fatalf("bulk write of non-manifest keys: %v", err)
	}
	if err := svc.DeleteEnvVar(ctx, "bp", "A"); err != nil {
		t.Fatalf("deleting a non-manifest key: %v", err)
	}
	if _, err := svc.PatchEnvironment(ctx, "bp", EnvironmentPatch{
		SaveMode: SaveModeOnly,
		EnvVars:  []EnvVarPatch{{Key: "C", Value: "3", ValueSet: true}},
	}); err != nil {
		t.Fatalf("patching a non-manifest key: %v", err)
	}
	list, err := svc.ListEnvVars(ctx, "bp")
	if err != nil {
		t.Fatalf("ListEnvVars: %v", err)
	}
	keys := map[string]bool{}
	for _, v := range list {
		keys[v.Key] = true
	}
	for _, want := range []string{"B", "C"} {
		if !keys[want] {
			t.Errorf("%s missing from %+v", want, list)
		}
	}
	if keys["MESSAGE"] {
		t.Error("MESSAGE was replaced away by the whole-set write and must not be listed")
	}
	if keys["A"] {
		t.Error("A was deleted and must not be listed")
	}
	if keys["TOKEN"] {
		t.Error("TOKEN was replaced away by the whole-set write and must not be listed")
	}
}

// w8/027: a create before the fix stored invalid names on spec.Env, where they
// read as `managedBy: blueprint` on a service with no Blueprint; DELETE sent
// the owner to a render.yaml that did not exist and `PUT []` answered [] while
// the var stayed. Such debris is listed as the store's, and removable.
func TestInvalidNameDebrisIsListedAndRemovable(t *testing.T) {
	debrisApp := func() *appv1alpha1.App {
		a := sampleApp("svc")
		a.Spec.Env = []appv1alpha1.EnvVar{{Name: "BAD/KEY", Value: "x"}, {Name: "BAD KEY", Value: "y"}, {Name: "MESSAGE", Value: "kept"}}
		return a
	}
	ctx := context.Background()

	svc := newService(newFakeSecretStore(), debrisApp())
	list, err := svc.ListEnvVars(ctx, "svc")
	if err != nil {
		t.Fatalf("ListEnvVars: %v", err)
	}
	for _, v := range list {
		if (v.Key == "BAD/KEY" || v.Key == "BAD KEY") && v.ManagedBy != "" {
			t.Errorf("%q reads managedBy %q; nothing manages an invalid name", v.Key, v.ManagedBy)
		}
	}
	if err := svc.DeleteEnvVar(ctx, "svc", "BAD/KEY"); err != nil {
		t.Fatalf("DELETE BAD/KEY: %v", err)
	}
	if err := svc.DeleteEnvVar(ctx, "svc", "BAD/KEY"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("second DELETE BAD/KEY = %v, want ErrNotFound", err)
	}
	if got := getApp(t, svc.Client, "svc").Spec.Env; len(got) != 2 || got[0].Name != "BAD KEY" || got[1].Name != "MESSAGE" {
		t.Errorf("spec.Env after DELETE = %+v, want only BAD/KEY removed", got)
	}

	svc = newService(newFakeSecretStore(), debrisApp())
	if _, err := svc.SetEnvVars(ctx, "svc", []EnvVarView{}); err != nil {
		t.Fatalf("PUT []: %v", err)
	}
	list, err = svc.ListEnvVars(ctx, "svc")
	if err != nil {
		t.Fatalf("ListEnvVars: %v", err)
	}
	for _, v := range list {
		if v.Key == "BAD/KEY" || v.Key == "BAD KEY" {
			t.Errorf("PUT [] left %q listed", v.Key)
		}
	}
}

// w6/m720 (t004): RENDER_API_URL is an operator default like
// RENDER_EXTERNAL_URL — absent from API/UI env lists when unset by the service,
// and an ordinary read/write variable when the service sets its own value.
func TestRenderAPIURLParityOnEnvVarSurfaces(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()

	list, err := svc.ListEnvVars(ctx, "web")
	if err != nil {
		t.Fatalf("ListEnvVars: %v", err)
	}
	for _, v := range list {
		if v.Key == "RENDER_API_URL" || v.Key == "RENDER_EXTERNAL_URL" {
			t.Fatalf("unset default %q must not appear on env-vars list: %+v", v.Key, list)
		}
	}

	if _, err := svc.SetEnvVar(ctx, "web", "RENDER_API_URL", EnvVarWrite{Value: "https://custom.example/v1"}); err != nil {
		t.Fatalf("SetEnvVar(RENDER_API_URL): %v", err)
	}
	got, err := svc.GetEnvVar(ctx, "web", "RENDER_API_URL")
	if err != nil || got.Value != "https://custom.example/v1" {
		t.Fatalf("GetEnvVar(RENDER_API_URL) = %+v, err=%v", got, err)
	}
	keys, err := svc.EnvVarKeys(ctx, "web")
	if err != nil || len(keys) != 1 || keys[0].Key != "RENDER_API_URL" {
		t.Fatalf("EnvVarKeys = %+v, err=%v", keys, err)
	}
}
