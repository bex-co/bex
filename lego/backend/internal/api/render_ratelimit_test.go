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
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w8/410: the Render-contract REST operations and MCP tools spend Render's
// per-endpoint rows (api-docs.render.com/reference/rate-limiting, read
// 2026-11-22) instead of the general BEX_RATE_LIMIT budget, through the
// composed server.

// renderRateServer is the composed server with the general limiter at 500 a
// minute and Render's rows on, over two services of workspace tea-a, web
// (srv-web) and api (srv-api), in the workspace's own namespace as
// store-managed Apps are, so REST and MCP each resolve them by id and by name.
// Its callers are rateKeys': tea-a's token-a and token-b (one user's keys) and
// token-c (another member's), a read-only key token-ro, a viewer's key
// token-v, and token-x, a key of another workspace (renderRateAuthz,
// renderRateGrants). With a fixed clock the buckets never refill unless
// advance moves it; without, they run on the wall clock (a deploy hook's own
// bucket reads time.Now).
func renderRateServer(t *testing.T, fixedClock bool) (*Server, http.Handler, func(time.Duration)) {
	t.Helper()
	var apps []client.Object
	for _, name := range []string{"web", "api"} {
		app := sampleApp(name)
		app.Namespace = "tea-a"
		app.Labels = map[string]string{store.LabelAppID: "srv-" + name, core.LabelTenant: "tea-a"}
		apps = append(apps, app)
	}
	workspace := fakeWorkspace{
		"key-a": "tea-a", "key-b": "tea-a", "key-c": "tea-a", "key-ro": "tea-a", "key-v": "tea-a", "identity-1": "tea-a",
		"key-x": "tea-b",
	}
	base := &core.Base{
		Client: fakeClient(apps...), Namespace: "default", Workspace: workspace,
		Authz: renderRateAuthz{}, KeyGrants: renderRateGrants{},
	}
	srv := NewServer(base, Deps{DeployStore: deployHookStore{}})
	srv.HydraAdminURL = rateKeysHydra(t)
	srv.KratosURL = fakeKratos(t).URL
	srv.RateLimiter = NewRateLimiter(500, 0)
	srv.RateLimiter.Workspace = workspace
	advance := func(time.Duration) { t.Fatal("advance needs the fixed clock") }
	if fixedClock {
		// The general limiter, the verbs' settle and the deploy hook's spend
		// of the service's bucket all read this clock.
		now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
		clock := func() time.Time { return now }
		srv.RateLimiter.now, base.Clock, srv.Deploys.RateLimitNow = clock, clock, clock
		advance = func(d time.Duration) { now = now.Add(d) }
	}
	srv.LimitRenderOperations()
	srv.RenderRateLimits.Keys = rateKeyCreators
	return srv, buildHandler(t, srv), advance
}

// renderRateAuthz allows tea-a's members everything, its viewer (key-v,
// created by identity-4) only can_view, and another workspace's key (key-x,
// created by identity-3) nothing.
type renderRateAuthz struct{}

func (renderRateAuthz) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	switch strings.TrimPrefix(subject, "user:") {
	case "key-x", "identity-3":
		return false, nil
	case "key-v", "identity-4":
		return relation == core.RelCanView, nil
	}
	return true, nil
}

// renderRateGrants scopes key-ro to reading services and deploys; every other
// key has every permission.
type renderRateGrants struct{}

func (renderRateGrants) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	if clientID == "key-ro" {
		return core.KeyGrantFromEntries([]string{"services:read", "deploys:read"}), nil
	}
	return core.AllKeyGrant(), nil
}

// limited sends n identical requests and answers how many were refused 429.
func limited(t *testing.T, h http.Handler, n int, method, path, token, body string) int {
	t.Helper()
	refused := 0
	for range n {
		if do(t, h, method, path, token, body).Code == http.StatusTooManyRequests {
			refused++
		}
	}
	return refused
}

