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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/m787: REST PATCH /v1/services/{id} and MCP update_service reach the
// same held save (apps.ApplyServicePatch). Behind a deploy the operator has
// not adopted yet, each answers at once, as Render's Update Service does,
// saves both settings, opens no deploy, and records the spec the deploy was
// requested with, which the operator runs it on. MCP's update_service takes
// no runtime, so it sends the repo and the shutdown delay.
func TestUpdateServiceBehindAnUnadoptedDeployAnswersAtOnceOnRESTAndMCP(t *testing.T) {
	ws := ids.New(ids.Workspace)
	const oldRepo, newRepo = "https://github.com/render-examples/express-hello-world", "https://github.com/render-examples/bun-docker"
	mk := func(name string) *appv1alpha1.App {
		a := &appv1alpha1.App{}
		a.Name, a.Namespace = core.CRName(ws, name), "default"
		a.Generation = 3
		a.Labels = map[string]string{
			core.LabelTenant:      ws,
			core.LabelServiceName: name,
			store.LabelAppID:      ids.New(ids.Service),
			store.LabelManagedBy:  store.ManagedByValue,
		}
		// Release 2 builds and release 3 waits behind it, not yet adopted.
		a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}
		a.Status.ReleaseGeneration = 2
		a.Spec = appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, Repo: oldRepo, Branch: "main",
			Runtime: "node", Builder: "native", BuildCommand: "npm ci", StartCommand: "node app.js",
		}
		return a
	}
	restApp, mcpApp := mk("rest-web"), mk("mcp-web")
	cl := fakeClient(restApp, mcpApp)
	depStore := newConformMutableDeployStore()
	h, _ := serverWith(t, &core.Base{
		Client:    cl,
		Namespace: "default",
		Authz:     &fakeChecker{allow: true},
		Workspace: fakeWorkspace{"client-1": ws},
	}, Deps{DeployStore: depStore})

	held := func(t *testing.T, a *appv1alpha1.App, send func(id string), saved func(appv1alpha1.AppSpec) bool) {
		t.Helper()
		id := a.Labels[store.LabelAppID]
		start := time.Now()
		send(id)
		if took := time.Since(start); took > 2*time.Second {
			t.Fatalf("the save took %s; want Render's answer at once", took)
		}
		got := &appv1alpha1.App{}
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(a), got); err != nil {
			t.Fatal(err)
		}
		if !saved(got.Spec) || got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" || len(depStore.byApp[id]) != 0 {
			t.Fatalf("spec %+v, annotations %v, deploys %d; want both settings saved for the next deploy, with no deploy of their own",
				got.Spec, got.Annotations, len(depStore.byApp[id]))
		}
		rec, err := appv1alpha1.RequestedReleaseOf(got)
		if err != nil || rec == nil || rec.Generation != 3 || rec.Spec.Repo != oldRepo || rec.Spec.Runtime != "node" || rec.Spec.MaxShutdownDelaySeconds != nil {
			t.Fatalf("record %+v, %v; want release 3 with the repo, runtime and delay it was requested with", rec, err)
		}
	}

	t.Run("REST PATCH", func(t *testing.T) {
		held(t, restApp, func(id string) {
			res := do(t, h, http.MethodPatch, "/v1/services/"+id, testToken, `{"repo":"`+newRepo+`","serviceDetails":{"runtime":"docker"}}`)
			if res.Code != http.StatusOK {
				t.Fatalf("PATCH = %d %s", res.Code, res.Body)
			}
		}, func(s appv1alpha1.AppSpec) bool { return s.Repo == newRepo && s.Runtime == "docker" })
	})

	t.Run("MCP update_service", func(t *testing.T) {
		held(t, mcpApp, func(id string) {
			payload, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0", "id": 1, "method": "tools/call",
				"params": map[string]any{"name": "update_service", "arguments": map[string]any{
					"serviceId": id, "repo": newRepo, "maxShutdownDelaySeconds": 120,
				}},
			})
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(string(payload)))
			req.Header.Set("Authorization", "Bearer "+testToken)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set(mcpSessionHeader, newMCPSessionID())
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
				t.Fatalf("update_service = %d %s", rec.Code, rec.Body.String())
			}
		}, func(s appv1alpha1.AppSpec) bool {
			return s.Repo == newRepo && s.MaxShutdownDelaySeconds != nil && *s.MaxShutdownDelaySeconds == 120
		})
	})
}

