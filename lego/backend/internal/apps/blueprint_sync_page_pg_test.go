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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// commitMessages is a Git host that knows each commit's message.
type commitMessages map[string]string

func (m commitMessages) ResolveCommit(_ context.Context, _, _, ref string) (store.CommitInfo, bool, error) {
	msg, ok := m[ref]
	return store.CommitInfo{Hash: ref, Message: msg}, ok, nil
}

const syncPageCommitMessage = "Serve the api from nginx"

// syncActionSummary is a stored sync's actions as "operation kind name"
// lines, in the order they were planned.
func syncActionSummary(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var actions []BlueprintPlanAction
	if err := json.Unmarshal(raw, &actions); err != nil {
		t.Fatalf("actions %s: %v", raw, err)
	}
	lines := make([]string, 0, len(actions))
	for _, a := range actions {
		lines = append(lines, fmt.Sprintf("%s %s %s", a.Operation, a.Kind, a.Name))
	}
	return strings.Join(lines, "; ")
}

// w3/m678 t002 on real Postgres: a first sync, a manual sync, an automatic
// sync and an approved plan each leave a row carrying the actions it planned
// and its commit's message, which the sync's page lists. A row recorded before
// syncs kept their actions still reads, with none.
func TestEverySyncPathRecordsItsActionsAndCommitMessagePG(t *testing.T) {
	svc, st, _, ctx, wsID := newRecreatePGService(t)
	svc.Commits = commitMessages{testCommitSHA: syncPageCommitMessage}
	repo := "https://github.com/acme/sync-record-" + wsID

	row := func(bp, sync string) store.PlannedBlueprintSync {
		t.Helper()
		p, err := st.BlueprintPlannedSync(ctx, ids.BlueprintStorageID(bp), ids.BlueprintSyncStorageID(sync))
		if err != nil {
			t.Fatalf("read sync %s: %v", sync, err)
		}
		return p
	}
	newest := func(bp string) store.BlueprintSync {
		t.Helper()
		runs, err := st.ListBlueprintSyncs(ctx, ids.BlueprintStorageID(bp), "", 1)
		if err != nil || len(runs) != 1 {
			t.Fatalf("syncs of %s = %+v, %v", bp, runs, err)
		}
		return runs[0]
	}
	recorded := func(step string, p store.PlannedBlueprintSync, state, actions string) {
		t.Helper()
		if p.State != state || p.CommitID != testCommitSHA || p.CommitMessage != syncPageCommitMessage {
			t.Errorf("%s: sync %s is %s at %s %q, want %s at %s %q", step, p.ID, p.State, p.CommitID, p.CommitMessage, state, testCommitSHA, syncPageCommitMessage)
		}
		if len(p.PlanActions) == 0 {
			t.Fatalf("%s: sync %s recorded no actions", step, p.ID)
		}
		if got := syncActionSummary(t, p.PlanActions); got != actions {
			t.Errorf("%s: actions = %q, want %q", step, got, actions)
		}
	}

	// The first sync of a one-step create.
	created, err := svc.CreateBlueprint(ctx, wsID, CreateBlueprintRequest{Repo: repo, Branch: "main"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	bp := created.ID
	first := newest(bp)
	recorded("first sync", row(bp, first.ID), store.BlueprintSyncStateSuccess, "create service api")
	if first.CommitMessage != syncPageCommitMessage {
		t.Errorf("the history lists the first sync with message %q", first.CommitMessage)
	}

	// A manual sync of a file that renamed the service: the new one is
	// created and the old one detached, and both are recorded.
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifestNaming("web")}
	if _, err := svc.SyncBlueprint(ctx, bp, wsID, "", "", nil); err != nil {
		t.Fatalf("manual sync: %v", err)
	}
	manual := newest(bp)
	recorded("manual sync", row(bp, manual.ID), store.BlueprintSyncStateSuccess, "create service web; detach service api")

	// An automatic sync, delivered by a push and run by the worker.
	svc.GitFetcher = fakeBlueprintFetcher{contents: strings.Replace(manifestNaming("web"), "nginx:1.27", "nginx:1.28", 1)}
	if _, err := st.EnqueueBlueprintAutoSyncIntent(ctx, store.BlueprintAutoSyncIntent{TenantID: wsID, BlueprintID: ids.BlueprintStorageID(bp),
		DeliveryDigest: "sync-record-" + wsID, CommitSHA: testCommitSHA, Path: CanonicalBlueprintFilename}); err != nil {
		t.Fatal(err)
	}
	claimed, err := st.ClaimBlueprintAutoSyncIntents(ctx, 50, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(claimed, func(c store.BlueprintAutoSyncIntent) bool { return c.TenantID == wsID })
	if i < 0 {
		t.Fatalf("claimed %+v, none for %s", claimed, wsID)
	}
	(&BlueprintAutoSyncWorker{Svc: svc}).process(ctx, claimed[i])
	auto := newest(bp)
	if auto.ID == manual.ID {
		t.Fatal("the automatic sync recorded no run")
	}
	recorded("automatic sync", row(bp, auto.ID), store.BlueprintSyncStateSuccess, "update service web")

	// A planned create, then its plan approved: the plan's row keeps the
	// actions and the message it was planned with.
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifestNaming("planned")}
	plan, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "planned", OwnerID: wsID, Source: RenderBlueprintSource{Repo: repo + "-planned"}})
	if err != nil || plan.PlanningOutcome != PlanningPlanned || plan.Sync == nil {
		t.Fatalf("planned create = %+v, %v", plan, err)
	}
	recorded("planned sync", row(plan.Blueprint.ID, plan.Sync.ID), store.BlueprintSyncStateCreated, "create service planned")
	approved, err := svc.ApproveBlueprint(ctx, plan.Blueprint.ID, wsID, plan.Sync.ID, nil)
	if err != nil || approved.ID != plan.Sync.ID {
		t.Fatalf("approve = %+v, %v", approved, err)
	}
	recorded("approved plan", row(plan.Blueprint.ID, approved.ID), store.BlueprintSyncStateSuccess, "create service planned")

	// A row from before syncs kept their actions still reads, with none.
	before := time.Now().Add(-time.Hour)
	old, err := st.InsertBlueprintSync(ctx, store.BlueprintSync{BlueprintID: ids.BlueprintStorageID(bp), CommitID: testCommitSHA,
		State: store.BlueprintSyncStateSuccess, StartedAt: before, CompletedAt: &before})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetBlueprintSync(ctx, bp, wsID, old.ID)
	if err != nil || detail.ActionsRecorded || len(detail.Actions) != 0 || detail.CommitMessage != "" {
		t.Fatalf("an old sync reads %+v, %v; want it with no actions recorded", detail, err)
	}
}