// Each row reports its own budget in Render's headers: 400 on a GET, 30 on a
// write and on a log read, 20 on a service create, and a service's 10 on a
// deploy or an update. GraphQL and a bex-native route keep the general 500.
func TestRenderRowsReportTheirOwnBudgets(t *testing.T) {
	_, h, _ := renderRateServer(t, true)
	for _, c := range []struct {
		method, path, body, limit, remaining string
	}{
		{http.MethodGet, "/v1/services?limit=1", "", "400", "399"},
		{http.MethodHead, "/v1/services?limit=1", "", "400", "398"},
		{http.MethodPost, "/v1/env-groups", `{}`, "30", "29"},
		{http.MethodGet, "/v1/logs?ownerId=tea-a&resource=srv-web", "", "30", "29"},
		{http.MethodGet, "/v1/logs/values?ownerId=tea-a&resource=srv-web&label=level", "", "30", "28"},
		{http.MethodPost, "/v1/services", `{}`, "20", "19"},
		{http.MethodPost, "/v1/services/srv-web/custom-domains", `{}`, "50", "49"},
		{http.MethodPost, "/v1/services/srv-web/jobs", `{}`, "100", "99"},
		{http.MethodPost, "/v1/services/srv-web/deploys", `{}`, "10", "9"},
		{http.MethodPatch, "/v1/services/srv-web?dryRun=true", `{"serviceDetails":{"plan":"free"}}`, "10", "8"},
		{http.MethodPut, "/v1/services/srv-web/env-vars", `[]`, "30", "28"},
		// A PATCH naming no field changes nothing and spends the caller's
		// general budget, not the service's ten (w37/m980).
		{http.MethodPatch, "/v1/services/srv-web", `{}`, "500", "499"},
		{http.MethodPost, "/graphql", gqlBody(`{ __typename }`), "500", "498"},
		{http.MethodGet, "/v1/webhooks/event-types", "", "500", "497"},
	} {
		rec := do(t, h, c.method, c.path, "token-a", c.body)
		if rec.Code == http.StatusTooManyRequests || rec.Header().Get("RateLimit-Limit") != c.limit || rec.Header().Get("RateLimit-Remaining") != c.remaining {
			t.Errorf("%s %s = %d, RateLimit-Limit %q Remaining %q, want %s and %s",
				c.method, c.path, rec.Code, rec.Header().Get("RateLimit-Limit"), rec.Header().Get("RateLimit-Remaining"), c.limit, c.remaining)
		}
	}
}

