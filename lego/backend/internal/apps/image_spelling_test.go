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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/382: a read returns an image in its qualified form
// (store.RenderImagePath) while the stored value keeps the caller's spelling,
// so writing back what was read must change nothing.
const (
	shortWhoami     = "traefik/whoami:v1.10.3"
	qualifiedWhoami = "docker.io/traefik/whoami:v1.10.3"
	newerWhoami     = "traefik/whoami:v1.10.4"
)

func TestWritingBackTheReadImageChangesNothing(t *testing.T) {
	writers := map[string]func(*testing.T, *Service, string){
		"REST PATCH": func(t *testing.T, svc *Service, image string) {
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/web",
				strings.NewReader(`{"image":{"imagePath":"`+image+`"}}`)))
			if rec.Code != http.StatusOK {
				t.Fatalf("PATCH = %d: %s", rec.Code, rec.Body.String())
			}
		},
		"MCP update_service": func(t *testing.T, svc *Service, image string) {
			if res := callMCPTool(t, svc, "update_service", map[string]any{"serviceId": "web", "image": image}); res.IsError {
				t.Fatalf("update_service: %s", mcpResultText(res))
			}
		},
		"GraphQL setImage": func(t *testing.T, svc *Service, image string) {
			mustMutate(t, gqlSchema(t, svc), `mutation { setImage(id: "web", image: "`+image+`") { id } }`)
		},
	}
	for surface, write := range writers {
		for _, tc := range []struct {
			name, stored, sent string
			changed            bool
		}{
			{"the qualified form of a short name", shortWhoami, qualifiedWhoami, false},
			{"the short name of a qualified form", qualifiedWhoami, shortWhoami, false},
			{"an implied latest tag", "nginx", "docker.io/library/nginx:latest", false},
			{"another tag", shortWhoami, newerWhoami, true},
			{"another registry", shortWhoami, "ghcr.io/" + shortWhoami, true},
		} {
			t.Run(surface+"/"+tc.name, func(t *testing.T) {
				app := managedImageApp("web")
				app.Spec.Image = tc.stored
				st, sink := &recordingStore{}, &captureAuditSink{}
				svc, cl := newService(st, app)
				svc.Audit = sink
				before := getApp(t, cl, "web")
				write(t, svc, tc.sent)
				after := getApp(t, cl, "web")

				want := tc.stored
				if tc.changed {
					want = tc.sent
				}
				if after.Spec.Image != want {
					t.Errorf("stored image = %q, want %q", after.Spec.Image, want)
				}
				if wrote := after.ResourceVersion != before.ResourceVersion; wrote != tc.changed {
					t.Errorf("App written = %v, want %v", wrote, tc.changed)
				}
				if wrote := st.sourceCalls > 0; wrote != tc.changed {
					t.Errorf("source row written = %v, want %v", wrote, tc.changed)
				}
				if recorded := len(allowedRows(sink, core.AuditVerbSetSourceAndRegistryCredential)) > 0; recorded != tc.changed {
					t.Errorf("source_changed recorded = %v, want %v", recorded, tc.changed)
				}
				if pending := after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != ""; pending != tc.changed {
					t.Errorf("source pending = %v, want %v", pending, tc.changed)
				}
			})
		}
	}
}

// setImage(deploy: true) is an explicit request to deploy, so it still deploys
// an image that did not change.
func TestSetImageDeploysAnUnchangedImageWhenAsked(t *testing.T) {
	app := managedImageApp("web")
	app.Spec.Image = shortWhoami
	st := &recordingStore{}
	svc, cl := newService(st, app)
	deploys := 0
	svc.TriggerSourceDeploy = func(context.Context, string) (string, bool, error) {
		deploys++
		return "dep-1", false, nil
	}
	mustMutate(t, gqlSchema(t, svc), `mutation { setImage(id: "web", image: "`+qualifiedWhoami+`", deploy: true) { latestDeployId } }`)
	if deploys != 1 || st.sourceCalls != 0 || getApp(t, cl, "web").Spec.Image != shortWhoami {
		t.Errorf("deploys = %d, source writes = %d, image = %q; want one deploy of the unchanged source",
			deploys, st.sourceCalls, getApp(t, cl, "web").Spec.Image)
	}
}

// A new registry credential sent with the qualified form is still a change,
// and it keeps the stored spelling.
func TestACredentialChangeKeepsTheStoredImageSpelling(t *testing.T) {
	app := managedImageApp("web")
	app.Spec.Image = shortWhoami
	image, credential := qualifiedWhoami, "rgc-1"
	next, err := resolveSourcePatch(app, sourcePatch{Image: &image, RegistryCredentialID: &credential})
	if err != nil {
		t.Fatal(err)
	}
	if next.image != shortWhoami || next.registryCredentialID == nil || *next.registryCredentialID != credential {
		t.Errorf("resolved source = %+v, want %s with the new credential", next, shortWhoami)
	}
}

