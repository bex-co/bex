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
	"net/http"
	"net/http/httptest"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"github.com/graphql-go/graphql"
)

// Save only, cancellation and historical selection can leave saved configuration
// different from the serving release. The operator owns the fact; the API must
// carry it without treating the notification metadata itself as divergence.

func TestViewCarriesUndeployedChanges(t *testing.T) {
	a := sampleApp("web")
	if view(a).UndeployedChanges {
		t.Fatal("an ordinary service reports undeployed changes")
	}
	a.Status.UndeployedChanges = true
	if !view(a).UndeployedChanges {
		t.Fatal("the operator's undeployedChanges did not reach the view")
	}
}

// REST and MCP share renderService. The field is a bex extension, so it must be
// absent — not `false` — on an ordinary service: a Render client then sees nothing
// it did not ask for.
func TestRenderServiceOmitsUndeployedChangesUnlessSet(t *testing.T) {
	a := sampleApp("web")
	raw, err := json.Marshal(toRenderService(view(a)))
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	_ = json.Unmarshal(raw, &wire)
	if _, present := wire["undeployedChanges"]; present {
		t.Errorf("ordinary service carries undeployedChanges on the wire: %s", raw)
	}

	a.Status.UndeployedChanges = true
	raw, _ = json.Marshal(toRenderService(view(a)))
	wire = map[string]any{}
	_ = json.Unmarshal(raw, &wire)
	if wire["undeployedChanges"] != true {
		t.Errorf("undeployedChanges = %v on the wire, want true: %s", wire["undeployedChanges"], raw)
	}
}

