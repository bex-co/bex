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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// filter_test.go covers w2/m31: the ListFilter translation (FilterOf), the
// REST query params, the GraphQL arguments, the MCP limit/cursor knobs, and
// the cross-surface agreement between them.

// seedHistory fills a fakeStore with a deterministic newest-first history for
// srv-1: dep-5 (open, newest) > dep-4 (canceled) > dep-3 (live) > dep-2
// (update_failed) > dep-1 (live, oldest), one minute apart from base.
func seedHistory(ds *fakeStore) (base time.Time) {
	base = time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	statuses := []string{
		store.DeployLive, store.DeployUpdateFailed, store.DeployLive,
		store.DeployCanceled, store.DeployUpdateInProgress,
	}
	for i, status := range statuses {
		created := base.Add(time.Duration(i) * time.Minute)
		updated := created.Add(30 * time.Second)
		d := store.Deploy{
			ID: fmt.Sprintf("dep-%d", i+1), AppID: "srv-1", Trigger: store.TriggerAPI,
			Status: status, CreatedAt: created, UpdatedAt: updated,
		}
		if store.IsTerminalDeployStatus(status) {
			d.FinishedAt = &updated
		}
		ds.byApp["srv-1"] = append([]store.Deploy{d}, ds.byApp["srv-1"]...)
	}
	return base
}

// --- FilterOf -----------------------------------------------------------------

func TestFilterOfRejectsMalformedParams(t *testing.T) {
	for _, tc := range []struct {
		before, after *string
		limit         int
	}{
		{new("yesterday"), nil, 0},
		{nil, new("2026-13-45"), 0},
		{new("1699999999"), nil, 0}, // an epoch, not RFC3339
		{new(""), nil, 0},           // a bound sent empty is present, not omitted (w2/m1010)
		{nil, new(""), 0},
		{nil, nil, -1},  // a negative limit must never read as "unbounded"
		{nil, nil, 101}, // nor one above Render's 100 as the store's clamp (w37/m978)
	} {
		if _, err := FilterOf(nil, tc.before, tc.after, nil, nil, nil, nil, "", tc.limit); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("FilterOf(before=%v, after=%v, limit=%d): want core.ErrBadRequest, got %v", tc.before, tc.after, tc.limit, err)
		}
	}
}

func TestFilterOfParses(t *testing.T) {
	f, err := FilterOf([]string{"live"}, new("2026-07-01T00:05:00Z"), new("2026-07-01T00:00:00Z"), nil, nil, nil, nil, "dep-3", 7)
	if err != nil {
		t.Fatalf("FilterOf: %v", err)
	}
	if f.CreatedBefore.IsZero() || f.CreatedAfter.IsZero() || f.Cursor != "dep-3" || len(f.Statuses) != 1 || f.Limit != 7 {
		t.Errorf("FilterOf = %+v", f)
	}
	if empty, err := FilterOf(nil, nil, nil, nil, nil, nil, nil, "", 0); err != nil ||
		len(empty.Statuses) != 0 || !empty.CreatedBefore.IsZero() || !empty.CreatedAfter.IsZero() ||
		empty.Cursor != "" || empty.Limit != 0 {
		t.Errorf("all-absent params must be the zero filter (the full history), got %+v (err %v)", empty, err)
	}
}

// --- REST ---------------------------------------------------------------------

// newRESTHarness registers svc's REST fragment on a fresh mux and returns a
// request driver — the one REST test harness this package's suites share.
func newRESTHarness(t *testing.T, svc *Service) func(method, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}
}

func decodeList(t *testing.T, rec *httptest.ResponseRecorder) []deployWithCursor {
	t.Helper()
	var list []deployWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list %s: %v", rec.Body, err)
	}
	return list
}

