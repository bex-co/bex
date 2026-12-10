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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestARestartOfAServiceItsFreePlanHoldsIsRefusedOnEverySurface (w5/m929): a
// Free web service held for spent Free hours or high egress, with a Starter
// plan saved for its next deploy, comes back only through that deploy, as
// Render restores it only "by moving it to any paid compute plan"
// (render.com/docs/free). A restart runs the Free release again and lifts
// nothing, so REST, GraphQL and MCP refuse it 409 naming the deploy, open no
// deploy and leave the App as it was; serverActions reads Restart suspended
// while deployActions keeps Deploy, the way back, open.
func TestARestartOfAServiceItsFreePlanHoldsIsRefusedOnEverySurface(t *testing.T) {
	for name, hold := range map[string]string{
		"spent Free hours": core.AnnotFreeHoursSuspended,
		"high egress":      core.AnnotHighEgressSuspended,
	} {
		t.Run(name, func(t *testing.T) {
			serviceID := ids.New(ids.Service)
			a := sampleApp("web")
			a.Labels = map[string]string{core.LabelTenant: "tea-cli", core.LabelAppID: serviceID}
			a.Annotations = map[string]string{hold: "2026-12"}
			a.Spec.Type = appv1alpha1.TypeWebService
			a.Spec.Tier = "starter"
			a.Spec.Suspended = true
			a.Status.ServedTier = "free"
			cl := fakeClient(a)
			deploys := &conformDeployStore{byApp: map[string][]store.Deploy{
				serviceID: {{ID: "dep-live", AppID: serviceID, Status: store.DeployLive, Image: "web:v1", Generation: 1}},
			}}
			base := &core.Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli", "dana": "tea-cli"}}
			h, srv := serverWith(t, base, Deps{DeployStore: deploys})
			before := getAppHold(t, cl)

			const why = "is suspended; deploy it to apply its saved starter plan and run it again"
			if res := do(t, h, http.MethodPost, "/v1/services/"+serviceID+"/restart", testToken, ""); res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), why) {
				t.Fatalf("REST restart = %d %s, want 409 naming the deploy", res.Code, res.Body)
			}
			_, errs, body := rawGraphQL(t, h, fmt.Sprintf(`mutation { restartServer(serviceId: %q) { id } }`, serviceID))
			if len(errs) != 1 || !strings.Contains(body, why) {
				t.Fatalf("GraphQL restartServer = %s, want one error naming the deploy", body)
			}
			res := mcpCall(t, srv, core.Identity{Subject: "dana", Method: "session"}, "restart_service", map[string]any{"serviceId": serviceID})
			if !res.IsError || !strings.Contains(mcpText(res), why) {
				t.Fatalf("MCP restart_service = %s, want a tool error naming the deploy", mcpText(res))
			}
			if after := getAppHold(t, cl); after.ResourceVersion != before.ResourceVersion || !after.Spec.Suspended || after.Annotations[hold] == "" {
				t.Fatalf("a refused restart changed the App: suspended %v annotations %v", after.Spec.Suspended, after.Annotations)
			}
			if rows := deploys.byApp[serviceID]; len(rows) != 1 {
				t.Fatalf("a refused restart opened a deploy: %+v", rows)
			}

			actions := gql(t, h, fmt.Sprintf(`{ serverActions(id: %q) { action precondition } deployActions(serviceId: %q) { action outcome precondition } }`, serviceID, serviceID))
			if got := actionField(actions["serverActions"], core.ActionRestart, "precondition"); got != core.PrecondSuspended {
				t.Errorf("serverActions restart precondition = %v, want %s", got, core.PrecondSuspended)
			}
			if got := actionField(actions["deployActions"], core.ActionDeploy, "precondition"); got != nil {
				t.Errorf("deployActions deploy precondition = %v, want none: the deploy applies the saved plan", got)
			}
		})
	}
}

func getAppHold(t *testing.T, cl client.Client) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
		t.Fatal(err)
	}
	return &a
}

// actionField is field of the row for action in a GraphQL action projection.
func actionField(rows any, action, field string) any {
	list, _ := rows.([]any)
	for _, row := range list {
		if m, _ := row.(map[string]any); m["action"] == action {
			return m[field]
		}
	}
	return fmt.Sprintf("no %s row", action)
}
