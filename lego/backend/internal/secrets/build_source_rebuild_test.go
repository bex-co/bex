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
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m700: Render's build source Environment offers "Save and rebuild" and
// "Save only" (VariablesActionButtons `xt`, an ArtifactSource). A rebuild save
// stages like Save only, then starts one build of the build source through
// BuildBuildSource; deploy is refused, as a build source has nothing to
// deploy.

const restartedBeforeSave = "running-release"

// gitBuildSource is a git build source's carrier with id as its public id.
func gitBuildSource(id string) *appv1alpha1.App {
	carrier := managedApp(id)
	carrier.Labels[store.LabelAppID] = id
	carrier.Spec.Type = appv1alpha1.TypeBuildSource
	carrier.Spec.Repo = "https://github.com/acme/mono"
	carrier.Spec.EnvFromSecret = id + "-env"
	carrier.Spec.RestartedAt = restartedBeforeSave
	carrier.Status = appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-1"}
	return carrier
}

// buildSourceCtx is the context the build-source surfaces act in.
func buildSourceCtx() context.Context { return core.WithBuildSources(auditCtx()) }

func TestBuildSourceRebuildSaveStagesThenBuildsOnce(t *testing.T) {
	id := ids.New(ids.BuildSource)
	secretStore := newFakeSecretStore()
	svc := newService(secretStore, gitBuildSource(id))
	svc.RebuildService = func(context.Context, string) (string, json.RawMessage, error) {
		t.Error("a build source's rebuild save rebuilt it as a service")
		return "", nil, nil
	}
	callerCtx := buildSourceCtx()
	var built []string
	svc.BuildBuildSource = func(ctx context.Context, buildSourceID string) (string, error) {
		if ctx != callerCtx {
			t.Error("the build ran with the scoped write context, not the caller's")
		}
		if secretStore.m[envPath(id)]["FAKE_FLAG"] != "on" {
			t.Errorf("the build started before the save landed: %#v", secretStore.m[envPath(id)])
		}
		built = append(built, buildSourceID)
		return "bld-1", nil
	}

	result, err := svc.PatchEnvironment(callerCtx, id, EnvironmentPatch{
		SaveMode: SaveModeRebuild,
		EnvVars:  []EnvVarPatch{{Key: "FAKE_FLAG", Value: "on"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.RolledOut || result.RolloutError != "" || fmt.Sprint(built) != "["+id+"]" {
		t.Fatalf("result %+v, built %v; want one build of %s reported as started", result, built, id)
	}
	// The save stages like Save only: the build is the one thing it starts.
	if got := getApp(t, svc.Client, id).Spec.RestartedAt; got != restartedBeforeSave {
		t.Fatalf("the rebuild save also rolled the carrier (restartedAt %q)", got)
	}

	// The editor's retry re-sends an empty rebuild patch: nothing to write, one
	// more build.
	result, err = svc.PatchEnvironment(callerCtx, id, EnvironmentPatch{SaveMode: SaveModeRebuild})
	if err != nil || !result.RolledOut || len(built) != 2 {
		t.Fatalf("empty rebuild retry = %+v, %v (built %v), want a second build", result, err, built)
	}

	// Save only stays a save: nothing builds.
	if _, err := svc.PatchEnvironment(callerCtx, id, EnvironmentPatch{
		SaveMode: SaveModeOnly,
		EnvVars:  []EnvVarPatch{{Key: "FAKE_FLAG", Value: "off"}},
	}); err != nil || len(built) != 2 {
		t.Fatalf("save_only = %v, built %v; want saved with no build", err, built)
	}
}

func TestBuildSourceRebuildRefusedKeepsTheSaveAndSaysWhy(t *testing.T) {
	id := ids.New(ids.BuildSource)
	secretStore := newFakeSecretStore()
	svc := newService(secretStore, gitBuildSource(id))
	refusal := fmt.Errorf("%w: billing is suspended for this workspace", core.ErrPaymentRequired)
	svc.BuildBuildSource = func(context.Context, string) (string, error) { return "", refusal }

	result, err := svc.PatchEnvironment(buildSourceCtx(), id, EnvironmentPatch{
		SaveMode: SaveModeRebuild,
		EnvVars:  []EnvVarPatch{{Key: "FAKE_FLAG", Value: "on"}},
	})
	if err != nil {
		t.Fatalf("a refused build failed the save: %v", err)
	}
	if result.RolledOut || result.RolloutError != refusal.Error() {
		t.Fatalf("result = %+v, want not started with %q", result, refusal)
	}
	if secretStore.m[envPath(id)]["FAKE_FLAG"] != "on" {
		t.Fatal("the save did not stand")
	}
}

// An API key that may set a build source's variables but not build it saves
// with a rebuild save and starts nothing: the build asks for the same
// permission the build source's own Trigger build route does.
func TestBuildSourceRebuildNeedsTheKeysBuildPermission(t *testing.T) {
	for name, tc := range map[string]struct {
		entries []string
		build   bool
	}{
		"variables only":       {entries: []string{"build_source_env:write"}},
		"variables and builds": {entries: []string{"build_source_env:write", "build_sources:read_write"}, build: true},
	} {
		t.Run(name, func(t *testing.T) {
			id := ids.New(ids.BuildSource)
			secretStore := newFakeSecretStore()
			svc := newService(secretStore, gitBuildSource(id))
			svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
				return core.KeyGrantFromEntries(tc.entries), nil
			})
			built := 0
			svc.BuildBuildSource = func(context.Context, string) (string, error) { built++; return "bld-1", nil }
			key := core.WithBuildSources(core.WithIdentity(context.Background(),
				core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2}))

			result, err := svc.PatchEnvironment(key, id, EnvironmentPatch{
				SaveMode: SaveModeRebuild,
				EnvVars:  []EnvVarPatch{{Key: "FAKE_FLAG", Value: "on"}},
			})
			if err != nil {
				t.Fatalf("the save failed: %v", err)
			}
			if secretStore.m[envPath(id)]["FAKE_FLAG"] != "on" {
				t.Fatal("the save did not stand")
			}
			if tc.build {
				if built != 1 || !result.RolledOut {
					t.Fatalf("built %d, result %+v; want one build", built, result)
				}
				return
			}
			if built != 0 || result.RolledOut || !strings.Contains(result.RolloutError, "not granted") {
				t.Fatalf("built %d, result %+v; want no build and the key's refusal", built, result)
			}
		})
	}
}

func TestBuildSourceSaveRefusesWhatItCannotDoBeforeWriting(t *testing.T) {
	for name, tc := range map[string]struct {
		mode  SaveMode
		image bool
		hook  bool
		want  error
		words string
	}{
		"deploy":                       {mode: SaveModeDeploy, hook: true, want: core.ErrBadRequest, words: "nothing to deploy"},
		"rebuild of an image source":   {mode: SaveModeRebuild, image: true, hook: true, want: core.ErrBadRequest, words: "image-backed"},
		"rebuild with no build verb":   {mode: SaveModeRebuild, want: core.ErrDeploysUnavailable},
		"rebuild of a deleted carrier": {mode: SaveModeRebuild, hook: true, want: core.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			id := ids.New(ids.BuildSource)
			carrier := gitBuildSource(id)
			if tc.image {
				carrier.Spec.Repo, carrier.Spec.Image = "", "ghcr.io/acme/app:1.0"
			}
			secretStore := newFakeSecretStore()
			svc := newService(secretStore, carrier)
			if tc.want == core.ErrNotFound {
				svc = newService(secretStore)
			}
			built := 0
			if tc.hook {
				svc.BuildBuildSource = func(context.Context, string) (string, error) { built++; return "bld-1", nil }
			}
			_, err := svc.PatchEnvironment(buildSourceCtx(), id, EnvironmentPatch{
				SaveMode: tc.mode,
				EnvVars:  []EnvVarPatch{{Key: "FAKE_FLAG", Value: "on"}},
			})
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.words) {
				t.Fatalf("err = %v, want %v saying %q", err, tc.want, tc.words)
			}
			if _, wrote := secretStore.m[envPath(id)]["FAKE_FLAG"]; wrote || built != 0 {
				t.Fatalf("a refused save wrote %v or built %d times", secretStore.m[envPath(id)], built)
			}
		})
	}
}

type keyGrantsFunc func(context.Context, string) (core.KeyGrant, error)

func (f keyGrantsFunc) APIKeyGrant(ctx context.Context, clientID string) (core.KeyGrant, error) {
	return f(ctx, clientID)
}
