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
	"net/url"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// commitHistory resolves a build source's branch head and one older commit,
// as GitHub answers the branch name or a SHA.
type commitHistory map[string]store.CommitInfo

func (h commitHistory) ResolveCommit(_ context.Context, _, _, ref string) (store.CommitInfo, bool, error) {
	c, ok := h[ref]
	if !ok {
		return store.CommitInfo{}, false, store.ErrCommitNotFound
	}
	return c, true, nil
}

// w41/m2: Render's trigger-build-source-build commitId, sent over REST through
// the request validator, builds that commit, and a commit behind the branch
// head turns auto-deploy off on the service it deploys. The switch-off reads
// as Render's auto_deploy_disabled {reason: manual_deploy, fromTrigger} on
// REST, GraphQL and MCP's event reads (and, from the same apps.SetAutoDeploy
// row, the webhook worker's); a build of the head changes nothing.
func TestPGBuildSourceCommitBuildTurnsAutoDeployOffOnEveryEventRead(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "bds-commit-"+uniqueRunSuffix(), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, owner.ID)
		_ = st.DeleteTenant(context.Background(), owner.ID)
	})

	const (
		repoURL  = "https://github.com/acme/monorepo"
		older    = "5cbf2d39423f0a1b2c3d4e5f60718293a4b5c6d7"
		head     = "aa449532ec7b0f1d2e3c4b5a69788796a5b4c3d2"
		oldImage = "zot.test/acme/bds@sha256:oldbuild"
	)
	carrierID := ids.New(ids.BuildSource)
	if _, err := st.CreateApp(ctx, store.App{
		ID: carrierID, DisplayName: "Mono", TenantID: owner.ID, Name: carrierID, Type: store.TypeBuildSource,
		Repo: repoURL, Branch: "main", Port: 8080, Replicas: 1, Tier: "free",
	}); err != nil {
		t.Fatalf("CreateApp carrier: %v", err)
	}
	carrier, _, _ := metadataResources(owner.ID)
	carrier.Name = store.CRName(owner.ID, carrierID)
	carrier.Labels[store.LabelManagedBy] = store.ManagedByValue
	carrier.Labels[store.LabelAppID] = carrierID
	carrier.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, DisplayName: "Mono", Repo: repoURL, Branch: "main", Runtime: "node", AutoDeploy: true}

	objects := []client.Object{carrier}
	svcIDs := map[string]string{}
	svcKeys := map[string]client.ObjectKey{}
	for _, name := range []string{"picked-api", "head-api"} {
		row, err := st.CreateApp(ctx, store.App{
			TenantID: owner.ID, Name: name, Type: appv1alpha1.TypeWebService, BuildSourceID: carrierID,
			BuildSourceImage: oldImage, Port: 8080, Replicas: 1, Tier: "starter",
		})
		if err != nil {
			t.Fatalf("CreateApp %s: %v", name, err)
		}
		svcIDs[name] = row.ID
		a, _, _ := metadataResources(owner.ID)
		a.Name = store.CRName(owner.ID, name)
		a.Labels[store.LabelManagedBy] = store.ManagedByValue
		a.Labels[store.LabelAppID] = row.ID
		a.Labels[core.LabelServiceName] = name
		a.Spec = appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, AutoDeploy: true,
			BuildSource: &appv1alpha1.BuildSourceLink{Name: carrier.Name, Image: oldImage},
		}
		svcKeys[name] = client.ObjectKeyFromObject(a)
		objects = append(objects, a)
	}

	base := serverBase(t, st)
	base.Client = fakeClient(objects...)
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	base.Audit = st
	srv := NewServer(base, Deps{WorkspaceStore: st, Store: st, DeployStore: st, EventStore: st, EventFacts: st})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.Deploys.Commits = commitHistory{
		"main":    {Hash: head, Message: "feat: the branch head"},
		"aa44953": {Hash: head, Message: "feat: the branch head"},
		"5cbf2d3": {Hash: older, Message: "fix: an older commit"},
		older:     {Hash: older, Message: "fix: an older commit"},
		head:      {Hash: head, Message: "feat: the branch head"},
	}
	h := buildHandler(t, srv)
	cs := mcpSessionAs(t, srv, "client-1")
	start := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)

	trigger := func(commitID, service string) {
		t.Helper()
		body := fmt.Sprintf(`{"commitId":%q,"deploy":{"serviceScope":"custom","serviceIds":[%q]}}`, commitID, svcIDs[service])
		rec := do(t, h, http.MethodPost, "/v1/build-sources/"+carrierID+"/builds", testToken, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("trigger %s for %s = %d %s", commitID, service, rec.Code, rec.Body.String())
		}
		var res struct {
			Deploys        []struct{ ServiceID string } `json:"deploys"`
			QueuedServices []struct{ ServiceID string } `json:"queuedServices"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if n := len(res.Deploys) + len(res.QueuedServices); n != 1 {
			t.Fatalf("trigger %s = %s, want one service receiving it", commitID, rec.Body.String())
		}
	}
	autoDeploy := func(service string) (bool, string) {
		t.Helper()
		var a appv1alpha1.App
		if err := base.Client.Get(ctx, svcKeys[service], &a); err != nil {
			t.Fatal(err)
		}
		return a.Spec.AutoDeploy, core.AutoDeployDisabledReason(&a)
	}

	trigger("5cbf2d3", "picked-api")
	trigger("aa44953", "head-api")
	if on, reason := autoDeploy("picked-api"); on || reason != core.AutoDeployReasonManualDeploy {
		t.Fatalf("picked-api after a build behind the head: autoDeploy %v reason %q, want off with manual_deploy", on, reason)
	}
	if on, _ := autoDeploy("head-api"); !on {
		t.Fatal("head-api after a build of the head: auto-deploy turned off")
	}
	if !carrierAutoBuild(t, base, carrier) {
		t.Fatal("the build source's own auto-build was turned off")
	}

	for service, want := range map[string]int{"picked-api": 1, "head-api": 0} {
		id := svcIDs[service]
		// REST GET /v1/services/{id}/events
		query := url.Values{"type": {events.TypeAutoDeployDisabled}, "startTime": {start}, "limit": {"100"}}
		rec := do(t, h, http.MethodGet, "/v1/services/"+id+"/events?"+query.Encode(), testToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("REST events %s = %d %s", service, rec.Code, rec.Body.String())
		}
		var page []restEvent
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if len(page) != want {
			t.Fatalf("REST events %s = %s, want %d auto_deploy_disabled", service, rec.Body.String(), want)
		}
		for _, item := range page {
			if item.Event.Details["reason"] != core.AutoDeployReasonManualDeploy || item.Event.Details["fromTrigger"] != core.AutoDeployTriggerCommit {
				t.Errorf("REST %s details = %v, want reason manual_deploy from commit", service, item.Event.Details)
			}
		}

		// GraphQL serviceEvents
		gqlList := gql(t, h, fmt.Sprintf(`{serviceEvents(serviceId:%q,type:%q,startTime:%q,limit:100){type details{autoDeployTrigger autoDeployDisabledReason}}}`,
			id, events.TypeAutoDeployDisabled, start))["serviceEvents"].([]any)
		if len(gqlList) != want {
			t.Fatalf("GraphQL serviceEvents %s = %v, want %d", service, gqlList, want)
		}
		for _, raw := range gqlList {
			details := raw.(map[string]any)["details"].(map[string]any)
			if details["autoDeployDisabledReason"] != core.AutoDeployReasonManualDeploy || details["autoDeployTrigger"] != core.AutoDeployTriggerCommit {
				t.Errorf("GraphQL %s details = %v, want manual_deploy from commit", service, details)
			}
		}

		// MCP list_events
		mcpPage, _ := callRenderEvents(t, cs, map[string]any{
			"serviceId": id, "eventTypes": []string{events.TypeAutoDeployDisabled}, "startTime": start, "limit": 100,
		})
		if len(mcpPage) != want {
			t.Fatalf("MCP list_events %s = %+v, want %d", service, mcpPage, want)
		}
		for _, ev := range mcpPage {
			if ev.Details["reason"] != core.AutoDeployReasonManualDeploy || ev.Details["fromTrigger"] != core.AutoDeployTriggerCommit {
				t.Errorf("MCP %s details = %v, want reason manual_deploy from commit", service, ev.Details)
			}
		}
	}
}

func carrierAutoBuild(t *testing.T, base *core.Base, carrier *appv1alpha1.App) bool {
	t.Helper()
	var a appv1alpha1.App
	if err := base.Client.Get(context.Background(), client.ObjectKeyFromObject(carrier), &a); err != nil {
		t.Fatal(err)
	}
	return a.Spec.AutoDeploy
}
