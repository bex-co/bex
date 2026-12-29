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

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/routers"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/environments"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// The sandbox group tests run against the real control-plane Postgres, because
// the properties they prove (one default group per workspace, the 429 that
// never overshoots under parallel creates) are the database's: they skip
// locally without BEX_TEST_DB_URI and fail in CI, like the store's own.

func openGroupsPG(t *testing.T) *store.PGStore {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return store.NewPGStore(pool)
}

// groupFixture is the idle fixture's fake OpenSandbox and exec gateway with a
// real workspace and the real group store behind the Service.
type groupFixture struct {
	*idleFixture
	st      *store.PGStore
	ws      string
	mux     *http.ServeMux
	handler http.Handler
	// lastEnvironment is the public id of the environment the fixture created
	// last (environmentOf), for a scenario that reads it back.
	lastEnvironment string
}

func newGroupFixture(t *testing.T) *groupFixture {
	t.Helper()
	st := openGroupsPG(t)
	stamp := time.Now().UnixNano()
	tenant, err := st.CreateWorkspace(context.Background(), fmt.Sprintf("sbgroups-%d", stamp), store.PlanHobby, fmt.Sprintf("sbgroups-owner-%d", stamp))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })

	f := newIdleFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": tenant.ID}
	f.meter.keys = []store.SandboxTenantKey{{WorkspaceID: tenant.ID, APIKey: "key-a"}}
	f.svc.Templates = map[string]Template{"node": {Image: "node:20", Entrypoint: []string{"sh"}, CPU: "500m", Memory: "512Mi"}}
	f.svc.DefaultTemplate = "node"
	f.svc.Region = "oregon"
	f.svc.Groups = st
	f.svc.MaxGroups = 3
	f.svc.MaxGroupConcurrency = RenderMaxGroupConcurrency
	// The environments feature as bex-api wires it: it resolves a create's
	// environment and serves Render's environment-resources routes, which move
	// a group (w22/m603), for REST and for the group's GraphQL and MCP verb.
	envs := &environments.Service{Base: f.svc.Base, Store: st, SandboxGroups: st}
	f.svc.Environments = environments.NewCreateResolver(envs)
	f.svc.Protection = st
	f.svc.PlaceGroup = func(ctx context.Context, environmentID, groupID string, add bool) error {
		_, err := envs.ChangeResources(ctx, environmentID, []string{groupID}, add)
		return err
	}

	mux := http.NewServeMux()
	f.svc.RegisterREST(mux)
	envs.RegisterREST(mux)
	// Every response to a group operation, and to the environment-resources
	// routes that move one, is checked against the pinned Render schema. The
	// sandbox responses are not: their 20-character ids differ from Render's
	// 25 on purpose (the request gate widens the pattern, ids.Sandbox), which
	// is a recorded divergence this feature does not touch.
	contract := rendertest.Load(t).MuxMatcher(mux)
	groupsOnly := func(r *http.Request) *routers.Route {
		if !strings.HasPrefix(r.URL.Path, "/v1/sandbox-groups") && !strings.HasSuffix(r.URL.Path, "/resources") {
			return nil
		}
		return contract(r)
	}
	return &groupFixture{idleFixture: f, st: st, ws: tenant.ID, mux: mux, handler: rendertest.Wrap(t, mux, groupsOnly)}
}

// do calls the REST surface as the workspace's member.
func (f *groupFixture) do(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	return f.doAs(t, "id-a", method, path, body)
}

// doAs calls the REST surface as another subject.
func (f *groupFixture) doAs(t *testing.T, subject, method, path, body string) (int, string) {
	t.Helper()
	rec := f.record(subject, method, path, body)
	return rec.Code, rec.Body.String()
}

// record is doAs with the whole response, for a test that reads its headers.
func (f *groupFixture) record(subject, method, path, body string) *httptest.ResponseRecorder {
	return f.recordCtx(identityCtx(subject), method, path, body)
}

