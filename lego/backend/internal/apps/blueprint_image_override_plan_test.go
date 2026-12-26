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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m418 (round 407): a Blueprint sync that rolls a service serving an
// imageUrl override replaces it with the declared image, and its plan named
// only envVars. The plan names image, with the running and declared images;
// an unchanged manifest stays a noop, as on Render.
func TestBlueprintPlanNamesAReplacedImageOverride(t *testing.T) {
	const running = "docker.io/library/busybox:1.37"
	manifest := emptyEnvironmentManifest("web")
	svc, cl := newService(&recordingStore{})
	ctx := context.Background()
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	app := manage(getApp(t, cl, "empty-env"), id.New(id.Service))
	app.Generation = 4
	app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: running}
	app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration, app.Status.ActiveRevision = 4, 4, "rev-4"
	svc.Client = fakeClient(serializedBlueprintApp(t, app))

	assertEmptyEnvironmentPlan(t, svc, manifest, app.Name, false)

	changed := manifest + "    envVars:\n      - {key: QA_BP, value: plan-vs-apply}\n"
	v, err := svc.ValidateBlueprint(ctx, "", changed, "")
	if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 {
		t.Fatalf("plan=%+v err=%v", v, err)
	}
	action := v.Plan.Actions[0]
	paths := make([]string, 0, len(action.ChangedFields))
	for _, c := range action.ChangedFields {
		paths = append(paths, c.Path)
	}
	if action.Operation != BlueprintPlanUpdate || !slices.Equal(paths, []string{"envVars", "image"}) {
		t.Fatalf("action=%+v, want an update of envVars and image", action)
	}
	if !strings.Contains(action.Message, running) || !strings.Contains(action.Message, "nginx:1.27") {
		t.Fatalf("message=%q, want the running %s and the declared nginx:1.27", action.Message, running)
	}

	// A file that moves the service to a repository declares no image to name.
	v, err = svc.ValidateBlueprint(ctx, "", strings.Replace(manifest, "runtime: image\n    image: {url: nginx:1.27}", "runtime: docker\n    repo: https://github.com/acme/web", 1), "")
	if err != nil || v.Plan == nil || len(v.Plan.Actions) != 1 {
		t.Fatalf("plan=%+v err=%v", v, err)
	}
	if action := v.Plan.Actions[0]; action.Operation != BlueprintPlanUpdate || action.Message != "" {
		t.Fatalf("action=%+v, want an update with no message", action)
	}

	// Without an override the same change names envVars alone.
	app.Spec.ReleaseConfig = nil
	svc.Client = fakeClient(serializedBlueprintApp(t, app))
	v, err = svc.ValidateBlueprint(ctx, "", changed, "")
	if err != nil || v.Plan == nil || len(v.Plan.Actions) != 1 {
		t.Fatalf("plan=%+v err=%v", v, err)
	}
	if action := v.Plan.Actions[0]; len(action.ChangedFields) != 1 || action.ChangedFields[0].Path != "envVars" || action.Message != "" {
		t.Fatalf("action=%+v, want envVars alone and no message", action)
	}

	// A clean restart pinning the digest resolved from the declared tag is not an
	// image override (w34-routine/074): the plan names envVars alone.
	const digest = "nginx@sha256:1699d99cb4b9acc17f74ca670b3d8d0b7ba27c948b3445f0593b58ebece92f04"
	app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 1, Image: digest, PreserveGroupValues: true}
	app.Status.ActiveRevision = "rev-4"
	app.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: digest, Source: app.Spec.Image, Revision: "rev-4"}
	svc.Client = fakeClient(serializedBlueprintApp(t, app))
	v, err = svc.ValidateBlueprint(ctx, "", changed, "")
	if err != nil || v.Plan == nil || len(v.Plan.Actions) != 1 {
		t.Fatalf("plan=%+v err=%v", v, err)
	}
	if action := v.Plan.Actions[0]; len(action.ChangedFields) != 1 || action.ChangedFields[0].Path != "envVars" || action.Message != "" {
		t.Fatalf("restarted tag digest action=%+v, want envVars alone and no message", action)
	}
}

// w34-routine/644: the plan names the image a sync replaces exactly when the
// sync deploys. A sync deploys any changed setting, one the running release
// takes in place included, while a new group link alone reruns the image the
// service runs, a domain waits for its verification, and a suspended service
// for its next deploy.
func TestBlueprintPlanNamesAReplacedImageWhenTheSyncDeploys(t *testing.T) {
	const (
		running = "docker.io/library/busybox:1.37"
		domain  = "shop.example.com"
		domains = "    domains: [" + domain + "]\n"
	)
	for _, tc := range []struct {
		name, has, declares string
		suspended, deploys  bool
	}{
		{name: "a variable", declares: "    envVars:\n      - {key: LOG_LEVEL, value: debug}\n", deploys: true},
		{name: "the instance count", declares: "    numInstances: 2\n", deploys: true},
		{name: "a group", declares: "    envVars:\n      - {fromGroup: shared}\n"},
		{name: "a group and the instance count", declares: "    numInstances: 2\n    envVars:\n      - {fromGroup: shared}\n", deploys: true},
		{name: "a new domain", declares: domains},
		{name: "a domain it no longer has", has: domains, declares: "    domains: []\n", deploys: true},
		{name: "maintenance mode", declares: "    maintenanceMode: {enabled: true}\n"},
		{name: "a variable of a suspended service", declares: "    envVars:\n      - {key: LOG_LEVEL, value: debug}\n", suspended: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := newMemoryDomainClaimStore()
			svc, cl := newService(claims)
			svc.EnvGroups = newFakeEnvGroups("shared")
			ctx := context.Background()
			manifest := emptyEnvironmentManifest("web") + "    plan: starter\n"
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatal(err)
			}
			app := manage(getApp(t, cl, "empty-env"), id.New(id.Service))
			app.Generation, app.Spec.Suspended = 4, tc.suspended
			app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: running}
			app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration, app.Status.ActiveRevision = 4, 4, "rev-4"
			app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "4"}
			if tc.has != "" {
				app.Spec.Host = domain
				claims.claims[domain] = store.Domain{AppID: managedAppID(app), Host: domain, Primary: true, ClaimState: "verified"}
			}
			svc.Client = fakeClient(serializedBlueprintApp(t, app))

			v, err := svc.ValidateBlueprint(ctx, "", manifest+tc.declares, "")
			if err != nil || !v.Valid || v.Plan == nil {
				t.Fatalf("plan=%+v err=%v", v, err)
			}
			action := planAction(t, v.Plan.Actions, "empty-env")
			named := slices.ContainsFunc(action.ChangedFields, func(c BlueprintFieldChange) bool { return c.Path == "image" })
			if action.Operation != BlueprintPlanUpdate || named != tc.deploys || strings.Contains(action.Message, "replaces the running image") != tc.deploys {
				t.Errorf("action=%+v, want an update that names the replaced image: %v", action, tc.deploys)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest + tc.declares}); err != nil {
				t.Fatal(err)
			}
			if deployed := getApp(t, svc.Client, "empty-env").Annotations[appv1alpha1.AnnotationReleaseGeneration] == "5"; deployed != tc.deploys {
				t.Errorf("the sync deploys: %v, want %v", deployed, tc.deploys)
			}
		})
	}
}
