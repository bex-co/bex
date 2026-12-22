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

package envgroups

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// enforcedService is recordedService in a workspace under billing
// enforcement: its tracker's gate refuses every write that would roll, as the
// composition root's (server.go) refuses one in such a workspace.
func enforcedService(rec *recordingDeploys, apps ...*appv1alpha1.App) *Service {
	svc := recordedService(rec, apps...)
	svc.Rollout = &rollout.Tracker{Store: rec, RequireBillingMutation: func(context.Context, string) error {
		return core.NewBillingEnforcedError()
	}}
	return svc
}

// w22/m1211 (w34-routine/357): in a workspace under billing enforcement a link
// or unlink that would deploy stands and waits for the next deploy, as a
// suspended service's does (w4/m234): no row, no release. GraphQL answers the
// refusal beside the change, as it answers a refused rebuild (w4/777); REST
// and MCP answer BILLING_ENFORCED; a create names the service pending; a
// group delete still detaches.
func TestALinkUnderBillingEnforcementStandsAndWaits(t *testing.T) {
	rec := &recordingDeploys{}
	svc := enforcedService(rec, managedApp("web"))
	started := rebuilds(svc)
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	answer := func(t *testing.T, field string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: *envGroupSchema(t, svc), Context: testCtx(),
			RequestString: `mutation { answered: ` + field + ` { deployId rolloutError } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s failed with %v, want the change answered", field, res.Errors)
		}
		return res.Data.(map[string]any)["answered"].(map[string]any)
	}
	nothingStarted := func(t *testing.T) {
		t.Helper()
		if len(rec.rows) != 0 || len(*started) != 0 {
			t.Fatalf("rows %+v, builds %v; want nothing started", rec.rows, *started)
		}
		if a := getApp(t, svc.Client, "web"); a.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "" {
			t.Fatalf("a held change was stamped as a release: %v", a.Annotations)
		}
	}

	got := answer(t, `linkEnvGroup(id: "`+group.ID+`", serviceId: "web", deployMode: DEPLOY_ONLY)`)
	if got["rolloutError"] != core.BillingEnforcedMessage || got["deployId"] != nil {
		t.Fatalf("a link under enforcement answered %v, want rolloutError %q and no deploy", got, core.BillingEnforcedMessage)
	}
	// Held as a suspended service's write is: saved, and pending for the next
	// deploy, while the operator keeps the active release serving.
	if a := getApp(t, svc.Client, "web"); !mountsGroup(a, group.ID) || a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" {
		t.Fatalf("the held link is not saved pending the next deploy: annotations %v", a.Annotations)
	}
	nothingStarted(t)

	if _, err := svc.UnlinkService(testCtx(), group.ID, "web", DeployModeDeployOnly); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("a REST/MCP unlink under enforcement = %v, want BILLING_ENFORCED", err)
	}
	if mountsGroup(getApp(t, svc.Client, "web"), group.ID) {
		t.Fatal("the refused deploy undid the unlink")
	}
	nothingStarted(t)

	// "Link only" is not refused: it deploys nothing.
	if _, err := svc.LinkService(testCtx(), group.ID, "web", DeployModeNoDeploy); err != nil {
		t.Fatalf("a link-only link under enforcement = %v", err)
	}
	nothingStarted(t)

	// A create names the held service pending.
	created, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "created", ServiceIDs: []string{"web"}})
	if err != nil || !slices.Equal(created.PendingServiceIDs, []string{"srv-web"}) {
		t.Fatalf("create = %+v, %v; want the held service pending", created.PendingServiceIDs, err)
	}
	nothingStarted(t)

	// A group delete detaches every service, enforced or not.
	if rec := serveREST(svc, http.MethodDelete, "/v1/env-groups/"+created.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE under enforcement = %d %s", rec.Code, rec.Body)
	}
	if mountsGroup(getApp(t, svc.Client, "web"), created.ID) {
		t.Fatal("the deleted group is still mounted")
	}
	nothingStarted(t)
}

// A group save that would deploy a service in a workspace under billing
// enforcement saves, and reports that service failed with the refusal as
// rolloutError, as it reports a refused rebuild (w4/777).
func TestAGroupSaveUnderBillingEnforcementSavesAndSaysWhy(t *testing.T) {
	rec := &recordingDeploys{}
	svc := enforcedService(rec, trackedRepoApp("web", true))
	started := rebuilds(svc)
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkService(testCtx(), group.ID, "web", DeployModeNoDeploy); err != nil {
		t.Fatal(err)
	}
	result, err := svc.PatchEnvironment(testCtx(), group.ID, EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "v2", ValueSet: true}}, SaveMode: SaveModeDeploy,
	})
	if err != nil {
		t.Fatalf("group save: %v", err)
	}
	if result.RolledOut || result.RolloutError != core.BillingEnforcedMessage || len(result.FailedServiceIDs) != 1 {
		t.Fatalf("result %+v, want the service failed with rolloutError %q", result, core.BillingEnforcedMessage)
	}
	if !slices.Contains(result.EnvVarKeys, "MESSAGE") || len(rec.rows) != 0 || len(*started) != 0 {
		t.Fatalf("keys %v, rows %d, builds %v; want the save to stand and nothing started", result.EnvVarKeys, len(rec.rows), *started)
	}
}