// recordCtx is record for the caller ctx names: a key's or an app's token.
func (f *groupFixture) recordCtx(ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

// addBox puts a sandbox of the workspace straight into OpenSandbox with no
// group binding, as a sandbox created before groups existed.
func (f *groupFixture) addBox(id, state string) {
	f.os.add(id, state, f.now.Add(-time.Minute), "0", map[string]string{metadataWorkspace: f.ws})
}

// fillDefault puts n running sandboxes with no binding into OpenSandbox, where
// they count in the workspace's default group.
func (f *groupFixture) fillDefault(n int) {
	for i := range n {
		f.addBox(fmt.Sprintf("os-fill-%04d", i), "Running")
	}
}

func (f *groupFixture) createGroup(t *testing.T, name string) Group {
	t.Helper()
	code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":%q}`, f.ws, name))
	var g Group
	if err := json.Unmarshal([]byte(body), &g); code != http.StatusCreated || err != nil {
		t.Fatalf("create group %q = %d %s", name, code, body)
	}
	return g
}

func (f *groupFixture) setLimit(t *testing.T, g Group, limit int) Group {
	t.Helper()
	code, body := f.do(t, http.MethodPatch, "/v1/sandbox-groups/"+g.ID, fmt.Sprintf(`{"concurrencyLimit":%d}`, limit))
	var out Group
	if err := json.Unmarshal([]byte(body), &out); code != http.StatusOK || err != nil {
		t.Fatalf("set limit %d = %d %s", limit, code, body)
	}
	return out
}

// create starts a sandbox in a group ("" = the default) and returns the status
// and body.
func (f *groupFixture) create(t *testing.T, groupID string) (int, string) {
	t.Helper()
	body := fmt.Sprintf(`{"ownerId":%q}`, f.ws)
	if groupID != "" {
		body = fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q}`, f.ws, groupID)
	}
	return f.do(t, http.MethodPost, "/v1/sandboxes", body)
}

// mustCreate creates a sandbox in groupID and waits for its create to settle.
func (f *groupFixture) mustCreate(t *testing.T, groupID string) Sandbox {
	t.Helper()
	code, body := f.create(t, groupID)
	var sb Sandbox
	if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
		t.Fatalf("create in %q = %d %s", groupID, code, body)
	}
	f.settleCreates()
	return sb
}

// suspend pauses a sandbox through the API, so its slot lease is cleared as in
// production, and lets the fake OpenSandbox settle it as Paused.
func (f *groupFixture) suspend(t *testing.T, sb Sandbox) {
	t.Helper()
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/suspend?ownerId="+f.ws, ""); code != http.StatusAccepted {
		t.Fatalf("suspend %s = %d %s", sb.ID, code, body)
	}
	f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.state = "Paused" })
}

func errCode(body string) string {
	var out struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal([]byte(body), &out)
	return out.Code
}

// w22/m311: Render's group routes answer in Render's shape, the first group is
// the default, names are unique, the cap and the limit clamp hold.
func TestSandboxGroupRoutes(t *testing.T) {
	f := newGroupFixture(t)

	code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"CI agents"}`, f.ws))
	if code != http.StatusCreated {
		t.Fatalf("create = %d %s", code, body)
	}
	var raw map[string]any
	_ = json.Unmarshal([]byte(body), &raw)
	// Every field of the pinned schema has a value; environmentId is an explicit null.
	for _, key := range []string{"id", "ownerId", "name", "region", "isDefault", "environmentId", "concurrencyLimit", "createdAt", "updatedAt"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("create response lacks %q: %s", key, body)
		}
	}
	// The fixture's workspace is on Hobby, whose groups Render holds to 100 each.
	if raw["environmentId"] != nil || raw["ownerId"] != f.ws || raw["region"] != "oregon" || raw["isDefault"] != true || raw["concurrencyLimit"] != float64(100) {
		t.Fatalf("first group = %s, want oregon, the workspace's default, Hobby's limit 100, no environment", body)
	}
	first := raw["id"].(string)

	second := f.createGroup(t, "Nightly")
	if second.IsDefault {
		t.Error("the second group became the default")
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"CI agents"}`, f.ws)); code != http.StatusConflict || errCode(body) != CodeSandboxGroupNameTaken {
		t.Errorf("duplicate name = %d %s, want 409 %s", code, body, CodeSandboxGroupNameTaken)
	}
	third := f.createGroup(t, "Third")
	// At the cap, the next create is Render's own 400 code.
	if code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"Fourth"}`, f.ws)); code != http.StatusBadRequest || errCode(body) != CodeSandboxGroupLimitReached {
		t.Errorf("create past the cap = %d %s, want 400 %s", code, body, CodeSandboxGroupLimitReached)
	}
	for name, tc := range map[string]struct{ body, code string }{
		"region":      {`{"ownerId":"` + f.ws + `","name":"x","region":"frankfurt"}`, CodeSandboxGroupRegionInvalid},
		"empty name":  {`{"ownerId":"` + f.ws + `","name":""}`, CodeSandboxGroupNameInvalid},
		"padded name": {`{"ownerId":"` + f.ws + `","name":" x"}`, CodeSandboxGroupNameInvalid},
		"long name":   {`{"ownerId":"` + f.ws + `","name":"` + strings.Repeat("a", 101) + `"}`, CodeSandboxGroupNameInvalid},
		"no name":     {`{"ownerId":"` + f.ws + `"}`, CodeSandboxGroupNameInvalid},
	} {
		if code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups", tc.body); code != http.StatusBadRequest || errCode(body) != tc.code {
			t.Errorf("%s = %d %s, want 400 %s", name, code, body, tc.code)
		}
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"x","region":"oregon"}`, f.ws)); code != http.StatusBadRequest || errCode(body) != CodeSandboxGroupLimitReached {
		t.Errorf("explicit oregon at the cap = %d %s, want the cap, not a region error", code, body)
	}

	// The list is newest first, pages by cursor, and each item carries its cursor.
	list := func(query string) []GroupEnvelope {
		t.Helper()
		code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups?ownerId="+f.ws+query, "")
		var out []GroupEnvelope
		if err := json.Unmarshal([]byte(body), &out); code != http.StatusOK || err != nil {
			t.Fatalf("list %s = %d %s", query, code, body)
		}
		return out
	}
	all := list("")
	if len(all) != 3 || all[0].SandboxGroup.ID != third.ID || all[2].SandboxGroup.ID != first || all[0].Cursor != third.ID {
		t.Fatalf("list = %+v, want Third, Nightly, CI agents with cursors", all)
	}
	if page := list("&limit=1"); len(page) != 1 || page[0].SandboxGroup.ID != third.ID {
		t.Fatalf("first page = %+v", page)
	}
	if page := list("&limit=2&cursor=" + third.ID); len(page) != 2 || page[0].SandboxGroup.ID != second.ID || page[1].SandboxGroup.ID != first {
		t.Fatalf("second page = %+v", page)
	}
	if page := list("&cursor=" + first); len(page) != 0 {
		t.Fatalf("page after the last = %+v, want empty", page)
	}

	// Retrieve, and the not-found / malformed answers.
	if code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+second.ID, ""); code != http.StatusOK || !strings.Contains(body, `"name":"Nightly"`) {
		t.Fatalf("retrieve = %d %s", code, body)
	}
	missing := "sbg-aaaaaaaaaaaaaaaaaaag"
	if code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+missing, ""); code != http.StatusNotFound || errCode(body) != CodeSandboxGroupNotFound {
		t.Errorf("unknown group = %d %s, want 404 %s", code, body, CodeSandboxGroupNotFound)
	}
	if code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/not-an-id", ""); code != http.StatusBadRequest || errCode(body) != CodeInvalidSandboxGroupID {
		t.Errorf("malformed id = %d %s, want 400 %s", code, body, CodeInvalidSandboxGroupID)
	}

	// PATCH answers the effective limit: a value above the workspace's
	// per-group number (Hobby's 100) is capped, a value below 1 or an absent
	// one is refused.
	if g := f.setLimit(t, second, 7); g.ConcurrencyLimit != 7 || !g.UpdatedAt.After(second.UpdatedAt) {
		t.Errorf("limit 7 = %+v", g)
	}
	if g := f.setLimit(t, second, 5000); g.ConcurrencyLimit != 100 {
		t.Errorf("limit 5000 = %d, want it capped to Hobby's 100, not refused", g.ConcurrencyLimit)
	}
	for name, tc := range map[string]string{"zero": `{"concurrencyLimit":0}`, "negative": `{"concurrencyLimit":-3}`, "absent": `{}`} {
		if code, body := f.do(t, http.MethodPatch, "/v1/sandbox-groups/"+second.ID, tc); code != http.StatusBadRequest || errCode(body) != CodeSandboxGroupLimitInvalid {
			t.Errorf("limit %s = %d %s, want 400 %s", name, code, body, CodeSandboxGroupLimitInvalid)
		}
	}
	if code, body := f.do(t, http.MethodPatch, "/v1/sandbox-groups/"+missing, `{"concurrencyLimit":2}`); code != http.StatusNotFound || errCode(body) != CodeSandboxGroupNotFound {
		t.Errorf("patch unknown group = %d %s, want 404", code, body)
	}
	if got := f.setLimit(t, second, 7); got.ConcurrencyLimit != 7 {
		t.Fatalf("limit = %d", got.ConcurrencyLimit)
	}
}

// A workspace with no group gets exactly one default the first time a sandbox
// needs one, without anyone creating it.
func TestFirstSandboxCreatesTheDefaultGroup(t *testing.T) {
	f := newGroupFixture(t)
	if code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups?ownerId="+f.ws, ""); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Fatalf("a workspace that never made a group lists %d %s, want []", code, body)
	}
	sb := f.mustCreate(t, "")
	if !strings.HasPrefix(sb.SandboxGroupID, "sbg-") {
		t.Fatalf("created sandbox = %+v, want a group", sb)
	}
	groups, err := f.st.SandboxGroups(context.Background(), f.ws)
	if err != nil || len(groups) != 1 || groups[0].ID != sb.SandboxGroupID || !groups[0].IsDefault || groups[0].Name != "Default" {
		t.Fatalf("groups = %+v (%v), want the one default, named Default", groups, err)
	}
	// More creates reuse it; the workspace still has exactly one.
	if again := f.mustCreate(t, ""); again.SandboxGroupID != sb.SandboxGroupID {
		t.Fatalf("second create in %s, want the default %s", again.SandboxGroupID, sb.SandboxGroupID)
	}
	if groups, _ = f.st.SandboxGroups(context.Background(), f.ws); len(groups) != 1 {
		t.Fatalf("%d groups after two creates, want 1", len(groups))
	}
}

// A sandbox created with a group lists under that group and not another; one
// created before groups existed belongs to the default group.
func TestSandboxesListUnderTheirGroup(t *testing.T) {
	f := newGroupFixture(t)
	def := f.createGroup(t, "default-one")
	other := f.createGroup(t, "other")
	f.addBox("os-legacy", "Running")

	inDefault := f.mustCreate(t, "")
	inOther := f.mustCreate(t, other.ID)
	if inDefault.SandboxGroupID != def.ID || inOther.SandboxGroupID != other.ID {
		t.Fatalf("created in %s and %s, want %s and %s", inDefault.SandboxGroupID, inOther.SandboxGroupID, def.ID, other.ID)
	}

	listIDs := func(query string) []string {
		t.Helper()
		code, body := f.do(t, http.MethodGet, "/v1/sandboxes?ownerId="+f.ws+query, "")
		var items []SandboxEnvelope
		if err := json.Unmarshal([]byte(body), &items); code != http.StatusOK || err != nil {
			t.Fatalf("list%s = %d %s", query, code, body)
		}
		var out []string
		for _, item := range items {
			out = append(out, item.Sandbox.ID+"@"+item.Sandbox.SandboxGroupID)
		}
		return out
	}
	if got := listIDs("&sandboxGroupId=" + other.ID); len(got) != 1 || got[0] != inOther.ID+"@"+other.ID {
		t.Errorf("list in the other group = %v, want only %s", got, inOther.ID)
	}
	got := listIDs("&sandboxGroupId=" + def.ID)
	if len(got) != 2 || !slices.Contains(got, inDefault.ID+"@"+def.ID) || !slices.Contains(got, "os-legacy@"+def.ID) {
		t.Errorf("list in the default group = %v, want the new sandbox and the pre-groups one", got)
	}
	if all := listIDs(""); len(all) != 3 {
		t.Errorf("unfiltered list = %v, want all three", all)
	}
	// A get carries the group too.
	if code, body := f.do(t, http.MethodGet, "/v1/sandboxes/"+inOther.ID+"?ownerId="+f.ws, ""); code != http.StatusOK || !strings.Contains(body, `"sandboxGroupId":"`+other.ID+`"`) {
		t.Errorf("get = %d %s, want its group", code, body)
	}

	// A group that is not this workspace's, or not a group id, is refused.
	if code, body := f.do(t, http.MethodGet, "/v1/sandboxes?ownerId="+f.ws+"&sandboxGroupId=sbg-aaaaaaaaaaaaaaaaaaag", ""); code != http.StatusNotFound || errCode(body) != CodeSandboxGroupNotFound {
		t.Errorf("list in an unknown group = %d %s, want 404 %s", code, body, CodeSandboxGroupNotFound)
	}
	if code, body := f.create(t, "sbg-aaaaaaaaaaaaaaaaaaag"); code != http.StatusNotFound || errCode(body) != CodeSandboxGroupNotFound {
		t.Errorf("create in an unknown group = %d %s, want 404", code, body)
	}
	if f.os.count("Running") != 3 {
		t.Errorf("%d sandboxes running, want 3: a refused create must start nothing", f.os.count("Running"))
	}
}

// Agent-session sandboxes are not Render sandboxes: no group, never counted.
func TestAgentSessionSandboxesHaveNoGroupAndDoNotCount(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "g")
	f.setLimit(t, g, 1)
	f.os.add("os-agent", "Running", f.now.Add(-time.Minute), "0", map[string]string{metadataWorkspace: f.ws, metadataAgentSession: "ags-1"})
	if code, body := f.create(t, g.ID); code != http.StatusCreated {
		t.Fatalf("create with an agent-session sandbox running = %d %s, want it uncounted", code, body)
	}
	code, body := f.do(t, http.MethodGet, "/v1/sandboxes?ownerId="+f.ws, "")
	var items []SandboxEnvelope
	if err := json.Unmarshal([]byte(body), &items); code != http.StatusOK || err != nil {
		t.Fatal(code, body)
	}
	for _, item := range items {
		if item.Sandbox.ID == "os-agent" && item.Sandbox.SandboxGroupID != "" {
			t.Errorf("an agent-session sandbox reports group %s", item.Sandbox.SandboxGroupID)
		}
	}
}

// The scenario Render documents: at the limit a create answers 429; a suspended
// sandbox does not count, so suspending one makes room; resuming a sandbox
// needs room too; lowering the limit stops nothing.
func TestConcurrencyLimitOnCreateAndResume(t *testing.T) {
	f := newGroupFixture(t)
	f.svc.Metrics = NewMetrics(prometheus.NewRegistry())
	g := f.createGroup(t, "limited")
	f.setLimit(t, g, 2)

	a := f.mustCreate(t, g.ID)
	b := f.mustCreate(t, g.ID)
	code, body := f.create(t, g.ID)
	if code != http.StatusTooManyRequests || errCode(body) != CodeSandboxGroupConcurrencyLimit {
		t.Fatalf("third create = %d %s, want 429 %s", code, body, CodeSandboxGroupConcurrencyLimit)
	}
	if !strings.Contains(body, g.ID) || !strings.Contains(body, `"concurrencyLimit":2`) {
		t.Errorf("the 429 does not name the group and its limit: %s", body)
	}
	if n := f.os.count("Running"); n != 2 {
		t.Fatalf("%d sandboxes running after a refused create, want 2", n)
	}

	// Suspending one frees a slot: suspended sandboxes do not count.
	f.suspend(t, a)
	c := f.mustCreate(t, g.ID)

	// Resuming the suspended one now needs a slot, and there is none.
	code, body = f.do(t, http.MethodPost, "/v1/sandboxes/"+a.ID+"/resume?ownerId="+f.ws, "")
	if code != http.StatusTooManyRequests || errCode(body) != CodeSandboxGroupConcurrencyLimit {
		t.Fatalf("resume at the limit = %d %s, want 429 %s", code, body, CodeSandboxGroupConcurrencyLimit)
	}
	if got := f.os.state(f.os.idOf(a.ID)); got != "Paused" {
		t.Fatalf("the refused resume left the sandbox %s, want Paused", got)
	}
	for _, call := range f.os.lifecycleCalls() {
		if strings.HasPrefix(call, "resume") {
			t.Fatalf("the refused resume reached OpenSandbox: %v", f.os.lifecycleCalls())
		}
	}

	// Terminating another makes room, and the same resume succeeds.
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+b.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s", code, body)
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+a.ID+"/resume?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("resume with room = %d %s, want it admitted", code, body)
	}
	_ = c

	// Lowering the limit below the running count stops nothing, and refuses
	// every new one until the count falls below it.
	running := f.os.count("Running", "Resuming")
	if running != 2 {
		t.Fatalf("%d sandboxes active, want 2", running)
	}
	f.setLimit(t, g, 1)
	if got := f.os.count("Running", "Resuming"); got != running {
		t.Fatalf("lowering the limit changed the active sandboxes from %d to %d", running, got)
	}
	if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests {
		t.Fatalf("create above a lowered limit = %d %s, want 429", code, body)
	}
	// Each refusal was counted by what refused it, and none as a create failure.
	for labels, want := range map[[2]string]float64{{"group", "create"}: 2, {"group", "resume"}: 1} {
		if got := testutil.ToFloat64(f.svc.Metrics.refusals.WithLabelValues(labels[0], labels[1])); got != want {
			t.Errorf("refusals%v = %v, want %v", labels, got, want)
		}
	}
	if got := testutil.ToFloat64(f.svc.Metrics.creates.WithLabelValues(outcomeFailed)); got != 0 {
		t.Errorf("a refused create counted as %v failure(s)", got)
	}
}

// Every path that resumes a suspended sandbox is held to the limit: the
// explicit resume, and the exec and the two connect-token mints that wake it.
func TestImplicitResumeIsHeldToTheLimit(t *testing.T) {
	for _, route := range []struct{ name, method, path, body string }{
		{"exec", http.MethodPost, "/exec", `{"command":"true"}`},
		{"run token", http.MethodPost, "/runs/stream/token", `{"command":"true"}`},
		{"file token", http.MethodPost, "/files/upload/token?path=rel/f.txt", ""},
	} {
		t.Run(route.name, func(t *testing.T) {
			f := newGroupFixture(t)
			f.svc.Exec.FileGatewayURL = f.svc.Exec.GatewayURL + "/sandbox-files"
			g := f.createGroup(t, "limited")
			f.setLimit(t, g, 1)
			asleep := f.mustCreate(t, g.ID)
			f.suspend(t, asleep)
			f.mustCreate(t, g.ID) // takes the only slot

			path := "/v1/sandboxes/" + asleep.ID + route.path
			sep := "?"
			if strings.Contains(path, "?") {
				sep = "&"
			}
			code, body := f.do(t, route.method, path+sep+"ownerId="+f.ws, route.body)
			if code != http.StatusTooManyRequests || errCode(body) != CodeSandboxGroupConcurrencyLimit {
				t.Fatalf("%s on a suspended sandbox at the limit = %d %s, want 429 %s", route.name, code, body, CodeSandboxGroupConcurrencyLimit)
			}
			for _, call := range f.os.lifecycleCalls() {
				if strings.HasPrefix(call, "resume") {
					t.Fatalf("%s resumed a sandbox of a group at its limit: %v", route.name, f.os.lifecycleCalls())
				}
			}
			if got := f.os.state(f.os.idOf(asleep.ID)); got != "Paused" {
				t.Fatalf("%s left the sandbox %s, want Paused", route.name, got)
			}
		})
	}
}

// A request to a suspended sandbox's public URL is held to the limit as an exec
// is (w8-routine/m990): in a group at its limit the resolve wakes nothing and
// answers the sandbox suspended, so the edge answers 503 at once. Once a slot
// is free, the same request wakes it.
func TestPortWakeIsHeldToTheLimit(t *testing.T) {
	f := newGroupFixture(t)
	f.svc.ExposedPorts = f.st
	f.svc.Keys = &byIDKeys{keys: map[string]string{f.ws: "key-a"}}
	f.svc.Pods = podReader(t)
	g := f.createGroup(t, "limited")
	f.setLimit(t, g, 1)
	asleep := f.mustCreate(t, g.ID)
	if _, exceeded, err := f.st.ExposeSandboxPort(context.Background(), f.ws, asleep.ID, 8080, 10); err != nil || exceeded {
		t.Fatalf("expose = %v, %v", exceeded, err)
	}
	f.suspend(t, asleep)
	other := f.mustCreate(t, g.ID) // takes the only slot

	if code, target := wakeOverHTTP(t, f.svc, asleep.ID, 8080); code != http.StatusOK || target.Status != string(StatusSuspended) {
		t.Fatalf("a URL request at the limit = %d %+v, want suspended", code, target)
	}
	for _, call := range f.os.lifecycleCalls() {
		if strings.HasPrefix(call, "resume") {
			t.Fatalf("a URL request resumed a sandbox of a group at its limit: %v", f.os.lifecycleCalls())
		}
	}
	if got := f.os.state(f.os.idOf(asleep.ID)); got != "Paused" {
		t.Fatalf("the refused wake left the sandbox %s, want Paused", got)
	}

	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+other.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s", code, body)
	}
	f.now = f.now.Add(resumeRetryInterval)
	if code, target := wakeOverHTTP(t, f.svc, asleep.ID, 8080); code != http.StatusOK || target.Status != string(StatusResuming) {
		t.Fatalf("a URL request with room = %d %+v, want resuming", code, target)
	}
	if got := f.os.state(f.os.idOf(asleep.ID)); got != "Resuming" {
		t.Fatalf("the wake left the sandbox %s, want Resuming", got)
	}
}

// A sandbox that is not running does not make the exec route 429 when there is
// room: the same wake-on-exec succeeds once a slot is free.
func TestImplicitResumeSucceedsWithRoom(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "roomy")
	f.setLimit(t, g, 1)
	asleep := f.mustCreate(t, g.ID)
	f.suspend(t, asleep)
	code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+asleep.ID+"/exec?ownerId="+f.ws, `{"command":"true"}`)
	if code != http.StatusOK || !strings.Contains(body, "marker") {
		t.Fatalf("exec on a suspended sandbox with room = %d %s, want it woken and run", code, body)
	}
}

// However many creates race for the last slots, no more than the limit start.
func TestParallelCreatesNeverExceedTheLimit(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "racy")
	const limit, racers = 3, 24
	f.setLimit(t, g, limit)
	f.os.mu.Lock()
	f.os.createDelay = 20 * time.Millisecond // a pod takes time to start, so the list lags the admissions
	f.os.mu.Unlock()

	var created, refused atomic.Int32
	var wg sync.WaitGroup
	for range racers {
		wg.Go(func() {
			switch code, body := f.create(t, g.ID); {
			case code == http.StatusCreated:
				created.Add(1)
			case code == http.StatusTooManyRequests && errCode(body) == CodeSandboxGroupConcurrencyLimit:
				refused.Add(1)
			default:
				t.Errorf("create = %d %s", code, body)
			}
		})
	}
	wg.Wait()
	if created.Load() != limit || refused.Load() != racers-limit || f.os.count("Running") != limit {
		t.Fatalf("created %d, refused %d, running %d of %d racers; want exactly %d created", created.Load(), refused.Load(), f.os.count("Running"), racers, limit)
	}
}

// Parallel resumes are admitted the same way, including while OpenSandbox's
// list still reads an accepted resume as suspended.
func TestParallelResumesNeverExceedTheLimit(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "wake")
	f.setLimit(t, g, 3)
	f.mustCreate(t, g.ID) // one running, holding a slot
	var asleep []Sandbox
	for range 4 {
		sb := f.mustCreate(t, g.ID)
		f.suspend(t, sb)
		f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.lag = true })
		asleep = append(asleep, sb)
	}

	var admitted, refused atomic.Int32
	var wg sync.WaitGroup
	for _, sb := range asleep {
		wg.Go(func() {
			switch code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/resume?ownerId="+f.ws, ""); {
			case code == http.StatusNoContent:
				admitted.Add(1)
			case code == http.StatusTooManyRequests:
				refused.Add(1)
			default:
				t.Errorf("resume = %d %s", code, body)
			}
		})
	}
	wg.Wait()
	// The fake accepted every admitted resume but still lists those sandboxes as
	// Paused (lag): only the lease keeps them counted.
	if admitted.Load() != 2 || refused.Load() != 2 {
		t.Fatalf("admitted %d, refused %d resumes, want 2 admitted into the 2 free slots", admitted.Load(), refused.Load())
	}
	// A repeat of an admitted resume is not refused for holding its own slot.
	for _, sb := range asleep {
		code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/resume?ownerId="+f.ws, "")
		if code == http.StatusTooManyRequests {
			continue // the two refused ones stay refused
		}
		if code != http.StatusNoContent {
			t.Fatalf("repeat resume = %d %s", code, body)
		}
	}
}

// A sandbox that was accepted for resume but still reads suspended holds its
// slot for the lease, so the list's lag cannot let another create take it; and a
// resume that silently did nothing cannot hold the slot past the lease.
func TestSlotLeaseCoversListLagAndExpires(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "lease")
	f.setLimit(t, g, 1)
	sb := f.mustCreate(t, g.ID)
	f.suspend(t, sb)
	f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.lag = true })
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/resume?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("resume = %d %s", code, body)
	}
	// OpenSandbox accepted it but still lists it Paused: the slot is still taken.
	if got := f.os.state(f.os.idOf(sb.ID)); got != "Paused" {
		t.Fatalf("fixture: the box reads %s, want Paused (lag)", got)
	}
	if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests {
		t.Fatalf("create while an accepted resume is not listed yet = %d %s, want 429", code, body)
	}
	// Past the lease with the list still saying Paused, nothing holds the slot.
	f.now = f.now.Add(settleLease + time.Second)
	if code, body := f.create(t, g.ID); code != http.StatusCreated {
		t.Fatalf("create after the lease ended = %d %s, want the slot free", code, body)
	}
}

// An admitted create or resume that then fails gives its slot back.
func TestFailedCreateFreesItsSlot(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "failing")
	f.setLimit(t, g, 1)
	f.os.mu.Lock()
	f.os.createStatus, f.os.createBody = http.StatusInternalServerError, "boom"
	f.os.mu.Unlock()
	if code, body := f.create(t, g.ID); code < 500 {
		t.Fatalf("failing create = %d %s", code, body)
	}
	members, err := f.st.SandboxGroupMembers(context.Background(), f.ws)
	if err != nil || len(members) != 0 {
		t.Fatalf("a failed create left bindings %v (%v)", members, err)
	}
	f.os.mu.Lock()
	f.os.createStatus = 0
	f.os.mu.Unlock()
	if code, body := f.create(t, g.ID); code != http.StatusCreated {
		t.Fatalf("create after a failed one = %d %s, want the slot free", code, body)
	}
}

// A create that timed out waiting for its pod may still come up, so its slot
// stays reserved until the lease ends; it is not handed to the next create.
func TestPodReadyTimeoutKeepsTheSlotUntilItsLeaseEnds(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "slow")
	f.setLimit(t, g, 1)
	f.os.mu.Lock()
	f.os.createStatus, f.os.createBody = http.StatusInternalServerError, podReadyTimeoutCode
	f.os.mu.Unlock()
	if code, body := f.create(t, g.ID); code < 400 {
		t.Fatalf("timed-out create = %d %s", code, body)
	}
	f.os.mu.Lock()
	f.os.createStatus = 0
	f.os.mu.Unlock()
	if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests {
		t.Fatalf("create while a timed-out one may still start = %d %s, want 429", code, body)
	}
	f.now = f.now.Add(createLease + time.Minute)
	if code, body := f.create(t, g.ID); code != http.StatusCreated {
		t.Fatalf("create after the lease ended = %d %s, want it admitted", code, body)
	}
}

// Terminating frees the slot at once, even inside the post-create lease.
func TestTerminateFreesTheSlotImmediately(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "term")
	f.setLimit(t, g, 1)
	sb := f.mustCreate(t, g.ID)
	if code, _ := f.create(t, g.ID); code != http.StatusTooManyRequests {
		t.Fatal("the second create was not refused")
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s", code, body)
	}
	if code, body := f.create(t, g.ID); code != http.StatusCreated {
		t.Fatalf("create after terminating = %d %s, want the slot free", code, body)
	}
}

// The workspace cap spans groups; suspended sandboxes do not count toward it.
func TestWorkspaceCapSpansGroups(t *testing.T) {
	f := newGroupFixture(t)
	f.svc.MaxActive = 3
	a, b := f.createGroup(t, "a"), f.createGroup(t, "b")
	first := f.mustCreate(t, a.ID)
	f.mustCreate(t, a.ID)
	f.mustCreate(t, b.ID)
	for _, g := range []Group{a, b} {
		code, body := f.create(t, g.ID)
		if code != http.StatusTooManyRequests || errCode(body) != CodeSandboxWorkspaceConcurrencyLimit {
			t.Fatalf("create in %s at the workspace cap = %d %s, want 429 %s", g.Name, code, body, CodeSandboxWorkspaceConcurrencyLimit)
		}
	}
	// Suspending one frees a workspace slot for either group.
	if code, _ := f.do(t, http.MethodPost, "/v1/sandboxes/"+first.ID+"/suspend?ownerId="+f.ws, ""); code != http.StatusAccepted {
		t.Fatal("suspend failed")
	}
	f.os.set(f.os.idOf(first.ID), func(b *fakeBox) { b.state = "Paused" })
	f.mustCreate(t, b.ID)
	// And the sandbox that was suspended cannot come back while the workspace is full.
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+first.ID+"/resume?ownerId="+f.ws, ""); code != http.StatusTooManyRequests || errCode(body) != CodeSandboxWorkspaceConcurrencyLimit {
		t.Fatalf("resume at the workspace cap = %d %s, want 429 %s", code, body, CodeSandboxWorkspaceConcurrencyLimit)
	}
}

// w22/039, w41/002: the plan's number caps each group, not the workspace's
// total, as Render's does: render.com/docs/sandboxes-limits § Sandbox
// concurrency limits (read 2026-12-21) gives 100 per group on Hobby, 5,000 on
// Pro and 10,000 on Scale, and answers 429 "while a group is at or above its
// concurrency limit". So a Hobby workspace whose default group holds 100 still
// starts sandboxes in its second group, where the workspace total bex counted
// before (w7/069) refused the 101st, and a Pro group's 5,000th sandbox starts
// where its 5,001st answers 429. The number is read from the workspace's stored
// plan at each admission and each read, caps a group's own limit without
// rewriting it, and a plan that cannot be read admits nothing.
func TestGroupCapFollowsThePlan(t *testing.T) {
	f := newGroupFixture(t)
	f.svc.Base.Plans = f.st            // the fixture's workspace is on Hobby
	def := f.createGroup(t, "default") // the first group is the default, where unbound sandboxes count
	g := f.createGroup(t, "g")
	refusedAt := func(t *testing.T, group Group, want int) {
		t.Helper()
		code, body := f.create(t, group.ID)
		var out struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Params  map[string]any `json:"params"`
		}
		_ = json.Unmarshal([]byte(body), &out)
		if code != http.StatusTooManyRequests || out.Code != CodeSandboxGroupConcurrencyLimit ||
			out.Params["sandboxGroupId"] != group.ID || out.Params["concurrencyLimit"] != float64(want) ||
			!strings.Contains(out.Message, strconv.Quote(group.Name)) {
			t.Fatalf("create in %s past its limit = %d %s, want 429 %s naming the group and limit %d", group.Name, code, body, CodeSandboxGroupConcurrencyLimit, want)
		}
	}
	limitOf := func(t *testing.T, group Group) int {
		t.Helper()
		code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+group.ID, "")
		var got Group
		if err := json.Unmarshal([]byte(body), &got); code != http.StatusOK || err != nil {
			t.Fatalf("retrieve %s = %d %s", group.Name, code, body)
		}
		return got.ConcurrencyLimit
	}
	running := func() int { return f.os.count("Running") }
	filled := 0
	fill := func(n int) { // unbound sandboxes count in the default group
		for range n {
			filled++
			f.addBox(fmt.Sprintf("os-fill-%04d", filled), "Running")
		}
	}

	hobby := core.ConcurrentSandboxes(store.PlanHobby)
	if def.ConcurrencyLimit != hobby || limitOf(t, g) != hobby {
		t.Fatalf("Hobby groups read %d and %d, want Render's %d each", def.ConcurrencyLimit, limitOf(t, g), hobby)
	}
	fill(hobby)
	refusedAt(t, def, hobby)
	// The second group has its own 100, so the workspace runs past 100.
	f.mustCreate(t, g.ID)
	f.mustCreate(t, g.ID)
	if running() != hobby+2 {
		t.Fatalf("running = %d, want %d", running(), hobby+2)
	}
	// A limit set above the plan's number answers and holds the plan's number.
	if got := f.setLimit(t, g, 500); got.ConcurrencyLimit != hobby {
		t.Fatalf("a Hobby group's limit set to 500 = %d, want %d", got.ConcurrencyLimit, hobby)
	}

	// The same workspace on Pro: the default group has room up to 5,000, and
	// the 500 set on Hobby takes effect without being set again.
	plan := store.PlanPro
	f.svc.Base.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
	pro := core.ConcurrentSandboxes(store.PlanPro)
	if limitOf(t, def) != pro || limitOf(t, g) != 500 {
		t.Fatalf("on Pro the groups read %d and %d, want %d and 500", limitOf(t, def), limitOf(t, g), pro)
	}
	fill(pro - hobby - 1)
	f.mustCreate(t, def.ID)
	refusedAt(t, def, pro)
	f.mustCreate(t, g.ID) // the workspace holds more than 5,000

	// Render has no total across groups; a platform ceiling adds one, and
	// only then does the workspace refuse.
	f.svc.MaxActive = 500
	if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests || errCode(body) != CodeSandboxWorkspaceConcurrencyLimit {
		t.Fatalf("create under a platform ceiling of 500 = %d %s, want 429 %s", code, body, CodeSandboxWorkspaceConcurrencyLimit)
	}
	f.svc.MaxActive = 0

	// A workspace whose plan cannot be read is not admitted on a guess, and
	// its groups' limits are not reported on one.
	f.svc.Base.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
		return "", errors.New("plan store down")
	})
	before := running()
	if code, body := f.create(t, g.ID); code < http.StatusInternalServerError {
		t.Fatalf("create with an unreadable plan = %d %s, want a 5xx", code, body)
	}
	if running() != before {
		t.Fatal("a create with an unreadable plan started a sandbox")
	}
	if code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+g.ID, ""); code < http.StatusInternalServerError {
		t.Fatalf("retrieve with an unreadable plan = %d %s, want a 5xx", code, body)
	}
}

func TestCountSlots(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	future, past := now.Add(time.Minute), now.Add(-time.Minute)
	box := func(public, state string, extra map[string]string) osSandbox {
		md := map[string]string{
			metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
			metadataNetworkPolicy: string(NetworkPolicyDenyAll), metadataPublicID: public,
		}
		for k, v := range extra {
			md[k] = v
		}
		raw := osSandbox{ID: "os-" + public, Metadata: md}
		raw.Status.State = state
		return raw
	}
	members := map[string]store.SandboxGroupMember{
		"sbx-run":      {GroupID: "g1"},
		"sbx-asleep":   {GroupID: "g1"},
		"sbx-woken":    {GroupID: "g1", LeaseUntil: &future}, // resume accepted, list still Paused
		"sbx-stale":    {GroupID: "g1", LeaseUntil: &past},   // an expired lease holds nothing
		"sbx-err":      {GroupID: "g1", LeaseUntil: &future}, // errored never counts
		"sbx-pending":  {GroupID: "g2", LeaseUntil: &future}, // reserved, not listed yet
		"sbx-vanished": {GroupID: "g2", LeaseUntil: &past},
		"sbx-dropped":  {GroupID: "g2", LeaseUntil: &future}, // ended during its create, its lease left behind
	}
	live := []osSandbox{
		box("sbx-run", "Running", nil),
		box("sbx-asleep", "Paused", nil),
		box("sbx-woken", "Paused", nil),
		box("sbx-stale", "Paused", nil),
		box("sbx-err", "Failed", nil),
		box("sbx-creating", "Creating", nil),                                      // bound to nothing: default group
		box("sbx-suspending", "Pausing", map[string]string{}),                     // still holds its pod
		box("sbx-resuming", "Resuming", nil),                                      // in flight
		box("sbx-agent", "Running", map[string]string{metadataAgentSession: "x"}), // never counted
		box("sbx-foreign", "Running", map[string]string{metadataWorkspace: "tea-b"}),
		box("sbx-ended", "Pending", nil), // ended during its create, which goes on
	}
	ended := map[string]bool{"sbx-ended": true, "sbx-dropped": true}
	got := countSlots(live, "tea-a", members, ended, "gdef", now)
	// g1: run + woken. g2: pending. gdef: creating + suspending + resuming.
	if got.byGroup["g1"] != 2 || got.byGroup["g2"] != 1 || got.byGroup["gdef"] != 3 || got.workspace != 6 {
		t.Fatalf("ledger = %+v, want g1=2 g2=1 gdef=3 across 6", got)
	}
	for _, id := range []string{"sbx-asleep", "sbx-stale", "sbx-err", "sbx-vanished", "sbx-agent", "sbx-foreign", "sbx-ended", "sbx-dropped"} {
		if got.holders[id] {
			t.Errorf("%s holds a slot", id)
		}
	}
	for _, id := range []string{"sbx-run", "sbx-woken", "sbx-pending", "sbx-creating", "sbx-suspending", "sbx-resuming"} {
		if !got.holders[id] {
			t.Errorf("%s holds no slot", id)
		}
	}
}

// Which statuses count is the one decision Render's docs leave open; this pins
// bex's reading so a change to it is a visible one.
func TestHoldsSlotStatus(t *testing.T) {
	for status, want := range map[Status]bool{
		StatusCreating: true, StatusRunning: true, StatusSuspending: true, StatusResuming: true,
		StatusSuspended: false, StatusErrored: false, StatusTerminated: false,
	} {
		if got := holdsSlotStatus(status); got != want {
			t.Errorf("holdsSlotStatus(%s) = %v, want %v", status, got, want)
		}
	}
}

func TestGroupValidators(t *testing.T) {
	for _, name := range []string{"CI agents", "a", strings.Repeat("é", 100), "emoji ✨"} {
		if err := validateGroupName(name); err != nil {
			t.Errorf("name %q refused: %v", name, err)
		}
	}
	for _, name := range []string{"", " lead", "trail ", strings.Repeat("a", 101), "tab\there", "nul\x00", "line sep"} {
		err := validateGroupName(name)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != CodeSandboxGroupNameInvalid {
			t.Errorf("name %q = %v, want %s", name, err, CodeSandboxGroupNameInvalid)
		}
	}
	svc := &Service{MaxGroupConcurrency: RenderMaxGroupConcurrency}
	if svc.clampLimit(50000) != 10000 || svc.clampLimit(7) != 7 || svc.newGroupLimit() != 10000 {
		t.Error("clamp or default limit is wrong with Render's ceiling of 10,000")
	}
	low := &Service{MaxGroupConcurrency: 50}
	if low.newGroupLimit() != 50 || low.clampLimit(1000) != 50 || low.effectiveLimit(store.SandboxGroup{ConcurrencyLimit: 400}, 1000) != 50 {
		t.Error("a ceiling below Render's 10,000 must cap the default, a requested value and a stored one")
	}
	// w22/039: the plan's per-group number caps a stored limit above it, and a
	// stored limit below it stands.
	if svc.effectiveLimit(store.SandboxGroup{ConcurrencyLimit: 1000}, 100) != 100 || svc.effectiveLimit(store.SandboxGroup{ConcurrencyLimit: 7}, 100) != 7 {
		t.Error("the plan's per-group number must cap a group's limit, and a lower limit must stand")
	}
	if (&Service{}).clampLimit(1<<40) != 1<<31-1 {
		t.Error("with no ceiling a limit must still fit the column")
	}
}

// w41/002: under the default ceiling a new group is held to its plan's number,
// Render's "Default concurrent sandboxes per group" (render.com/pricing, read
// 2026-12-21): 100 on Hobby, 5,000 on Pro, 10,000 on Scale, and Scale's on
// Enterprise, whose cell is "Custom". A ceiling an operator lowers still wins.
func TestGroupCapIsThePlansPerGroupNumber(t *testing.T) {
	ctx := context.Background()
	for plan, want := range map[string]int{
		store.PlanHobby: 100, store.PlanPro: 5000, store.PlanScale: 10000, store.PlanEnterprise: 10000,
	} {
		svc := &Service{
			Base:                &core.Base{Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })},
			MaxGroupConcurrency: RenderMaxGroupConcurrency,
		}
		groupCap, err := svc.groupCap(ctx, "tea-a")
		if err != nil || groupCap != want {
			t.Errorf("groupCap on %s = %d, %v; want %d", plan, groupCap, err, want)
		}
		if got := svc.effectiveLimit(store.SandboxGroup{ConcurrencyLimit: svc.newGroupLimit()}, groupCap); got != want {
			t.Errorf("a new group on %s reads %d, want %d", plan, got, want)
		}
		svc.MaxGroupConcurrency = 1000
		if groupCap, _ := svc.groupCap(ctx, "tea-a"); groupCap != min(want, 1000) {
			t.Errorf("groupCap on %s under a 1,000 ceiling = %d, want %d", plan, groupCap, min(want, 1000))
		}
	}
}

// busyGroups is a group store whose admission lock is never free.
type busyGroups struct{ GroupStore }

func (busyGroups) WithSandboxAdmission(context.Context, string, func(store.SandboxAdmission) error) error {
	return store.ErrSandboxAdmissionBusy
}

// An admission that waited too long for its workspace's lock is a retryable 503,
// not a 500 and not a 429.
func TestBusyAdmissionIsARetryable503(t *testing.T) {
	svc := &Service{Groups: busyGroups{}}
	_, _, err := svc.admit(context.Background(), "", "tea-a", "sbx-1", "create", createLease,
		func(_ store.SandboxAdmission, _ map[string]store.SandboxGroupMember, defaultGroup store.SandboxGroup) (store.SandboxGroup, error) {
			return defaultGroup, nil
		})
	if !errors.Is(err, core.ErrUnavailable) || !hasCode(err, CodeSandboxAdmissionBusy) || errors.Is(err, core.ErrTooManyRequests) {
		t.Fatalf("admit = %v, want a 503 %s", err, CodeSandboxAdmissionBusy)
	}
}

// w32/016: a sandbox and its group read the same region, the platform's as
// services read it; Render's `oregon` is still accepted on a group create,
// and a sandbox create's region does not change what it reads.
func TestASandboxAndItsGroupReadTheSameRegion(t *testing.T) {
	f := newGroupFixture(t)
	f.svc.Region = "frankfurt"
	for _, region := range []string{"", "oregon", "frankfurt"} {
		body := fmt.Sprintf(`{"ownerId":%q,"name":"g-%s","region":%q}`, f.ws, region, region)
		if region == "" {
			body = fmt.Sprintf(`{"ownerId":%q,"name":"g-none"}`, f.ws)
		}
		code, out := f.do(t, http.MethodPost, "/v1/sandbox-groups", body)
		var g Group
		if err := json.Unmarshal([]byte(out), &g); code != http.StatusCreated || err != nil || g.Region != "frankfurt" {
			t.Fatalf("create group with region %q = %d %s, want 201 in frankfurt", region, code, out)
		}
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"x","region":"virginia"}`, f.ws)); code != http.StatusBadRequest || errCode(body) != CodeSandboxGroupRegionInvalid {
		t.Fatalf("create group in virginia = %d %s, want 400 %s", code, body, CodeSandboxGroupRegionInvalid)
	}
	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"region":"oregon"}`, f.ws))
	var sb Sandbox
	if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
		t.Fatalf("create sandbox = %d %s", code, body)
	}
	code, body = f.do(t, http.MethodGet, "/v1/sandbox-groups/"+sb.SandboxGroupID, "")
	var g Group
	if err := json.Unmarshal([]byte(body), &g); code != http.StatusOK || err != nil {
		t.Fatalf("get group = %d %s", code, body)
	}
	if sb.Region != "frankfurt" || g.Region != sb.Region {
		t.Fatalf("sandbox reads %q and its group %q, want both frankfurt", sb.Region, g.Region)
	}
}

type unitGroupStore struct {
	GroupStore
	mu     sync.Mutex
	groups map[string]store.SandboxGroup
}

func (u *unitGroupStore) SandboxGroup(_ context.Context, ws, id string) (store.SandboxGroup, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	g, ok := u.groups[id]
	if !ok || g.WorkspaceID != ws {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}

func (u *unitGroupStore) SandboxGroupWorkspace(_ context.Context, id string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	g, ok := u.groups[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return g.WorkspaceID, nil
}

func (u *unitGroupStore) UpdateSandboxGroup(_ context.Context, ws, id string, name *string, limit *int) (store.SandboxGroup, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	g, ok := u.groups[id]
	if !ok || g.WorkspaceID != ws {
		return store.SandboxGroup{}, false, store.ErrNotFound
	}
	newName := g.Name
	if name != nil {
		newName = *name
	}
	newLimit := g.ConcurrencyLimit
	if limit != nil {
		newLimit = *limit
	}
	if newName == g.Name && newLimit == g.ConcurrencyLimit {
		return g, false, nil
	}
	for otherID, other := range u.groups {
		if otherID != id && other.WorkspaceID == ws && other.Name == newName {
			return store.SandboxGroup{}, false, store.ErrSandboxGroupNameTaken
		}
	}
	g.Name = newName
	g.ConcurrencyLimit = newLimit
	g.UpdatedAt = g.UpdatedAt.Add(time.Second)
	u.groups[id] = g
	return g, true, nil
}

func (u *unitGroupStore) SetDefaultSandboxGroup(_ context.Context, ws, id string) (store.SandboxGroup, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	g, ok := u.groups[id]
	if !ok || g.WorkspaceID != ws {
		return store.SandboxGroup{}, false, store.ErrNotFound
	}
	if g.IsDefault {
		return g, false, nil
	}
	for k, other := range u.groups {
		if other.WorkspaceID == ws && other.IsDefault {
			other.IsDefault = false
			u.groups[k] = other
		}
	}
	g.IsDefault = true
	g.UpdatedAt = g.UpdatedAt.Add(time.Second)
	u.groups[id] = g
	return g, true, nil
}

// Non-PG unit coverage for w33/m1060 t001/t003: existence-before-validation on
// UpdateGroup, no-op / clamped-no-op audit suppression, and SetDefaultGroup /
// SetGroupEnvironment no-op audit suppression.
func TestGroupMutationsExistenceFirstAndNoOpAudit(t *testing.T) {
	const ws = "tea-a"
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	alphaID := "sbg-aaaaaaaaaaaaaaaaaaag"
	betaID := "sbg-bbbbbbbbbbbbbbbbbbbg"
	missingID := "sbg-cccccccccccccccccccg"
	st := &unitGroupStore{groups: map[string]store.SandboxGroup{
		alphaID: {ID: alphaID, WorkspaceID: ws, Name: "alpha", Region: "oregon", ConcurrencyLimit: RenderMaxGroupConcurrency, IsDefault: true, CreatedAt: now, UpdatedAt: now},
		betaID:  {ID: betaID, WorkspaceID: ws, Name: "beta", Region: "oregon", ConcurrencyLimit: RenderMaxGroupConcurrency, CreatedAt: now, UpdatedAt: now},
	}}
	audit := &credAuditSpy{}
	svc := &Service{
		Base: &core.Base{
			Authz:     roleAuthzChecker{roles: map[string]string{"u1": "admin"}},
			Workspace: fakeWorkspace{"u1": ws},
			Audit:     audit,
		},
		Groups:              st,
		MaxGroupConcurrency: RenderMaxGroupConcurrency,
		PlaceGroup: func(_ context.Context, envID, groupID string, add bool) error {
			st.mu.Lock()
			defer st.mu.Unlock()
			g := st.groups[groupID]
			if add {
				g.EnvironmentID = envID
			} else {
				g.EnvironmentID = ""
			}
			st.groups[groupID] = g
			return nil
		},
	}
	ctx := identityCtx("u1")
	allowed := func() []string {
		var out []string
		for _, ev := range audit.events {
			if ev.Outcome == core.AuditAllowed {
				out = append(out, ev.Verb)
			}
		}
		return out
	}

	// Existence before validation on missing group.
	zero := 0
	badName := ""
	for label, upd := range map[string]GroupUpdate{
		"empty":    {},
		"zero":     {ConcurrencyLimit: &zero},
		"bad name": {Name: &badName},
		"both bad": {Name: &badName, ConcurrencyLimit: &zero},
	} {
		if _, err := svc.UpdateGroup(ctx, missingID, upd); !errors.Is(err, core.ErrNotFound) || !hasCode(err, CodeSandboxGroupNotFound) {
			t.Errorf("UpdateGroup(missing, %s) = %v, want 404 %s", label, err, CodeSandboxGroupNotFound)
		}
	}
	if got := allowed(); len(got) != 0 {
		t.Fatalf("missing group updates emitted allowed rows: %v", got)
	}

	// No-op rename, no-op limit, clamped no-op limit, no-op SetDefaultGroup, no-op SetGroupEnvironment.
	sameName := "alpha"
	sameLimit, overLimit := RenderMaxGroupConcurrency, 99999
	if g, err := svc.UpdateGroup(ctx, alphaID, GroupUpdate{Name: &sameName}); err != nil || !g.UpdatedAt.Equal(now) {
		t.Fatalf("no-op rename = (%+v, %v)", g, err)
	}
	if g, err := svc.UpdateGroup(ctx, alphaID, GroupUpdate{ConcurrencyLimit: &sameLimit}); err != nil || !g.UpdatedAt.Equal(now) {
		t.Fatalf("no-op limit = (%+v, %v)", g, err)
	}
	if g, err := svc.UpdateGroup(ctx, alphaID, GroupUpdate{ConcurrencyLimit: &overLimit}); err != nil || !g.UpdatedAt.Equal(now) {
		t.Fatalf("clamped no-op limit = (%+v, %v)", g, err)
	}
	if _, err := svc.SetDefaultGroup(ctx, alphaID); err != nil {
		t.Fatalf("no-op SetDefaultGroup: %v", err)
	}
	if _, err := svc.SetGroupEnvironment(ctx, alphaID, nil); err != nil {
		t.Fatalf("no-op ungrouped SetGroupEnvironment: %v", err)
	}
	if got := allowed(); len(got) != 0 {
		t.Fatalf("no-op group mutations emitted allowed rows: %v", got)
	}

	// Colliding combined update rolls back limit and emits zero audit rows.
	takenName := "beta"
	newLim := 5
	if _, err := svc.UpdateGroup(ctx, alphaID, GroupUpdate{Name: &takenName, ConcurrencyLimit: &newLim}); !errors.Is(err, core.ErrConflict) || !hasCode(err, CodeSandboxGroupNameTaken) {
		t.Fatalf("colliding combined update = %v, want 409 %s", err, CodeSandboxGroupNameTaken)
	}
	if st.groups[alphaID].ConcurrencyLimit != RenderMaxGroupConcurrency || !st.groups[alphaID].UpdatedAt.Equal(now) {
		t.Fatalf("colliding update mutated alpha: %+v", st.groups[alphaID])
	}
	if got := allowed(); len(got) != 0 {
		t.Fatalf("colliding update emitted allowed rows: %v", got)
	}

	// Real mutations emit their canonical single audit row each; same-env repeat emits none.
	newName := "gamma"
	if _, err := svc.UpdateGroup(ctx, alphaID, GroupUpdate{Name: &newName, ConcurrencyLimit: &newLim}); err != nil {
		t.Fatalf("real UpdateGroup: %v", err)
	}
	if _, err := svc.SetDefaultGroup(ctx, betaID); err != nil {
		t.Fatalf("real SetDefaultGroup: %v", err)
	}
	if _, err := svc.SetGroupEnvironment(ctx, alphaID, ptr("env-1")); err != nil {
		t.Fatalf("real SetGroupEnvironment: %v", err)
	}
	if _, err := svc.SetGroupEnvironment(ctx, alphaID, ptr("env-1")); err != nil {
		t.Fatalf("same-env no-op SetGroupEnvironment: %v", err)
	}
	want := []string{"sandbox.UpdateGroup", "sandbox.SetDefaultGroup", "sandbox.SetGroupEnvironment"}
	if got := allowed(); !slices.Equal(got, want) {
		t.Fatalf("allowed rows = %v, want %v", got, want)
	}
}