// w3/m678 t003 on real Postgres: GraphQL's blueprintSync reads one sync with
// its actions, a state for each, its located errors and the sync:false values
// approving it needs, authorized as blueprintSyncs is: another Blueprint's sync
// is not found, and another workspace's Blueprint is refused as its history
// is. blueprintSyncs lists the waiting plan on its first page, as Render's
// dashboard does, where REST and MCP still leave it out.
func TestBlueprintSyncReadOnEveryStatePG(t *testing.T) {
	svc, st, _, ctx, wsID := newRecreatePGService(t)
	svc.Commits = commitMessages{testCommitSHA: syncPageCommitMessage}
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.example"}
	schema := blueprintSchema(t, svc)
	repo := "https://github.com/acme/sync-read-" + wsID
	read := func(bp, sync string) (map[string]any, []string) {
		t.Helper()
		out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(`{ blueprintSync(id:%q, syncId:%q) {
			id commitId commitMessage state actionsRecorded dashboardUrl
			actions { operation kind name } actionStates { state }
			errors { severity message path line column } requiredManualEnvVars { serviceType serviceName key } } }`, bp, sync)})
		var codes []string
		for _, e := range out.Errors {
			code, _ := e.Extensions["code"].(string)
			codes = append(codes, code+": "+e.Message)
		}
		data, _ := out.Data.(map[string]any)
		got, _ := data["blueprintSync"].(map[string]any)
		return got, codes
	}

	withSecret := strings.Replace(recreateManifest, "url: docker.io/library/nginx:1.27", "url: docker.io/library/nginx:1.27\n    envVars:\n      - key: API_TOKEN\n        sync: false", 1)
	svc.GitFetcher = fakeBlueprintFetcher{contents: withSecret}
	plan, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "read", OwnerID: wsID, Source: RenderBlueprintSource{Repo: repo}})
	if err != nil || plan.Sync == nil {
		t.Fatalf("planned create = %+v, %v", plan, err)
	}
	bp, waiting := plan.Blueprint.ID, plan.Sync.ID

	got, errs := read(bp, waiting)
	if len(errs) > 0 {
		t.Fatalf("read the waiting plan: %v", errs)
	}
	want := fmt.Sprintf(`map[actionStates:[map[state:created]] actions:[map[kind:service name:api operation:create]] actionsRecorded:true commitId:%s commitMessage:%s dashboardUrl:https://dashboard.example/blueprint/%s/sync/%s errors:[] id:%s requiredManualEnvVars:[map[key:API_TOKEN serviceName:api serviceType:web]] state:created]`,
		testCommitSHA, syncPageCommitMessage, bp, waiting, waiting)
	if fmt.Sprint(got) != want {
		t.Fatalf("the waiting plan reads\n%v\nwant\n%s", got, want)
	}

	// Syncs on bex's GraphQL lists the waiting plan; REST and MCP do not.
	listed := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(`{ blueprintSyncs(id:%q) { id state commitMessage } }`, bp)})
	if fmt.Sprint(listed.Data) != fmt.Sprintf("map[blueprintSyncs:[map[commitMessage:%s id:%s state:created]]]", syncPageCommitMessage, waiting) || len(listed.Errors) > 0 {
		t.Fatalf("GraphQL blueprintSyncs = %v %v, want the waiting plan", listed.Data, listed.Errors)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/blueprints/"+bp+"/syncs?ownerId="+wsID, nil).WithContext(ctx))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("REST syncs = %d %s, want none", rec.Code, rec.Body)
	}
	session := blueprintMCPSession(t, svc, ctx)
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprint_syncs", Arguments: map[string]any{"id": bp}})
	if raw, _ := json.Marshal(res.StructuredContent); err != nil || res.IsError || !strings.Contains(string(raw), `"syncs":[]`) {
		t.Fatalf("MCP list_blueprint_syncs = %s, %v; want none", raw, err)
	}

	// Approved, it reads as a success; each action succeeded with it.
	token := "s3cret"
	if _, err := svc.ApproveBlueprint(ctx, bp, wsID, waiting, []ManualEnvVar{{ServiceType: "web", ServiceName: "api", Key: "API_TOKEN", Value: &token}}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	got, _ = read(bp, waiting)
	if got["state"] != store.BlueprintSyncStateSuccess || fmt.Sprint(got["actionStates"]) != "[map[state:success]]" || fmt.Sprint(got["requiredManualEnvVars"]) != "[]" {
		t.Fatalf("the approved plan reads %v", got)
	}

	// A plan of a broken file fails with its located notice.
	svc.GitFetcher = fakeBlueprintFetcher{contents: "services:\n  - type: web\n    name: api\n    runtime: rocket\n"}
	failed, err := svc.PlanBlueprint(ctx, bp, wsID)
	if err != nil || failed.PlanningOutcome != PlanningFailed || failed.Sync == nil {
		t.Fatalf("plan a broken file = %+v, %v", failed, err)
	}
	got, _ = read(bp, failed.Sync.ID)
	notices, _ := got["errors"].([]any)
	first, _ := slices.Concat(notices, []any{nil})[0].(map[string]any)
	if got["state"] != store.BlueprintSyncStateError || got["actionsRecorded"] != false || len(notices) == 0 ||
		first["severity"] != "error" || first["line"] == nil || first["message"] == "" || strings.HasPrefix(fmt.Sprint(first["message"]), "planning failed") {
		t.Fatalf("the failed plan reads %v, want its located notices", got)
	}

	// A sync of another Blueprint is not found from this one.
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifestNaming("other")}
	other, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "other", OwnerID: wsID, Source: RenderBlueprintSource{Repo: repo + "-other"}})
	if err != nil || other.Sync == nil {
		t.Fatalf("second planned create = %+v, %v", other, err)
	}
	if got, errs := read(bp, other.Sync.ID); got != nil || len(errs) != 1 || !strings.HasPrefix(errs[0], "NOT_FOUND") && !strings.Contains(errs[0], "not found") {
		t.Fatalf("another Blueprint's sync reads %v %v, want not found", got, errs)
	}

	// Another workspace's Blueprint answers as its history does.
	outsider, err := st.CreateWorkspace(ctx, "sync-read-outsider-"+wsID, store.PlanHobby, "sync-read-outsider-"+wsID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), outsider.ID) })
	svc.Workspace = fakeWorkspace{"recreate-owner": wsID, "sync-read-outsider": outsider.ID}
	stranger := core.WithIdentity(context.Background(), core.Identity{Subject: "sync-read-outsider", Method: "oauth2"})
	_, historyErr := svc.ListBlueprintSyncs(stranger, bp, "", "", 0)
	_, readErr := svc.GetBlueprintSync(stranger, bp, "", waiting)
	if historyErr == nil || readErr == nil || readErr.Error() != historyErr.Error() {
		t.Fatalf("a stranger's read = %v, the history's = %v; want the same refusal", readErr, historyErr)
	}
}