func TestRESTListFiltersAndPaginates(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	do := newRESTHarness(t, svc)
	get := func(path string) *httptest.ResponseRecorder { return do("GET", path) }

	rec := get("/v1/services/web/deploys?status=live&limit=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status+limit: code=%d body=%s", rec.Code, rec.Body)
	}
	list := decodeList(t, rec)
	if len(list) != 1 || list[0].Deploy.ID != "dep-3" {
		t.Fatalf("status=live&limit=1 = %+v, want the newest live deploy dep-3", list)
	}
	// The cursor carries the deploy's keyset, which the REST gate issues opaque.
	if at, err := core.DecodeKeysetCursor(list[0].Cursor); err != nil || at.Key != "dep-3" || at.At.Format(time.RFC3339) != list[0].Deploy.CreatedAt {
		t.Fatalf("cursor %q = %+v (%v), want dep-3's keyset", list[0].Cursor, at, err)
	}
	// Another service's deploy cursor pages from its position, as on Render;
	// a deploy id still pages.
	other := url.QueryEscape(core.EncodeKeysetCursor(time.Date(2026, 7, 1, 0, 1, 30, 0, time.UTC), "dep-elsewhere"))
	if from := decodeList(t, get("/v1/services/web/deploys?cursor="+other)); len(from) != 2 || from[0].Deploy.ID != "dep-2" {
		t.Fatalf("another service's cursor = %+v, want the deploys from its position, dep-2 and dep-1", from)
	}
	if byID := decodeList(t, get("/v1/services/web/deploys?status=live&cursor=dep-3")); len(byID) != 1 || byID[0].Deploy.ID != "dep-1" {
		t.Fatalf("a deploy id cursor = %+v, want dep-1", byID)
	}

	// The item cursor resumes the SAME filtered listing on the next call.
	rec = get("/v1/services/web/deploys?status=live&limit=1&cursor=" + list[0].Cursor)
	if list = decodeList(t, rec); len(list) != 1 || list[0].Deploy.ID != "dep-1" {
		t.Fatalf("next live page = %+v, want dep-1", list)
	}

	// Repeated status params OR together.
	rec = get("/v1/services/web/deploys?status=update_failed&status=canceled")
	if list = decodeList(t, rec); len(list) != 2 || list[0].Deploy.ID != "dep-4" || list[1].Deploy.ID != "dep-2" {
		t.Fatalf("two statuses = %+v, want [dep-4 dep-2]", list)
	}

	// Exclusive time bounds, spelled RFC3339 like every other bex window param.
	rec = get("/v1/services/web/deploys?createdAfter=2026-07-01T00:01:00Z&createdBefore=2026-07-01T00:04:00Z")
	if list = decodeList(t, rec); len(list) != 2 || list[0].Deploy.ID != "dep-4" || list[1].Deploy.ID != "dep-3" {
		t.Fatalf("window = %+v, want [dep-4 dep-3]", list)
	}

	// No params returns Render's first page of 20; all 5 fit here.
	rec = get("/v1/services/web/deploys")
	if list = decodeList(t, rec); len(list) != 5 {
		t.Fatalf("no params = %d rows, want all 5 (under the page)", len(list))
	}
}

// w10/m377: an unpaged REST list is Render's first page of 20, with the cursor
// that fetches the rest; an explicit limit still reaches 100.
func TestRESTUnpagedDeployListIsRendersFirstPage(t *testing.T) {
	ds := newFakeStore()
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	for i := range 25 {
		created := base.Add(time.Duration(i) * time.Minute)
		ds.byApp["srv-1"] = append([]store.Deploy{{
			ID: fmt.Sprintf("dep-%02d", i), AppID: "srv-1", Trigger: store.TriggerAPI,
			Status: store.DeployLive, CreatedAt: created, UpdatedAt: created,
		}}, ds.byApp["srv-1"]...)
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	get := func(path string) []deployWithCursor {
		return decodeList(t, newRESTHarness(t, svc)("GET", path))
	}
	first := get("/v1/services/web/deploys")
	if len(first) != core.DefaultPageLimit || first[0].Deploy.ID != "dep-24" {
		t.Fatalf("unpaged = %+v, want the newest %d from dep-24", first, core.DefaultPageLimit)
	}
	if rest := get("/v1/services/web/deploys?cursor=" + first[len(first)-1].Cursor); len(rest) != 5 || rest[0].Deploy.ID != "dep-04" {
		t.Fatalf("the cursor's page = %d rows, want the remaining 5 from dep-04", len(rest))
	}
	if all := get("/v1/services/web/deploys?limit=100"); len(all) != 25 {
		t.Fatalf("limit=100 = %d rows, want all 25", len(all))
	}
}

func TestRESTListRejectsMalformedParams(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	do := newRESTHarness(t, svc)
	get := func(path string) *httptest.ResponseRecorder { return do("GET", path) }

	for _, path := range []string{
		"/v1/services/web/deploys?createdBefore=yesterday",
		"/v1/services/web/deploys?createdAfter=not-a-time",
		"/v1/services/web/deploys?updatedBefore=not-a-time",
		"/v1/services/web/deploys?finishedAfter=not-a-time",
		"/v1/services/web/deploys?limit=abc",
		"/v1/services/web/deploys?limit=-3",
	} {
		if rec := get(path); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s: code=%d body=%s, want 400 — a malformed param must never be a silently-dropped filter", path, rec.Code, rec.Body)
		}
	}
}

