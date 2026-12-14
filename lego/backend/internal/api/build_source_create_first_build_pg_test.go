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
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type fixedCommitResolver struct {
	commit store.CommitInfo
}

func (f fixedCommitResolver) ResolveCommit(context.Context, string, string, string) (store.CommitInfo, bool, error) {
	return f.commit, true, nil
}

// generationFakeClient mirrors Kubernetes API server generation semantics for
// Apps: Create starts at generation 1, and a Patch that modifies spec bumps
// generation by 1, while preserving rendertest.StampOnCreate metadata.
func generationFakeClient(objs ...client.Object) client.Client {
	return fake.NewClientBuilder().
		WithScheme(testScheme()).
		WithObjects(rendertest.Stamped(objs...)...).
		WithReturnManagedFields().
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if a, ok := obj.(*appv1alpha1.App); ok && a.Generation == 0 {
					a.Generation = 1
				}
				return rendertest.StampOnCreate.Create(ctx, c, obj, opts...)
			},
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				app, isApp := obj.(*appv1alpha1.App)
				if !isApp {
					return c.Patch(ctx, obj, patch, opts...)
				}
				var before appv1alpha1.App
				if err := c.Get(ctx, client.ObjectKeyFromObject(app), &before); err != nil {
					return err
				}
				if err := c.Patch(ctx, obj, patch, opts...); err != nil {
					return err
				}
				if !equality.Semantic.DeepEqual(before.Spec, app.Spec) {
					app.Generation = before.Generation + 1
					return c.Update(ctx, app)
				}
				return nil
			},
		}).
		Build()
}