// w34-routine/245 on real Postgres: GraphQL blueprintSync reads a plan a
// re-plan replaced, and a plan left waiting 24 hours that the sweep has not
// deleted yet, as it reads a sync that never existed, as Render deletes both
// for approve; the newest plan opens with the values approving it needs.
func TestAReplacedOrExpiredPlanReadsAsGonePG(t *testing.T) {
	svc, _, _, ctx, wsID := newRecreatePGService(t)
	now := time.Now().UTC()
	svc.Base.Clock = func() time.Time { return now }
	schema := blueprintSchema(t, svc)
	read := func(bp, sync string) string {
		t.Helper()
		out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(
			`{ blueprintSync(id:%q, syncId:%q) { state requiredManualEnvVars { key } } }`, bp, sync)})
		if len(out.Errors) > 0 {
			return fmt.Sprintf("%v: %s", out.Errors[0].Extensions["code"], out.Errors[0].Message)
		}
		return fmt.Sprint(out.Data.(map[string]any)["blueprintSync"])
	}
	withSecret := strings.Replace(recreateManifest, "url: docker.io/library/nginx:1.27", "url: docker.io/library/nginx:1.27\n    envVars:\n      - key: API_TOKEN\n        sync: false", 1)
	svc.GitFetcher = fakeBlueprintFetcher{contents: withSecret}
	first, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "replaced", OwnerID: wsID, Source: RenderBlueprintSource{Repo: "https://github.com/acme/replaced-" + wsID}})
	if err != nil || first.Sync == nil {
		t.Fatalf("planned create = %+v, %v", first, err)
	}
	bp := first.Blueprint.ID
	second, err := svc.PlanBlueprint(ctx, bp, wsID)
	if err != nil || second.PlanningOutcome != PlanningPlanned || second.Sync.ID == first.Sync.ID {
		t.Fatalf("re-plan = %+v, %v; want a new plan", second, err)
	}
	gone := read(bp, ids.BlueprintSyncPublicID(ids.New(ids.BlueprintSync)))
	const waiting = "map[requiredManualEnvVars:[map[key:API_TOKEN]] state:created]"
	for sync, want := range map[string]string{first.Sync.ID: gone, second.Sync.ID: waiting} {
		if got := read(bp, sync); got != want {
			t.Errorf("sync %s reads %q, want %q", sync, got, want)
		}
	}
	now = now.Add(store.BlueprintPlanApprovalWindow)
	if got := read(bp, second.Sync.ID); got != gone {
		t.Errorf("the plan 24 hours on reads %q, want %q", got, gone)
	}
}

