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
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/592: Render moves a service's updatedAt when its deploy is
// created, and leaves it alone on an environment write that deploys nothing
// and on a PATCH that repeats the stored values (render-oss/terraform-provider-render
// e98b5cfb4a, the recorded answers under internal/provider/*/resource/testdata).
// So whatever opened the deploy, updatedAfter finds the service.
func TestPGADeployMovesTheServicesUpdatedAt(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "updated-at-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, owner.ID)
		_ = st.DeleteTenant(context.Background(), owner.ID)
	})

	const (
		ghSecret       = "pg-updated-at-gh-secret"
		installationID = int64(592592)
		repoURL        = "https://github.com/acme/updated-at"
		repoID         = int64(592593)
		commitSHA      = "5925925925925925925925925925925925925925"
	)
	if _, err := st.MaintainGitWebhookReplayEpochs(ctx, store.GitWebhookReplayEpochs("", ghSecret), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.BindGitConnection(ctx, store.GitConnection{WorkspaceID: owner.ID, InstallationID: installationID, AccountLogin: "acme"}, 10, 10); err != nil {
		t.Fatal(err)
	}

	// web and paused run a prebuilt image, and pushed deploys its repository's
	// pushes.
	rows := map[string]string{}
	var objects []client.Object
	for name, spec := range map[string]appv1alpha1.AppSpec{
		"web":    {Image: "nginx:1"},
		"paused": {Image: "nginx:1"},
		"pushed": {Repo: repoURL, Branch: "main", Runtime: "docker", AutoDeploy: true},
	} {
		row, err := st.CreateApp(ctx, store.App{TenantID: owner.ID, Name: name, Type: appv1alpha1.TypeWebService,
			Image: spec.Image, Repo: spec.Repo, Branch: spec.Branch, Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		rows[name] = row.ID
		a, _, _ := metadataResources(owner.ID)
		a.Name = store.CRName(owner.ID, name)
		a.Labels[store.LabelManagedBy], a.Labels[store.LabelAppID], a.Labels[core.LabelServiceName] = store.ManagedByValue, row.ID, name
		spec.Type, spec.Tier, spec.Replicas, spec.Port = appv1alpha1.TypeWebService, "starter", 1, 80
		a.Spec = spec
		if spec.Repo != "" {
			core.SetGitHubRepoID(a, repoID)
		}
		objects = append(objects, a)
	}

	base := serverBase(t, st)
	base.Client = fakeClient(objects...)
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	srv := NewServer(base, Deps{
		WorkspaceStore: st, Store: st, DeployStore: st, GitHubStore: st, EventFacts: st, EnvGroupsStore: st,
		Secrets: newMemSecretStore(), DeployHookBaseURL: "https://api.bex.test",
	})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.GitHubWebhookSecret, srv.MultitenantWebhook, srv.WebhookReplays = ghSecret, true, st
	h := buildHandler(t, srv)
	session := mcpSessionAs(t, srv, "client-1")

	rest := func(t *testing.T, method, path, body string, want int) []byte {
		t.Helper()
		rec := do(t, h, method, path, testToken, body)
		if rec.Code != want {
			t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body.String(), want)
		}
		return rec.Body.Bytes()
	}
	deploysOf := func(t *testing.T, name string) []store.Deploy {
		t.Helper()
		out, err := st.ListDeploys(ctx, rows[name], store.DeployFilter{})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// settle ends name's open deploys live, so the next one never waits.
	settle := func(t *testing.T, name string) {
		t.Helper()
		for _, d := range deploysOf(t, name) {
			if d.Status == store.DeployLive || d.Status == store.DeployDeactivated {
				continue
			}
			image := "registry.test/" + name + "@sha256:" + strings.Repeat("a", 64)
			if _, err := st.TransitionDeploy(ctx, d.ID, store.DeployLive, store.RanImage{Ref: image}, "", "", "", nil); err != nil {
				t.Fatal(err)
			}
			var a appv1alpha1.App
			if err := base.Client.Get(ctx, client.ObjectKey{Namespace: owner.ID, Name: store.CRName(owner.ID, name)}, &a); err != nil {
				t.Fatal(err)
			}
			leaveReleaseRecord(t, base.Client, &a, d.Generation)
		}
	}
	// age puts name's update time back in July, as no write moved it since.
	const july = "2026-07-15T12:05:00Z"
	age := func(t *testing.T, name string) {
		t.Helper()
		var a appv1alpha1.App
		if err := base.Client.Get(ctx, client.ObjectKey{Namespace: owner.ID, Name: store.CRName(owner.ID, name)}, &a); err != nil {
			t.Fatal(err)
		}
		a.Annotations[resourcemeta.UpdatedAtAnnotation] = july
		a.Status.ReleaseGeneration = a.Generation + 100 // adopted whatever deployed last
		if err := base.Client.Update(ctx, &a); err != nil {
			t.Fatal(err)
		}
	}
	// updatedAt reads name's update time, the same on every surface.
	updatedAt := func(t *testing.T, name string) string {
		t.Helper()
		var got struct{ UpdatedAt string }
		if err := json.Unmarshal(rest(t, http.MethodGet, "/v1/services/"+rows[name], "", http.StatusOK), &got); err != nil {
			t.Fatal(err)
		}
		graphQL := gql(t, h, fmt.Sprintf(`{service(id:%q){updatedAt}}`, rows[name]))["service"].(map[string]any)["updatedAt"]
		if tool := callTool[map[string]any](t, session, "get_service", map[string]any{"serviceId": rows[name]})["updatedAt"]; graphQL != got.UpdatedAt || tool != got.UpdatedAt {
			t.Errorf("%s: updatedAt is %q on REST, %v on GraphQL, %v on MCP", name, got.UpdatedAt, graphQL, tool)
		}
		return got.UpdatedAt
	}
	// updatedAfter lists the services REST's filter finds.
	updatedAfter := func(t *testing.T, at time.Time) []string {
		t.Helper()
		var page []struct{ Service struct{ Name string } }
		query := url.Values{"ownerId": {owner.ID}, "updatedAfter": {at.UTC().Format(time.RFC3339Nano)}}
		if err := json.Unmarshal(rest(t, http.MethodGet, "/v1/services?"+query.Encode(), "", http.StatusOK), &page); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range page {
			out = append(out, s.Service.Name)
		}
		return out
	}
	for name := range rows {
		settle(t, name)
	}
	firstDeploy := deploysOf(t, "web")[0].ID
	service := func(id string) string { return "/v1/services/" + id }

	for _, tc := range []struct {
		name    string
		service string // "" is web
		before  func(t *testing.T)
		write   func(t *testing.T, id string)
		trigger string
	}{
		{name: "REST create deploy", trigger: store.TriggerAPI, write: func(t *testing.T, id string) {
			rest(t, http.MethodPost, service(id)+"/deploys", `{}`, http.StatusCreated)
		}},
		{name: "GraphQL triggerDeploy", trigger: store.TriggerManual, write: func(t *testing.T, id string) {
			gql(t, h, fmt.Sprintf(`mutation{triggerDeploy(serviceId:%q){id}}`, id))
		}},
		{name: "deploy hook", trigger: store.TriggerDeployHook, write: func(t *testing.T, id string) {
			_, hook := restAs(t, srv, core.Identity{Subject: "client-1", Method: core.MethodSession}, http.MethodGet, service(id)+"/deploy-hook", "")
			address, _ := hook["url"].(string)
			if rec := do(t, h, http.MethodPost, strings.TrimPrefix(address, "https://api.bex.test"), "", ""); rec.Code/100 != 2 {
				t.Fatalf("deploy hook = %d %s", rec.Code, rec.Body.String())
			}
		}},
		{name: "restart", trigger: store.TriggerRestart, write: func(t *testing.T, id string) {
			rest(t, http.MethodPost, service(id)+"/restart", "", http.StatusOK)
		}},
		{name: "rollback", trigger: store.TriggerRollback, write: func(t *testing.T, id string) {
			rest(t, http.MethodPost, service(id)+"/rollback", fmt.Sprintf(`{"deployId":%q}`, firstDeploy), http.StatusCreated)
		}},
		{name: "resume", service: "paused", trigger: store.TriggerServiceResumed,
			before: func(t *testing.T) {
				rest(t, http.MethodPost, service(rows["paused"])+"/suspend", "", http.StatusAccepted)
			},
			write: func(t *testing.T, id string) {
				rest(t, http.MethodPost, service(id)+"/resume", "", http.StatusAccepted)
			}},
		{name: "MCP environment save", trigger: store.TriggerConfigChange, write: func(t *testing.T, id string) {
			// It answers in prose, which callTool does not read.
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_environment_variables",
				Arguments: map[string]any{"serviceId": id, "envVars": []map[string]any{{"key": "MODE", "value": "deployed"}}}})
			if err != nil || res.IsError {
				t.Fatalf("update_environment_variables = %+v, %v", res, err)
			}
		}},
		{name: "environment save and deploy", trigger: store.TriggerConfigChange, write: func(t *testing.T, id string) {
			rest(t, http.MethodPatch, service(id)+"/environment", `{"saveMode":"deploy","envVars":[{"key":"MODE","value":"again"}]}`, http.StatusOK)
		}},
		{name: "env group link", trigger: store.TriggerConfigChange, write: func(t *testing.T, id string) {
			var group struct{ ID string }
			if err := json.Unmarshal(rest(t, http.MethodPost, "/v1/env-groups", fmt.Sprintf(`{"name":"shared","ownerId":%q,"envVars":[{"key":"SHARED","value":"1"}]}`, owner.ID), http.StatusCreated), &group); err != nil {
				t.Fatal(err)
			}
			gql(t, h, fmt.Sprintf(`mutation{linkEnvGroup(id:%q,serviceId:%q,deployMode:DEPLOY_ONLY){deployId}}`, group.ID, id))
		}},
		{name: "dashboard settings save", trigger: store.TriggerSettingsChange, write: func(t *testing.T, id string) {
			gql(t, h, fmt.Sprintf(`mutation{setStartCommand(id:%q,command:"nginx-debug"){id}}`, id))
		}},
		{name: "Blueprint sync", trigger: store.TriggerBlueprintSync, write: func(t *testing.T, _ string) {
			manifest := "services:\n- type: web\n  name: web\n  runtime: image\n  plan: starter\n  image:\n    url: nginx:2\n"
			body, _ := json.Marshal(map[string]string{"ownerId": owner.ID, "bexYaml": manifest})
			rest(t, http.MethodPost, "/v1/blueprints/deploy", string(body), http.StatusOK)
		}},
		{name: "push", service: "pushed", trigger: store.TriggerNewCommit, write: func(t *testing.T, _ string) {
			payload, _ := json.Marshal(map[string]any{
				"ref": "refs/heads/main", "after": commitSHA, "installation": map[string]int64{"id": installationID},
				"repository":  map[string]any{"id": repoID, "clone_url": repoURL + ".git", "html_url": repoURL},
				"commits":     []map[string]any{{"modified": []string{"main.go"}}},
				"head_commit": map[string]string{"id": commitSHA, "message": "feat: ship", "timestamp": "2026-12-24T12:00:00Z"},
			})
			req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/git", strings.NewReader(string(payload)))
			req.Header.Set("X-Hub-Signature-256", signGitWebhook(ghSecret, payload))
			req.Header.Set("X-GitHub-Event", "push")
			req.Header.Set("X-GitHub-Delivery", "updated-at-"+owner.ID)
			rec := httptest.NewRecorder()
			if h.ServeHTTP(rec, req); rec.Code != http.StatusOK {
				t.Fatalf("push = %d %s", rec.Code, rec.Body.String())
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := tc.service
			if name == "" {
				name = "web"
			}
			if tc.before != nil {
				tc.before(t)
			}
			age(t, name)
			had, start := len(deploysOf(t, name)), time.Now()
			tc.write(t, rows[name])
			if got := deploysOf(t, name); len(got) != had+1 || got[0].Trigger != tc.trigger {
				t.Fatalf("deploys after = %+v, want one more, opened by %s", got, tc.trigger)
			}
			if at, err := time.Parse(time.RFC3339Nano, updatedAt(t, name)); err != nil || at.Before(start) {
				t.Errorf("updatedAt = %v (%v), want the time of the deploy opened after %v", at, err, start)
			}
			if got := updatedAfter(t, start.Add(-time.Second)); !slices.Contains(got, name) {
				t.Errorf("updatedAfter lists %v, want %s, which just deployed", got, name)
			}
			settle(t, name)
		})
	}

	for name, write := range map[string]func(t *testing.T, id string){
		"REST environment variable": func(t *testing.T, id string) {
			rest(t, http.MethodPut, service(id)+"/env-vars/SAVED", `{"value":"only"}`, http.StatusOK)
		},
		"REST secret file": func(t *testing.T, id string) {
			rest(t, http.MethodPut, service(id)+"/secret-files/saved.txt", `{"content":"only"}`, http.StatusOK)
		},
		"environment save only": func(t *testing.T, id string) {
			rest(t, http.MethodPatch, service(id)+"/environment", `{"saveMode":"save_only","envVars":[{"key":"SAVED","value":"later"}]}`, http.StatusOK)
		},
		"PATCH of the stored values": func(t *testing.T, id string) {
			rest(t, http.MethodPatch, service(id), `{"name":"web","autoDeploy":"no","serviceDetails":{"plan":"starter","healthCheckPath":""}}`, http.StatusOK)
		},
		"update_service of the stored values": func(t *testing.T, id string) {
			callTool[map[string]any](t, session, "update_service", map[string]any{"serviceId": id, "displayName": "web", "autoDeploy": false, "plan": "starter"})
		},
		"GraphQL setters of the stored values": func(t *testing.T, id string) {
			gql(t, h, fmt.Sprintf(`mutation($id:String=%q){setDisplayName(id:$id,displayName:"web"){id} setAutoDeploy(id:$id,enabled:false){id} updateServicePlan(id:$id,plan:"starter"){id} scaleService(id:$id,numInstances:1){id}}`, id))
		},
	} {
		t.Run(name, func(t *testing.T) {
			age(t, "web")
			had, start := len(deploysOf(t, "web")), time.Now()
			write(t, rows["web"])
			if got := deploysOf(t, "web"); len(got) != had {
				t.Fatalf("deploys after = %+v, want none opened", got)
			}
			if got := updatedAt(t, "web"); got != july {
				t.Errorf("updatedAt = %q, want it unchanged at %q", got, july)
			}
			if got := updatedAfter(t, start.Add(-time.Second)); slices.Contains(got, "web") {
				t.Errorf("updatedAfter lists %v, though nothing deployed or changed web", got)
			}
		})
	}
}

// w34-routine/595: lastDeployedAt is when a deploy last went live, which the
// dashboard's Updated column shows as Render's does. A deploy that is still
// running or that failed, and a rename, leave it; a service none of whose
// deploys went live has none.
func TestPGLastDeployedAtIsWhenADeployLastWentLive(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "last-deployed-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, owner.ID)
		_ = st.DeleteTenant(context.Background(), owner.ID)
	})
	rows := map[string]store.App{}
	var objects []client.Object
	for _, name := range []string{"web", "fresh"} {
		row, err := st.CreateApp(ctx, store.App{TenantID: owner.ID, Name: name, Type: appv1alpha1.TypeWebService,
			Image: "nginx:1", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		rows[name] = row
		a, _, _ := metadataResources(owner.ID)
		a.Name = store.CRName(owner.ID, name)
		a.Labels[store.LabelManagedBy], a.Labels[store.LabelAppID], a.Labels[core.LabelServiceName] = store.ManagedByValue, row.ID, name
		a.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter", Replicas: 1, Port: 80}
		objects = append(objects, a)
	}
	base := serverBase(t, st)
	base.Client = fakeClient(objects...)
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	srv := NewServer(base, Deps{WorkspaceStore: st, Store: st, DeployStore: st, EnvGroupsStore: st, Secrets: newMemSecretStore()})
	srv.HydraAdminURL = fakeHydraURL(t)
	h := buildHandler(t, srv)

	// read is what the dashboard's list reads of a service.
	read := func(t *testing.T, name string) (lastDeployedAt, updatedAt any) {
		t.Helper()
		for _, row := range gql(t, h, fmt.Sprintf(`{services(ownerId:%q){id updatedAt lastDeployedAt}}`, owner.ID))["services"].([]any) {
			if service := row.(map[string]any); service["id"] == rows[name].ID {
				return service["lastDeployedAt"], service["updatedAt"]
			}
		}
		t.Fatalf("services does not list %s", name)
		return nil, nil
	}
	end := func(t *testing.T, id, status string) {
		t.Helper()
		if ok, err := st.TransitionDeploy(ctx, id, status, store.RanImage{}, "", "", "", nil); err != nil || !ok {
			t.Fatalf("end %s %s = %v, %v", id, status, ok, err)
		}
	}
	wentLive := func(t *testing.T, id string) string {
		t.Helper()
		d, err := st.GetDeploy(ctx, rows["web"].ID, id)
		if err != nil || d.FinishedAt == nil {
			t.Fatalf("deploy %s = %+v, %v; want it ended", id, d, err)
		}
		return d.FinishedAt.UTC().Format(time.RFC3339Nano)
	}
	expect := func(t *testing.T, when, name string, want any) {
		t.Helper()
		if got, _ := read(t, name); got != want {
			t.Errorf("%s: %s lastDeployedAt = %v, want %v", when, name, got, want)
		}
	}
	deploy := func(t *testing.T, generation int64) string {
		t.Helper()
		d, err := st.CreateDeploy(ctx, rows["web"].ID, store.TriggerAPI, "", generation, store.CommitInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		return d.ID
	}

	expect(t, "first deploy running", "web", nil)
	first := rows["web"].FirstDeployID
	end(t, first, store.DeployLive)
	end(t, rows["fresh"].FirstDeployID, store.DeployUpdateFailed)
	expect(t, "first deploy live", "web", wentLive(t, first))
	expect(t, "first deploy failed", "fresh", nil)

	second := deploy(t, 2)
	expect(t, "second deploy running", "web", wentLive(t, first))
	end(t, second, store.DeployLive) // deactivates the first
	expect(t, "second deploy live", "web", wentLive(t, second))
	end(t, deploy(t, 3), store.DeployUpdateFailed)
	expect(t, "third deploy failed", "web", wentLive(t, second))

	_, before := read(t, "web")
	gql(t, h, fmt.Sprintf(`mutation{setDisplayName(id:%q,displayName:"storefront"){id}}`, rows["web"].ID))
	if _, after := read(t, "web"); after == before {
		t.Errorf("a rename left updatedAt at %v", before)
	}
	expect(t, "renamed", "web", wentLive(t, second))
}