// Twenty service creates an hour per user, across the user's API keys; a
// refused create counts, as the validator runs after the limiter. The bucket
// refills one create every three minutes.
func TestRenderServiceCreatesAreTwentyAnHourPerUser(t *testing.T) {
	_, h, advance := renderRateServer(t, true)
	if n := limited(t, h, 20, http.MethodPost, "/v1/services", "token-a", `{}`); n != 0 {
		t.Fatalf("%d of the first 20 creates were rate limited", n)
	}
	rec := do(t, h, http.MethodPost, "/v1/services", "token-b", `{}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "180" ||
		rec.Header().Get("RateLimit-Limit") != "20" || rec.Header().Get("RateLimit-Remaining") != "0" {
		t.Fatalf("21st create from the same user's other key = %d %v, want 429 with Retry-After 180", rec.Code, rec.Header())
	}
	if got := do(t, h, http.MethodPost, "/v1/services", "token-c", `{}`).Code; got == http.StatusTooManyRequests {
		t.Fatal("another user's first create was rate limited")
	}
	// Other rows are untouched.
	if got := do(t, h, http.MethodGet, "/v1/services", "token-a", "").Code; got == http.StatusTooManyRequests {
		t.Fatal("a GET was refused by the spent create row")
	}
	advance(3 * time.Minute)
	if n := limited(t, h, 2, http.MethodPost, "/v1/services", "token-a", `{}`); n != 1 {
		t.Fatalf("%d of 2 creates three minutes later were rate limited, want exactly the second", n)
	}
}

// The deploy row is ten a minute per service, whichever of its workspace's
// members sends them, across update, deploy, suspend and resume; another
// service has its own ten.
func TestRenderDeploysAreTenAMinutePerService(t *testing.T) {
	_, h, advance := renderRateServer(t, true)
	sent := limited(t, h, 4, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`) +
		limited(t, h, 4, http.MethodPatch, "/v1/services/srv-web?dryRun=true", "token-c", `{"serviceDetails":{"plan":"free"}}`) +
		limited(t, h, 1, http.MethodPost, "/v1/services/srv-web/suspend", "token-a", "") +
		limited(t, h, 1, http.MethodPost, "/v1/services/srv-web/resume", "token-c", "")
	if sent != 0 {
		t.Fatalf("%d of srv-web's first 10 deploy-row calls were rate limited", sent)
	}
	if got := do(t, h, http.MethodPost, "/v1/services/srv-web/deploys", "token-c", `{}`).Code; got != http.StatusTooManyRequests {
		t.Fatalf("srv-web's 11th deploy-row call = %d, want 429", got)
	}
	if n := limited(t, h, 10, http.MethodPost, "/v1/services/srv-api/deploys", "token-a", `{}`); n != 0 {
		t.Fatalf("%d of srv-api's deploys were refused by srv-web's bucket", n)
	}
	// A restart is another write, not the deploy row.
	if got := do(t, h, http.MethodPost, "/v1/services/srv-web/restart", "token-a", "").Code; got == http.StatusTooManyRequests {
		t.Fatal("a restart was refused by the deploy row")
	}
	// The bucket refills one call every six seconds.
	advance(6 * time.Second)
	if n := limited(t, h, 2, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`); n != 1 {
		t.Fatalf("%d of 2 deploys six seconds later were rate limited, want exactly the second", n)
	}
}

// Render's limits are per user, and per service for deploys, and nothing else
// (w22/042): the members of one workspace each spend their own rows, and so
// does each API key with no recorded creator, and no bucket keyed on the
// workspace refuses them together. 20 of them spending every per-user row in
// full send 12,600 requests in one instant, past the 10,000 a minute bex once
// bounded a workspace's Render rows at.
func TestAWorkspacesMembersEachSpendTheirOwnRenderRowsAndNothingBoundsThemTogether(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.RateLimiter = NewRateLimiter(500, 0)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	srv.RateLimiter.now = func() time.Time { return now }
	workspace := fakeWorkspace{}
	srv.RateLimiter.Workspace = workspace
	srv.LimitRenderOperations()
	creators := keyCreators{}
	srv.RenderRateLimits.Keys = creators
	h := restLimiter(t, srv)
	admitted := 0
	for member := range 20 {
		key := fmt.Sprintf("key-%d", member)
		if member%2 == 0 {
			creators[key] = fmt.Sprintf("member-%d", member)
		} // an odd member's key has no recorded creator: a caller of its own
		workspace[key] = "tea-a"
		id := core.Identity{Subject: key, ClientID: key, Method: core.MethodOAuth2}
		for _, row := range []struct {
			method, path string
			limit        int
		}{
			{http.MethodGet, "/v1/services", 400},
			{http.MethodPost, "/v1/env-groups", 30},
			{http.MethodGet, "/v1/logs?ownerId=tea-a&resource=srv-web", 30},
			{http.MethodPost, "/v1/services/srv-web/jobs", 100},
			{http.MethodPost, "/v1/services/srv-web/custom-domains", 50},
			{http.MethodPost, "/v1/services", 20},
		} {
			got := 0
			for range row.limit + 1 {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, reqWith(row.method, row.path, id))
				if rec.Code != http.StatusTooManyRequests {
					got++
				}
			}
			if got != row.limit {
				t.Fatalf("member %d: %s %s admitted %d of %d in one instant, want its own %d (%d admitted to the workspace before it)",
					member, row.method, row.path, got, row.limit+1, row.limit, admitted)
			}
			admitted += got
		}
	}
	if admitted != 12600 {
		t.Fatalf("the workspace was admitted %d requests, want 12,600", admitted)
	}
	// The deploy row is per service, spent by the verb once it authorizes
	// the caller (TestRenderDeploysAreTenAMinutePerService). Until then a
	// request holds only its caller's general token, never the workspace's:
	// 26 from each member, 520 in all, pass the workspace's 500.
	for member := range 20 {
		id := core.Identity{Subject: fmt.Sprintf("key-%d", member), ClientID: fmt.Sprintf("key-%d", member), Method: core.MethodOAuth2}
		for range 26 {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, reqWith(http.MethodPost, fmt.Sprintf("/v1/services/srv-%d/deploys", member), id))
			if rec.Code == http.StatusTooManyRequests {
				t.Fatalf("member %d's deploy-row request was refused by a bucket the workspace shares: %v", member, rec.Header())
			}
		}
	}
}

// A deploy hook spends its service's deploy row, the bucket the API's deploys
// spend, both ways round, and its refusal is the hook's own 429. A hook call
// whose key names no service spends no service's bucket.
func TestADeployHookSharesItsServicesDeployRow(t *testing.T) {
	srv, h, _ := renderRateServer(t, true)
	owner := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-1", Method: core.MethodSession})
	hook, err := srv.Deploys.GetDeployHook(owner, "web")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(hook.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("key", "not-a-hook-key")
	u.RawQuery = q.Encode()
	for range 10 {
		if got := do(t, h, http.MethodPost, u.String(), "", "").Code; got != http.StatusNotFound && got != http.StatusTooManyRequests {
			t.Fatalf("hook with an unknown key = %d, want a refusal", got)
		}
	}
	if n := srv.RenderRateLimits.ServiceDeploys().Entries(); n != 0 {
		t.Fatalf("hook calls naming no service opened %d service buckets", n)
	}
	if n := limited(t, h, 5, http.MethodPost, hook.URL, "", ""); n != 0 {
		t.Fatalf("%d of 5 hook deploys were rate limited", n)
	}
	if n := limited(t, h, 5, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`); n != 0 {
		t.Fatalf("%d of 5 REST deploys after 5 hook deploys were rate limited", n)
	}
	if got := do(t, h, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`).Code; got != http.StatusTooManyRequests {
		t.Fatalf("REST deploy after 5 hook and 5 REST deploys = %d, want 429", got)
	}
	rec := do(t, h, http.MethodPost, hook.URL, "", "")
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "deploy hook rate limit exceeded") ||
		rec.Header().Get("Retry-After") == "" || rec.Header().Get("RateLimit-Limit") != "10" || rec.Header().Get("RateLimit-Remaining") != "0" {
		t.Fatalf("hook after 10 deploys = %d %s %v, want the hook's 429 on the service's bucket", rec.Code, rec.Body.String(), rec.Header())
	}
}

// mcpTool calls one MCP tool over HTTP with args, a JSON object.
func mcpTool(t *testing.T, h http.Handler, token, tool, args string) *httptest.ResponseRecorder {
	t.Helper()
	return mcpHTTPCall(t, h, token, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args))
}

// A call that may not act on a service spends nothing of its deploy row
// (w37/m980): another workspace's key, a read-only key, a viewer, a spelling
// that names no service, on REST and on MCP. Each is refused, or previewed,
// on its caller's own general budget, whose RateLimit headers it reports, and
// opens no bucket, so the owner's ten deploys a minute stand.
func TestRefusedCallsLeaveTheServicesDeployRowWhole(t *testing.T) {
	srv, h, _ := renderRateServer(t, true)
	patch := `{"serviceDetails":{"plan":"free"}}`
	for _, c := range []struct{ method, path, token, body string }{
		{http.MethodPost, "/v1/services/srv-web/deploys", "token-x", `{}`},
		{http.MethodPatch, "/v1/services/srv-web", "token-x", patch},
		{http.MethodPost, "/v1/services/srv-web/suspend", "token-x", ""},
		{http.MethodPost, "/v1/services/srv-web/resume", "token-x", ""},
		{http.MethodPost, "/v1/services/srv-web/deploys", "token-ro", `{}`},
		{http.MethodPatch, "/v1/services/srv-web", "token-ro", patch},
		{http.MethodPost, "/v1/services/srv-web/suspend", "token-ro", ""},
		{http.MethodPost, "/v1/services/srv-web/suspend", "token-v", ""},
		{http.MethodPatch, "/v1/services/srv-web?dryRun=true", "token-v", patch},
		{http.MethodPost, "/v1/services/srv-nope/deploys", "token-a", `{}`},
		{http.MethodPost, "/v1/services/%20srv-web/deploys", "token-a", `{}`},
	} {
		for range 10 {
			rec := do(t, h, c.method, c.path, c.token, c.body)
			if rec.Code == http.StatusTooManyRequests || rec.Header().Get("RateLimit-Limit") != "500" {
				t.Fatalf("%s %s by %s = %d RateLimit-Limit %q, want its caller's general 500",
					c.method, c.path, c.token, rec.Code, rec.Header().Get("RateLimit-Limit"))
			}
		}
	}
	for _, c := range []struct{ token, tool, args string }{
		{"token-x", "trigger_deploy", `{"serviceId":"srv-web","workspaceId":"tea-a"}`},
		{"token-x", "trigger_deploy", `{"serviceId":"srv-web"}`},
		{"token-ro", "trigger_deploy", `{"serviceId":"srv-web","workspaceId":"tea-a"}`},
		{"token-ro", "suspend_service", `{"serviceId":"srv-web","workspaceId":"tea-a"}`},
		{"token-v", "resume_service", `{"serviceId":"web","workspaceId":"tea-a"}`},
		{"token-a", "trigger_deploy", `{"serviceId":" srv-web ","workspaceId":"tea-a"}`},
	} {
		for range 10 {
			rec := mcpTool(t, h, c.token, c.tool, c.args)
			if body := rec.Body.String(); !strings.Contains(body, `"isError":true`) || strings.Contains(body, "rate_limited") ||
				rec.Header().Get("RateLimit-Limit") != "500" {
				t.Fatalf("MCP %s %s by %s = %s RateLimit-Limit %q, want a refusal on its caller's general 500",
					c.tool, c.args, c.token, body, rec.Header().Get("RateLimit-Limit"))
			}
		}
	}
	if n := srv.RenderRateLimits.ServiceDeploys().Entries(); n != 0 {
		t.Fatalf("refused calls opened %d service buckets, want none", n)
	}
	for i := range 10 {
		rec := do(t, h, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`)
		if want := strconv.Itoa(9 - i); rec.Code == http.StatusTooManyRequests || rec.Header().Get("RateLimit-Remaining") != want {
			t.Fatalf("owner's deploy %d after the refusals = %d RateLimit-Remaining %q, want admitted with %s", i+1, rec.Code, rec.Header().Get("RateLimit-Remaining"), want)
		}
	}
	if got := do(t, h, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`).Code; got != http.StatusTooManyRequests {
		t.Fatalf("owner's 11th deploy = %d, want 429", got)
	}
}

// Every spelling of a service a surface resolves, its srv- id, its name and,
// on MCP's suspend and resume, either padded with whitespace, spends the
// service's one bucket across REST and MCP, and every answer reads that
// bucket's RateLimit headers, counting down whatever the spelling.
func TestEverySpellingSpendsTheServicesBucketAndReadsIt(t *testing.T) {
	_, h, _ := renderRateServer(t, true)
	patch := `{"serviceDetails":{"plan":"free"}}`
	rest := func(method, path, token, body string) func() *httptest.ResponseRecorder {
		return func() *httptest.ResponseRecorder { return do(t, h, method, path, token, body) }
	}
	mcp := func(token, tool, serviceID string) func() *httptest.ResponseRecorder {
		return func() *httptest.ResponseRecorder {
			return mcpTool(t, h, token, tool, fmt.Sprintf(`{"serviceId":%q,"workspaceId":"tea-a"}`, serviceID))
		}
	}
	for i, call := range []func() *httptest.ResponseRecorder{
		rest(http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`),
		rest(http.MethodPost, "/v1/services/web/deploys", "token-b", `{}`),
		rest(http.MethodPatch, "/v1/services/web?dryRun=true", "token-c", patch),
		mcp("token-a", "trigger_deploy", "web"),
		mcp("token-c", "trigger_deploy", "srv-web"),
		mcp("token-a", "suspend_service", " srv-web"),
		mcp("token-b", "resume_service", "web "),
		rest(http.MethodPost, "/v1/services/srv-web/suspend", "token-a", ""),
		rest(http.MethodPost, "/v1/services/web/resume", "token-c", ""),
		rest(http.MethodPatch, "/v1/services/web", "token-a", patch),
	} {
		rec := call()
		limit, remaining := rec.Header().Get("RateLimit-Limit"), rec.Header().Get("RateLimit-Remaining")
		if rec.Code == http.StatusTooManyRequests || strings.Contains(rec.Body.String(), "rate_limited") ||
			limit != "10" || remaining != strconv.Itoa(9-i) || rec.Header().Get("RateLimit-Reset") != strconv.Itoa(6*(i+1)) {
			t.Fatalf("call %d = %d RateLimit %s/%s reset %s (%s), want admitted on the service's 10 with %d left",
				i+1, rec.Code, remaining, limit, rec.Header().Get("RateLimit-Reset"), rec.Body.String(), 9-i)
		}
	}
	rec := do(t, h, http.MethodPost, "/v1/services/srv-api/deploys", "token-a", `{}`)
	if rec.Header().Get("RateLimit-Limit") != "10" || rec.Header().Get("RateLimit-Remaining") != "9" {
		t.Fatalf("another service's first deploy reads %v, want its own 10 with 9 left", rec.Header())
	}
}

