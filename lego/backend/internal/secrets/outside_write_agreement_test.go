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

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// trackedBlueprintApp is a service as a Blueprint sync leaves it: the manifest
// declares MESSAGE, the last sync recorded that declaration
// (core.AnnotationBlueprintEnv, written by stampBlueprintEnv on every
// create/sync/adopt/takeover), and the literal sits on spec.Env. This is the
// live-fleet shape; blueprintApp's last sync predates the record.
func trackedBlueprintApp(name string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Labels = map[string]string{core.LabelBlueprint: "bp-1"}
	a.Annotations = map[string]string{core.AnnotationBlueprintEnv: "MESSAGE"}
	a.Spec.Env = []appv1alpha1.EnvVar{
		{Name: "MESSAGE", Value: "file-value"},
	}
	return a
}

// TestDeclaredKeyWriteResponsesStayFlagged pins I1: a name the Blueprint
// declares keeps managedBy: blueprint on every projection that carries its
// value — the list, the single-key read, the key list, the value reveal, and
// the write's own response — until the next sync writes the file's value back.
// A whole-set replace that omits it drops it everywhere instead. The write
// responses matter because REST's single PUT and MCP's set_env_var answer them
// directly: a bare {key,value} would tell the caller the variable is ordinary
// while every read says the next sync overwrites it.
func TestDeclaredKeyWriteResponsesStayFlagged(t *testing.T) {
	ctx := context.Background()

	t.Run("SetEnvVar answers the flag its reads keep", func(t *testing.T) {
		svc := newService(newFakeSecretStore(), trackedBlueprintApp("bp"))
		got, err := svc.SetEnvVar(ctx, "bp", "MESSAGE", EnvVarWrite{Value: "edited"})
		if err != nil {
			t.Fatalf("SetEnvVar: %v", err)
		}
		if got.Value != "edited" || got.ManagedBy != core.ManagedByBlueprint {
			t.Errorf("SetEnvVar answered %+v, want the edited value flagged blueprint", got)
		}
		one, err := svc.GetEnvVar(ctx, "bp", "MESSAGE")
		if err != nil {
			t.Fatalf("GetEnvVar: %v", err)
		}
		if one.Value != "edited" || one.ManagedBy != core.ManagedByBlueprint {
			t.Errorf("GetEnvVar = %+v, want the edited value flagged blueprint", one)
		}
		if _, still := specEnvNames(getApp(t, svc.Client, "bp"))["MESSAGE"]; still {
			t.Error("spec.Env still carries MESSAGE, which would shadow the store")
		}
	})

	t.Run("SetEnvVars answers the flag for a named declared key", func(t *testing.T) {
		svc := newService(newFakeSecretStore(), trackedBlueprintApp("bp"))
		got, err := svc.SetEnvVars(ctx, "bp", []EnvVarView{{Key: "MESSAGE", Value: "edited"}})
		if err != nil {
			t.Fatalf("SetEnvVars: %v", err)
		}
		if len(got) != 1 || got[0].Value != "edited" || got[0].ManagedBy != core.ManagedByBlueprint {
			t.Errorf("SetEnvVars answered %+v, want the edited value flagged blueprint", got)
		}
	})

	t.Run("SetEnvVars omitting a declared key drops it everywhere", func(t *testing.T) {
		svc := newService(newFakeSecretStore(), trackedBlueprintApp("bp"))
		got, err := svc.SetEnvVars(ctx, "bp", []EnvVarView{{Key: "OTHER", Value: "o"}})
		if err != nil {
			t.Fatalf("SetEnvVars: %v", err)
		}
		for _, v := range got {
			if v.Key == "MESSAGE" {
				t.Errorf("SetEnvVars answered %+v, want MESSAGE replaced away", got)
			}
		}
		if _, err := svc.GetEnvVar(ctx, "bp", "MESSAGE"); err == nil {
			t.Error("GetEnvVar(MESSAGE) succeeded after the replace, want not found until the next sync")
		}
	})

	t.Run("rename moves the value and the flag stays with the declared name", func(t *testing.T) {
		svc := newService(newFakeSecretStore(), trackedBlueprintApp("bp"))
		if _, err := svc.PatchEnvironment(ctx, "bp", EnvironmentPatch{
			SaveMode: SaveModeOnly,
			EnvVars:  []EnvVarPatch{{Key: "RENAMED", FromKey: "MESSAGE"}},
		}); err != nil {
			t.Fatalf("rename: %v", err)
		}
		renamed, err := svc.GetEnvVar(ctx, "bp", "RENAMED")
		if err != nil || renamed.Value != "file-value" {
			t.Fatalf("GetEnvVar(RENAMED) = %+v (err %v), want the moved value", renamed, err)
		}
		// The file declares MESSAGE, not RENAMED, so the next sync writes
		// MESSAGE back and never RENAMED: the new name reads ordinary.
		if renamed.ManagedBy != "" {
			t.Errorf("GetEnvVar(RENAMED) = %+v, want no flag: no sync writes it back", renamed)
		}
		if _, err := svc.GetEnvVar(ctx, "bp", "MESSAGE"); err == nil {
			t.Error("GetEnvVar(MESSAGE) succeeded after the rename, want not found until the next sync")
		}
	})
}