// w3/m678 t007: the planned and the approved sync's dashboardUrl on REST,
// GraphQL and MCP is that sync's page, Render's /blueprint/<id>/sync/<syncId>
// ("Link to this Sync in the Render Dashboard", the pinned CLI's
// SyncWithPlan; "Link to the sync in the Render Dashboard", its ApprovedSync).
func TestBlueprintSyncLinksOpenTheSyncOnEverySurfacePG(t *testing.T) {
	svc, _, _, ctx, wsID := newRecreatePGService(t)
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.example"}
	schema := blueprintSchema(t, svc)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	session := blueprintMCPSession(t, svc, ctx)
	repo := "https://github.com/acme/sync-links-" + wsID
	page := func(bp, sync string) string { return "https://dashboard.example/blueprint/" + bp + "/sync/" + sync }

	plan, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "links", OwnerID: wsID, Source: RenderBlueprintSource{Repo: repo}})
	if err != nil || plan.Sync == nil {
		t.Fatalf("planned create = %+v, %v", plan, err)
	}
	bp := plan.Blueprint.ID
	if plan.Sync.DashboardURL != page(bp, plan.Sync.ID) {
		t.Errorf("create's sync links %q", plan.Sync.DashboardURL)
	}
	type sync struct {
		ID           string `json:"id"`
		DashboardURL string `json:"dashboardUrl"`
	}
	check := func(surface string, got sync) {
		t.Helper()
		if !strings.HasPrefix(got.ID, "exe-") || got.DashboardURL != page(bp, got.ID) {
			t.Errorf("%s: sync %s links %q, want %q", surface, got.ID, got.DashboardURL, page(bp, got.ID))
		}
	}
	// Each replan must name a service no earlier plan named: a plan with no
	// changes has no sync to return or approve.
	replan := func(name string) {
		svc.GitFetcher = fakeBlueprintFetcher{contents: manifestNaming(name)}
	}

	// REST: plan, then approve.
	replan("rest")
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bp+"/syncs?ownerId="+wsID, nil).WithContext(ctx))
	var restPlan struct{ Sync sync }
	if err := json.Unmarshal(rec.Body.Bytes(), &restPlan); err != nil || rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("REST plan = %d %s", rec.Code, rec.Body)
	}
	check("REST plan", restPlan.Sync)
	rec = httptest.NewRecorder()
	approve := httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bp+"/approve?ownerId="+wsID, strings.NewReader(`{}`)).WithContext(ctx)
	approve.Header.Set("Content-Type", "application/json")
	validated(t, mux).ServeHTTP(rec, approve)
	var restApproved sync
	if err := json.Unmarshal(rec.Body.Bytes(), &restApproved); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST approve = %d %s", rec.Code, rec.Body)
	}
	check("REST approve", restApproved)

	// GraphQL: plan, then approve.
	replan("graphql")
	gql := func(query string, field string, path ...string) sync {
		t.Helper()
		out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(out.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", field, out.Errors)
		}
		v := out.Data.(map[string]any)[field]
		for _, p := range path {
			v = v.(map[string]any)[p]
		}
		raw, _ := json.Marshal(v)
		var got sync
		_ = json.Unmarshal(raw, &got)
		return got
	}
	check("GraphQL planBlueprintSync", gql(fmt.Sprintf(`mutation { planBlueprintSync(id:%q) { sync { id dashboardUrl } } }`, bp), "planBlueprintSync", "sync"))
	check("GraphQL approveBlueprint", gql(fmt.Sprintf(`mutation { approveBlueprint(id:%q) { id dashboardUrl } }`, bp), "approveBlueprint"))

	// MCP: plan_blueprint, then approve_blueprint.
	replan("mcp")
	call := func(name string) map[string]any {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: map[string]any{"blueprintId": bp}})
		if err != nil || res.IsError {
			t.Fatalf("MCP %s = %+v, %v", name, res, err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return out
	}
	asSync := func(v any) sync {
		raw, _ := json.Marshal(v)
		var got sync
		_ = json.Unmarshal(raw, &got)
		return got
	}
	check("MCP plan_blueprint", asSync(call("plan_blueprint")["sync"]))
	check("MCP approve_blueprint", asSync(call("approve_blueprint")))
}

// failAppCreateClient fails Create for one named App so a real-Postgres sync
// test can fail deterministically at the second planned action. It fails the
// write only: a dry run passes, as the API server's would for a failure
// admission cannot foresee, so the apply's preview of its creates (w36/m951)
// lets the sync reach the write.
type failAppCreateClient struct {
	client.Client
	tenantID string
	failName string
	err      error
}