func TestDeployLifecycleFiltersAndUpdatedAtMatchEverySurface(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))

	// dep-3 is the only live deploy updated after 00:01 and finished before
	// 00:03. REST returns the authoritative updatedAt on the same object.
	do := newRESTHarness(t, svc)
	rest := decodeList(t, do("GET", "/v1/services/web/deploys?status=live&updatedAfter=2026-07-01T00:01:00Z&finishedBefore=2026-07-01T00:03:00Z"))
	if len(rest) != 1 || rest[0].Deploy.ID != "dep-3" || rest[0].Deploy.UpdatedAt != "2026-07-01T00:02:30Z" {
		t.Fatalf("REST lifecycle filter = %+v, want dep-3 with stored updatedAt", rest)
	}

	schema := testSchema(t, svc)
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{
		deploys(serviceId: "web", status: ["live"], updatedAfter: "2026-07-01T00:01:00Z", finishedBefore: "2026-07-01T00:03:00Z") { id updatedAt }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL lifecycle filter: %v", res.Errors)
	}
	gql := res.Data.(map[string]any)["deploys"].([]any)
	if len(gql) != 1 || gql[0].(map[string]any)["id"] != "dep-3" || gql[0].(map[string]any)["updatedAt"] != "2026-07-01T00:02:30Z" {
		t.Fatalf("GraphQL lifecycle filter = %+v, want dep-3 with stored updatedAt", gql)
	}

	page := callListDeploys(t, newMCPSession(t, svc), map[string]any{
		"serviceId":      "web",
		"status":         []string{"live"},
		"updatedAfter":   "2026-07-01T00:01:00Z",
		"finishedBefore": "2026-07-01T00:03:00Z",
	})
	if len(page.Deploys) != 1 || page.Deploys[0].ID != "dep-3" || page.Deploys[0].UpdatedAt != "2026-07-01T00:02:30Z" {
		t.Fatalf("MCP lifecycle filter = %+v, want dep-3 with stored updatedAt", page)
	}
}

func TestDeployTimestampFormattingPreservesSubsecondTransitionOrder(t *testing.T) {
	created := time.Date(2026, 7, 15, 12, 0, 0, 100, time.UTC)
	updated := created.Add(time.Microsecond)
	got := toRenderDeploy(DeployView{CreatedAt: created, UpdatedAt: updated})
	if got.CreatedAt == got.UpdatedAt {
		t.Fatalf("createdAt=%q updatedAt=%q, want distinct serialized transition instants", got.CreatedAt, got.UpdatedAt)
	}
}