// TestPGCreateServiceOnRunningFirstBuildCrossSurface pins w37/031 end to end
// against real PostgreSQL and the composed REST, GraphQL, and MCP surfaces:
//   - a service created on a build source whose first build is still running
//     (REST POST /v1/services, GraphQL createService, MCP create_web_service
//     and create_cron_job, with autoDeploy true or false) starts with its
//     create deploy awaiting that build;
//   - when the build succeeds, BuildSucceeded promotes the create deploy in
//     place (keeping the create's deployId and trigger=create) instead of
//     opening a second new_commit deploy that cancels the create deploy as
//     "Superseded by …";
//   - once the operator converges that release, REST/GraphQL/MCP deploy lists
//     each show exactly one live deploy (the create's) and zero canceled rows;
//   - an explicitly canceled create deploy is respected when the build succeeds.
func TestPGCreateServiceOnRunningFirstBuildCrossSurface(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "bds-first-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, owner.ID)
		_ = st.DeleteTenant(context.Background(), owner.ID)
	})

	const (
		commitSHA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		commitMsg  = "initial build source commit"
		builtImage = "zot.test/acme/bds-first@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	)

	cl := generationFakeClient()
	base := serverBase(t, st)
	base.Client = cl
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	srv := NewServer(base, Deps{
		WorkspaceStore: st,
		Store:          st,
		DeployStore:    st,
		EventFacts:     st,
		EventStore:     st,
	})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.Apps.Commits = fixedCommitResolver{commit: store.CommitInfo{Hash: commitSHA, Message: commitMsg}}
	handler := buildHandler(t, srv)
	session := mcpSessionAs(t, srv, "client-1")

	// 1. Create a git build source; its first build starts running (open, no ActiveRevision/Image yet).
	createBDSRec := do(t, handler, http.MethodPost, "/v1/build-sources", testToken, fmt.Sprintf(
		`{"ownerId":%q,"name":"first-bds","git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"node","buildCommand":"npm ci"}}`,
		owner.ID,
	))
	if createBDSRec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/build-sources => %d: %s", createBDSRec.Code, createBDSRec.Body.String())
	}
	var createdBDS struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(createBDSRec.Body.Bytes(), &createdBDS); err != nil || createdBDS.ID == "" {
		t.Fatalf("decode build source: %v body=%s", err, createBDSRec.Body.String())
	}
	carrierDeploys, err := st.ListDeploys(ctx, createdBDS.ID, store.DeployFilter{Limit: 10})
	if err != nil || len(carrierDeploys) != 1 {
		t.Fatalf("carrier deploys = %+v, %v; want 1 open initial build", carrierDeploys, err)
	}
	firstCarrierDeploy := carrierDeploys[0]
	firstBuildID := deploys.BuildID(firstCarrierDeploy.ID)

	type createdSvc struct {
		label    string
		id       string
		deployID string
	}
	var created []createdSvc

	// 2a. REST create (web_service, autoDeploy=yes).
	restCreateRec := do(t, handler, http.MethodPost, "/v1/services", testToken, fmt.Sprintf(
		`{"ownerId":%q,"name":"svc-rest","type":"web_service","autoDeploy":"yes","serviceDetails":{"plan":"free","buildSourceId":%q,"envSpecificDetails":{"startCommand":"node web.js"}}}`,
		owner.ID, createdBDS.ID,
	))
	if restCreateRec.Code != http.StatusCreated {
		t.Fatalf("REST POST /v1/services => %d: %s", restCreateRec.Code, restCreateRec.Body.String())
	}
	var restCreated struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
		DeployID string `json:"deployId"`
	}
	if err := json.Unmarshal(restCreateRec.Body.Bytes(), &restCreated); err != nil || restCreated.Service.ID == "" || restCreated.DeployID == "" {
		t.Fatalf("decode REST create: %v body=%s", err, restCreateRec.Body.String())
	}
	created = append(created, createdSvc{label: "REST web", id: restCreated.Service.ID, deployID: restCreated.DeployID})

	// 2b. GraphQL createService (web_service, autoDeploy=false to prove first-build create ships even with autoDeploy off).
	gqlData := gql(t, handler, fmt.Sprintf(
		`mutation { createService(ownerId:%q, name:"svc-gql", type:"web_service", plan:"free", autoDeploy:false, buildSourceId:%q, startCommand:"node gql.js") { id latestDeployId } }`,
		owner.ID, createdBDS.ID,
	))
	gqlCreated := gqlData["createService"].(map[string]any)
	gqlID, _ := gqlCreated["id"].(string)
	gqlDeployID, _ := gqlCreated["latestDeployId"].(string)
	if gqlID == "" || gqlDeployID == "" {
		t.Fatalf("GraphQL createService = %+v, want id and latestDeployId", gqlCreated)
	}
	created = append(created, createdSvc{label: "GraphQL web", id: gqlID, deployID: gqlDeployID})

	// 2c. MCP create_web_service.
	mcpWeb := callTool[struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
		DeployID string `json:"deployId"`
	}](t, session, "create_web_service", map[string]any{
		"name":          "svc-mcp-web",
		"plan":          "free",
		"buildSourceId": createdBDS.ID,
		"startCommand":  "node mcp.js",
	})
	if mcpWeb.Service.ID == "" || mcpWeb.DeployID == "" {
		t.Fatalf("MCP create_web_service = %+v, want service.id and deployId", mcpWeb)
	}
	created = append(created, createdSvc{label: "MCP web", id: mcpWeb.Service.ID, deployID: mcpWeb.DeployID})

	// 2d. MCP create_cron_job.
	mcpCron := callTool[struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
		DeployID string `json:"deployId"`
	}](t, session, "create_cron_job", map[string]any{
		"name":          "svc-mcp-cron",
		"plan":          "starter",
		"schedule":      "0 * * * *",
		"buildSourceId": createdBDS.ID,
		"startCommand":  "node cron.js",
	})
	if mcpCron.Service.ID == "" || mcpCron.DeployID == "" {
		t.Fatalf("MCP create_cron_job = %+v, want service.id and deployId", mcpCron)
	}
	created = append(created, createdSvc{label: "MCP cron", id: mcpCron.Service.ID, deployID: mcpCron.DeployID})

	// 2e. Control: a service whose create deploy is explicitly canceled while
	// the first build is still running must stay canceled with no second deploy.
	canceledCreateRec := do(t, handler, http.MethodPost, "/v1/services", testToken, fmt.Sprintf(
		`{"ownerId":%q,"name":"svc-canceled","type":"web_service","autoDeploy":"yes","serviceDetails":{"plan":"free","buildSourceId":%q,"envSpecificDetails":{"startCommand":"node cancel.js"}}}`,
		owner.ID, createdBDS.ID,
	))
	if canceledCreateRec.Code != http.StatusCreated {
		t.Fatalf("REST create canceled control => %d: %s", canceledCreateRec.Code, canceledCreateRec.Body.String())
	}
	var canceledCreated struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
		DeployID string `json:"deployId"`
	}
	if err := json.Unmarshal(canceledCreateRec.Body.Bytes(), &canceledCreated); err != nil {
		t.Fatal(err)
	}
	cancelRec := do(t, handler, http.MethodPost, "/v1/services/"+canceledCreated.Service.ID+"/deploys/"+canceledCreated.DeployID+"/cancel", testToken, "")
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel awaiting create deploy => %d: %s", cancelRec.Code, cancelRec.Body.String())
	}

	// Verify each active created service is waiting on the first build before it succeeds.
	for _, s := range created {
		d, err := st.GetDeploy(ctx, s.id, s.deployID)
		if err != nil {
			t.Fatalf("%s GetDeploy: %v", s.label, err)
		}
		if !d.AwaitingBuild || d.Status != store.DeployCreated || d.Trigger != store.TriggerCreate || d.BuildID != firstBuildID || d.Commit != commitSHA {
			t.Fatalf("%s initial deploy = %+v, want awaiting_build create deploy on %s at %s", s.label, d, firstBuildID, commitSHA)
		}
	}

	// 3. Complete the build source's first build and run BuildSucceeded.
	var carrierList appv1alpha1.AppList
	if err := cl.List(ctx, &carrierList, client.MatchingLabels{core.LabelAppID: createdBDS.ID}); err != nil || len(carrierList.Items) != 1 {
		t.Fatalf("list carrier CR for %s = %d, %v; want 1", createdBDS.ID, len(carrierList.Items), err)
	}
	carrierCR := carrierList.Items[0]
	carrierCR.Status.Image = builtImage
	carrierCR.Status.ActiveRevision = "rev-1"
	carrierCR.Status.Phase = appv1alpha1.PhaseRunning
	carrierCR.Status.ReleaseGeneration = 1
	carrierCR.Status.ObservedGeneration = 1
	meta.SetStatusCondition(&carrierCR.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Built", ObservedGeneration: 1,
	})
	if err := cl.Update(ctx, &carrierCR); err != nil {
		t.Fatalf("update carrier CR status: %v", err)
	}
	if ok, err := st.TransitionDeploy(ctx, firstCarrierDeploy.ID, store.DeployLive, store.RanImage{Ref: builtImage}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("transition carrier build live: ok=%v err=%v", ok, err)
	}
	if err := srv.Deploys.BuildSucceeded(ctx, store.BuiltSource{
		TenantID:         owner.ID,
		CarrierID:        createdBDS.ID,
		DeployID:         firstCarrierDeploy.ID,
		BuildDeployScope: firstCarrierDeploy.BuildDeployScope,
		Commit:           firstCarrierDeploy.CommitInfo(),
		Namespace:        carrierCR.Namespace,
		Carrier:          carrierCR.Name,
		Image:            builtImage,
	}); err != nil {
		t.Fatalf("BuildSucceeded: %v", err)
	}

	// 4. Simulate the operator converging each service's promoted release and
	// run the reconciler so every promoted deploy reaches live.
	findServiceCR := func(appID string) *appv1alpha1.App {
		t.Helper()
		var list appv1alpha1.AppList
		if err := cl.List(ctx, &list, client.MatchingLabels{core.LabelAppID: appID}); err != nil {
			t.Fatalf("list CR for %s: %v", appID, err)
		}
		items := core.ServiceApps(list.Items)
		if len(items) != 1 {
			t.Fatalf("CRs for %s = %d, want 1", appID, len(items))
		}
		return &items[0]
	}
	for _, s := range created {
		cr := findServiceCR(s.id)
		if cr.Spec.BuildSource == nil || cr.Spec.BuildSource.Image != builtImage {
			t.Fatalf("%s CR spec.buildSource = %+v, want %s", s.label, cr.Spec.BuildSource, builtImage)
		}
		cr.Status.Image = builtImage
		cr.Status.ActiveRevision = fmt.Sprintf("rev-%d", cr.Generation)
		cr.Status.Phase = appv1alpha1.PhaseRunning
		cr.Status.ReleaseGeneration = cr.Generation
		cr.Status.ObservedGeneration = cr.Generation
		meta.SetStatusCondition(&cr.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Running", ObservedGeneration: cr.Generation,
		})
		if err := cl.Update(ctx, cr); err != nil {
			t.Fatalf("%s update CR status: %v", s.label, err)
		}
	}
	rec := &store.Reconciler{
		Store:                st,
		Client:               cl,
		BuildFanout:          srv.Deploys,
		DeployGateTimeout:    time.Hour,
		BuildGateTimeout:     time.Hour,
		PreDeployGateTimeout: time.Hour,
	}
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("ReconcileOnce: %v", err)
	}

	// 5. Verify on REST, GraphQL, and MCP that every created service has
	// exactly one deploy: the create's own deploy, live, with zero canceled rows.
	for _, s := range created {
		// REST list deploys.
		restListRec := do(t, handler, http.MethodGet, "/v1/services/"+s.id+"/deploys", testToken, "")
		if restListRec.Code != http.StatusOK {
			t.Fatalf("%s REST list deploys => %d: %s", s.label, restListRec.Code, restListRec.Body.String())
		}
		var restDeploys []struct {
			Deploy struct {
				ID      string `json:"id"`
				Status  string `json:"status"`
				Trigger string `json:"trigger"`
				BuildID string `json:"buildId"`
			} `json:"deploy"`
		}
		if err := json.Unmarshal(restListRec.Body.Bytes(), &restDeploys); err != nil {
			t.Fatalf("%s decode REST deploys: %v", s.label, err)
		}
		if len(restDeploys) != 1 {
			t.Fatalf("%s REST deploys = %+v (count %d), want exactly 1 deploy (%s)", s.label, restDeploys, len(restDeploys), s.deployID)
		}
		rd := restDeploys[0].Deploy
		if rd.ID != s.deployID || rd.Status != store.DeployLive || rd.Trigger != "other" || rd.BuildID != firstBuildID {
			t.Errorf("%s REST deploy = %+v, want id=%s status=live trigger=other buildId=%s", s.label, rd, s.deployID, firstBuildID)
		}

		// GraphQL deploys.
		gqlDeploys := gql(t, handler, fmt.Sprintf(`{ deploys(serviceId:%q) { id status trigger buildId } }`, s.id))["deploys"].([]any)
		if len(gqlDeploys) != 1 {
			t.Fatalf("%s GraphQL deploys = %+v, want 1", s.label, gqlDeploys)
		}
		gd := gqlDeploys[0].(map[string]any)
		if gd["id"] != s.deployID || gd["status"] != store.DeployLive || gd["buildId"] != firstBuildID {
			t.Errorf("%s GraphQL deploy = %+v, want id=%s status=live buildId=%s", s.label, gd, s.deployID, firstBuildID)
		}

		// MCP list_deploys (Render's array JSON followed by optional cursor line).
		mcpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_deploys",
			Arguments: map[string]any{"serviceId": s.id},
		})
		if err != nil || mcpRes.IsError {
			t.Fatalf("%s MCP list_deploys = %+v, %v", s.label, mcpRes, err)
		}
		rawMCP, _, _ := strings.Cut(mcpText(mcpRes), "\n")
		var mcpDeploys []struct {
			ID         string `json:"id"`
			Status     string `json:"status"`
			Trigger    string `json:"trigger"`
			BexTrigger string `json:"bexTrigger"`
			BuildID    string `json:"buildId"`
		}
		if err := json.Unmarshal([]byte(rawMCP), &mcpDeploys); err != nil {
			t.Fatalf("%s decode MCP list_deploys: %v (%s)", s.label, err, rawMCP)
		}
		if len(mcpDeploys) != 1 || mcpDeploys[0].ID != s.deployID || mcpDeploys[0].Status != store.DeployLive || mcpDeploys[0].Trigger != "other" || mcpDeploys[0].BuildID != firstBuildID {
			t.Errorf("%s MCP list_deploys = %+v, want single live deploy %s for %s", s.label, mcpDeploys, s.deployID, firstBuildID)
		}

		// Store check: trigger stays create and no canceled deploy exists.
		rows, err := st.ListDeploys(ctx, s.id, store.DeployFilter{Limit: 10})
		if err != nil || len(rows) != 1 || rows[0].ID != s.deployID || rows[0].Trigger != store.TriggerCreate || rows[0].Status != store.DeployLive {
			t.Errorf("%s store deploys = %+v, %v; want single live TriggerCreate row %s", s.label, rows, err, s.deployID)
		}

		// Service events check: deploy_started with firstBuild:true and deploy_ended with status:live, zero canceled events.
		evRec := do(t, handler, http.MethodGet, "/v1/services/"+s.id+"/events", testToken, "")
		if evRec.Code != http.StatusOK {
			t.Fatalf("%s GET events => %d: %s", s.label, evRec.Code, evRec.Body.String())
		}
		var evItems []struct {
			Event struct {
				Type    string         `json:"type"`
				Details map[string]any `json:"details"`
			} `json:"event"`
		}
		if err := json.Unmarshal(evRec.Body.Bytes(), &evItems); err != nil {
			t.Fatalf("%s decode events: %v", s.label, err)
		}
		var sawStarted, sawEndedLive bool
		for _, item := range evItems {
			switch item.Event.Type {
			case "deploy_started":
				trig, _ := item.Event.Details["trigger"].(map[string]any)
				if item.Event.Details["deployId"] != s.deployID || trig["firstBuild"] != true {
					t.Errorf("%s unexpected deploy_started event: %+v", s.label, item.Event)
				}
				sawStarted = true
			case "deploy_ended":
				if item.Event.Details["deployId"] != s.deployID || item.Event.Details["deployStatus"] != "succeeded" || item.Event.Details["buildId"] != firstBuildID {
					t.Errorf("%s unexpected deploy_ended event: %+v", s.label, item.Event)
				}
				sawEndedLive = true
			}
		}
		if !sawStarted || !sawEndedLive {
			t.Errorf("%s events missing deploy_started (%v) or live deploy_ended (%v): %+v", s.label, sawStarted, sawEndedLive, evItems)
		}
	}

	// Control: the canceled create deploy stayed the only deploy and remained canceled.
	canceledRows, err := st.ListDeploys(ctx, canceledCreated.Service.ID, store.DeployFilter{Limit: 10})
	if err != nil || len(canceledRows) != 1 || canceledRows[0].ID != canceledCreated.DeployID || canceledRows[0].Status != store.DeployCanceled {
		t.Fatalf("canceled control deploys = %+v, %v; want single canceled deploy %s", canceledRows, err, canceledCreated.DeployID)
	}
}