func (c *failAppCreateClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	dryRun := len((&client.CreateOptions{}).ApplyOptions(opts).DryRun) > 0
	if app, ok := obj.(*appv1alpha1.App); ok && !dryRun && (app.Name == c.failName || app.Name == core.CRName(c.tenantID, c.failName)) {
		return c.err
	}
	return c.Client.Create(ctx, obj, opts...)
}

// w3/136 on real Postgres: when deployParsedStack fails at its second planned
// action, action_states records success for the first, error with the reason
// for the second, and created (not applied) for the third — on both a direct
// sync and an approved plan — and GraphQL blueprintSync returns them as
// actionStates { state message }. The reason is what every API surface
// answers for the failure (w34-routine/330): a refusal keeps its words, and an
// internal failure, here a Kubernetes API error naming the cluster's address,
// reads "internal error" in the sync's errorMessage, its errors and the
// action's reason, on GraphQL, REST and MCP alike.
func TestFailedSyncRecordsPerActionStatesPG(t *testing.T) {
	svc, st, _, ctx, wsID := newRecreatePGService(t)
	schema := blueprintSchema(t, svc)
	const failReason = "service quota reached for workspace"
	refusal := core.NewPlanLimitError(failReason, store.PlanHobby, 1)
	const clusterAddress = "10.96.0.1:443"
	internal := errors.New(`Post "https://` + clusterAddress + `/apis/bex.co/v1alpha1/namespaces/bex-tenants/apps": dial tcp ` + clusterAddress + `: connect: connection refused`)
	threeServiceManifest := func(prefix string) string {
		return fmt.Sprintf(`services:
  - type: web
    name: %s-first
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
  - type: web
    name: %s-second
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
  - type: web
    name: %s-third
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
`, prefix, prefix, prefix)
	}
	readActionStates := func(bpID, syncID string) (string, []map[string]any) {
		t.Helper()
		out := graphql.Do(graphql.Params{
			Schema:  schema,
			Context: ctx,
			RequestString: fmt.Sprintf(`{ blueprintSync(id:%q, syncId:%q) {
				state errorMessage errors { message } actions { operation kind name } actionStates { state message }
			} }`, bpID, syncID),
		})
		if len(out.Errors) > 0 {
			t.Fatalf("blueprintSync errors: %v", out.Errors)
		}
		got := out.Data.(map[string]any)["blueprintSync"].(map[string]any)
		if errs := fmt.Sprint(got["errors"]); errs != fmt.Sprintf("[map[message:%v]]", got["errorMessage"]) {
			t.Errorf("sync %s: errors = %s, want its errorMessage %v", syncID, errs, got["errorMessage"])
		}
		rawStates := got["actionStates"].([]any)
		states := make([]map[string]any, len(rawStates))
		for i, s := range rawStates {
			states[i] = s.(map[string]any)
		}
		return got["state"].(string) + ": " + fmt.Sprint(got["errorMessage"]), states
	}
	assertThreeStates := func(label, syncState, reason string, states []map[string]any) {
		t.Helper()
		if !strings.HasPrefix(syncState, store.BlueprintSyncStateError+": ") || !strings.Contains(syncState, reason) {
			t.Fatalf("%s: sync = %q, want error with %q", label, syncState, reason)
		}
		if len(states) != 3 {
			t.Fatalf("%s: got %d actionStates (%v), want 3", label, len(states), states)
		}
		if states[0]["state"] != store.BlueprintSyncStateSuccess || states[0]["message"] != "" {
			t.Errorf("%s: actionStates[0] = %v, want success with empty message", label, states[0])
		}
		if states[1]["state"] != store.BlueprintSyncStateError || !strings.Contains(fmt.Sprint(states[1]["message"]), reason) {
			t.Errorf("%s: actionStates[1] = %v, want error containing %q", label, states[1], reason)
		}
		if states[2]["state"] != store.BlueprintSyncStateCreated || states[2]["message"] != "" {
			t.Errorf("%s: actionStates[2] = %v, want created (not applied) with empty message", label, states[2])
		}
	}

	// 1. Direct sync (runSync via SyncBlueprint) failing at its second action.
	repo := "https://github.com/acme/action-states-" + wsID
	baseClient := svc.Client
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifestNaming("seed")}
	created, err := svc.CreateBlueprint(ctx, wsID, CreateBlueprintRequest{Repo: repo, Branch: "main"})
	if err != nil {
		t.Fatalf("seed create: %v", err)
	}
	svc.Client = &failAppCreateClient{Client: baseClient, tenantID: wsID, failName: "dir-second", err: refusal}
	svc.GitFetcher = fakeBlueprintFetcher{contents: threeServiceManifest("dir")}
	if _, err := svc.SyncBlueprint(ctx, created.ID, wsID, "", "", nil); err == nil || !strings.Contains(err.Error(), failReason) {
		t.Fatalf("direct sync err = %v, want %q", err, failReason)
	}
	runs, err := st.ListBlueprintSyncs(ctx, ids.BlueprintStorageID(created.ID), "", 1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("list syncs = %+v, %v", runs, err)
	}
	// The manual sync also planned a detach for "seed" as action 4.
	syncState, states := readActionStates(created.ID, runs[0].ID)
	if len(states) != 4 {
		t.Fatalf("direct sync: got %d actionStates (%v), want 4 (3 creates + 1 detach)", len(states), states)
	}
	assertThreeStates("direct sync", syncState, failReason, states[:3])
	if states[3]["state"] != store.BlueprintSyncStateCreated || states[3]["message"] != "" {
		t.Errorf("direct sync: detach actionStates[3] = %v, want created (not applied)", states[3])
	}

	// Verify the first service actually exists while the third was never created.
	var appsList appv1alpha1.AppList
	if err := baseClient.List(ctx, &appsList); err != nil {
		t.Fatal(err)
	}
	var names []string
	for i := range appsList.Items {
		names = append(names, appsList.Items[i].Name)
	}
	if !slices.Contains(names, core.CRName(wsID, "dir-first")) || slices.Contains(names, core.CRName(wsID, "dir-third")) {
		t.Errorf("workspace apps = %v, want %s present and %s absent", names, core.CRName(wsID, "dir-first"), core.CRName(wsID, "dir-third"))
	}

	// 2. Approved planned sync failing at its second action keeps actionStates
	// parallel to the approved plan's stored plan_actions.
	svc.Client = baseClient
	svc.GitFetcher = fakeBlueprintFetcher{contents: threeServiceManifest("pln")}
	plan, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name: "planned-fail", OwnerID: wsID, Source: RenderBlueprintSource{Repo: repo + "-planned"},
	})
	if err != nil || plan.Sync == nil {
		t.Fatalf("planned create = %+v, %v", plan, err)
	}
	svc.Client = &failAppCreateClient{Client: baseClient, tenantID: wsID, failName: "pln-second", err: internal}
	if _, err := svc.ApproveBlueprint(ctx, plan.Blueprint.ID, wsID, plan.Sync.ID, nil); err == nil || core.IsPublicError(err) {
		t.Fatalf("approve err = %v, want the internal failure", err)
	}
	syncState, states = readActionStates(plan.Blueprint.ID, plan.Sync.ID)
	assertThreeStates("approved plan", syncState, "internal error", states)
	if syncState != "error: internal error" || states[1]["message"] != "internal error" {
		t.Errorf("approved plan: sync %q, actionStates[1] %v; want exactly internal error", syncState, states[1])
	}

	// REST and MCP list the same history, with nothing of the internal
	// failure in it.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/blueprints/"+plan.Blueprint.ID+"/syncs?ownerId="+wsID, nil).WithContext(ctx))
	session := blueprintMCPSession(t, svc, ctx)
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprint_syncs", Arguments: map[string]any{"id": plan.Blueprint.ID}})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_blueprint_syncs = %+v, %v", res, err)
	}
	listed, _ := json.Marshal(res.StructuredContent)
	for surface, body := range map[string]string{"REST": rec.Body.String(), "MCP": string(listed)} {
		if !strings.Contains(body, `"errorMessage":"internal error"`) || strings.Contains(body, clusterAddress) {
			t.Errorf("%s sync history = %s, want errorMessage internal error and no cluster address", surface, body)
		}
	}
}