// w5/m930: a Free plan saved through Update Service after a rollback opened on
// a paid service, before the operator adopted it, cannot make that rollback
// run on Free. The save waits for the next deploy, and the record keeps the
// plan and the release selection the rollback was requested with, which the
// operator runs it on (w22/m787): its depth was judged on that plan.
func TestAFreePlanSavedBehindAnUnadoptedRollbackLeavesTheRollbackOnItsPlan(t *testing.T) {
	ws := ids.New(ids.Workspace)
	selection := &appv1alpha1.ReleaseConfigReference{Generation: 5, SourceGeneration: 1, Image: "docker.io/traefik/whoami@sha256:" + strings.Repeat("1", 64)}
	mk := func(name string) *appv1alpha1.App {
		a := &appv1alpha1.App{}
		a.Name, a.Namespace = core.CRName(ws, name), "default"
		a.Generation = 5
		a.Labels = map[string]string{
			core.LabelTenant:      ws,
			core.LabelServiceName: name,
			store.LabelAppID:      ids.New(ids.Service),
			store.LabelManagedBy:  store.ManagedByValue,
		}
		// The rollback to release 1 stamped release 5; release 4 serves.
		a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "5"}
		a.Status.ReleaseGeneration, a.Status.ServedTier = 4, "starter"
		a.Spec = appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, Image: "docker.io/traefik/whoami:v1.10.4", Tier: "starter",
			ReleaseConfig: selection.DeepCopy(),
		}
		return a
	}
	restApp, mcpApp := mk("rest-web"), mk("mcp-web")
	cl := fakeClient(restApp, mcpApp)
	h, _ := serverWith(t, &core.Base{
		Client:    cl,
		Namespace: "default",
		Authz:     &fakeChecker{allow: true},
		Workspace: fakeWorkspace{"client-1": ws},
	}, Deps{DeployStore: newConformMutableDeployStore()})

	held := func(t *testing.T, a *appv1alpha1.App, send func(id string)) {
		t.Helper()
		send(a.Labels[store.LabelAppID])
		got := &appv1alpha1.App{}
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(a), got); err != nil {
			t.Fatal(err)
		}
		if got.Spec.Tier != "free" || got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" {
			t.Fatalf("plan %q, annotations %v; want Free saved for the next deploy", got.Spec.Tier, got.Annotations)
		}
		rec, err := appv1alpha1.RequestedReleaseOf(got)
		if err != nil || rec == nil || rec.Generation != 5 || rec.Spec.Tier != "starter" || rec.Spec.ReleaseConfig == nil || *rec.Spec.ReleaseConfig != *selection {
			t.Fatalf("record %+v, %v; want the rollback's release 5 on the starter plan and selection it was requested with", rec, err)
		}
	}

	t.Run("REST PATCH", func(t *testing.T) {
		held(t, restApp, func(id string) {
			res := do(t, h, http.MethodPatch, "/v1/services/"+id, testToken, `{"serviceDetails":{"plan":"free"}}`)
			if res.Code != http.StatusOK {
				t.Fatalf("PATCH = %d %s", res.Code, res.Body)
			}
		})
	})

	t.Run("MCP update_service", func(t *testing.T) {
		held(t, mcpApp, func(id string) {
			payload, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0", "id": 1, "method": "tools/call",
				"params": map[string]any{"name": "update_service", "arguments": map[string]any{"serviceId": id, "plan": "free"}},
			})
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(string(payload)))
			req.Header.Set("Authorization", "Bearer "+testToken)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set(mcpSessionHeader, newMCPSessionID())
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
				t.Fatalf("update_service = %d %s", rec.Code, rec.Body.String())
			}
		})
	})
}
