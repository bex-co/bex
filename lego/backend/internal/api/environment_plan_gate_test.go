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
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w41/m3: Render's update-environment says "Enabling environment protection
// or network isolation requires Pro or higher … Requests that fail this plan
// check return 403". Through the composed server, a Hobby workspace that
// protects or isolates an environment on PATCH /v1/environments/{id},
// POST /v1/environments or POST /v1/projects gets Render's 403 error body
// (validated against the pinned schema, without bex's code), and nothing is
// written. Leaving both off is accepted, and Pro takes both.
func TestEnvironmentPlanChecksAnswerRenders403(t *testing.T) {
	const ws = "tea-conform"
	for _, plan := range []string{store.PlanHobby, store.PlanPro} {
		t.Run(plan, func(t *testing.T) {
			hobby := plan == store.PlanHobby
			peStore := newConformProjectEnvStore()
			wsStore := newFakeWSStore()
			wsStore.tenants = []store.Tenant{{ID: ws, Name: "Acme", Plan: plan, CreatedAt: conformEpoch}}
			wsStore.members[ws] = []store.TenantMember{{TenantID: ws, Subject: "user-1", Role: "admin"}}
			srv := NewServer(
				&core.Base{
					Client:    fakeClient(),
					Namespace: "default",
					Workspace: fakeWorkspace{"user-1": ws},
					Authz:     &fakeChecker{allow: true},
					Clock:     func() time.Time { return conformEpoch },
					Plans:     core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil }),
				},
				Deps{
					ProjectsStore:     peStore,
					EnvironmentsStore: peStore,
					WorkspaceStore:    wsStore,
					Identities:        metadataIdentities{},
					Region:            "fsn1",
					DashboardURL:      "https://dashboard.bex.co",
				},
			)
			// A signed-in Admin, who may protect and isolate environments.
			srv.HydraAdminURL = fakeHydraURL(t)
			srv.KratosURL = fakeConformKratos(t, "user-1", "alice@example.com")
			h := buildHandler(t, srv)
			gated := func(method, path, body, field, message string) {
				t.Helper()
				if !hobby {
					want := http.StatusOK
					if method == http.MethodPost {
						want = http.StatusCreated
					}
					conformDoSession(t, h, method, path, body, want)
					return
				}
				w := conformDoSession(t, h, method, path, body, http.StatusForbidden)
				var got map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if got["message"] != message || got["id"] == "" || got["code"] != nil {
					t.Fatalf("%s %s = %s, want Render's error body with %q", method, path, w.Body.String(), message)
				}
				if !strings.Contains(message, field) {
					t.Fatalf("the refusal %q does not name %s", message, field)
				}
			}
			const (
				protection = "protectedStatus: protected environments require the Pro plan or higher; this workspace is on Hobby"
				isolation  = "networkIsolationEnabled: network-isolated environments require the Pro plan or higher; this workspace is on Hobby"
			)
			countEnvironments := func() int {
				t.Helper()
				envs, err := peStore.ListWorkspaceEnvironments(t.Context(), ws)
				if err != nil {
					t.Fatal(err)
				}
				return len(envs)
			}

			gated(http.MethodPost, "/v1/projects",
				`{"name":"locked","ownerId":"`+ws+`","environments":[{"name":"prod","protectedStatus":"protected"}]}`,
				"protectedStatus", "invalid request body at /environments/0/protectedStatus: "+protection)
			gated(http.MethodPost, "/v1/projects",
				`{"name":"walled","ownerId":"`+ws+`","environments":[{"name":"prod","networkIsolationEnabled":true}]}`,
				"networkIsolationEnabled", "invalid request body at /environments/0/networkIsolationEnabled: "+isolation)
			if hobby && countEnvironments() != 0 {
				t.Fatal("a refused project create left environments behind")
			}

			w := conformDoSession(t, h, http.MethodPost, "/v1/projects",
				`{"name":"open","ownerId":"`+ws+`","environments":[{"name":"prod","protectedStatus":"unprotected","networkIsolationEnabled":false}]}`,
				http.StatusCreated)
			var prj struct {
				ID             string
				EnvironmentIDs []string
			}
			if err := json.Unmarshal(w.Body.Bytes(), &prj); err != nil || len(prj.EnvironmentIDs) != 1 {
				t.Fatalf("create-project body = %s", w.Body.String())
			}
			before := countEnvironments()
			gated(http.MethodPost, "/v1/environments",
				`{"name":"guarded","projectId":"`+prj.ID+`","protectedStatus":"protected"}`, "protectedStatus", protection)
			if hobby && countEnvironments() != before {
				t.Fatal("a refused environment create left one behind")
			}

			environment := "/v1/environments/" + prj.EnvironmentIDs[0]
			gated(http.MethodPatch, environment, `{"protectedStatus":"protected"}`, "protectedStatus", protection)
			gated(http.MethodPatch, environment, `{"networkIsolationEnabled":true}`, "networkIsolationEnabled", isolation)
			if !hobby {
				return
			}
			var view struct {
				ProtectedStatus         string `json:"protectedStatus"`
				NetworkIsolationEnabled bool   `json:"networkIsolationEnabled"`
			}
			if err := json.Unmarshal(conformDoSession(t, h, http.MethodGet, environment, "", http.StatusOK).Body.Bytes(), &view); err != nil {
				t.Fatal(err)
			}
			if view.ProtectedStatus != "unprotected" || view.NetworkIsolationEnabled {
				t.Fatalf("refused patches wrote %+v", view)
			}
			// Re-sending the settings it has is accepted on Hobby.
			conformDoSession(t, h, http.MethodPatch, environment, `{"protectedStatus":"unprotected","networkIsolationEnabled":false}`, http.StatusOK)
		})
	}
}