// TestUnknownStartIsMissingOnEverySurface (w4/m156): a live deploy whose start
// was never observed keeps its established missing-value encoding on every
// read alias — REST and MCP omit startedAt, GraphQL answers null
// (w3-routine/251) — and no adapter substitutes the finish or creation time.
// The evidenced control serializes its real start unchanged.
func TestUnknownStartIsMissingOnEverySurface(t *testing.T) {
	created := time.Date(2026, 10, 3, 3, 14, 52, 339929000, time.UTC)
	finished := time.Date(2026, 10, 3, 3, 15, 8, 748639000, time.UTC)
	started := time.Date(2026, 10, 3, 3, 36, 54, 304286000, time.UTC)
	ds := newFakeStore()
	ds.byApp["srv-1"] = []store.Deploy{
		{ID: "dep-known", AppID: "srv-1", Trigger: store.TriggerAPI, Status: store.DeployDeactivated,
			Image: "traefik/whoami:v1.10.1", CreatedAt: created.Add(-time.Hour), UpdatedAt: finished,
			StartedAt: &started, FinishedAt: &finished},
		{ID: "dep-unknown", AppID: "srv-1", Trigger: store.TriggerAPI, Status: store.DeployLive,
			Image: "traefik/whoami:v1.10.1", CreatedAt: created, UpdatedAt: finished, FinishedAt: &finished},
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	wantFinished := "2026-10-03T03:15:08.748639Z"
	wantStarted := "2026-10-03T03:36:54.304286Z"

	do := newRESTHarness(t, svc)
	var raw map[string]any
	if err := json.Unmarshal(do("GET", "/v1/services/web/deploys/dep-unknown").Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["startedAt"]; ok || raw["finishedAt"] != wantFinished {
		t.Errorf("REST get = %v, want startedAt omitted and finishedAt %s", raw, wantFinished)
	}
	restList := decodeList(t, do("GET", "/v1/services/web/deploys"))
	if len(restList) != 2 {
		t.Fatalf("REST list = %+v, want both deploys", restList)
	}
	for _, d := range restList {
		want := map[string]string{"dep-known": wantStarted, "dep-unknown": ""}[d.Deploy.ID]
		if d.Deploy.StartedAt != want {
			t.Errorf("REST list %s startedAt = %q, want %q", d.Deploy.ID, d.Deploy.StartedAt, want)
		}
	}

	schema := testSchema(t, svc)
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{
		unknown: deploy(serviceId: "web", deployId: "dep-unknown") { startedAt finishedAt }
		known: deploy(serviceId: "web", deployId: "dep-known") { startedAt }
		deploys(serviceId: "web") { id startedAt }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	data := res.Data.(map[string]any)
	if u := data["unknown"].(map[string]any); u["startedAt"] != nil || u["finishedAt"] != wantFinished {
		t.Errorf("GraphQL deploy = %v, want null startedAt and finishedAt %s", u, wantFinished)
	}
	if k := data["known"].(map[string]any); k["startedAt"] != wantStarted {
		t.Errorf("GraphQL evidenced deploy = %v, want startedAt %s", k, wantStarted)
	}
	gqlList := data["deploys"].([]any)
	if len(gqlList) != 2 {
		t.Fatalf("GraphQL list = %v, want both deploys", gqlList)
	}
	for _, d := range gqlList {
		row := d.(map[string]any)
		if row["id"] == "dep-unknown" && row["startedAt"] != nil {
			t.Errorf("GraphQL list unknown startedAt = %v, want null", row["startedAt"])
		}
	}

	cs := newMCPSession(t, svc)
	one, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_deploy",
		Arguments: map[string]any{"serviceId": "web", "deployId": "dep-unknown"}})
	if err != nil || one.IsError {
		t.Fatalf("get_deploy: %v isErr=%v", err, one.IsError)
	}
	var mcpRaw map[string]any
	if err := decodeStructured(one.StructuredContent, &mcpRaw); err != nil {
		t.Fatal(err)
	}
	if _, ok := mcpRaw["startedAt"]; ok || mcpRaw["finishedAt"] != wantFinished {
		t.Errorf("MCP get_deploy = %v, want startedAt omitted and finishedAt %s", mcpRaw, wantFinished)
	}
	mcpList := callListDeploys(t, cs, map[string]any{"serviceId": "web"}).Deploys
	if len(mcpList) != 2 {
		t.Fatalf("MCP list = %+v, want both deploys", mcpList)
	}
	for _, d := range mcpList {
		if d.ID == "dep-unknown" && d.StartedAt != "" {
			t.Errorf("MCP list_deploys unknown startedAt = %q, want omitted", d.StartedAt)
		}
	}
}

func TestEveryDeployStatusFilterMatchesEverySurface(t *testing.T) {
	ds := newFakeStore()
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	for i, status := range store.DeployStatuses() {
		at := base.Add(time.Duration(i) * time.Minute)
		ds.byApp["srv-1"] = append([]store.Deploy{{
			ID: fmt.Sprintf("dep-%02d", i), AppID: "srv-1", Trigger: store.TriggerAPI,
			Status: status, CreatedAt: at, UpdatedAt: at,
		}}, ds.byApp["srv-1"]...)
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	do := newRESTHarness(t, svc)
	schema := testSchema(t, svc)
	cs := newMCPSession(t, svc)

	for i, status := range store.DeployStatuses() {
		wantID := fmt.Sprintf("dep-%02d", i)
		t.Run(status, func(t *testing.T) {
			rest := decodeList(t, do("GET", "/v1/services/web/deploys?status="+status))
			if len(rest) != 1 || rest[0].Deploy.ID != wantID {
				t.Fatalf("REST status %s = %+v, want %s", status, rest, wantID)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
				RequestString: fmt.Sprintf(`{ deploys(serviceId: "web", status: ["%s"]) { id } }`, status)})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL status %s: %v", status, res.Errors)
			}
			gql := res.Data.(map[string]any)["deploys"].([]any)
			if len(gql) != 1 || gql[0].(map[string]any)["id"] != wantID {
				t.Fatalf("GraphQL status %s = %+v, want %s", status, gql, wantID)
			}
			mcpPage := callListDeploys(t, cs, map[string]any{"serviceId": "web", "status": []string{status}})
			if len(mcpPage.Deploys) != 1 || mcpPage.Deploys[0].ID != wantID {
				t.Fatalf("MCP status %s = %+v, want %s", status, mcpPage, wantID)
			}
		})
	}
}

