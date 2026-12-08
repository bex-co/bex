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

package deploys

import (
	"context"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRebuildIsAConfigChangeAndTriggerStaysManual is w4/347: an environment
// save's rebuild was opened through Trigger and read as a Manual Deploy
// (api, envUpdated:false). Rebuild records the configuration change that
// asked for it; a Manual Deploy keeps its api cause. Both build the latest
// commit.
func TestRebuildIsAConfigChangeAndTriggerStaysManual(t *testing.T) {
	ds := newFakeStore()
	resolver := &fakeResolver{commit: store.CommitInfo{Hash: "abc1234def5678"}, ok: true}
	svc, _ := newService(ds, repoApp("web", "srv-1", "main"))
	svc.Commits = resolver

	rebuilt, err := svc.Rebuild(context.Background(), "web")
	if err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if rebuilt.Trigger != store.TriggerConfigChange || rebuilt.CommitID != "abc1234def5678" || resolver.gotRef != "main" {
		t.Errorf("rebuild = trigger %q commit %q (ref %q), want config_change building main's head", rebuilt.Trigger, rebuilt.CommitID, resolver.gotRef)
	}

	manual, err := svc.Trigger(context.Background(), "web", TriggerParams{})
	if err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if manual.Trigger != store.TriggerAPI {
		t.Errorf("manual deploy trigger = %q, want %q", manual.Trigger, store.TriggerAPI)
	}
}

// w3-routine/219: opening a release through Rebuild or Trigger activates
// staged pending-env-secret / pending-files-secret annotations into spec and
// clears both annotations so they do not linger into held release views.
func TestTriggerAndRebuildActivatePendingProjectionReferences(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(context.Context, *Service) (DeployView, error)
	}{
		{
			name: "Rebuild",
			run:  func(ctx context.Context, svc *Service) (DeployView, error) { return svc.Rebuild(ctx, "web") },
		},
		{
			name: "Trigger",
			run: func(ctx context.Context, svc *Service) (DeployView, error) {
				return svc.Trigger(ctx, "web", TriggerParams{})
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := newFakeStore()
			app := repoApp("web", "srv-1", "main")
			app.Annotations = map[string]string{
				appv1alpha1.PendingEnvSecretAnnotation:   "web-env",
				appv1alpha1.PendingFilesSecretAnnotation: "web-files",
			}
			svc, cl := newService(ds, app)

			if _, err := tc.run(context.Background(), svc); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			after := getApp(t, cl, "web")
			if after.Spec.EnvFromSecret != "web-env" {
				t.Errorf("EnvFromSecret = %q, want %q", after.Spec.EnvFromSecret, "web-env")
			}
			if !slices.Equal(after.Spec.FilesFromSecrets, []string{"web-files"}) {
				t.Errorf("FilesFromSecrets = %v, want [web-files]", after.Spec.FilesFromSecrets)
			}
			if got := after.Annotations[appv1alpha1.PendingEnvSecretAnnotation]; got != "" {
				t.Errorf("PendingEnvSecretAnnotation = %q, want cleared", got)
			}
			if got := after.Annotations[appv1alpha1.PendingFilesSecretAnnotation]; got != "" {
				t.Errorf("PendingFilesSecretAnnotation = %q, want cleared", got)
			}
		})
	}
}

// w3-routine/219: a Rebuild deferred behind an unadopted deploy in flight keeps
// the pending projection annotations staged until the deferred deploy actually
// opens, at which point they activate into spec and clear from annotations.
func TestDeferredRebuildKeepsPendingProjectionReferencesUntilOpened(t *testing.T) {
	ds := newDeferringStore()
	ctx := context.Background()
	flight, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerCreate, "", 1, store.CommitInfo{}, "")
	ds.set(flight.ID, func(d *store.Deploy) { d.ID, d.Status = "dep-flight", store.DeployBuildInProgress })

	app := repoApp("web", "srv-1", "main")
	app.Generation = 1
	// Status.ReleaseGeneration < flight.ReleaseGeneration (1): unadopted, so Rebuild defers.
	app.Status.ReleaseGeneration = 0
	app.Annotations = map[string]string{
		appv1alpha1.PendingEnvSecretAnnotation:   "web-env",
		appv1alpha1.PendingFilesSecretAnnotation: "web-files",
	}
	svc := &Service{
		Base:  &core.Base{Client: generationBumpingClient(app), Namespace: "default", Clock: fixedNow},
		Store: ds,
	}
	before := getApp(t, svc.Client, "web")

	d, err := svc.Rebuild(ctx, "web")
	if err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if d.Status != store.DeployQueued {
		t.Fatalf("Rebuild status = %q, want %q", d.Status, store.DeployQueued)
	}
	whileDeferred := getApp(t, svc.Client, "web")
	if whileDeferred.ResourceVersion != before.ResourceVersion {
		t.Fatalf("deferred rebuild patched the App early: rv %q -> %q", before.ResourceVersion, whileDeferred.ResourceVersion)
	}
	if whileDeferred.Spec.EnvFromSecret != "" || len(whileDeferred.Spec.FilesFromSecrets) != 0 {
		t.Fatalf("deferred rebuild mutated spec early: env=%q files=%v",
			whileDeferred.Spec.EnvFromSecret, whileDeferred.Spec.FilesFromSecrets)
	}
	if whileDeferred.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "web-env" ||
		whileDeferred.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != "web-files" {
		t.Fatalf("deferred rebuild dropped pending annotations early: %v", whileDeferred.Annotations)
	}

	// Once the in-flight deploy settles and the worker opens the deferred
	// rebuild, both staged projections activate into spec and clear.
	settle(t, ds, svc, "dep-flight")
	opened := getApp(t, svc.Client, "web")
	if opened.Spec.EnvFromSecret != "web-env" || !slices.Equal(opened.Spec.FilesFromSecrets, []string{"web-files"}) {
		t.Fatalf("opened deferred rebuild spec = env:%q files:%v, want web-env / [web-files]",
			opened.Spec.EnvFromSecret, opened.Spec.FilesFromSecrets)
	}
	if opened.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "" ||
		opened.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != "" {
		t.Fatalf("opened deferred rebuild left pending annotations behind: %v", opened.Annotations)
	}
}