// w3/143 on real Postgres: a Blueprint sync that fails reading its repository
// persists failure_reason (PlanBlueprint and failSync alike), exposes it on
// GraphQL blueprintSyncs (including cursor paging) and blueprintSync, and keeps
// REST (validated against Render's pinned OpenAPI spec) and MCP free of it.
func TestBlueprintSyncFailureReasonPG(t *testing.T) {
	svc, _, _, ctx, wsID := newRecreatePGService(t)
	schema := blueprintSchema(t, svc)
	repo := "https://github.com/acme/repo-gone-" + wsID

	svc.GitFetcher = fakeBlueprintFetcher{contents: recreateManifest}
	created, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name: "repo-gone", OwnerID: wsID, Source: RenderBlueprintSource{Repo: repo},
	})
	if err != nil || created.Blueprint == nil || created.Sync == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	bp := created.Blueprint.ID
	if _, err := svc.ApproveBlueprint(ctx, bp, wsID, created.Sync.ID, nil); err != nil {
		t.Fatalf("approve = %v", err)
	}

	// 1. PlanBlueprint with repo_not_found_or_no_access.
	svc.GitFetcher = fakeBlueprintFetcher{err: github.ErrRepoNotFoundOrNoAccess}
	failedPlan, err := svc.PlanBlueprint(ctx, bp, wsID)
	if err != nil || failedPlan.PlanningOutcome != PlanningFailed || failedPlan.Sync == nil {
		t.Fatalf("PlanBlueprint = %+v, %v", failedPlan, err)
	}

	// 2. Direct SyncBlueprint (failSync) with access_denied.
	svc.GitFetcher = fakeBlueprintFetcher{err: &github.APIError{Status: http.StatusForbidden}}
	if _, err := svc.SyncBlueprint(ctx, bp, wsID, "", "", nil); err == nil {
		t.Fatal("SyncBlueprint with 403 succeeded, want error")
	}

	// GraphQL blueprintSyncs page 1 + cursor page 2 both return failureReason.
	page1 := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: fmt.Sprintf(`{ blueprintSyncs(id:%q, limit:1) { id state failureReason } }`, bp),
	})
	if len(page1.Errors) > 0 {
		t.Fatalf("page1 errors: %v", page1.Errors)
	}
	rows1 := page1.Data.(map[string]any)["blueprintSyncs"].([]any)
	if len(rows1) != 1 {
		t.Fatalf("page1 = %v, want 1 row", rows1)
	}
	first := rows1[0].(map[string]any)
	if first["failureReason"] != string(BlueprintFetchAccessDenied) {
		t.Fatalf("newest failSync failureReason = %v, want %q", first["failureReason"], BlueprintFetchAccessDenied)
	}

	page2 := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: fmt.Sprintf(`{ blueprintSyncs(id:%q, cursor:%q, limit:1) { id state failureReason } }`, bp, first["id"]),
	})
	if len(page2.Errors) > 0 {
		t.Fatalf("page2 errors: %v", page2.Errors)
	}
	rows2 := page2.Data.(map[string]any)["blueprintSyncs"].([]any)
	if len(rows2) != 1 || rows2[0].(map[string]any)["id"] != failedPlan.Sync.ID ||
		rows2[0].(map[string]any)["failureReason"] != string(BlueprintFetchRepoNotFound) {
		t.Fatalf("page2 = %v, want %s with %q", rows2, failedPlan.Sync.ID, BlueprintFetchRepoNotFound)
	}

	// GraphQL blueprintSync detail returns failureReason too.
	detailOut := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: fmt.Sprintf(`{ blueprintSync(id:%q, syncId:%q) { id state failureReason } }`, bp, failedPlan.Sync.ID),
	})
	if len(detailOut.Errors) > 0 {
		t.Fatalf("blueprintSync errors: %v", detailOut.Errors)
	}
	if detailOut.Data.(map[string]any)["blueprintSync"].(map[string]any)["failureReason"] != string(BlueprintFetchRepoNotFound) {
		t.Fatalf("blueprintSync = %v, want failureReason %q", detailOut.Data, BlueprintFetchRepoNotFound)
	}

	// REST (OpenAPI-validated) and MCP omit failureReason.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/blueprints/"+bp+"/syncs?ownerId="+wsID, nil).WithContext(ctx))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "failureReason") {
		t.Fatalf("REST syncs = %d %s, must be 200 without failureReason", rec.Code, rec.Body)
	}
	session := blueprintMCPSession(t, svc, ctx)
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprint_syncs", Arguments: map[string]any{"id": bp}})
	if raw, _ := json.Marshal(res.StructuredContent); err != nil || res.IsError || strings.Contains(string(raw), "failureReason") {
		t.Fatalf("MCP list_blueprint_syncs = %s, %v; must not contain failureReason", raw, err)
	}
}