func TestBuildSourceUpdateWithTheReadImageIsNotASourceChange(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	sink := &captureAuditSink{}
	svc.Audit = sink
	source, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: shortWhoami},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		image, want string
		changes     int
	}{{qualifiedWhoami, shortWhoami, 0}, {newerWhoami, newerWhoami, 1}} {
		got, err := svc.UpdateBuildSource(ctx, source.ID, UpdateBuildSourceRequest{Image: &BuildSourceImage{ImageURL: tc.image}})
		if err != nil {
			t.Fatal(err)
		}
		if rows := allowedRows(sink, core.AuditVerbSetSourceAndRegistryCredential); got.Image.ImageURL != tc.want || len(rows) != tc.changes {
			t.Errorf("after %s: image %q, %d source changes; want %q, %d", tc.image, got.Image.ImageURL, len(rows), tc.want, tc.changes)
		}
	}
}

func TestBlueprintImageSpellingPlansANoop(t *testing.T) {
	manifest := func(image string) string {
		return "services:\n- {name: own-source, type: web, runtime: image, image: {url: '" + image + "'}, plan: free}\n"
	}
	for _, tc := range []struct {
		stored, declared string
		want             BlueprintPlanOperation
	}{
		{shortWhoami, qualifiedWhoami, BlueprintPlanNoop},
		{qualifiedWhoami, shortWhoami, BlueprintPlanNoop},
		{shortWhoami, newerWhoami, BlueprintPlanUpdate},
	} {
		t.Run(tc.stored+" to "+tc.declared, func(t *testing.T) {
			ctx := context.Background()
			svc, _ := newService(&recordingStore{})
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest(tc.stored)}); err != nil {
				t.Fatal(err)
			}
			v, err := svc.ValidateBlueprint(ctx, "", manifest(tc.declared), "")
			if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 {
				t.Fatalf("validation = %+v, %v", v, err)
			}
			if action := v.Plan.Actions[0]; action.Operation != tc.want {
				t.Errorf("action = %+v, want %s", action, tc.want)
			}

			initial := imageBornSpec()
			initial.Image = tc.stored
			got, rec := switchSource(t, initial, manifest(tc.declared))
			wantImage, wantDeploys := tc.stored, 0
			if tc.want == BlueprintPlanUpdate {
				wantImage, wantDeploys = tc.declared, 1
			}
			if got.Image != wantImage || len(rec.deployCalls) != wantDeploys {
				t.Errorf("sync: image %q, %d deploys; want %q, %d", got.Image, len(rec.deployCalls), wantImage, wantDeploys)
			}
		})
	}
}

func TestServingImageIgnoresTheSavedImagesSpelling(t *testing.T) {
	const digest = "docker.io/traefik/whoami@sha256:1699d99cb4b9acc17f74ca670b3d8d0b7ba27c948b3445f0593b58ebece92f04"
	for _, tc := range []struct{ name, serving, source, want string }{
		{"the saved image, qualified", qualifiedWhoami, "", ""},
		{"a digest resolved from the qualified form", digest, qualifiedWhoami, ""},
		{"another tag", newerWhoami, "", newerWhoami},
		{"a digest resolved from another tag", digest, newerWhoami, digest},
	} {
		app := managedImageApp("web")
		app.Generation = 2
		app.Spec.Image = shortWhoami
		app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, Image: tc.serving}
		app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration, app.Status.ActiveRevision = 2, 2, "rev-2"
		if tc.source != "" {
			app.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: tc.serving, Source: tc.source}
		}
		if got := viewAt(app, time.Now()).ServingImage; got != tc.want {
			t.Errorf("%s: servingImage = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A settings change after a deploy of the saved image by its qualified name
// runs the saved image: it selected no image of its own to keep (w6/159).
func TestASettingsChangeAfterDeployingTheSavedImageSelectsNothing(t *testing.T) {
	app, st := overriddenWhoami()
	app.Spec.Image = strings.TrimPrefix(overrideWhoami, "docker.io/")
	svc, cl := newService(st, app)
	if _, err := svc.SetPlan(context.Background(), "web", "standard"); err != nil {
		t.Fatal(err)
	}
	// The deploy's own selection stays on its release, 6; the settings change
	// opens release 7 with none.
	if ref := getApp(t, cl, "web").Spec.ReleaseConfig; ref != nil && ref.Generation != 6 {
		t.Errorf("release config = %+v, want none for the new release", ref)
	}
	if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerSettingsChange || st.deployCalls[0].Image != app.Spec.Image {
		t.Errorf("deploy rows = %+v, want one running %s", st.deployCalls, app.Spec.Image)
	}
}
