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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/616: an image build source's new image reaches a linked service
// with the service's next deploy, on REST, GraphQL and MCP. The edit itself
// deploys nothing, a service with auto-deploy on included, and records the
// image as a build of the source, whose id that deploy carries. A deploy made
// before the operator has seen the edit ships the new image too: it used to
// name the image before, which the operator then refused.
func TestPGImageSourceEditShipsWithTheNextDeployOnEverySurface(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "bds-image-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, owner.ID)
		_ = st.DeleteTenant(context.Background(), owner.ID)
	})
	cl := generationFakeClient()
	base := serverBase(t, st)
	base.Client = cl
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	srv := NewServer(base, Deps{WorkspaceStore: st, Store: st, DeployStore: st, EventFacts: st, EventStore: st})
	srv.HydraAdminURL = fakeHydraURL(t)
	h := buildHandler(t, srv)
	session := mcpSessionAs(t, srv, "client-1")
	rec := &store.Reconciler{Store: st, Client: cl, BuildFanout: srv.Deploys, DeployGateTimeout: time.Hour, BuildGateTimeout: time.Hour, PreDeployGateTimeout: time.Hour}

	appCR := func(id string) *appv1alpha1.App {
		t.Helper()
		var list appv1alpha1.AppList
		if err := cl.List(ctx, &list, client.MatchingLabels{core.LabelAppID: id}); err != nil || len(list.Items) != 1 {
			t.Fatalf("CRs of %s = %d, %v; want 1", id, len(list.Items), err)
		}
		return &list.Items[0]
	}
	// serve is the operator taking id's requested release live on image, and
	// the control plane closing its row.
	serve := func(id, image string) {
		t.Helper()
		a := appCR(id)
		a.Status.Image, a.Status.Phase = image, appv1alpha1.PhaseRunning
		a.Status.ActiveRevision = fmt.Sprintf("rev-%d", a.Generation)
		a.Status.ReleaseGeneration, a.Status.ObservedGeneration = a.Generation, a.Generation
		meta.SetStatusCondition(&a.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Ready", ObservedGeneration: a.Generation,
		})
		if err := cl.Update(ctx, a); err != nil {
			t.Fatal(err)
		}
		if err := rec.ReconcileOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	rest := func(method, path, body string, status int, out any) {
		t.Helper()
		got := do(t, h, method, path, testToken, body)
		if got.Code != status {
			t.Fatalf("%s %s = %d %s", method, path, got.Code, got.Body.String())
		}
		if err := json.Unmarshal(got.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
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
				rest(http.MethodPatch, "/v1/build-sources/"+source, fmt.Sprintf(`{"image":{"imageUrl":%q}}`, image), http.StatusOK, &out)
			},
			deploy: func(service string) (d shipped) {
				rest(http.MethodPost, "/v1/services/"+service+"/deploys", `{}`, http.StatusCreated, &d)
				return d
			},
		},
		"graphql": {
			edit: func(source, image string) {
				gql(t, h, fmt.Sprintf(`mutation { updateBuildSource(id:%q, image:{ownerId:%q, imageUrl:%q}) { id } }`, source, owner.ID, image))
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
			rest(http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":%q,"image":{"ownerId":%q,"imageUrl":%q}}`, owner.ID, "src-"+name, owner.ID, first), http.StatusCreated, &source)
			serve(source.ID, first)
			var created struct {
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			}
			rest(http.MethodPost, "/v1/services", fmt.Sprintf(
				`{"ownerId":%q,"name":%q,"type":"web_service","autoDeploy":"yes","serviceDetails":{"plan":"free","buildSourceId":%q}}`, owner.ID, "web-"+name, source.ID), http.StatusCreated, &created)
			service := created.Service.ID
			serve(service, first)

			surface.edit(source.ID, second)
			d := surface.deploy(service)
			if link := appCR(service).Spec.BuildSource; link == nil || link.Image != second {
				t.Fatalf("the deploy after the edit ships %+v, want %s", link, second)
			}
			builds, err := st.ListDeploys(ctx, source.ID, store.DeployFilter{})
			if err != nil || len(builds) != 2 || builds[0].Image != second || builds[0].BuildDeployScope != store.BuildDeployScopeNone {
				t.Fatalf("builds of the source = %+v, %v; want the new image's, deploying nothing by itself, over the first", builds, err)
			}
			if want := store.DeployBuildID(builds[0].ID); d.BuildID != want {
				t.Fatalf("the deploy carries build %q, want %s", d.BuildID, want)
			}

			serve(source.ID, second)
			serve(service, second)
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