// Once a service's ten are spent, each operation of its deploy row is
// refused, in every spelling the surface resolves: REST with 429 and the
// limiter's body, MCP with a rate_limited tool error, each with Retry-After
// and the service bucket's RateLimit headers reading 0 left.
func TestEachDeployRowOperationIsRefusedAsTheEleventh(t *testing.T) {
	patch := `{"serviceDetails":{"plan":"free"}}`
	type call struct {
		name string
		send func(h http.Handler) *httptest.ResponseRecorder
	}
	var calls []call
	for _, spelling := range []string{"srv-web", "web"} {
		for _, op := range []struct{ method, suffix, body string }{
			{http.MethodPost, "/deploys", `{}`},
			{http.MethodPatch, "", patch},
			{http.MethodPatch, "?dryRun=true", patch},
			{http.MethodPost, "/suspend", ""},
			{http.MethodPost, "/resume", ""},
		} {
			path := "/v1/services/" + spelling + op.suffix
			calls = append(calls, call{op.method + " " + path, func(h http.Handler) *httptest.ResponseRecorder {
				return do(t, h, op.method, path, "token-c", op.body)
			}})
		}
	}
	for _, tool := range []string{"trigger_deploy", "suspend_service", "resume_service"} {
		spellings := []string{"srv-web", "web"}
		if tool != "trigger_deploy" {
			spellings = append(spellings, " srv-web ", "web\t")
		}
		for _, serviceID := range spellings {
			args := fmt.Sprintf(`{"serviceId":%q,"workspaceId":"tea-a"}`, serviceID)
			calls = append(calls, call{"MCP " + tool + " " + args, func(h http.Handler) *httptest.ResponseRecorder {
				return mcpTool(t, h, "token-c", tool, args)
			}})
		}
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, h, _ := renderRateServer(t, true)
			if n := limited(t, h, 10, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`); n != 0 {
				t.Fatalf("%d of the first 10 deploys were rate limited", n)
			}
			rec := c.send(h)
			if rec.Header().Get("Retry-After") != "6" || rec.Header().Get("RateLimit-Limit") != "10" || rec.Header().Get("RateLimit-Remaining") != "0" {
				t.Fatalf("eleventh call's headers = %v, want Retry-After 6 and the service's 10 with 0 left", rec.Header())
			}
			body := rec.Body.String()
			if strings.HasPrefix(c.name, "MCP ") {
				if rec.Code != http.StatusOK || !strings.Contains(body, `rate_limited: rate limit exceeded; retry in 6 seconds`) || !strings.Contains(body, `"isError":true`) {
					t.Fatalf("eleventh MCP call = %d %s, want a rate_limited tool error", rec.Code, body)
				}
				return
			}
			if rec.Code != http.StatusTooManyRequests || !strings.Contains(body, `"id":"rate_limited"`) || !strings.Contains(body, `"message":"rate limit exceeded; retry in 6 seconds"`) {
				t.Fatalf("eleventh REST call = %d %s, want 429 with the limiter's body", rec.Code, body)
			}
		})
	}
}

// A dashboard session keeps the general budget on REST: Render's dashboard
// does not use the public API, whose limits are for API keys.
func TestADashboardSessionKeepsTheGeneralBudgetOnREST(t *testing.T) {
	_, h, _ := renderRateServer(t, true)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/services?limit=1", ""},
		{http.MethodGet, "/v1/logs?ownerId=tea-a&resource=srv-web", ""},
		// Its deploy-row calls too, in any spelling: the settle covers the
		// callers the limiter classifies into rows, API keys.
		{http.MethodPatch, "/v1/services/web?dryRun=true", `{"serviceDetails":{"plan":"free"}}`},
		{http.MethodPost, "/v1/services/srv-web/deploys", `{}`},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		r.Header.Set("Cookie", "ory_kratos_session=live")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Header().Get("RateLimit-Limit") != "500" {
			t.Errorf("session %s %s = %d RateLimit-Limit %q, want the general 500", c.method, c.path, rec.Code, rec.Header().Get("RateLimit-Limit"))
		}
	}
}

func mcpHTTPCall(t *testing.T, h http.Handler, token, call string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(call))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set(mcpSessionHeader, newMCPSessionID())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// A Render MCP tool spends the row of its REST request and none of the
// general budget; trigger_deploy spends its service's deploy row once it has
// authorized the caller; a bex-only tool keeps the general budget.
func TestRenderMCPToolsSpendTheirRESTRow(t *testing.T) {
	_, h, _ := renderRateServer(t, true)
	rec := mcpHTTPCall(t, h, "token-a", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_services","arguments":{"workspaceId":"tea-a"}}}`)
	if rec.Code != http.StatusOK || rec.Header().Get("RateLimit-Limit") != "400" || rec.Header().Get("RateLimit-Remaining") != "399" {
		t.Fatalf("list_services = %d RateLimit-Limit %q Remaining %q, want the read row's 400 and 399", rec.Code, rec.Header().Get("RateLimit-Limit"), rec.Header().Get("RateLimit-Remaining"))
	}
	if got := do(t, h, http.MethodPost, "/graphql", "token-a", gqlBody(`{ __typename }`)).Header().Get("RateLimit-Remaining"); got != "499" {
		t.Fatalf("general remaining after an MCP read = %q, want 499: the tool gave its general token back", got)
	}
	deploy := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"trigger_deploy","arguments":{"serviceId":"srv-web","workspaceId":"tea-a"}}}`
	for i := range 10 {
		if body := mcpHTTPCall(t, h, "token-a", deploy).Body.String(); strings.Contains(body, "rate_limited") || !strings.Contains(body, "dep-") {
			t.Fatalf("trigger_deploy %d = %s, want a deploy", i+1, body)
		}
	}
	if body := mcpHTTPCall(t, h, "token-c", deploy).Body.String(); !strings.Contains(body, "rate_limited: rate limit exceeded") {
		t.Fatalf("11th trigger_deploy of srv-web = %s, want a tool error coded rate_limited", body)
	}
	if got := do(t, h, http.MethodPost, "/v1/services/srv-web/deploys", "token-a", `{}`).Code; got != http.StatusTooManyRequests {
		t.Fatalf("REST deploy of srv-web after 10 MCP deploys = %d, want 429", got)
	}
	if got := do(t, h, http.MethodPost, "/graphql", "token-a", gqlBody(`{ __typename }`)).Header().Get("RateLimit-Remaining"); got != "498" {
		t.Fatalf("general remaining after 10 MCP deploys = %q, want 498: each deploy gave its general token back", got)
	}
	// list_projects is Render's tool since render-mcp-server e67b4a07 (w3/m746):
	// it spends the read row of the GET /v1/projects Render's server makes.
	rec = mcpHTTPCall(t, h, "token-a", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_projects","arguments":{"workspaceId":"tea-a"}}}`)
	if rec.Header().Get("RateLimit-Limit") != "400" {
		t.Fatalf("list_projects RateLimit-Limit = %q, want the read row's 400", rec.Header().Get("RateLimit-Limit"))
	}
	rec = mcpHTTPCall(t, h, "token-a", `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"list_environments","arguments":{"workspaceId":"tea-a"}}}`)
	if rec.Header().Get("RateLimit-Limit") != "500" {
		t.Fatalf("bex-only list_environments RateLimit-Limit = %q, want the general 500", rec.Header().Get("RateLimit-Limit"))
	}
}

