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

package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w34-routine/616: an image build source's new image reaches a linked service
// with the service's next deploy, on REST, GraphQL and MCP. The edit itself
// deploys nothing, a service with auto-deploy on included, and records the
// image as a build of the source, whose id that deploy carries. A deploy made
// before the operator has seen the edit ships the new image too: it used to
// name the image before, which the operator then refused.
func TestPGImageSourceEditShipsWithTheNextDeployOnEverySurface(t *testing.T) {
	f := newBuildSourcePG(t)
	ctx, st, h, session := f.ctx, f.st, f.h, f.session
	type shipped struct {
		ID      string `json:"id"`
		BuildID string `json:"buildId"`
	}

	for name, surface := range map[string]struct {
		edit   func(source, image string)
		deploy func(service string) shipped
	}{
		"rest": {
			edit: func(source, image string) {
				var out map[string]any
				f.rest(t, http.MethodPatch, "/v1/build-sources/"+source, fmt.Sprintf(`{"image":{"imageUrl":%q}}`, image), http.StatusOK, &out)
			},
			deploy: func(service string) (d shipped) {
				f.rest(t, http.MethodPost, "/v1/services/"+service+"/deploys", `{}`, http.StatusCreated, &d)
				return d
			},
		},
		"graphql": {
			edit: func(source, image string) {
				gql(t, h, fmt.Sprintf(`mutation { updateBuildSource(id:%q, image:{ownerId:%q, imageUrl:%q}) { id } }`, source, f.owner, image))
			},
			deploy: func(service string) shipped {
				d := gql(t, h, fmt.Sprintf(`mutation { triggerDeploy(serviceId:%q) { id buildId } }`, service))["triggerDeploy"].(map[string]any)
				buildID, _ := d["buildId"].(string)
				return shipped{ID: d["id"].(string), BuildID: buildID}
			},
		},
		"mcp": {
			edit: func(source, image string) {
				callTool[map[string]any](t, session, "update_build_source", map[string]any{"buildSourceId": source, "image": map[string]any{"imageUrl": image}})
			},
			deploy: func(service string) shipped {
				return callTool[shipped](t, session, "trigger_deploy", map[string]any{"serviceId": service})
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			first, second := "docker.io/acme/"+name+":v1", "docker.io/acme/"+name+":v2"
			var source struct {
				ID string `json:"id"`
			}
			f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":%q,"image":{"ownerId":%q,"imageUrl":%q}}`, f.owner, "src-"+name, f.owner, first), http.StatusCreated, &source)
			f.serve(t, source.ID, first)
			var created struct {
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			}
			f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(
				`{"ownerId":%q,"name":%q,"type":"web_service","autoDeploy":"yes","serviceDetails":{"plan":"free","buildSourceId":%q}}`, f.owner, "web-"+name, source.ID), http.StatusCreated, &created)
			service := created.Service.ID
			f.serve(t, service, first)

			surface.edit(source.ID, second)
			d := surface.deploy(service)
			if link := f.app(t, service).Spec.BuildSource; link == nil || link.Image != second {
				t.Fatalf("the deploy after the edit ships %+v, want %s", link, second)
			}
			builds, err := st.ListDeploys(ctx, source.ID, store.DeployFilter{})
			if err != nil || len(builds) != 2 || builds[0].Image != second || builds[0].BuildDeployScope != store.BuildDeployScopeNone {
				t.Fatalf("builds of the source = %+v, %v; want the new image's, deploying nothing by itself, over the first", builds, err)
			}
			if want := store.DeployBuildID(builds[0].ID); d.BuildID != want {
				t.Fatalf("the deploy carries build %q, want %s", d.BuildID, want)
			}

			f.serve(t, source.ID, second)
			f.serve(t, service, second)
			deploys, err := st.ListDeploys(ctx, service, store.DeployFilter{})
			if err != nil || len(deploys) != 2 || deploys[0].ID != d.ID || deploys[0].Status != store.DeployLive {
				t.Fatalf("the service's deploys = %+v, %v; want its create's and %s, live", deploys, err, d.ID)
			}
			if builds, err = st.ListDeploys(ctx, source.ID, store.DeployFilter{}); err != nil || builds[0].Status != store.DeployLive {
				t.Fatalf("the new image's build = %+v, %v; want it live", builds, err)
			}
		})
	}
}
