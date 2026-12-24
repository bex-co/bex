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

package deploys

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func buildSourceScopeFixture(t *testing.T) (*Service, *fakeStore, string, string, string, string, string) {
	t.Helper()
	const tenant = "tea-scope"
	cr := func(name string) string { return store.CRName(tenant, name) }
	ds := newFakeStore()
	ds.mintIDs = true
	bdsID := ids.New(ids.BuildSource)
	autoID := ids.New(ids.Service)
	manualID := ids.New(ids.Service)
	suspID := ids.New(ids.Service)
	unlinkedID := ids.New(ids.Service)

	carrier := sampleBuildSource(bdsID, "https://github.com/acme/mono")
	auto := linkedService(cr("auto"), autoID, bdsID, "registry.local/mono:old", true)
	manual := linkedService(cr("manual"), manualID, bdsID, "registry.local/mono:old", false)
	susp := linkedService(cr("susp"), suspID, bdsID, "registry.local/mono:old", true)
	susp.Spec.Suspended = true
	unlinked := sampleApp(cr("unlinked"), unlinkedID)

	ds.links = []store.App{
		{ID: autoID, TenantID: tenant, Name: "auto", BuildSourceID: bdsID, BuildSourceImage: "registry.local/mono:old"},
		{ID: manualID, TenantID: tenant, Name: "manual", BuildSourceID: bdsID, BuildSourceImage: "registry.local/mono:old"},
		{ID: suspID, TenantID: tenant, Name: "susp", BuildSourceID: bdsID, BuildSourceImage: "registry.local/mono:old"},
	}

	svc, _ := newService(ds, carrier, auto, manual, susp, unlinked)
	return svc, ds, bdsID, autoID, manualID, suspID, unlinkedID
}