func TestServiceReadsCarryAuthoritativeUndeployedChanges(t *testing.T) {
	for _, pending := range []bool{false, true} {
		name := "saved matches serving release"
		if pending {
			name = "saved differs from serving release"
		}
		t.Run(name, func(t *testing.T) {
			a := sampleApp("web")
			a.Status.UndeployedChanges = pending
			a.Annotations = map[string]string{appv1alpha1.AnnotationSavedConfigRevision: "opaque-notification"}
			svc, _ := newService(nil, a)
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			response := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/services/web", nil))
			if response.Code != http.StatusOK {
				t.Fatalf("REST read: %d %s", response.Code, response.Body.String())
			}
			var rest map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &rest); err != nil {
				t.Fatal(err)
			}
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()
			mcp := call("get_service", map[string]any{"serviceId": "web"})
			for surface, result := range map[string]map[string]any{"REST": rest, "MCP": mcp} {
				got, exists := result["undeployedChanges"]
				if pending && got != true || !pending && exists {
					t.Errorf("%s undeployedChanges = %v (present %t), pending %t", surface, got, exists, pending)
				}
			}
			res := graphql.Do(graphql.Params{
				Schema:        mustSchema(t, svc),
				Context:       context.Background(),
				RequestString: `{ service(id:"web") { undeployedChanges } server(id:"web") { undeployedChanges } }`,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
			for _, alias := range []string{"service", "server"} {
				got := res.Data.(map[string]any)[alias].(map[string]any)["undeployedChanges"]
				if got != pending {
					t.Errorf("GraphQL %s undeployedChanges = %v, want %t", alias, got, pending)
				}
			}
		})
	}
}

// w34-routine/074: servingImage must stay empty on a restarted tag-based image
// service whose active ReleaseConfig pins the digest resolved from spec.image
// (and on repo-backed services), while remaining populated on real imageUrl
// overrides, rollbacks to a different tag, and restarts after saving a new tag.
func TestServingImageAcrossSurfaces(t *testing.T) {
	const (
		savedTag  = "docker.io/traefik/whoami:v1.10"
		otherTag  = "docker.io/traefik/whoami:v1.11"
		olderTag  = "docker.io/traefik/whoami:v1.9"
		digest    = "docker.io/traefik/whoami@sha256:1699d99cb4b9acc17f74ca670b3d8d0b7ba27c948b3445f0593b58ebece92f04"
		altDigest = "docker.io/traefik/whoami@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)
	for _, tc := range []struct {
		name string
		prep func(*appv1alpha1.App)
		want string
	}{
		{
			name: "clean restarted configured-port image service with verified digest",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Port = 80
				a.Spec.Image = savedTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: digest, PreserveGroupValues: true}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
				a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: digest, Source: savedTag, Revision: "rev-2"}
			},
			want: "",
		},
		{
			name: "clean restarted image-port service with serving network digest",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Image = savedTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: digest, PreserveGroupValues: true}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
				a.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: digest, Source: savedTag, Revision: "rev-2"}
			},
			want: "",
		},
		{
			name: "clean restarted pre-upgrade configured-port service converged without VerifiedImage",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Port = 80
				a.Spec.Image = savedTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: digest, PreserveGroupValues: true}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
				a.Status.UndeployedChanges = false
			},
			want: "",
		},
		{
			name: "restarted configured-port image service with pending non-image saved edit",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Port = 80
				a.Spec.Image = savedTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: digest, PreserveGroupValues: true}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
				a.Status.UndeployedChanges = true
				a.Status.UndeployedChangesReason = appv1alpha1.UndeployedReasonHistoricalRelease
				a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: digest, Source: savedTag, Revision: "rev-2"}
			},
			want: "",
		},
		{
			name: "restarted repo-backed service does not leak internal platform digest",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Image = ""
				a.Spec.Repo = "https://github.com/acme/app"
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: "zot.bex-registry.svc:5000/bex/srv-1:gen-1@sha256:aaaa", PreserveGroupValues: true}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
			},
			want: "",
		},
		{
			name: "manual imageUrl tag override reports servingImage",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Port = 80
				a.Spec.Image = savedTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, Image: otherTag}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
				a.Status.UndeployedChanges = true
				a.Status.UndeployedChangesReason = appv1alpha1.UndeployedReasonImageOverride
				a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: altDigest, Source: otherTag, Revision: "rev-2"}
			},
			want: otherTag,
		},
		{
			name: "manual imageUrl digest override reports servingImage",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Port = 80
				a.Spec.Image = savedTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, Image: altDigest}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
				a.Status.UndeployedChanges = true
				a.Status.UndeployedChangesReason = appv1alpha1.UndeployedReasonImageOverride
				a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: altDigest, Source: altDigest, Revision: "rev-2"}
			},
			want: altDigest,
		},
		{
			name: "rollback to a different tag reports servingImage",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 3
				a.Spec.Port = 80
				a.Spec.Image = savedTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 3, SourceGeneration: 1, Image: olderTag}
				a.Status.ReleaseGeneration = 3
				a.Status.SelectedReleaseGeneration = 3
				a.Status.ActiveRevision = "rev-3"
				a.Status.UndeployedChanges = true
				a.Status.UndeployedChangesReason = appv1alpha1.UndeployedReasonHistoricalRelease
				a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: altDigest, Source: olderTag, Revision: "rev-3"}
			},
			want: olderTag,
		},
		{
			name: "restart of older tag digest after saving a new spec.image reports servingImage",
			prep: func(a *appv1alpha1.App) {
				a.Generation = 2
				a.Spec.Port = 80
				a.Spec.Image = otherTag
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: digest, PreserveGroupValues: true}
				a.Status.ReleaseGeneration = 2
				a.Status.SelectedReleaseGeneration = 2
				a.Status.ActiveRevision = "rev-2"
				a.Status.UndeployedChanges = true
				a.Status.UndeployedChangesReason = appv1alpha1.UndeployedReasonHistoricalRelease
				a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: digest, Source: savedTag, Revision: "rev-2"}
			},
			want: digest,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := sampleApp("web")
			tc.prep(a)
			svc, _ := newService(nil, a)

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/web", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("REST read: %d %s", rec.Code, rec.Body.String())
			}
			var rest map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
				t.Fatal(err)
			}
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()
			mcp := call("get_service", map[string]any{"serviceId": "web"})
			for surface, result := range map[string]map[string]any{"REST": rest, "MCP": mcp} {
				got, exists := result["servingImage"]
				if tc.want == "" {
					if exists {
						t.Errorf("%s servingImage = %v (present), want omitted", surface, got)
					}
				} else if got != tc.want {
					t.Errorf("%s servingImage = %v, want %q", surface, got, tc.want)
				}
			}

			res := graphql.Do(graphql.Params{
				Schema:        mustSchema(t, svc),
				Context:       context.Background(),
				RequestString: `{ service(id:"web") { servingImage } server(id:"web") { servingImage } }`,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
			for _, alias := range []string{"service", "server"} {
				got := res.Data.(map[string]any)[alias].(map[string]any)["servingImage"]
				if got != tc.want {
					t.Errorf("GraphQL %s servingImage = %v, want %q", alias, got, tc.want)
				}
			}
		})
	}
}
