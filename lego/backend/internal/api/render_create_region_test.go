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
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestRenderServiceCreateAnswersARegionOutsideRendersInRendersWords is
// Render's live read of its service create (2026-12-25, w6/400, on bodies it
// refuses before it writes) through the composed server. POST /services
// refuses a serviceDetails.region it does not know, a blank, padded or
// capitalised one included, with 400 `invalid region: <r>. valid regions are:
// [oregon, frankfurt, ohio, singapore, virginia]`, the five in that order on
// every read, on every service type. It answers after the type, the owner and
// the plan, and before the runtime and a missing repo or image. bex repeats
// the region only when it is made of an id's characters (ADR006). GraphQL
// keeps the pinned Render CLI's sentence.
func TestRenderServiceCreateAnswersARegionOutsideRendersInRendersWords(t *testing.T) {
	const valid = ". valid regions are: [oregon, frankfurt, ohio, singapore, virginia]"
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	create := func(body string) (int, string, string) {
		t.Helper()
		w := do(t, h, http.MethodPost, "/v1/services", testToken, body)
		var refused struct{ Message string }
		_ = json.Unmarshal(w.Body.Bytes(), &refused)
		return w.Code, refused.Message, strings.TrimSpace(w.Body.String())
	}
	service := func(typ, details string) string {
		return `{"type":"` + typ + `","name":"web","ownerId":"tea-cli","serviceDetails":{` + details + `}}`
	}

	for region, want := range map[string]string{
		`"mars"`:    "invalid region: mars" + valid,
		`"Oregon"`:  "invalid region" + valid,
		`"fsn1"`:    "invalid region: fsn1" + valid,
		`" oregon"`: "invalid region" + valid,
		`""`:        "invalid region: " + valid,
		`"<x>"`:     "invalid region" + valid,
		`"a b"`:     "invalid region" + valid,
	} {
		for _, typ := range []string{"web_service", "private_service", "background_worker", "cron_job", "static_site"} {
			if status, msg, body := create(service(typ, `"region":`+region)); status != http.StatusBadRequest || msg != want {
				t.Errorf("%s region %s = %d %s, want 400 %q", typ, region, status, body, want)
			}
		}
	}

	// The region answers before the runtime and a missing repo or image.
	mars := "invalid region: mars" + valid
	for _, details := range []string{
		`"region":"mars"`,
		`"region":"mars","runtime":"bogus"`,
		`"region":"mars","plan":"starter","runtime":"node"`,
	} {
		if status, msg, body := create(service("web_service", details)); status != http.StatusBadRequest || msg != mars {
			t.Errorf("serviceDetails {%s} = %d %s, want 400 %q", details, status, body, mars)
		}
	}
	// Left out, the region is the default, and the missing source answers.
	if status, msg, body := create(service("web_service", `"runtime":"node"`)); status != http.StatusBadRequest || msg != "repo is required when using runtime: node" {
		t.Errorf("no region = %d %s, want the missing source's refusal", status, body)
	}

	// The type, the owner and the plan answer first, as with a region Render
	// knows.
	const image = `"image":{"imagePath":"nginx:alpine","ownerId":""}`
	for _, body := range []string{
		`{"type":"bogus","name":"web","ownerId":"tea-cli","serviceDetails":{"region":"oregon"}}`,
		`{"type":"web_service","name":"web","serviceDetails":{"region":"oregon"}}`,
		`{"type":"web_service","name":"web","ownerId":"","serviceDetails":{"region":"oregon"}}`,
		`{"type":"web_service","name":"web","ownerId":"tea-cli",` + image + `,"serviceDetails":{"region":"oregon","runtime":"image","plan":"bogus"}}`,
		`{"type":"private_service","name":"web","ownerId":"tea-cli",` + image + `,"serviceDetails":{"region":"oregon","runtime":"image","plan":"free"}}`,
		`{"type":"web_service","name":"web","ownerId":"tea-cli","plan":"bogus",` + image + `,"serviceDetails":{"region":"oregon","runtime":"image"}}`,
	} {
		wantStatus, want, wantBody := create(body)
		if wantStatus != http.StatusBadRequest || strings.Contains(want, "region") {
			t.Fatalf("POST %s = %d %s, want a refusal of another field", body, wantStatus, wantBody)
		}
		marsBody := strings.Replace(body, `"region":"oregon"`, `"region":"mars"`, 1)
		if status, msg, got := create(marsBody); status != wantStatus || msg != want {
			t.Errorf("POST %s = %d %s, want %d %s as with a region Render knows", marsBody, status, got, wantStatus, wantBody)
		}
	}

	// GraphQL keeps the pinned Render CLI's sentence.
	gql := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"mutation { createService(name: \"web\", type: \"web_service\", image: \"nginx:alpine\", region: \"mars\") { id } }"}`)
	if !strings.Contains(gql.Body.String(), "region must be one of: frankfurt, ohio, oregon, singapore, virginia") {
		t.Errorf("GraphQL createService region mars = %s, want the pinned CLI's sentence", gql.Body.String())
	}
}

// TestRenderDatastoreCreatesAnswerARegionOutsideRendersInRendersWords is
// Render's live read of its Postgres and Key Value creates (2026-12-25,
// w6/400, on bodies it refuses before it writes) through the composed server,
// /redis included. Both refuse a region they do not know, a blank or
// capitalised one included, with 400 `<r> must be one of [...]`, the five in
// an order that changes from one read to the next, which bex lists in its own
// fixed order. Postgres answers it after the owner, the name, the allow list,
// the plan and the version, and before databaseName; Key Value after the
// allow list, the plan and maxmemoryPolicy, and before environmentId. bex
// repeats the region only when it is made of an id's characters (ADR006),
// otherwise naming the field. Left out, the region keeps its meaning.
// GraphQL keeps the pinned Render CLI's sentence.
func TestRenderDatastoreCreatesAnswerARegionOutsideRendersInRendersWords(t *testing.T) {
	const valid = " must be one of [frankfurt, ohio, oregon, singapore, virginia]"
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	create := func(path, body string) (int, string, string) {
		t.Helper()
		w := do(t, h, http.MethodPost, path, testToken, body)
		var refused struct{ Message string }
		_ = json.Unmarshal(w.Body.Bytes(), &refused)
		return w.Code, refused.Message, strings.TrimSpace(w.Body.String())
	}
	// Each body is one Render refuses for its region alone; {region} is the
	// region's JSON.
	creates := map[string]string{
		"/v1/postgres":  `{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":{region}}`,
		"/v1/key-value": `{"name":"kv","ownerId":"tea-cli","plan":"free","region":{region}}`,
		"/v1/redis":     `{"name":"rd","ownerId":"tea-cli","plan":"free","region":{region}}`,
	}
	for path, body := range creates {
		for region, want := range map[string]string{
			`"mars"`:    "mars" + valid,
			`"Oregon"`:  "region" + valid,
			`"fsn1"`:    "fsn1" + valid,
			`""`:        valid,
			`" oregon"`: "region" + valid,
			`"<x>"`:     "region" + valid,
		} {
			sent := strings.Replace(body, "{region}", region, 1)
			if status, msg, got := create(path, sent); status != http.StatusBadRequest || msg != want {
				t.Errorf("POST %s %s = %d %s, want 400 %q", path, sent, status, got, want)
			}
		}
	}

	// What Render judges after the region answers after it.
	for path, body := range map[string]string{
		"/v1/postgres":  `{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":"mars","databaseName":"bad name!"}`,
		"/v1/key-value": `{"name":"kv","ownerId":"tea-cli","plan":"free","region":"mars","environmentId":"evm-c0000000000000000000"}`,
	} {
		if status, msg, got := create(path, body); status != http.StatusBadRequest || msg != "mars"+valid {
			t.Errorf("POST %s %s = %d %s, want the region's refusal", path, body, status, got)
		}
	}

	// What Render judges first answers first, as with a region Render knows.
	badIP := `"ipAllowList":[{"cidrBlock":"bogus","description":"x"}]`
	for path, body := range map[string][]string{
		"/v1/postgres": {
			`{"name":"db","plan":"free","version":"16","region":"oregon"}`,
			`{"ownerId":"tea-cli","plan":"free","version":"16","region":"oregon"}`,
			`{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":"oregon",` + badIP + `}`,
			`{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"16","region":"oregon"}`,
			`{"name":"db","ownerId":"tea-cli","plan":"free","version":"1","region":"oregon"}`,
		},
		"/v1/key-value": {
			`{"name":"kv","ownerId":"tea-cli","plan":"free","region":"oregon",` + badIP + `}`,
			`{"name":"kv","ownerId":"tea-cli","plan":"bogus","region":"oregon"}`,
			`{"name":"kv","ownerId":"tea-cli","plan":"free","maxmemoryPolicy":"bogus","region":"oregon"}`,
		},
	} {
		for _, known := range body {
			wantStatus, want, wantBody := create(path, known)
			if wantStatus < http.StatusBadRequest || strings.Contains(want, "region") {
				t.Fatalf("POST %s %s = %d %s, want a refusal of another field", path, known, wantStatus, wantBody)
			}
			mars := strings.Replace(known, `"region":"oregon"`, `"region":"mars"`, 1)
			if status, msg, got := create(path, mars); status != wantStatus || msg != want {
				t.Errorf("POST %s %s = %d %s, want %d %s as with a region Render knows", path, mars, status, got, wantStatus, wantBody)
			}
		}
	}

	// Left out, the region is the default (one free Key Value a workspace).
	for _, path := range []string{"/v1/postgres", "/v1/key-value"} {
		left := strings.Replace(creates[path], `,"region":{region}`, "", 1)
		if status, _, got := create(path, left); status != http.StatusCreated {
			t.Errorf("POST %s %s = %d %s, want 201 in the default region", path, left, status, got)
		}
	}

	// GraphQL keeps the pinned Render CLI's sentence.
	for _, mutation := range []string{
		`createDatabase(name: \"g-db\", region: \"mars\") { id }`,
		`createKeyValue(name: \"g-kv\", region: \"mars\") { id }`,
	} {
		gql := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"mutation { `+mutation+` }"}`)
		if !strings.Contains(gql.Body.String(), "region must be one of: frankfurt, ohio, oregon, singapore, virginia") {
			t.Errorf("GraphQL %s = %s, want the pinned CLI's sentence", mutation, gql.Body.String())
		}
	}
}

// TestRenderMCPCreateToolsRelayARegionOutsideRenders is Render's live read of
// its MCP server's create tools (2026-12-25, w6/415, on calls Render refuses
// before it writes) through the composed server. Render checks no input
// schema: create_web_service, create_cron_job, create_postgres and
// create_key_value forward region to the REST create unchecked, and relay its
// refusal of a region it does not know, a blank one included, as `received
// response code 400: <REST's sentence>`: the service create's `invalid region:
// <r>. valid regions are: [...]`, the datastore creates' `<r> must be one of
// [...]` (w6/400). It answers after every argument the handler checks itself
// and after what the REST create judges first (a service's autoDeploy, a
// Postgres version, a Key Value maxmemoryPolicy or persistenceMode), and
// before what that create judges after it (a missing repo, the environment, a
// Postgres databaseName). tools/list keeps the pin's enum
// (TestMCPArgumentEnumsMatchUpstream).
func TestRenderMCPCreateToolsRelayARegionOutsideRenders(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	srv.DashboardURL = testDashboardURL
	cs := mcpSessionAs(t, srv, "user-1")
	call := func(tool string, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", tool, err)
		}
		var text strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text.WriteString(tc.Text)
			}
		}
		return res.IsError, text.String()
	}
	with := func(args map[string]any, extra ...any) map[string]any {
		out := maps.Clone(args)
		for i := 0; i < len(extra); i += 2 {
			out[extra[i].(string)] = extra[i+1]
		}
		return out
	}
	const (
		relay      = "received response code 400: "
		services   = ". valid regions are: [oregon, frankfurt, ohio, singapore, virginia]"
		datastores = " must be one of [frankfurt, ohio, oregon, singapore, virginia]"
	)
	native := map[string]any{"name": "w", "runtime": "node", "buildCommand": "", "startCommand": "npm start"}
	cron := with(native, "name", "c", "schedule", "0 * * * *")
	pg := map[string]any{"name": "pg", "version": 18}
	kv := map[string]any{"name": "kv"}

	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		want       string
	}{
		// Each runtime, with no repo or image, which the REST create judges
		// after the region.
		{"native", "create_web_service", with(native, "region", "mars"), relay + "invalid region: mars" + services},
		{"docker", "create_web_service", map[string]any{"name": "w", "runtime": "docker", "region": "mars"}, relay + "invalid region: mars" + services},
		{"image", "create_web_service", map[string]any{"name": "w", "runtime": "image", "image": "nginx:1", "region": "mars"}, relay + "invalid region: mars" + services},
		{"blank", "create_web_service", with(native, "region", ""), relay + "invalid region: " + services},
		{"capitalised", "create_web_service", with(native, "region", "Oregon"), relay + "invalid region" + services},
		{"placement", "create_web_service", with(native, "region", "fsn1"), relay + "invalid region: fsn1" + services},
		{"before the environment", "create_web_service", with(native, "region", "mars", "environmentId", ""), relay + "invalid region: mars" + services},
		{"cron", "create_cron_job", with(cron, "region", "mars"), relay + "invalid region: mars" + services},
		{"cron blank", "create_cron_job", with(cron, "region", ""), relay + "invalid region: " + services},
		{"postgres", "create_postgres", with(pg, "region", "mars"), relay + "mars" + datastores},
		{"postgres blank", "create_postgres", with(pg, "region", ""), relay + datastores},
		{"postgres capitalised", "create_postgres", with(pg, "region", "Oregon"), relay + "region" + datastores},
		{"postgres before databaseName", "create_postgres", with(pg, "region", "mars", "databaseName", "bad name!"), relay + "mars" + datastores},
		{"key value", "create_key_value", with(kv, "region", "mars"), relay + "mars" + datastores},
		{"key value blank", "create_key_value", with(kv, "region", ""), relay + datastores},
		{"key value before the environment", "create_key_value", with(kv, "region", "mars", "environmentId", "evm-c0000000000000000000"), relay + "mars" + datastores},
		// The handler reads region as a string before it forwards it.
		{"mistyped", "create_web_service", with(native, "region", 7), "parameter region is not of expected type: string"},
		{"postgres mistyped", "create_postgres", with(pg, "region", 7), "parameter region is not of expected type: string"},
	} {
		if isError, got := call(tc.tool, tc.args); !isError || got != tc.want {
			t.Errorf("%s: %s %v = %q (isError %v), want %q", tc.name, tc.tool, tc.args, got, isError, tc.want)
		}
	}

	// What Render's handler checks itself, and what the REST create judges
	// before the region, answer first, as with a region Render knows.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"create_web_service", with(native, "plan", "bogus")},
		{"create_web_service", with(native, "healthCheckPath", "x")},
		{"create_web_service", with(native, "rootDir", "/")},
		{"create_web_service", with(native, "autoDeploy", "bogus")},
		{"create_web_service", map[string]any{"name": "w", "runtime": "node", "buildCommand": ""}},
		{"create_web_service", map[string]any{"runtime": "docker"}},
		{"create_cron_job", with(cron, "schedule", "bogus")},
		{"create_cron_job", with(cron, "plan", "bogus")},
		{"create_postgres", with(pg, "plan", "bogus")},
		{"create_postgres", with(pg, "plan", "basic_256mb", "diskSizeGb", 3)},
		{"create_postgres", with(pg, "version", 1)},
		{"create_key_value", with(kv, "plan", "bogus")},
		{"create_key_value", with(kv, "maxmemoryPolicy", "bogus")},
		{"create_key_value", with(kv, "persistenceMode", "bogus")},
	} {
		isError, want := call(tc.tool, with(tc.args, "region", "oregon"))
		if !isError || strings.Contains(want, "region") {
			t.Fatalf("%s %v = %q (isError %v), want a refusal of another argument", tc.tool, tc.args, want, isError)
		}
		mars := with(tc.args, "region", "mars")
		if isError, got := call(tc.tool, mars); !isError || got != want {
			t.Errorf("%s %v = %q, want %q as with a region Render knows", tc.tool, mars, got, want)
		}
	}

	// Left out, the region is the default: a service then answers its
	// missing repo, and with one, every tool creates.
	if _, got := call("create_web_service", native); got != relay+"repo is required when using runtime: node" {
		t.Errorf("create_web_service with no region and no repo = %q, want the missing source's refusal", got)
	}
	const repo = "https://github.com/acme/app"
	for tool, args := range map[string]map[string]any{
		"create_web_service": with(native, "repo", repo), "create_cron_job": with(cron, "repo", repo),
		"create_postgres": pg, "create_key_value": kv,
	} {
		if isError, got := call(tool, with(args, "dryRun", true)); isError {
			t.Errorf("%s with no region = %q, want the default region", tool, got)
		}
	}
}