// --- GraphQL ------------------------------------------------------------------

func testSchema(t *testing.T, s *Service) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	return schema
}

func TestGraphQLDeploysFiltersMatchREST(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	schema := testSchema(t, svc)
	ctx := context.Background()

	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ deploys(serviceId: "web", status: ["live"], createdBefore: "2026-07-01T00:04:00Z", limit: 1) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("deploys query: %v", res.Errors)
	}
	list := res.Data.(map[string]any)["deploys"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["id"] != "dep-3" {
		t.Fatalf("filtered deploys = %+v, want [dep-3]", list)
	}

	// The same filter through the Service (what REST renders) — identical set.
	want, err := svc.List(ctx, "web", ListFilter{
		Statuses: []string{"live"}, CreatedBefore: time.Date(2026, 7, 1, 0, 4, 0, 0, time.UTC), Limit: 1,
	})
	if err != nil || len(want) != 1 || want[0].ID != "dep-3" {
		t.Fatalf("Service.List = %+v (err %v) — GraphQL and REST must agree", want, err)
	}

	// A malformed timestamp is a resolver error (the REST 400), never a
	// silently-dropped filter — and an explicit negative limit is rejected the
	// same way REST rejects ?limit=-2 (only an ABSENT limit gets the default
	// store-bounded page; a zero is the first 1000,
	// TestADeployListReadsAZeroLimitAsItsFirstThousand).
	for _, q := range []string{
		`{ deploys(serviceId: "web", createdBefore: "yesterday") { id } }`,
		`{ deploys(serviceId: "web", limit: -2) { id } }`,
	} {
		if res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q}); len(res.Errors) == 0 {
			t.Errorf("%s: want a resolver error, got none", q)
		}
	}

	// Cursor pages the same keyset REST pages.
	res = graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ deploys(serviceId: "web", cursor: "dep-3") { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("cursor query: %v", res.Errors)
	}
	list = res.Data.(map[string]any)["deploys"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["id"] != "dep-2" || list[1].(map[string]any)["id"] != "dep-1" {
		t.Fatalf("cursor page = %+v, want [dep-2 dep-1]", list)
	}
}

// TestGraphQLDeploySingleRead covers w9/m1/t001: the deploy(serviceId,
// deployId) by-id field REST's GET .../deploys/{deployId} and MCP's
// get_deploy already had — found, unknown, and cross-service-owned-id, all
// through the same s.Get verb REST/MCP call, so the three surfaces cannot
// drift on fields or the not-found shape.
func TestGraphQLDeploySingleRead(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"), sampleApp("other", "srv-2"))
	schema := testSchema(t, svc)
	ctx := context.Background()

	// Found: the same DeployView fields the REST detail endpoint serves.
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ deploy(serviceId: "web", deployId: "dep-3") { id status preDeployStatus } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("deploy query: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["deploy"].(map[string]any)
	if got["id"] != "dep-3" || got["status"] != store.DeployLive {
		t.Fatalf("deploy = %+v, want id=dep-3 status=live", got)
	}

	// Cross-checked against Service.Get (what REST/MCP render) — identical.
	want, err := svc.Get(ctx, "web", "dep-3")
	if err != nil || want.ID != "dep-3" || want.Status != store.DeployLive {
		t.Fatalf("Service.Get = %+v (err %v) — GraphQL and REST/MCP must agree", want, err)
	}

	// Unknown deployId -> not-found (a resolver error), never a phantom deploy.
	res = graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ deploy(serviceId: "web", deployId: "dep-nope") { id } }`})
	if len(res.Errors) == 0 {
		t.Fatal("unknown deployId: want a not-found error, got none")
	}
	if !strings.Contains(res.Errors[0].Message, "not found") {
		t.Errorf("unknown deployId error = %q, want it to name not-found", res.Errors[0].Message)
	}

	// A deployId belonging to a DIFFERENT service must not resolve — never a
	// cross-app leak through the id alone (deploys.Service.Get's doc comment).
	res = graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ deploy(serviceId: "other", deployId: "dep-3") { id } }`})
	if len(res.Errors) == 0 {
		t.Fatal("cross-service deployId: want a not-found error, got none")
	}
}