// w8-routine/m1000 on real Postgres: the sync that ends at a new background worker
// on Free. A one-step create, an approval and a manual sync each record the state
// of every action and where the file has the refusal, claim what they wrote and
// nothing else, and are failed syncs to the email worker. The same create with the
// corrected file finishes the Blueprint it began.
func TestASyncThatEndsAtAFreeWorkerIsRecordedPG(t *testing.T) {
	svc, st, _, ctx, wsID := newRecreatePGService(t)
	schema := blueprintSchema(t, svc)
	repo := "https://github.com/acme/free-worker-" + wsID
	const refusal = `service "jobs": a background_worker requires a paid plan; plan must be one of starter|`
	page := func(bpID, syncID string) string {
		t.Helper()
		out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(`{ blueprintSync(id:%q, syncId:%q) {
			state errors { message path line } warnings { path line } actions { name } actionStates { state message } } }`, bpID, syncID)})
		if len(out.Errors) > 0 {
			t.Fatalf("blueprintSync errors: %v", out.Errors)
		}
		got := out.Data.(map[string]any)["blueprintSync"].(map[string]any)
		states, line := got["actionStates"].([]any), []string{got["state"].(string)}
		for i, a := range got["actions"].([]any) {
			state := states[i].(map[string]any)
			text := fmt.Sprintf("%v %v", a.(map[string]any)["name"], state["state"])
			if message := state["message"].(string); message != "" {
				text += fmt.Sprint(" ", strings.Contains(message, refusal))
			}
			line = append(line, text)
		}
		for _, e := range got["errors"].([]any) {
			e := e.(map[string]any)
			line = append(line, fmt.Sprintf("%v at %v:%v", strings.HasPrefix(e["message"].(string), refusal), e["path"], e["line"]))
		}
		for _, w := range got["warnings"].([]any) {
			line = append(line, fmt.Sprintf("warns at %v:%v", w.(map[string]any)["path"], w.(map[string]any)["line"]))
		}
		return strings.Join(line, ", ")
	}
	const wantPage = "error, api success, front created, jobs error true, true at services[1].plan:3"
	claimed := func(bpID string) string {
		t.Helper()
		claims, err := st.ListBlueprintResourceClaims(ctx, wsID, ids.BlueprintStorageID(bpID))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, c := range claims {
			names = append(names, c.Name)
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	newest := func(bpID string) store.BlueprintSync {
		t.Helper()
		runs, err := st.ListBlueprintSyncs(ctx, ids.BlueprintStorageID(bpID), "", 1)
		if err != nil || len(runs) != 1 {
			t.Fatalf("list syncs = %+v, %v", runs, err)
		}
		return runs[0]
	}
	// front references api, the other new service, so it waits.
	file := func(prefix, plan string) string {
		return strings.ReplaceAll(`services:
  - {type: web, name: P-api, runtime: image, image: {url: docker.io/library/nginx:1.27}, plan: free}
  - {type: worker, name: P-jobs, runtime: image, image: {url: docker.io/library/nginx:1.27}, plan: `+plan+`}
  - {type: web, name: P-front, runtime: image, image: {url: docker.io/library/nginx:1.27}, plan: free, envVars: [{key: API, fromService: {type: web, name: P-api, property: host}}]}
`, "P-", prefix)
	}

	// 1. The one-step create, and its repeat with the corrected file.
	svc.GitFetcher = fakeBlueprintFetcher{contents: file("", "free")}
	create := CreateBlueprintRequest{Repo: repo, Branch: "main"}
	_, err := svc.CreateBlueprint(ctx, wsID, create)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != BlueprintStoppedCode {
		t.Fatalf("create = %v, want %s", err, BlueprintStoppedCode)
	}
	bpID, syncID := coded.Params["blueprintId"].(string), coded.Params["syncId"].(string)
	if got := page(bpID, syncID); got != wantPage {
		t.Errorf("the create's sync = %s\nwant %s", got, wantPage)
	}
	if got := claimed(bpID); got != "api" {
		t.Errorf("claimed %q after the failed create, want api alone", got)
	}
	failed, err := st.GetBlueprint(ctx, ids.BlueprintStorageID(bpID), wsID)
	if err != nil || failed.Status != store.BlueprintStatusError || !failed.AutoSync {
		t.Errorf("the Blueprint = %s, auto-sync %v, %v; want error, auto-syncing", failed.Status, failed.AutoSync, err)
	}
	emails, err := st.ListFailedBlueprintSyncs(ctx, time.Now().Add(-time.Hour), "", time.Now().Add(time.Hour), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(emails, func(f store.FailedBlueprintSync) bool {
		return f.BlueprintID == failed.ID && strings.Contains(f.ErrorMessage, refusal)
	}) {
		t.Errorf("the failed syncs to mail = %+v, want this one", emails)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: file("", "starter")}
	finished, err := svc.CreateBlueprint(ctx, wsID, create)
	if err != nil || finished.ID != bpID || finished.Status != store.BlueprintStatusInSync {
		t.Fatalf("the repeated create = %+v, %v; want Blueprint %s finished", finished, err, bpID)
	}
	if got := claimed(bpID); got != "api front jobs" {
		t.Errorf("claimed %q after the repeat", got)
	}
	if got := page(bpID, newest(bpID).ID); !strings.HasPrefix(got, "success, ") || strings.Contains(got, " at ") {
		t.Errorf("the repeat's sync = %s", got)
	}

	// 2. A manual sync of a file that also drops a service.
	svc.GitFetcher = fakeBlueprintFetcher{contents: file("sync-", "free")}
	if _, err := svc.SyncBlueprint(ctx, bpID, wsID, "", "", nil); !refusedBy(BlueprintStoppedCode, err) {
		t.Fatalf("sync = %v, want %s", err, BlueprintStoppedCode)
	}
	if got := claimed(bpID); got != "api front jobs sync-api" {
		t.Errorf("claimed %q after the failed sync, want the dropped services' kept", got)
	}

	// 3. An approval, of a file that also has a key that does nothing. The plan
	// warns about both, and the sync that ends at the worker keeps the other
	// warning beside its error.
	svc.GitFetcher = fakeBlueprintFetcher{contents: strings.Replace(file("plan-", "free"), "property: host}", `property: host, prefix: "https://"}`, 1)}
	planned, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "planned-worker", OwnerID: wsID, Source: RenderBlueprintSource{Repo: repo + "-planned"}})
	if err != nil || planned.Sync == nil {
		t.Fatalf("planned create = %+v, %v", planned, err)
	}
	const ignoredKey = "warns at services[2].envVars[0].fromService.prefix:4"
	const waitingPage = "created, plan-api created, plan-front created, plan-jobs created, " + ignoredKey + ", warns at services[1].plan:3"
	if got := page(planned.Blueprint.ID, planned.Sync.ID); got != waitingPage {
		t.Errorf("the waiting plan = %s\nwant %s", got, waitingPage)
	}
	if _, err := svc.ApproveBlueprint(ctx, planned.Blueprint.ID, wsID, planned.Sync.ID, nil); !refusedBy(BlueprintStoppedCode, err) {
		t.Fatalf("approve = %v, want %s", err, BlueprintStoppedCode)
	}
	if got := page(planned.Blueprint.ID, planned.Sync.ID); !strings.HasPrefix(got, "error, plan-api success, plan-front created, plan-jobs error") ||
		!strings.HasSuffix(got, " at services[1].plan:3, "+ignoredKey) {
		t.Errorf("the approved sync = %s", got)
	}
	if got := claimed(planned.Blueprint.ID); got != "plan-api" {
		t.Errorf("claimed %q after the failed approval, want plan-api alone", got)
	}
}