// BEX_RATE_LIMIT=0 turns the rows off with the general limiter.
func TestRenderRateLimitsAreOffWithTheGeneralLimiter(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{DeployStore: deployHookStore{}})
	srv.LimitRenderOperations()
	if srv.RenderRateLimits != nil || srv.Deploys.ServiceDeployRate != nil {
		t.Fatal("Render rows are wired without a general limiter")
	}
}

// The REST mount asks the sandbox table first: a sandbox create spends the
// sandbox create class (6,000), not Render's generic write row (30).
func TestTheSandboxTableComesBeforeRendersRows(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.RateLimiter = NewRateLimiter(500, 0)
	srv.RateLimiter.Operations = sandbox.NewRateLimits(nil)
	srv.LimitRenderOperations()
	h := restLimiter(t, srv)
	id := core.Identity{Subject: "key-a", ClientID: "key-a", Method: core.MethodOAuth2}
	for path, want := range map[string]string{"/v1/sandboxes": "6000", "/v1/env-groups": "30"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, reqWith(http.MethodPost, path, id))
		if got := rec.Header().Get("RateLimit-Limit"); got != want {
			t.Errorf("POST %s RateLimit-Limit = %q, want %s", path, got, want)
		}
	}
}

// restLimiter is srv's REST-mount limiter in front of a handler that answers
// 200, so a test spends buckets without serving the route.
func restLimiter(t *testing.T, srv *Server) http.Handler {
	t.Helper()
	muxes, err := srv.composedMuxes()
	if err != nil {
		t.Fatal(err)
	}
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	return srv.restRateLimitMiddleware(muxes.rest, contract)(ok200)
}