// --- MCP ----------------------------------------------------------------------

func newMCPSession(t *testing.T, svc *Service) *mcp.ClientSession {
	t.Helper()
	return mcpSessionAs(t, svc, context.Background())
}

// listDeploysPage is list_deploys' Render text, parsed: the deploy array and
// the trailing cursor.
type listDeploysPage struct {
	Deploys []renderDeploy
	Cursor  string
}

func callListDeploys(t *testing.T, cs *mcp.ClientSession, args map[string]any) listDeploysPage {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_deploys", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_deploys(%v): %v isErr=%v", args, err, res.IsError)
	}
	rendertest.AssertRenderMCPResult(t, "list_deploys", res)
	var out listDeploysPage
	out.Cursor = rendertest.DecodeMCPListWithCursor(t, res, &out.Deploys)
	return out
}

// mcpResultText is a tool result's text contents, joined.
func mcpResultText(res *mcp.CallToolResult) string {
	var text string
	for _, content := range res.Content {
		if c, ok := content.(*mcp.TextContent); ok {
			text += c.Text
		}
	}
	return text
}

// TestMCPListDeploysPagination: with no limit, or a blank cursor alone, the
// tool lists 20 deploys, as Render's does: its schema declares 10, but its
// handler forwards no limit and the REST list's 20 stands (read live
// 2026-12-28, w6/499). The rest is paged by the result's cursor. A limit
// outside Render's 1-100 is refused, as REST refuses it (w37/m978).
func TestMCPListDeploysPagination(t *testing.T) {
	ds := newFakeStore()
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= 22; i++ {
		d := store.Deploy{
			ID: fmt.Sprintf("dep-%02d", i), AppID: "srv-1", Trigger: store.TriggerAPI,
			Status: store.DeployLive, CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}
		ds.byApp["srv-1"] = append([]store.Deploy{d}, ds.byApp["srv-1"]...)
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	cs := newMCPSession(t, svc)

	// No limit ⇒ Render's page of 20, newest first, cursor = last item.
	var page listDeploysPage
	for _, args := range []map[string]any{{"serviceId": "web", "cursor": ""}, {"serviceId": "web"}} {
		page = callListDeploys(t, cs, args)
		if len(page.Deploys) != 20 || page.Deploys[0].ID != "dep-22" || page.Cursor != "dep-03" {
			t.Fatalf("page of %v = %d deploys, cursor %q; want 20 ending at cursor dep-03", args, len(page.Deploys), page.Cursor)
		}
	}

	// The cursor fetches the remainder; its own cursor then ends the walk with
	// an empty page and an empty cursor.
	page = callListDeploys(t, cs, map[string]any{"serviceId": "web", "cursor": page.Cursor})
	if len(page.Deploys) != 2 || page.Deploys[0].ID != "dep-02" || page.Cursor != "dep-01" {
		t.Fatalf("second page = %+v, want [dep-02 dep-01]", page)
	}
	page = callListDeploys(t, cs, map[string]any{"serviceId": "web", "cursor": page.Cursor})
	if len(page.Deploys) != 0 || page.Cursor != "" {
		t.Fatalf("end of history = %+v, want an empty page with an empty cursor", page)
	}

	// An explicit limit within 1-100 is honored, both bounds included.
	if page = callListDeploys(t, cs, map[string]any{"serviceId": "web", "limit": 3}); len(page.Deploys) != 3 {
		t.Errorf("limit 3 = %d deploys", len(page.Deploys))
	}
	if page = callListDeploys(t, cs, map[string]any{"serviceId": "web", "limit": 1}); len(page.Deploys) != 1 {
		t.Errorf("limit 1 = %d deploys", len(page.Deploys))
	}
	if page = callListDeploys(t, cs, map[string]any{"serviceId": "web", "limit": 100}); len(page.Deploys) != 22 {
		t.Errorf("limit 100 = %d deploys, want all 22", len(page.Deploys))
	}
	// One outside it answers REST's refusal, relayed as Render's tool relays it
	// (w6/476), never the default page or one clamped to the cap.
	for _, limit := range []int{-1, 101, 200, 5000} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_deploys",
			Arguments: map[string]any{"serviceId": "web", "limit": limit}})
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if text := mcpResultText(res); !res.IsError || text != "received response code 400: "+coretest.LimitRefusal(limit) {
			t.Errorf("limit %d = isError %v %q, want REST's refusal", limit, res.IsError, text)
		}
	}
}