// TestUnrecordedAppWritesAgreeWithReads is w34-routine/404: on an App with no
// record of what a Blueprint declares, every write's answer and every read
// after it say the same thing about who manages the variable. A service no
// Blueprint manages (a bare deploy of a manifest) has none that is the
// Blueprint's; a service whose Blueprint last synced before the record existed
// keeps all of them, because the write records what spec.Env declared.
func TestUnrecordedAppWritesAgreeWithReads(t *testing.T) {
	ctx := context.Background()
	const kept = "KEPT" // declared beside MESSAGE, and named by no write but the replace
	patchValue := EnvVarPatch{Key: "MESSAGE", Value: "edited", ValueSet: true}
	set := func(svc *Service) ([]EnvVarView, error) {
		v, err := svc.SetEnvVar(ctx, "web", "MESSAGE", EnvVarWrite{Value: "edited"})
		return []EnvVarView{v}, err
	}
	writes := []struct {
		name string
		act  func(svc *Service) ([]EnvVarView, error)
	}{
		{"SetEnvVar", set},
		{"SetEnvVars", func(svc *Service) ([]EnvVarView, error) {
			return svc.SetEnvVars(ctx, "web", []EnvVarView{{Key: "MESSAGE", Value: "edited"}, {Key: kept, Value: "k"}})
		}},
		{"PatchEnvironment", func(svc *Service) ([]EnvVarView, error) {
			_, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{patchValue}})
			return nil, err
		}},
		{"PatchEnvironment at a revision", func(svc *Service) ([]EnvVarView, error) {
			one, err := svc.GetEnvVar(ctx, "web", "MESSAGE")
			if err != nil {
				return nil, err
			}
			_, err = svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly, ExpectedEnvRevision: &one.Revision, EnvVars: []EnvVarPatch{patchValue}})
			return nil, err
		}},
		{"DeleteEnvVar, then SetEnvVar", func(svc *Service) ([]EnvVarView, error) {
			if err := svc.DeleteEnvVar(ctx, "web", "MESSAGE"); err != nil {
				return nil, err
			}
			return set(svc)
		}},
	}
	for _, app := range []struct{ name, blueprint, want string }{
		{"no Blueprint", "", ""},
		{"a Blueprint synced before the record", "bp-1", core.ManagedByBlueprint},
	} {
		for _, w := range writes {
			t.Run(app.name+"/"+w.name, func(t *testing.T) {
				a := sampleApp("web")
				if app.blueprint != "" {
					a.Labels = map[string]string{core.LabelBlueprint: app.blueprint}
				}
				a.Spec.Env = []appv1alpha1.EnvVar{{Name: "MESSAGE", Value: "file-value"}, {Name: kept, Value: "k"}}
				svc := newService(newVersionedFakeSecretStore(), a)

				reads := func(when, message string) {
					t.Helper()
					want := map[string]string{"MESSAGE": message, kept: "k"}
					list, err := svc.ListEnvVars(ctx, "web")
					if err != nil || len(list) != len(want) {
						t.Fatalf("%s the write ListEnvVars = %+v (err %v), want %v", when, list, err, want)
					}
					for _, v := range list {
						if v.Value != want[v.Key] || v.ManagedBy != app.want {
							t.Errorf("%s the write the list reads %+v, want %q managed by %q", when, v, want[v.Key], app.want)
						}
					}
					keys, err := svc.EnvVarKeys(ctx, "web")
					if err != nil || len(keys) != len(want) {
						t.Fatalf("%s the write EnvVarKeys = %+v (err %v), want %v", when, keys, err, want)
					}
					for _, k := range keys {
						if k.ManagedBy != app.want {
							t.Errorf("%s the write the key list reads %+v, want managed by %q", when, k, app.want)
						}
					}
					one, err := svc.GetEnvVar(ctx, "web", "MESSAGE")
					if err != nil || one.Value != message || one.ManagedBy != app.want {
						t.Errorf("%s the write GetEnvVar = %+v (err %v), want %q managed by %q", when, one, err, message, app.want)
					}
				}

				reads("before", "file-value")
				answered, err := w.act(svc)
				if err != nil {
					t.Fatalf("%s: %v", w.name, err)
				}
				for _, v := range answered {
					if v.ManagedBy != app.want {
						t.Errorf("%s answered %+v, want managed by %q", w.name, v, app.want)
					}
				}
				reads("after", "edited")
				record, recorded := getApp(t, svc.Client, "web").Annotations[core.AnnotationBlueprintEnv]
				if wantRecord := app.blueprint != ""; recorded != wantRecord || (recorded && record != "KEPT,MESSAGE") {
					t.Errorf("the App records %q (recorded %v), want KEPT,MESSAGE only for a Blueprint's service", record, recorded)
				}
			})
		}
	}
}