// Every Render MCP tool bex serves has a row, the table names only Render's
// tools, and a tool Render marks read-only takes a read row.
func TestEveryRenderMCPToolHasARow(t *testing.T) {
	pin, err := loadRenderMCPContract()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range pin.Tools {
		_, upstreamOnly := mcpKnownUpstreamOnly[tool.Name]
		_, noRequest := renderMCPToolsWithoutRequest[tool.Name]
		if upstreamOnly || noRequest {
			if _, ok := renderMCPToolRows[tool.Name]; ok {
				t.Errorf("%s spends no row of Render's table but has one", tool.Name)
			}
			continue
		}
		row, ok := renderMCPToolRows[tool.Name]
		if !ok {
			t.Errorf("Render MCP tool %s has no row in renderMCPToolRows", tool.Name)
			continue
		}
		if tool.Annotations["readOnlyHint"] && row != renderRowRead && row != renderRowLogs {
			t.Errorf("read-only %s takes the %s row", tool.Name, row)
		}
	}
	for name := range renderMCPToolRows {
		if _, ok := pin.Tool(name); !ok {
			t.Errorf("renderMCPToolRows names %s, which Render's MCP server does not register", name)
		}
	}
}

// Every operation with a row of its own is an operation of the pinned spec.
func TestRenderOperationRowsNameRealOperations(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, item := range contract.document.Paths.Map() {
		for _, op := range item.Operations() {
			ids[op.OperationID] = true
		}
	}
	for id := range renderOperationRows {
		if !ids[id] {
			t.Errorf("renderOperationRows names %q, which the pinned spec does not have", id)
		}
	}
}