func TestTriggerBuildDeployScopesRESTGraphQLAndMCP(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, suspID, unlinkedID := buildSourceScopeFixture(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/build-sources/"+bdsID+"/builds", strings.NewReader(body))
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Omitted deploy -> autodeploy_only default: deploys autoID, silently skips suspended and manual.
	rec := post(`{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("default trigger = %d %s", rec.Code, rec.Body.String())
	}
	var res TriggerBuildResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Deploys) != 1 || res.Deploys[0].ServiceID != autoID || !strings.HasPrefix(res.Deploys[0].DeployID, "dep-") {
		t.Fatalf("autodeploy_only deploys = %+v, want [%s]", res.Deploys, autoID)
	}
	if len(res.SkippedServices) != 0 {
		t.Fatalf("autodeploy_only skippedServices = %+v, want []", res.SkippedServices)
	}
	// Awaiting-build row exists in store and promotes in place when BuildSucceeded runs.
	awaiting, err := ds.ListBuildAwaitingDeploys(context.Background(), res.ID)
	if err != nil || len(awaiting) != 1 || awaiting[0].ID != res.Deploys[0].DeployID || !awaiting[0].AwaitingBuild {
		t.Fatalf("awaiting rows = %+v, %v", awaiting, err)
	}
	svc.BuildSucceeded(context.Background(), store.BuiltSource{
		TenantID:         "tea-scope",
		CarrierID:        bdsID,
		DeployID:         res.BuildRun.ID,
		Namespace:        "default",
		Carrier:          bdsID,
		Image:            "registry.local/mono:sha1",
		BuildDeployScope: store.BuildDeployScopeAutoDeployOnly,
	})
	if d, err := ds.GetDeploy(context.Background(), autoID, res.Deploys[0].DeployID); err != nil || d.AwaitingBuild || d.BuildID != res.ID {
		t.Fatalf("promoted deploy = %+v, %v", d, err)
	}

	// 2. serviceScope=none: no awaiting deploys and BuildSucceeded deploys nothing.
	rec = post(`{"deploy":{"serviceScope":"none"}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("none trigger = %d %s", rec.Code, rec.Body.String())
	}
	res = TriggerBuildResult{}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Deploys) != 0 || len(res.SkippedServices) != 0 {
		t.Fatalf("none result = %+v, want empty deploys and skippedServices", res)
	}
	beforeManual := len(ds.byApp[manualID])
	svc.BuildSucceeded(context.Background(), store.BuiltSource{
		TenantID:         "tea-scope",
		CarrierID:        bdsID,
		DeployID:         res.BuildRun.ID,
		Namespace:        "default",
		Carrier:          bdsID,
		Image:            "registry.local/mono:sha2",
		BuildDeployScope: store.BuildDeployScopeNone,
	})
	if len(ds.byApp[manualID]) != beforeManual {
		t.Fatalf("none scope unexpectedly deployed manual service")
	}

	// 3. serviceScope=custom: deploys manualID (even with autoDeploy=false) and reports suspID as skipped(suspended).
	rec = post(`{"deploy":{"serviceScope":"custom","serviceIds":["` + manualID + `","` + suspID + `"]}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("custom trigger = %d %s", rec.Code, rec.Body.String())
	}
	res = TriggerBuildResult{}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Deploys) != 1 || res.Deploys[0].ServiceID != manualID {
		t.Fatalf("custom deploys = %+v, want [%s]", res.Deploys, manualID)
	}
	if len(res.SkippedServices) != 1 || res.SkippedServices[0].ServiceID != suspID || res.SkippedServices[0].Reason != SkipReasonSuspended {
		t.Fatalf("custom skippedServices = %+v, want [{%s suspended}]", res.SkippedServices, suspID)
	}

	// 4. Canceling a pre-created awaiting-build deploy closes it cleanly.
	if _, err := svc.Cancel(context.Background(), manualID, res.Deploys[0].DeployID); err != nil {
		t.Fatalf("Cancel awaiting deploy: %v", err)
	}
	if d, err := ds.GetDeploy(context.Background(), manualID, res.Deploys[0].DeployID); err != nil || d.Status != store.DeployCanceled || d.AwaitingBuild {
		t.Fatalf("after cancel, planned deploy = %+v, %v; want canceled and not awaiting", d, err)
	}

	// 5. Invalid deploy shapes -> 400 (and nonexistent service -> 404).
	for _, body := range []string{
		`{"deploy":{"serviceScope":"custom"}}`,
		`{"deploy":{"serviceScope":"custom","serviceIds":[]}}`,
		`{"deploy":{"serviceScope":"none","serviceIds":["` + autoID + `"]}}`,
		`{"deploy":{"serviceScope":"autodeploy_only","serviceIds":["` + autoID + `"]}}`,
		`{"deploy":{"serviceScope":"bogus"}}`,
		`{"deploy":{"serviceScope":"custom","serviceIds":["` + unlinkedID + `"]}}`,
	} {
		if r := post(body); r.Code != http.StatusBadRequest {
			t.Errorf("POST %s = %d %s, want 400", body, r.Code, r.Body.String())
		}
	}
	if r := post(`{"deploy":{"serviceScope":"custom","serviceIds":["srv-missing"]}}`); r.Code != http.StatusNotFound {
		t.Errorf("POST nonexistent custom service = %d %s, want 404", r.Code, r.Body.String())
	}

	// 6. GraphQL triggerBuild with deploy scope returns deploys & skippedServices.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: context.Background(),
		RequestString: `mutation { triggerBuild(buildSourceId: "` + bdsID + `", deploy: { serviceScope: "custom", serviceIds: ["` + manualID + `", "` + suspID + `"] }) {
			id deploys { serviceId deployId } skippedServices { serviceId reason }
		} }`,
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL triggerBuild errors = %v", gqlRes.Errors)
	}
	raw, _ := json.Marshal(gqlRes.Data)
	if !strings.Contains(string(raw), manualID) || !strings.Contains(string(raw), `"reason":"suspended"`) {
		t.Fatalf("GraphQL triggerBuild = %s", raw)
	}

	// 7. MCP trigger_build_source_build with deploy scope returns deploys & skippedServices.
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), c1, nil); err != nil {
		t.Fatal(err)
	}
	cli := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := cli.Connect(context.Background(), c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	out, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "trigger_build_source_build",
		Arguments: map[string]any{
			"buildSourceId": bdsID,
			"deploy": map[string]any{
				"serviceScope": "custom",
				"serviceIds":   []string{manualID, suspID},
			},
		},
	})
	if err != nil || out.IsError {
		t.Fatalf("MCP trigger_build_source_build = err %v, out %+v", err, out)
	}
	var mcpText string
	for _, c := range out.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			mcpText += tc.Text
		}
	}
	if !strings.Contains(mcpText, manualID) || !strings.Contains(mcpText, `"reason":"suspended"`) {
		t.Fatalf("MCP trigger_build_source_build text = %s", mcpText)
	}
}

// errFailAwaitingCreate is the injected mid-plan store failure below: the
// first `allow` awaiting-row creates succeed, later ones fail.
var errFailAwaitingCreate = errors.New("test: awaiting deploy create failed")

type failAwaitingAfter struct {
	*fakeStore
	allow int
	calls int
}

func (f *failAwaitingAfter) CreateAwaitingBuildDeploy(ctx context.Context, appID, trigger, buildID string, commit store.CommitInfo, triggeredBy string) (store.Deploy, error) {
	f.calls++
	if f.calls > f.allow {
		return store.Deploy{}, errFailAwaitingCreate
	}
	return f.fakeStore.CreateAwaitingBuildDeploy(ctx, appID, trigger, buildID, commit, triggeredBy)
}

func openAwaitingRows(ds *fakeStore) []store.Deploy {
	var out []store.Deploy
	for _, list := range ds.byApp {
		for _, d := range list {
			if d.AwaitingBuild && d.Status == store.DeployCreated {
				out = append(out, d)
			}
		}
	}
	return out
}

// A failed trigger plans nothing (T1/T2): when planning the awaiting rows
// fails partway, the rows planned so far are canceled and the carrier build
// is canceled too, so the fan-out finds nothing to promote for a build the
// caller saw fail. Otherwise the carrier build still runs and deploys the
// half-planned scope the 201 never named, and a caller retry builds and
// deploys those services a second time.
func TestTriggerBuildFailedPlanRollsBack(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, _, _ := buildSourceScopeFixture(t)
	svc.Store = &failAwaitingAfter{fakeStore: ds, allow: 1}

	svcIDs := []string{autoID, manualID}
	_, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{Deploy: &BuildDeployScope{
		ServiceScope: store.BuildDeployScopeCustom,
		ServiceIDs:   &svcIDs,
	}})
	if !errors.Is(err, errFailAwaitingCreate) {
		t.Fatalf("TriggerBuild with a mid-plan store failure = %v, want %v", err, errFailAwaitingCreate)
	}
	// No open awaiting row may survive a failed trigger.
	if open := openAwaitingRows(ds); len(open) != 0 {
		t.Fatalf("failed trigger left %d open awaiting rows: %+v", len(open), open)
	}
	// The carrier build must be canceled, not left running to fan out.
	carrier := ds.byApp[bdsID]
	if len(carrier) != 1 || carrier[0].Status != store.DeployCanceled {
		t.Fatalf("carrier build after failed trigger = %+v, want one canceled row", carrier)
	}
	// The fan-out of that build must deploy nothing.
	svc.BuildSucceeded(context.Background(), store.BuiltSource{
		TenantID:         "tea-scope",
		CarrierID:        bdsID,
		DeployID:         carrier[0].ID,
		Namespace:        "default",
		Carrier:          bdsID,
		Image:            "registry.local/mono:sha9",
		BuildDeployScope: store.BuildDeployScopeCustom,
		Commit:           store.CommitInfo{Hash: "sha9"},
	})
	if open := openAwaitingRows(ds); len(open) != 0 {
		t.Fatalf("fan-out after failed trigger left %d open awaiting rows: %+v", len(open), open)
	}
	for _, d := range ds.byApp[autoID] {
		if !d.AwaitingBuild && store.IsOpenDeployStatus(d.Status) {
			t.Fatalf("fan-out after failed trigger promoted %+v", d)
		}
	}
	if len(ds.byApp[manualID]) != 0 {
		t.Fatalf("fan-out after failed trigger opened rows for the unplanned service: %+v", ds.byApp[manualID])
	}
}

type denyOneAppChecker struct {
	deny string
}

func (c denyOneAppChecker) Check(_ context.Context, _, _, obj string) (bool, error) {
	return !strings.Contains(obj, c.deny), nil
}

func TestTriggerBuildCustomScopeRefusesUnauthorizedService(t *testing.T) {
	svc, _, bdsID, autoID, _, _, _ := buildSourceScopeFixture(t)
	svc.Base.Authz = denyOneAppChecker{deny: autoID}
	ids := []string{autoID}
	_, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{Deploy: &BuildDeployScope{
		ServiceScope: store.BuildDeployScopeCustom,
		ServiceIDs:   &ids,
	}})
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("unauthorized custom target = %v, want ErrForbidden", err)
	}
}

// A service counts as linked while its CR still links the carrier: the store
// link row alone must never open a deploy for a service that was re-linked (or
// unlinked) since. autodeploy_only silently skips the stale row, the way it
// skips suspended and opted-out services; custom scope refuses a named stale
// service, the way it refuses one never linked. Otherwise the 201 names a
// deploy the fan-out cancels as unlinked.
func TestTriggerBuildSkipsServiceRelinkedElsewhere(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, _, _ := buildSourceScopeFixture(t)
	relink := func(name, carrier string) {
		t.Helper()
		var cur appv1alpha1.App
		if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: store.CRName("tea-scope", name)}, &cur); err != nil {
			t.Fatal(err)
		}
		if carrier == "" {
			cur.Spec.BuildSource = nil
		} else {
			cur.Spec.BuildSource.Name = carrier
		}
		if err := svc.Client.Update(context.Background(), &cur); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("autodeploy_only skips the stale row", func(t *testing.T) {
		relink("auto", "bds-other")
		res, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{})
		if err != nil {
			t.Fatalf("TriggerBuild: %v", err)
		}
		if len(res.Deploys) != 0 {
			t.Fatalf("autodeploy_only deploys = %+v, want none for the re-linked service", res.Deploys)
		}
		if n := len(ds.byApp[autoID]); n != 0 {
			t.Fatalf("re-linked service has %d deploy rows, want 0", n)
		}
		if n := len(ds.byApp[bdsID]); n != 1 {
			t.Fatalf("carrier has %d deploy rows, want the build itself", n)
		}
	})

	t.Run("custom scope refuses the stale service", func(t *testing.T) {
		relink("manual", "bds-other")
		ids := []string{manualID}
		_, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{Deploy: &BuildDeployScope{
			ServiceScope: store.BuildDeployScopeCustom,
			ServiceIDs:   &ids,
		}})
		if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("custom scope over a re-linked service = %v, want ErrBadRequest", err)
		}
	})
}

// w2/091: a build's GraphQL read lists the deploys that ship it, as Render's
// Linked Services tab in a build's drawer does (artifact(id).deploys): the
// service a build chose and the deploy its fan-out opened, each with the
// service's name and type, its time and its trigger. The trigger's own answer
// carries them too, and REST's and MCP's build keep Render's object.
func TestBuildReadsListTheDeploysThatShipIt(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, _, _ := buildSourceScopeFixture(t)
	ctx := context.Background()
	// manual is a cron job named on its row and its App alike.
	ds.links[1].Type = appv1alpha1.TypeCronJob
	cron := getApp(t, svc.Client, store.CRName("tea-scope", "manual"))
	cron.Labels[core.LabelServiceName], cron.Spec.Type = "manual", appv1alpha1.TypeCronJob
	if err := svc.Client.Update(ctx, cron); err != nil {
		t.Fatal(err)
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	do := func(q string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if res.HasErrors() {
			t.Fatal(res.Errors)
		}
		return res.Data.(map[string]any)
	}
	const refFields = `deploys { serviceId deployId serviceName serviceType createdAt triggerDetails { type userAgent } }`
	only := func(build any) map[string]any {
		t.Helper()
		deploys, _ := build.(map[string]any)["deploys"].([]any)
		if len(deploys) != 1 {
			t.Fatalf("deploys = %+v, want one", build)
		}
		return deploys[0].(map[string]any)
	}

	// The build a dashboard starts for one chosen service answers with it.
	triggered := do(`mutation { triggerBuild(buildSourceId:"` + bdsID + `", deploy:{serviceScope:"custom", serviceIds:["` + manualID + `"]}) { id ` + refFields + ` } }`)["triggerBuild"].(map[string]any)
	chosenID := triggered["id"].(string)
	planned := only(triggered)
	if planned["serviceId"] != manualID || planned["serviceName"] != "manual" || planned["serviceType"] != appv1alpha1.TypeCronJob ||
		planned["createdAt"] == nil || planned["triggerDetails"].(map[string]any)["type"] != renderTriggerAPI {
		t.Fatalf("triggerBuild deploy = %+v", planned)
	}

	// A pushed commit's build deploys every auto-deploy service once it goes live.
	pushed, err := ds.CreateDeploy(ctx, bdsID, store.TriggerNewCommit, "", 2, store.CommitInfo{Hash: "abc1234"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.BuildSucceeded(ctx, store.BuiltSource{TenantID: "tea-scope", CarrierID: bdsID, DeployID: pushed.ID, Commit: pushed.CommitInfo(),
		Namespace: "default", Carrier: bdsID, Image: "registry.local/mono:new"}); err != nil {
		t.Fatal(err)
	}
	pushedID := store.DeployBuildID(pushed.ID)

	data := do(`{ chosen: build(buildSourceId:"` + bdsID + `", id:"` + chosenID + `") { ` + refFields + ` }
		pushed: build(buildSourceId:"` + bdsID + `", id:"` + pushedID + `") { ` + refFields + ` }
		builds(buildSourceId:"` + bdsID + `") { id deploys { serviceId } } }`)
	if got := only(data["chosen"]); got["deployId"] != planned["deployId"] || got["serviceName"] != "manual" || got["serviceType"] != appv1alpha1.TypeCronJob {
		t.Errorf("the chosen service's deploy = %+v, want %+v", got, planned)
	}
	fanout := only(data["pushed"])
	if fanout["serviceId"] != autoID || fanout["serviceName"] != "auto" || fanout["serviceType"] != appv1alpha1.TypeWebService ||
		fanout["deployId"] != ds.byApp[autoID][0].ID || fanout["triggerDetails"].(map[string]any)["type"] != store.TriggerNewCommit {
		t.Errorf("the fan-out deploy = %+v, want %s's new_commit deploy %s", fanout, autoID, ds.byApp[autoID][0].ID)
	}
	counts := map[string]int{}
	for _, b := range data["builds"].([]any) {
		build := b.(map[string]any)
		counts[build["id"].(string)] = len(build["deploys"].([]any))
	}
	if counts[chosenID] != 1 || counts[pushedID] != 1 {
		t.Errorf("builds' deploys = %v, want one for %s and %s", counts, chosenID, pushedID)
	}

	// A scoped key can read the build itself with Build Sources read alone.
	// Linked history names services and deploys, so both grants apply to it.
	buildsGrant := core.KeyGrantEntry{Permission: "buildsources", Level: core.KeyLevelRead}
	servicesGrant := core.KeyGrantEntry{Permission: "services", Level: core.KeyLevelRead}
	deploysGrant := core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelRead}
	svc.KeyGrants = coretest.KeyGrants{
		"no-services": {Grants: []core.KeyGrantEntry{buildsGrant, deploysGrant}},
		"no-deploys":  {Grants: []core.KeyGrantEntry{buildsGrant, servicesGrant}},
		"all-three":   {Grants: []core.KeyGrantEntry{buildsGrant, servicesGrant, deploysGrant}},
	}
	for _, tc := range []struct {
		key  string
		want int
	}{
		{"no-services", 0},
		{"no-deploys", 0},
		{"all-three", 1},
	} {
		t.Run(tc.key, func(t *testing.T) {
			keyCtx := core.WithIdentity(ctx, core.Identity{Subject: tc.key, ClientID: tc.key, Method: core.MethodOAuth2})
			result := graphql.Do(graphql.Params{Schema: schema, Context: keyCtx, RequestString: `{ build(buildSourceId:"` + bdsID + `", id:"` + chosenID + `") { id deploys { deployId } } builds(buildSourceId:"` + bdsID + `") { id deploys { deployId } } }`})
			if result.HasErrors() {
				t.Fatal(result.Errors)
			}
			data := result.Data.(map[string]any)
			build := data["build"].(map[string]any)
			if got, ok := build["deploys"].([]any); !ok || len(got) != tc.want {
				t.Errorf("build.deploys = %v, want %d rows", build["deploys"], tc.want)
			}
			for _, row := range data["builds"].([]any) {
				entry := row.(map[string]any)
				if got, ok := entry["deploys"].([]any); !ok || len(got) != tc.want {
					t.Errorf("builds[%v].deploys = %v, want %d rows", entry["id"], entry["deploys"], tc.want)
				}
			}
		})
	}

	// REST's and MCP's build object stays Render's.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/build-sources/"+bdsID+"/builds/"+pushedID, nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "deploys") {
		t.Errorf("REST build = %d %s, want Render's build object", rec.Code, rec.Body.String())
	}
	got, err := newMCPSession(t, svc).CallTool(ctx, &mcp.CallToolParams{Name: "get_build_source_build", Arguments: map[string]any{"buildSourceId": bdsID, "buildId": pushedID}})
	if err != nil || got.IsError {
		t.Fatalf("get_build_source_build = %+v, %v", got, err)
	}
	if encoded, _ := json.Marshal(got.StructuredContent); strings.Contains(string(encoded), "deploys") {
		t.Errorf("MCP build = %s, want Render's build object", encoded)
	}
}

// One build deploys a service once however the request names it
// (w34-routine/412): its srv- id and its name resolve to the same service, so
// a custom scope naming it both ways opens one awaiting_build deploy, and a
// suspended service named twice is skipped once. Distinct services keep their
// first-seen order.
func TestTriggerBuildDeploysAServiceNamedTwiceOnce(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, suspID, _ := buildSourceScopeFixture(t)
	name := func(service string) string { return store.CRName("tea-scope", service) }
	trigger := func(serviceIDs ...string) TriggerBuildResult {
		t.Helper()
		res, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{Deploy: &BuildDeployScope{
			ServiceScope: store.BuildDeployScopeCustom,
			ServiceIDs:   &serviceIDs,
		}})
		if err != nil {
			t.Fatalf("TriggerBuild(%v): %v", serviceIDs, err)
		}
		return res
	}
	deployed := func(res TriggerBuildResult) []string {
		var out []string
		for _, d := range res.Deploys {
			out = append(out, d.ServiceID)
		}
		return out
	}
	awaiting := func(res TriggerBuildResult) []string {
		t.Helper()
		rows, err := ds.ListBuildAwaitingDeploys(context.Background(), res.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, d := range rows {
			out = append(out, d.AppID)
		}
		slices.Sort(out)
		return out
	}

	res := trigger(manualID, name("manual"))
	if got := deployed(res); !slices.Equal(got, []string{manualID}) {
		t.Fatalf("deploys = %v, want [%s]", got, manualID)
	}
	if got := awaiting(res); !slices.Equal(got, []string{manualID}) {
		t.Fatalf("awaiting_build rows = %v, want one for %s", got, manualID)
	}
	if len(res.SkippedServices) != 0 {
		t.Fatalf("skippedServices = %+v, want none", res.SkippedServices)
	}

	res = trigger(suspID, name("susp"), manualID)
	if len(res.SkippedServices) != 1 || res.SkippedServices[0].ServiceID != suspID || res.SkippedServices[0].Reason != SkipReasonSuspended {
		t.Fatalf("skippedServices = %+v, want one suspended entry for %s", res.SkippedServices, suspID)
	}
	if got := deployed(res); !slices.Equal(got, []string{manualID}) {
		t.Fatalf("deploys = %v, want [%s]", got, manualID)
	}

	res = trigger(name("auto"), manualID, autoID, name("manual"))
	if got := deployed(res); !slices.Equal(got, []string{autoID, manualID}) {
		t.Fatalf("deploys = %v, want [%s %s] in first-seen order", got, autoID, manualID)
	}
	want := []string{autoID, manualID}
	slices.Sort(want)
	if got := awaiting(res); !slices.Equal(got, want) {
		t.Fatalf("awaiting_build rows = %v, want one each for %v", got, want)
	}
}

// A target whose deploy waits behind one in progress (Render's Wait policy) is
// listed in queuedServices and not in deploys, on REST, GraphQL and MCP's
// result; a target with nothing ahead of it is in deploys, and queuedServices
// is always an array (round 14, w2/m1156).
func TestTriggerBuildListsServicesWaitingBehindADeployInQueuedServices(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, _, _ := buildSourceScopeFixture(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	post := func(body string) TriggerBuildResult {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/build-sources/"+bdsID+"/builds", strings.NewReader(body)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("trigger = %d %s", rec.Code, rec.Body)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if string(raw["queuedServices"]) == "" || string(raw["queuedServices"]) == "null" {
			t.Fatalf("queuedServices = %q, want an array: %s", raw["queuedServices"], rec.Body)
		}
		var res TriggerBuildResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	serviceIDs := func(refs []BuildDeployRef) (out []string) {
		for _, r := range refs {
			out = append(out, r.ServiceID)
		}
		return out
	}
	both := `{"deploy":{"serviceScope":"custom","serviceIds":["` + autoID + `","` + manualID + `"]}}`

	// Nothing in progress: both deploy, none queue.
	res := post(both)
	if got := serviceIDs(res.Deploys); !slices.Equal(got, []string{autoID, manualID}) || len(res.QueuedServices) != 0 {
		t.Fatalf("idle: deploys = %v, queued = %+v, want both deployed", got, res.QueuedServices)
	}

	// A deploy of auto is executing: auto queues, manual still deploys.
	ds.mu.Lock()
	ds.byApp[autoID] = append(ds.byApp[autoID], store.Deploy{ID: "dep-ahead", AppID: autoID, Status: store.DeployBuildInProgress})
	ds.mu.Unlock()
	res = post(both)
	if got := serviceIDs(res.Deploys); !slices.Equal(got, []string{manualID}) {
		t.Fatalf("deploys = %v, want only %s", got, manualID)
	}
	if len(res.QueuedServices) != 1 || res.QueuedServices[0].ServiceID != autoID {
		t.Fatalf("queuedServices = %+v, want [%s]", res.QueuedServices, autoID)
	}
	// The queued service still has its awaiting row, so the fan-out can run it
	// once the deploy ahead ends.
	awaiting, err := ds.ListBuildAwaitingDeploys(context.Background(), res.ID)
	if err != nil || len(awaiting) != 2 {
		t.Fatalf("awaiting rows = %+v, %v, want one per target", awaiting, err)
	}

	// scope none: no target, so queuedServices is an empty array.
	if res = post(`{"deploy":{"serviceScope":"none"}}`); len(res.QueuedServices) != 0 {
		t.Fatalf("none: queuedServices = %+v", res.QueuedServices)
	}
}
