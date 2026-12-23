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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m930: a deploy row records the plan its release runs, and Render's
// "Updated to a free compute plan" exactly when that plan is Free and the
// instances ran a paid one, on the paths apps opens a release on: a Git
// push and a Blueprint sync. A plan saved for the next deploy (w6/m609) is
// applied by whichever deploy comes next.

func TestAGitPushAppliesTheSavedPlanAndRecordsAMoveOntoFree(t *testing.T) {
	const secret, repo = "s3cr3t", "https://github.com/x/app"
	for name, tc := range map[string]struct {
		running string
		move    bool
	}{
		"Starter running, Free saved":              {"starter", true},
		"Free running, Free saved after a Starter": {"free", false},
	} {
		t.Run(name, func(t *testing.T) {
			app := autoDeployApp("api", repo)
			app.Spec.Tier, app.Spec.Type, app.Status.ServedTier = "free", appv1alpha1.TypeWebService, tc.running
			app.Labels = map[string]string{core.LabelAppID: "srv-x1", store.LabelManagedBy: store.ManagedByValue}
			st := &recordingStore{}
			svc, _ := newService(st, app)
			h := &GitWebhook{Svc: svc, Secret: secret}
			if rec := postPush(t, h, secret, "push", pushBody(t, repo, "refs/heads/main")); rec.Code != http.StatusOK {
				t.Fatalf("push => %d: %s", rec.Code, rec.Body)
			}
			if len(st.deployCalls) != 1 {
				t.Fatalf("deploy rows = %+v, want one", st.deployCalls)
			}
			if d := st.deployCalls[0]; d.Plan != "free" || d.FreePlanTransition != tc.move {
				t.Fatalf("push deploy plan %q, move onto Free %v; want free, %v", d.Plan, d.FreePlanTransition, tc.move)
			}
		})
	}
}

func TestABlueprintSyncOntoFreeRecordsTheMove(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
	svc.DomainTraffic = allowDomainTraffic{}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: planManifest("standard")}); err != nil {
		t.Fatalf("create: %v", err)
	}
	// The operator ran the Standard release.
	app := getTenantApp(t, cl, "tea-a", "web")
	app.Status.ServedTier = "standard"
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	rec.deployCalls = nil
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: planManifest("free")}); err != nil {
		t.Fatalf("sync onto free: %v", err)
	}
	if n := len(rec.deployCalls); n == 0 {
		t.Fatal("the sync opened no deploy")
	}
	if d := rec.deployCalls[len(rec.deployCalls)-1]; d.Plan != "free" || !d.FreePlanTransition {
		t.Fatalf("sync deploy plan %q, move onto Free %v; want free, true", d.Plan, d.FreePlanTransition)
	}
}

// w27/007: a sync that gives a service another registry credential records that
// one as what its deploy pulls with, although the row is written before the
// credential's pull Secret is.
func TestABlueprintSyncRecordsTheCredentialItsDeployPullsWith(t *testing.T) {
	rec := &recordingStore{}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
	svc.DomainTraffic = allowDomainTraffic{}
	svc.RegistryCreds = &fakePullSecrets{name: "web-registry-pull", ok: true, credentialIDsByName: map[string]string{"first": "rgc-first", "second": "rgc-second"}}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})
	manifest := func(credential string) string {
		return ownershipManifest + "    registryCredential: {fromRegistryCreds: {name: " + credential + "}}\n"
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest("first")}); err != nil {
		t.Fatalf("create: %v", err)
	}
	rec.credentials = nil
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest("second")}); err != nil {
		t.Fatalf("sync onto another credential: %v", err)
	}
	if !slices.Equal(rec.credentials, []string{"rgc-second"}) {
		t.Fatalf("credentials recorded = %q, want the sync's", rec.credentials)
	}
}
