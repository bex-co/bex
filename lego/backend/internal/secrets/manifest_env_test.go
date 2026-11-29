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
func blueprintApp(name string) *appv1alpha1.App {
	a := sampleApp(name)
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

	// The dashboard seam has to know a row is read-only BEFORE anyone reveals
	// its value, or it renders an editable field for a variable no write can
	// change — so the flag rides the key list too.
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

// TestManifestKeyWritesAreRefused is w4/m120's write half, and the one that
// matters most: before it, a write to a manifest-owned key SUCCEEDED and did
// nothing observable. It landed in the store, the store was projected into the
// <name>-env Secret, and the container read that Secret through envFrom — which
// the manifest's own `env` entry beats. The API said 200, the Environment tab
// showed the new value, and the process kept the old one.
func TestManifestKeyWritesAreRefused(t *testing.T) {
	assertRefused := func(t *testing.T, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("a write to a manifest-owned key must be refused, not silently shadowed")
		}
		if !errors.Is(err, core.ErrConflict) {
			t.Errorf("refusal = %v, want the conflict class", err)
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != CodeEnvVarManifestManaged {
			t.Errorf("refusal must carry the stable %s code, got %v", CodeEnvVarManifestManaged, err)
		}
	}

	// A literal (w4/m120) and a Blueprint reference (w8/299): the container's
	// `env` beats the store's `envFrom` for both, so both shadow a store write.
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
			t.Run("SetEnvVar", func(t *testing.T) {
				store := newFakeSecretStore()
				svc := newService(store, tc.objs()...)
				_, err := svc.SetEnvVar(context.Background(), "bp", tc.key, EnvVarWrite{Value: "overwritten"})
				assertRefused(t, err)
				if _, wrote := store.m[envPath("bp")][tc.key]; wrote {
					t.Error("a refused write must leave nothing in the store")
				}
				// The read still reports what the process actually has.
				got, err := svc.GetEnvVar(context.Background(), "bp", tc.key)
				if err != nil || got.Value != tc.value {
					t.Errorf("after the refusal %s = %+v (err %v), want %q", tc.key, got, err, tc.value)
				}
			})

			t.Run("DeleteEnvVar", func(t *testing.T) {
				svc := newService(newFakeSecretStore(), tc.objs()...)
				assertRefused(t, svc.DeleteEnvVar(context.Background(), "bp", tc.key))
			})

			t.Run("SetEnvVars refuses the whole bulk write", func(t *testing.T) {
				store := newFakeSecretStore()
				svc := newService(store, tc.objs()...)
				_, err := svc.SetEnvVars(context.Background(), "bp", []EnvVarView{
					{Key: "INNOCENT", Value: "fine"},
					{Key: tc.key, Value: "overwritten"},
				})
				assertRefused(t, err)
				// All-or-nothing: the caller wrote this as one unit, so the innocent
				// half must not land either.
				if _, wrote := store.m[envPath("bp")]["INNOCENT"]; wrote {
					t.Error("a refused bulk write must not apply its innocent half")
				}
			})

			t.Run("PatchEnvironment", func(t *testing.T) {
				svc := newService(newFakeSecretStore(), tc.objs()...)
				_, err := svc.PatchEnvironment(context.Background(), "bp", EnvironmentPatch{
					SaveMode: SaveModeOnly,
					EnvVars:  []EnvVarPatch{{Key: tc.key, Value: "overwritten", ValueSet: true}},
				})
				assertRefused(t, err)
			})

			t.Run("PatchEnvironment rename away from a manifest key", func(t *testing.T) {
				// A rename deletes the source key, so naming a manifest key as fromKey
				// is the same shadowing hazard by another route.
				svc := newService(newFakeSecretStore(), tc.objs()...)
				_, err := svc.PatchEnvironment(context.Background(), "bp", EnvironmentPatch{
					SaveMode: SaveModeOnly,
					EnvVars:  []EnvVarPatch{{Key: "RENAMED", FromKey: tc.key, ValueSet: true}},
				})
				assertRefused(t, err)
			})
		})
	}
}

// TestNonManifestKeysStayWritable is the other regression target: the guard
// must not cost a blueprint service its ordinary env-var editing, which is how
// a `sync: false` or generateValue variable is managed.
func TestNonManifestKeysStayWritable(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, blueprintApp("bp"))
	ctx := context.Background()

	if _, err := svc.SetEnvVar(ctx, "bp", "TOKEN", EnvVarWrite{Value: "t0ken"}); err != nil {
		t.Fatalf("a key absent from the manifest must stay writable: %v", err)
	}
	// SetEnvVars is Render's whole-set REPLACE, so this drops TOKEN — and
	// leaves MESSAGE standing, because the manifest holds it on spec.Env where
	// a store replace cannot reach it. That asymmetry is the point: the
	// manifest's variables are not the store's to remove.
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
	for _, want := range []string{"MESSAGE", "B", "C"} {
		if !keys[want] {
			t.Errorf("%s missing from %+v", want, list)
		}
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