// TestRenderMCPCreateToolsRelayTheArgumentsTheyForward is Render's live read
// of its MCP server's create tools (2026-12-26, w6/423, on calls Render
// refuses before it writes) through the composed server. Render checks no
// input schema, and its handlers forward autoDeploy, runtime, maxmemoryPolicy
// and persistenceMode, as they forward region (w6/415), to the REST create
// unchecked, relaying its refusal of a value it does not take, a blank one
// included, as `received response code 400: <REST's sentence>`. The service
// create judges autoDeploy, then the region, then the runtime, which it reads
// in any case; the Key Value create maxmemoryPolicy, then persistenceMode,
// then the region, and takes a hyphenated spelling. Every argument the
// handler checks itself answers first: the native commands, which every
// runtime but docker needs, a runtime outside Render's included, the plan and
// rootDir. bex's image runtime and its stand-ins for a runtime left out keep
// working, a blank runtime beside one included. tools/list keeps the enums
// (TestMCPArgumentEnumsMatchUpstream).
func TestRenderMCPCreateToolsRelayTheArgumentsTheyForward(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	srv.DashboardURL = testDashboardURL
	cs := mcpSessionAs(t, srv, "user-1")
	call := func(tool string, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", tool, err)
		}
		var text strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text.WriteString(tc.Text)
			}
		}
		return res.IsError, text.String()
	}
	with := func(args map[string]any, extra ...any) map[string]any {
		out := maps.Clone(args)
		for i := 0; i < len(extra); i += 2 {
			out[extra[i].(string)] = extra[i+1]
		}
		return out
	}
	const (
		relay    = "received response code 400: "
		runtimes = ". valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]"
		yesNo    = ". Valid values are: [yes, no]"
		mars     = relay + "invalid region: mars. valid regions are: [oregon, frankfurt, ohio, singapore, virginia]"
		rootDir  = `rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got "/". Omit it to use the repository root`
	)
	native := map[string]any{"name": "w", "runtime": "node", "buildCommand": "", "startCommand": "npm start"}
	cobol := with(native, "runtime", "cobol")
	cron := with(native, "name", "c", "schedule", "0 * * * *")
	static := map[string]any{"name": "s", "buildCommand": "npm run build"}
	kv := map[string]any{"name": "kv"}

	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		want       string
	}{
		// autoDeploy: the REST create judges it before the region, after
		// every argument the handler checks itself.
		{"autoDeploy", "create_web_service", with(native, "autoDeploy", "bogus"), relay + "invalid autoDeploy: bogus" + yesNo},
		{"autoDeploy blank", "create_web_service", with(native, "autoDeploy", ""), relay + "invalid autoDeploy: " + yesNo},
		{"autoDeploy legacy boolean word", "create_web_service", with(native, "autoDeploy", "true"), relay + "invalid autoDeploy: true" + yesNo},
		{"autoDeploy before the region", "create_web_service", with(native, "autoDeploy", "bogus", "region", "mars"), relay + "invalid autoDeploy: bogus" + yesNo},
		{"autoDeploy after rootDir", "create_web_service", with(native, "autoDeploy", "bogus", "rootDir", "/"), rootDir},
		{"autoDeploy after the plan", "create_web_service", with(native, "autoDeploy", "bogus", "plan", "bogus"), "invalid service plan: bogus"},
		{"cron autoDeploy", "create_cron_job", with(cron, "autoDeploy", "bogus", "region", "mars"), relay + "invalid autoDeploy: bogus" + yesNo},
		{"static autoDeploy", "create_static_site", with(static, "autoDeploy", "bogus"), relay + "invalid autoDeploy: bogus" + yesNo},
		{"static autoDeploy after rootDir", "create_static_site", with(static, "autoDeploy", "bogus", "rootDir", "/"), rootDir},
		// runtime: every runtime but docker needs the native commands, and
		// the REST create judges it after the region and before the
		// environment and a missing repo.
		{"runtime outside Render's", "create_web_service", cobol, relay + "invalid runtime: cobol" + runtimes},
		{"runtime with no commands", "create_web_service", map[string]any{"name": "w", "runtime": "cobol"}, "required parameter not present: buildCommand"},
		{"runtime with no startCommand", "create_web_service", map[string]any{"name": "w", "runtime": "cobol", "buildCommand": ""}, "required parameter not present: startCommand"},
		{"runtime blank", "create_web_service", with(native, "runtime", ""), relay + "invalid runtime: " + runtimes},
		{"runtime not made of an id's characters", "create_web_service", with(native, "runtime", "COBOL"), relay + "invalid runtime" + runtimes},
		{"runtime after the region", "create_web_service", with(cobol, "region", "mars"), mars},
		{"runtime after autoDeploy", "create_web_service", with(cobol, "autoDeploy", "bogus"), relay + "invalid autoDeploy: bogus" + yesNo},
		{"runtime after rootDir", "create_web_service", with(cobol, "rootDir", "/"), rootDir},
		{"runtime before the environment", "create_web_service", with(cobol, "environmentId", ""), relay + "invalid runtime: cobol" + runtimes},
		{"cron runtime", "create_cron_job", with(cron, "runtime", "cobol"), relay + "invalid runtime: cobol" + runtimes},
		{"cron runtime after the region", "create_cron_job", with(cron, "runtime", "cobol", "region", "mars"), mars},
		// maxmemoryPolicy and persistenceMode: the REST create judges them
		// in that order, before the region, after the plan the handler
		// checks.
		{"maxmemoryPolicy", "create_key_value", with(kv, "maxmemoryPolicy", "bogus"), relay + `invalid max memory policy "bogus"`},
		{"persistenceMode", "create_key_value", with(kv, "persistenceMode", "bogus"), relay + `invalid persistence mode "bogus"`},
		{"maxmemoryPolicy first", "create_key_value", with(kv, "maxmemoryPolicy", "bogus", "persistenceMode", "bogus"), relay + `invalid max memory policy "bogus"`},
		{"maxmemoryPolicy blank", "create_key_value", with(kv, "maxmemoryPolicy", "", "region", "mars"), relay + `invalid max memory policy ""`},
		{"persistenceMode blank", "create_key_value", with(kv, "persistenceMode", "", "region", "mars"), relay + `invalid persistence mode ""`},
		{"maxmemoryPolicy before the region", "create_key_value", with(kv, "maxmemoryPolicy", "bogus", "region", "mars"), relay + `invalid max memory policy "bogus"`},
		{"persistenceMode before the region", "create_key_value", with(kv, "persistenceMode", "bogus", "region", "mars"), relay + `invalid persistence mode "bogus"`},
		{"maxmemoryPolicy not made of an id's characters", "create_key_value", with(kv, "maxmemoryPolicy", "allkeys_bogus"), relay + "invalid max memory policy"},
		{"maxmemoryPolicy hyphenated", "create_key_value", with(kv, "maxmemoryPolicy", "allkeys-lru", "region", "mars"), relay + "mars must be one of [frankfurt, ohio, oregon, singapore, virginia]"},
		{"maxmemoryPolicy after the plan", "create_key_value", with(kv, "maxmemoryPolicy", "bogus", "plan", "bogus"), "invalid Key Value plan: bogus"},
	} {
		if isError, got := call(tc.tool, tc.args); !isError || got != tc.want {
			t.Errorf("%s: %s %v = %q (isError %v), want %q", tc.name, tc.tool, tc.args, got, isError, tc.want)
		}
	}

	// Render's create reads a runtime in any case, and bex's image runtime
	// and its stand-ins for a runtime left out keep creating, a blank
	// runtime beside one included.
	const repo = "https://github.com/acme/app"
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"create_web_service", with(native, "runtime", "Node", "repo", repo)},
		{"create_web_service", map[string]any{"name": "w", "runtime": "docker", "repo": repo, "autoDeploy": "no"}},
		{"create_web_service", map[string]any{"name": "w", "runtime": "image", "image": "nginx:1"}},
		{"create_web_service", map[string]any{"name": "w", "runtime": "", "image": "nginx:1"}},
		{"create_web_service", map[string]any{"name": "w", "runtime": "", "repo": repo, "builder": "dockerfile"}},
		{"create_cron_job", map[string]any{"name": "c", "schedule": "0 * * * *", "runtime": "", "image": "busybox:1.36"}},
		{"create_static_site", with(static, "repo", repo, "autoDeploy", "yes")},
		{"create_key_value", with(kv, "maxmemoryPolicy", "noeviction", "persistenceMode", "off")},
	} {
		if isError, got := call(tc.tool, with(tc.args, "dryRun", true)); isError {
			t.Errorf("%s %v = %q, want the create", tc.tool, tc.args, got)
		}
	}
}