// --- cross-surface agreement (t005) --------------------------------------------

// TestDeployPaginationSurfaceParity drives the same paged query through REST,
// GraphQL, and MCP and asserts all three return the identical id sequence —
// the one-Service-three-adapters invariant, extended to w2/m31's paging.
func TestDeployPaginationSurfaceParity(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))

	// REST: limit 2, then follow the last item's cursor.
	do := newRESTHarness(t, svc)
	var restIDs []string
	cursor := ""
	for {
		path := "/v1/services/web/deploys?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		list := decodeList(t, do("GET", path))
		if len(list) == 0 {
			break
		}
		for _, item := range list {
			restIDs = append(restIDs, item.Deploy.ID)
		}
		cursor = list[len(list)-1].Cursor
	}

	// GraphQL: the same walk through deploys(serviceId, cursor, limit).
	schema := testSchema(t, svc)
	var gqlIDs []string
	cursor = ""
	for {
		q := `{ deploys(serviceId: "web", limit: 2` + map[bool]string{true: `, cursor: "` + cursor + `"`, false: ""}[cursor != ""] + `) { id } }`
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
		if len(res.Errors) > 0 {
			t.Fatalf("graphql page: %v", res.Errors)
		}
		list := res.Data.(map[string]any)["deploys"].([]any)
		if len(list) == 0 {
			break
		}
		for _, item := range list {
			gqlIDs = append(gqlIDs, item.(map[string]any)["id"].(string))
		}
		cursor = gqlIDs[len(gqlIDs)-1]
	}

	// MCP: the same walk through list_deploys' limit/cursor.
	cs := newMCPSession(t, svc)
	var mcpIDs []string
	args := map[string]any{"serviceId": "web", "limit": 2}
	for {
		page := callListDeploys(t, cs, args)
		if len(page.Deploys) == 0 {
			break
		}
		for _, d := range page.Deploys {
			mcpIDs = append(mcpIDs, d.ID)
		}
		args = map[string]any{"serviceId": "web", "limit": 2, "cursor": page.Cursor}
	}

	want := []string{"dep-5", "dep-4", "dep-3", "dep-2", "dep-1"}
	for name, got := range map[string][]string{"REST": restIDs, "GraphQL": gqlIDs, "MCP": mcpIDs} {
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s walk = %v, want %v", name, got, want)
		}
	}
}

// w2/m1010: GraphQL tells an omitted deploy bound from one sent "".
func TestFilterFromArgsRefusesABoundSentEmpty(t *testing.T) {
	for _, key := range []string{"createdBefore", "createdAfter", "updatedBefore", "updatedAfter", "finishedBefore", "finishedAfter"} {
		if _, err := filterFromArgs(map[string]any{key: ""}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("filterFromArgs(%s: \"\") = %v, want a bad request", key, err)
		}
		if _, err := filterFromArgs(map[string]any{key: "2026-07-01T00:00:00Z"}); err != nil {
			t.Errorf("filterFromArgs(%s: valid) = %v", key, err)
		}
	}
	if _, err := filterFromArgs(map[string]any{}); err != nil {
		t.Errorf("filterFromArgs(none) = %v", err)
	}
}
