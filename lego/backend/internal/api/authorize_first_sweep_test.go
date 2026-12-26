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
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The authorize-first sweep (w22/m1212, reads since w22/125) calls every
// operation apiActions lists, on REST, GraphQL and MCP, as a caller every
// authorization refuses. Such a caller must read the refusal (a denied audit
// row, 403, or 404 for a target it cannot see), never an answer about its
// arguments: a 400 tells it how to shape a request it may not make, and
// writes no denied row.
//
// Each operation is called with placeholder arguments, then with each
// optional argument added, then with every argument and every field of an
// input object set and each number out of range. A REST read is called with
// its query parameters the same way, each with a value it refuses
// (restReadCalls). The checks a framework makes before any handler
// runs are not the handler judging its arguments, and are passed over: a
// REST body that does not decode, a GraphQL argument of the wrong type, an
// MCP argument the tool's input schema refuses. So are the arguments an MCP
// tool reads before the workspace when a caller with several names none
// (w37/m971, mcputil.AddTool's beforeWorkspace): the sweep's caller has one.
// A read call that names less than every call refused names no resource,
// and may answer about its arguments (namesWhatARefusalNamed).
//
// authorizeFirstRows below holds the bad values a placeholder does not reach.

// notRefusedFirst is every operation the sweep cannot show refused before
// its arguments, with the reason. An entry the sweep shows refused first is
// stale and fails.
var notRefusedFirst = map[string]string{
	"REST POST /v1/oauth/revoke":                                "RFC 7009 token revocation, served by the auth handler beside restHandler: the token it revokes is its credential",
	"REST POST /v1/oauth/grants":                                "the caller's own account: it names no resource, and only a browser session may call it",
	"REST POST /v1/oauth/revocations":                           "the caller's own account: it names no resource, and only a browser session may call it",
	"REST GET /v1/git/callback":                                 "GitHub's OAuth callback: its signed state is its credential, and this fixture builds no GitHub app",
	"REST GET /v1/notification-settings/slack/callback":         "Slack's OAuth callback: its signed state is its credential, and an absent one is the 400 it answers",
	"REST POST /v1/object-storage/{ownerId}/access-keys":        "this fixture builds no access-key store (no OpenBao)",
	"REST DELETE /v1/object-storage/{ownerId}/access-keys/{id}": "this fixture builds no access-key store (no OpenBao)",
	"GQL Mutation.createObjectAccessKey":                        "this fixture builds no access-key store (no OpenBao)",
	"GQL Mutation.revokeObjectAccessKey":                        "this fixture builds no access-key store (no OpenBao)",
	"REST POST /v1/shared-filesystems":                          "Render's request gate refuses a missing or repeated ownerId before there is a workspace to authorize on (sandbox.requireOwnerID); authorizeFirstRows sends one",

	// Reads that name no resource: a fixed vocabulary, or the caller's own.
	"GQL Query.defaultDataCenter":                             "the region a new resource gets: it names no resource",
	"GQL Query.managedOidcRecommendedProviders":               "a fixed list: it names no resource",
	"GQL Query.pushEventUrgencies":                            "a fixed vocabulary: it names no resource",
	"GQL Query.webhookEventTypes":                             "a fixed vocabulary: it names no resource",
	"REST GET /v1/notification-settings/push/event-urgencies": "a fixed vocabulary: it names no resource",
	"REST GET /v1/webhooks/event-types":                       "a fixed vocabulary: it names no resource",
	"REST GET /v1/workflows":                                  "bex has no workflows: the Render CLI's probe reads an empty list (restHandler)",
	"GQL Query.accountTwoFactorRequirements":                  "the caller's own account: it names no resource, and this fixture builds no workspaces store",
	"MCP get_selected_workspace":                              "the session's own selection: it names no resource",
	"MCP select_workspace":                                    "it looks the named workspace up among the caller's, which this fixture's checker cannot list",
	"GQL Query.objectAccessKeys":                              "this fixture builds no access-key store (no OpenBao)",
	"REST GET /v1/object-storage/{ownerId}/access-keys":       "this fixture builds no access-key store (no OpenBao)",
	"REST POST /v1/blueprints/validate":                       "a body with no manifest does not decode, as a body that is not JSON does not (decodeBlueprintValidationRequest); authorizeFirstRows sends one",
	// Render's lists judge a filter that does not parse, a time filter
	// included, before they read an owner (read live 2026-12-25, w6/421),
	// and its log stream list a setting it does not know (w6/422).
	// The answer is the same whichever workspace is named, so it tells the
	// caller nothing of one.
	"REST GET /v1/disks":                 renderJudgesFiltersFirst,
	"REST GET /v1/environments":          renderJudgesFiltersFirst,
	"REST GET /v1/key-value":             renderJudgesFiltersFirst,
	"REST GET /v1/logs/streams/resource": renderJudgesFiltersFirst,
	"REST GET /v1/postgres":              renderJudgesFiltersFirst,
	"REST GET /v1/projects":              renderJudgesFiltersFirst,
	"REST GET /v1/redis":                 renderJudgesFiltersFirst,
	// A metrics read names its scope in a way a placeholder does not.
	"GQL Query.metrics":        "its scope is a filter on RESOURCE, PROJECT or ENVIRONMENT, and a placeholder filter's field is none of them; authorizeFirstRows names a resource",
	"GQL Query.metricsFilters": "its scope is a filter on RESOURCE, PROJECT or ENVIRONMENT, and a placeholder filter's field is none of them; authorizeFirstRows names a resource",
}

const renderJudgesFiltersFirst = "Render's list judges its filters before its owners (w6/421, w6/422)"

// judgesArgumentsFirst is every operation the sweep found answering about its
// arguments before refusing a caller with no access, each with the item that
// fixes it. An entry the sweep no longer finds is stale and fails.
var judgesArgumentsFirst = map[string]string{}

// authorizeFirstSweptWrites and authorizeFirstSweptReads are how many
// operations of each class the sweep showed refused first when it was last
// counted. Reaching fewer fails: the sweep stopped reaching operations it
// used to.
const (
	authorizeFirstSweptWrites = 743
	authorizeFirstSweptReads  = 485
)

type answerKind int

const (
	// answerOther is an answer that says nothing about the order: a success,
	// a store this fixture does not build, a framework's own check.
	answerOther answerKind = iota
	// answerRefused is a refusal: forbidden, or a target the caller cannot
	// see.
	answerRefused
	// answerArgument is a 400 or 413 that judged the call's arguments.
	answerArgument
)

// errorAnswer is the kind of answer err is, by the sentinel it wraps.
func errorAnswer(err error) answerKind {
	switch {
	case err == nil:
		return answerOther
	case errors.Is(err, core.ErrForbidden), errors.Is(err, core.ErrNotFound):
		return answerRefused
	case errors.Is(err, core.ErrBadRequest), errors.Is(err, core.ErrTooLarge):
		return answerArgument
	}
	return answerOther
}

// restAnswer is the kind of answer a REST status and body are. A body that
// did not decode is the transport's refusal, not the handler's judgement.
func restAnswer(code int, body string) answerKind {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return answerRefused
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		var reply struct{ Message string }
		_ = json.Unmarshal([]byte(body), &reply)
		if strings.HasPrefix(reply.Message, "bad request: json: ") || reply.Message == "bad request: EOF" {
			return answerOther
		}
		return answerArgument
	}
	return answerOther
}

// sweptAuthzCall is one call the sweep made: the operation, what was sent
// and the names of the arguments or query parameters it set, whether a
// denied audit row was written, the relations it asked OpenFGA for, and what
// it answered. again makes the same call as the fixture is now.
type sweptAuthzCall struct {
	op, sent string
	args     []string
	denied   bool
	verbs    []string // that wrote a denied audit row
	asked    []string
	answer   answerKind
	text     string
	again    func() sweptAuthzCall
}

// refusedFirst reports whether the call was refused before its arguments
// were judged.
func (c sweptAuthzCall) refusedFirst() bool { return c.denied || c.answer == answerRefused }

// judgedArgumentsFirst reports whether the call answered about its arguments
// and wrote no denied row.
func (c sweptAuthzCall) judgedArgumentsFirst() bool { return !c.denied && c.answer == answerArgument }

// namesWhatARefusalNamed reports whether c sets every argument one of the
// refused calls set. A read call that sets less names no resource the caller
// is refused, so it has nothing to authorize on, and may answer about its
// arguments: Render answers a logs or metrics read that names no resource
// with a 400 (argumentsBeforeResource).
func (c sweptAuthzCall) namesWhatARefusalNamed(refused []sweptAuthzCall) bool {
	return slices.ContainsFunc(refused, func(r sweptAuthzCall) bool {
		return !slices.ContainsFunc(r.args, func(arg string) bool { return !slices.Contains(c.args, arg) })
	})
}

// authzFirstFixture is the API over a workspace with sweptApps, the object
// store, projects and sandboxes, as a caller authz decides for.
type authzFirstFixture struct {
	caller   core.Identity
	ws       string
	sink     *lockedAuditSink
	authz    *switchChecker
	srv      *Server
	rest     *http.ServeMux
	contract *renderOpenAPIContract
	schema   graphql.Schema
	mcp      *mcp.ClientSession
	tools    []sweptTool

	mu      sync.Mutex
	toolErr error // the error the last tool call's handler returned
}

// sweptBuildSource is the build source sweptApps holds.
const sweptBuildSource = "bds-d0000000000000000000"

// sweptApps are what the sweep's placeholders name, so that a verb which looks
// its target up first gets to the gate behind that: a service by x (GraphQL
// and MCP) and by ws (REST), and a build source.
func sweptApps(ws string) client.Client {
	source := sampleApp(sweptBuildSource)
	source.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/acme/app"}
	return interceptor.NewClient(fakeClient(sampleApp("web"), sampleApp("x"), sampleApp(ws), source).(client.WithWatch), interceptor.Funcs{
		// A write answers and changes nothing, so no call decides what a later
		// one finds.
		Create: func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error { return nil },
		Update: func(context.Context, client.WithWatch, client.Object, ...client.UpdateOption) error { return nil },
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return nil
		},
		Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error { return nil },
	})
}

// noRegistry is the way to an image registry for a fixture that has none.
type noRegistry struct{}

func (noRegistry) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("this fixture reaches no registry")
}

func newAuthzFirstFixture(t *testing.T, caller core.Identity) *authzFirstFixture {
	t.Helper()
	svc, ws := newObjectService(t)
	f := &authzFirstFixture{caller: caller, ws: ws, sink: &lockedAuditSink{}, authz: &switchChecker{Checker: &fakeChecker{allow: false}}}
	base := &core.Base{Client: sweptApps(ws), Namespace: "default", Authz: f.authz, Audit: f.sink,
		PlatformClients: coretest.PlatformClients{bexClientID: true}}
	projects := newConformProjectEnvStore()
	sandboxes := newConformSandboxStore(ws)
	blueprints, _ := newConformBlueprintStore(ws)
	// A sandbox runtime that holds nothing: one that is not there is retried.
	runtime := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(runtime.Close)
	f.srv = NewServer(base, Deps{
		ObjectStorage: svc, BaseDomain: objectsTestBaseDomain, WebhookStore: newConformWebhookStore(),
		BlueprintsStore: censusBlueprintStore{blueprints}, APIKeys: newFakeKeyStore(),
		RegistryCredsStore: newFakeRCStore(), Secrets: newMemSecretStore(),
		ProjectsStore: projects, EnvironmentsStore: projects,
		SandboxClient: sandbox.NewClient(runtime.URL), SandboxGroups: sandboxes, SandboxImages: &sandbox.Images{Store: sandboxes},
		SandboxSnapshots: &sandbox.Snapshots{Store: sandboxes}, SandboxExecutions: sandboxes, SandboxRecords: sandboxes,
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base", SandboxDefaultPlan: sandbox.PlanStarter,
		ImageRegistryTransport: noRegistry{},
	})
	f.srv.HydraAdminURL = fakeHydraURL(t)
	f.rest = f.srv.restHandler(authRegistrar())
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	f.contract = contract
	schema, err := f.srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	f.schema = schema
	// The SDK turns a handler's error into an isError result before any
	// middleware runs, and keeps the error itself on the result (GetError) on
	// the server's side only.
	f.srv.MCPServer().AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			if call, ok := res.(*mcp.CallToolResult); ok {
				f.mu.Lock()
				f.toolErr = call.GetError()
				f.mu.Unlock()
			}
			return res, err
		}
	})
	f.as(t, caller)
	return f
}

// as makes caller the one the fixture's calls come from.
func (f *authzFirstFixture) as(t *testing.T, caller core.Identity) {
	t.Helper()
	f.caller = caller
	f.mcp = mcpSessionIdentity(t, f.srv, caller)
}

// settle completes call with what it left behind: its denied audit rows, and
// the relations it asked for.
func (f *authzFirstFixture) settle(call sweptAuthzCall) sweptAuthzCall {
	for _, ev := range f.sink.take() {
		if ev.Outcome == core.AuditDenied {
			call.denied = true
			call.verbs = append(call.verbs, ev.Verb)
		}
	}
	call.asked = f.authz.takeAsked()
	return call
}

// callREST sends one request as the sweep's caller.
func (f *authzFirstFixture) callREST(op, method, target, body string) sweptAuthzCall {
	rec := httptest.NewRecorder()
	func() {
		defer func() {
			if recover() != nil {
				rec.Code = http.StatusInternalServerError
			}
		}()
		req := httptest.NewRequest(method, target, strings.NewReader(body)).WithContext(core.WithIdentity(context.Background(), f.caller))
		req.Header.Set("Content-Type", "application/json")
		f.rest.ServeHTTP(rec, req)
	}()
	return f.settle(sweptAuthzCall{op: op, sent: method + " " + target + " " + body,
		answer: restAnswer(rec.Code, rec.Body.String()), text: fmt.Sprintf("%d %s", rec.Code, strings.TrimSpace(rec.Body.String())),
		again: func() sweptAuthzCall { return f.callREST(op, method, target, body) }})
}

// callGraphQL runs one document as the sweep's caller. An error no resolver
// returned is graphql-go's own argument check.
func (f *authzFirstFixture) callGraphQL(op, document string) sweptAuthzCall {
	call := sweptAuthzCall{op: op, sent: document, again: func() sweptAuthzCall { return f.callGraphQL(op, document) }}
	func() {
		defer func() { _ = recover() }()
		res := graphql.Do(graphql.Params{Schema: f.schema, RequestString: document, Context: core.WithIdentity(context.Background(), f.caller)})
		if len(res.Errors) > 0 {
			call.text = res.Errors[0].Message
			call.answer = errorAnswer(resolverError(res.Errors[0].OriginalError()))
		}
	}()
	return f.settle(call)
}

// callMCP calls one tool as the sweep's caller. The input schema's refusal
// and an argument the SDK cannot decode wrap no core sentinel.
func (f *authzFirstFixture) callMCP(op, tool string, args map[string]any) sweptAuthzCall {
	sent, _ := json.Marshal(args)
	call := sweptAuthzCall{op: op, sent: tool + " " + string(sent), again: func() sweptAuthzCall { return f.callMCP(op, tool, args) }}
	f.mu.Lock()
	f.toolErr = nil
	f.mu.Unlock()
	func() {
		defer func() { _ = recover() }()
		res, err := f.mcp.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res == nil || !res.IsError {
			return
		}
		for _, c := range res.Content {
			if text, ok := c.(*mcp.TextContent); ok {
				call.text = text.Text
			}
		}
		f.mu.Lock()
		call.answer = errorAnswer(f.toolErr)
		f.mu.Unlock()
	}()
	return f.settle(call)
}

// sweep makes every call to the operations of apiActions want names: each
// GET with its query parameters (restReadCalls), each other route with an
// empty object (and, when that does not decode, an empty list) for a body,
// each GraphQL field and MCP tool with its required arguments, then each
// optional one added, then every one.
func (f *authzFirstFixture) sweep(want func(op string) bool) []sweptAuthzCall {
	swept := func(op string) bool {
		_, listed := actionOf(op)
		return listed && want(op)
	}
	var out []sweptAuthzCall
	for _, pattern := range serveMuxPatterns(f.rest) {
		op := "REST " + pattern
		if !swept(op) {
			continue
		}
		method, path := splitPattern(pattern)
		target := fillWildcards(strings.Replace(path, "{buildSourceId}", sweptBuildSource, 1), f.ws)
		if strings.Contains(path, "{region}") {
			target = strings.Replace(path, "{region}", string(objectstorage.Oregon), 1)
			target = fillWildcards(strings.Replace(target, "{ownerId}", f.ws, 1), "k")
		}
		if method == http.MethodGet || method == http.MethodHead {
			out = append(out, f.restReadCalls(op, method, target, f.queryParams(pattern, method, target))...)
			continue
		}
		for _, body := range []string{"{}", "[]"} {
			call := f.callREST(op, method, target, body)
			out = append(out, call)
			if !strings.Contains(call.text, "json: cannot unmarshal object") {
				break
			}
		}
	}
	for _, root := range []struct {
		op, prefix string
		fields     graphql.FieldDefinitionMap
	}{{"query", "GQL Query.", f.schema.QueryType().Fields()}, {"mutation", "GQL Mutation.", f.schema.MutationType().Fields()}} {
		for _, name := range slices.Sorted(maps.Keys(root.fields)) {
			op := root.prefix + name
			if !swept(op) {
				continue
			}
			for _, v := range gqlArgVariants(root.op, name, root.fields[name]) {
				call := f.callGraphQL(op, v.document)
				call.args = v.args
				out = append(out, call)
			}
		}
	}
	for _, tool := range f.toolVariants() {
		if !swept(tool.op) {
			continue
		}
		for _, args := range tool.args {
			call := f.callMCP(tool.op, tool.name, args)
			call.args = slices.Sorted(maps.Keys(args))
			out = append(out, call)
		}
	}
	return out
}

// sweptTool is an MCP tool and each set of arguments the sweep calls it with.
type sweptTool struct {
	op, name string
	args     []map[string]any
}

// toolVariants is every tool the server lists, which are the same for every
// caller, read once a fixture.
func (f *authzFirstFixture) toolVariants() []sweptTool {
	if f.tools != nil {
		return f.tools
	}
	listed, err := f.mcp.ListTools(context.Background(), nil)
	if err != nil {
		return nil
	}
	for _, tool := range listed.Tools {
		encoded, _ := json.Marshal(tool.InputSchema)
		var schema map[string]any
		_ = json.Unmarshal(encoded, &schema)
		f.tools = append(f.tools, sweptTool{"MCP " + tool.Name, tool.Name, schemaArgVariants(schema)})
	}
	return f.tools
}

// queryParam is a query parameter a GET is called with: a value it accepts
// and one it refuses.
type queryParam struct{ name, good, bad string }

// queryParams is each query parameter a GET takes: those Render's contract
// declares for it, or, for a bex-native route, nativeQuery.
func (f *authzFirstFixture) queryParams(pattern, method, target string) []queryParam {
	route, _, _, ok := f.contract.renderOperation(pattern, httptest.NewRequest(method, target, nil))
	if !ok {
		out := slices.Clone(nativeQuery)
		for i := range out {
			if namesResource(out[i].name) {
				out[i].good = f.ws
			}
		}
		return out
	}
	var out []queryParam
	for _, p := range append(slices.Clone(route.PathItem.Parameters), route.Operation.Parameters...) {
		if p.Value == nil || p.Value.In != openapi3.ParameterInQuery {
			continue
		}
		var schema *openapi3.Schema
		if p.Value.Schema != nil {
			schema = p.Value.Schema.Value
		}
		out = append(out, schemaQueryParam(p.Value.Name, schema, f.ws))
	}
	return out
}

// namesResource reports whether a query parameter names what a read reads,
// so the sweep sends the workspace for it.
func namesResource(name string) bool {
	switch name {
	case "resource", "project", "environment", "service", "sandbox", "build", "task", "taskRun":
		return true
	}
	return strings.HasSuffix(name, "Id")
}

// schemaQueryParam is the values a parameter Render declares takes: the
// workspace for one that names a resource, and otherwise a value of its
// schema and one outside it.
func schemaQueryParam(name string, schema *openapi3.Schema, ws string) queryParam {
	for schema != nil && schema.Type.Is(openapi3.TypeArray) && schema.Items != nil {
		schema = schema.Items.Value
	}
	p := queryParam{name: name, good: "x", bad: "!"}
	switch {
	case namesResource(name):
		p.good = ws
	case schema == nil:
	case len(schema.Enum) > 0:
		p.good = fmt.Sprint(schema.Enum[0])
	case schema.Type.Is(openapi3.TypeInteger) || schema.Type.Is(openapi3.TypeNumber):
		p.good, p.bad = "1", "-1"
		if schema.Min != nil && *schema.Min > 1 {
			p.good = fmt.Sprint(*schema.Min)
		}
	case schema.Type.Is(openapi3.TypeBoolean):
		p.good, p.bad = "true", "maybe"
	case schema.Format == "date-time":
		p.good = "2026-01-01T00:00:00Z"
	}
	return p
}

// nativeQuery is the query parameters bex's own reads take, which Render's
// contract does not declare. Each bex-native GET is called with each; a read
// ignores one it does not take. One that names a resource is sent the
// fixture's workspace (namesResource).
var nativeQuery = []queryParam{
	{"ownerId", "", "!"}, {"project", "", "!"}, {"environment", "", "!"},
	{"service", "", "!"}, {"resource", "", "!"}, {"parentSessionId", "", "!"},
	{"automationId", "", "!"}, {"sandboxGroupId", "", "!"},
	{"limit", "1", "-1"}, {"afterSeq", "1", "-1"}, {"turn", "1", "-1"}, {"resolutionSeconds", "60", "-1"},
	{"startTime", "2026-01-01T00:00:00Z", "!"}, {"endTime", "2026-01-01T00:00:00Z", "!"},
	{"start", "2026-01-01T00:00:00Z", "!"}, {"end", "2026-01-01T00:00:00Z", "!"}, {"after", "2026-01-01T00:00:00Z", "!"},
	{"mine", "true", "maybe"}, {"archived", "true", "maybe"}, {"fresh", "true", "maybe"},
	{"includeReplicas", "true", "maybe"},
	{"cursor", "x", "!"}, {"direction", "backward", "!"}, {"status", "x", "!"}, {"name", "x", "!"},
	{"region", "oregon", "!"}, {"kind", "x", "!"}, {"tag", "x", "!"}, {"period", "x", "!"},
	{"prefix", "x", "!"}, {"delimiter", "/", "!"}, {"marker", "x", "!"}, {"text", "x", "!"},
	{"textMode", "x", "!"}, {"path", "x", "!"}, {"host", "x", "!"}, {"method", "GET", "!"},
	{"instance", "x", "!"}, {"subject", "x", "!"},
}

// restReadCalls calls a GET with no query string, then with each parameter
// alone, then with those that name what it reads (each refused alone where
// the bare call was not) and each other parameter set to a value it
// refuses, then with every one refused at once.
func (f *authzFirstFixture) restReadCalls(op, method, target string, params []queryParam) []sweptAuthzCall {
	call := func(q url.Values) sweptAuthzCall {
		sent := target
		if len(q) > 0 {
			sent += "?" + q.Encode()
		}
		c := f.callREST(op, method, sent, "")
		c.args = slices.Sorted(maps.Keys(q))
		return c
	}
	out := []sweptAuthzCall{call(nil)}
	named := url.Values{}
	for _, p := range params {
		c := call(url.Values{p.name: {p.good}})
		out = append(out, c)
		if c.refusedFirst() && !out[0].refusedFirst() {
			named.Set(p.name, p.good)
		}
	}
	every := maps.Clone(named)
	for _, p := range params {
		if named.Has(p.name) {
			continue
		}
		q := maps.Clone(named)
		q.Set(p.name, p.bad)
		every.Set(p.name, p.bad)
		out = append(out, call(q))
	}
	if len(every) > len(named) {
		out = append(out, call(every))
	}
	return out
}

// schemaArgVariants is toolArgVariants with values the input schema
// accepts where it can say which: an enum's first value, an object with its
// required properties, so the call reaches the handler. The call with every
// argument leaves out an optional workspaceId: the session selects the
// caller's one workspace, and a placeholder one is refused before the tool
// runs (canAccessCallWorkspace), so no other value would reach the handler.
func schemaArgVariants(schema map[string]any) []map[string]any {
	props, _ := schema["properties"].(map[string]any)
	variants := toolArgVariants(schema)
	for _, args := range variants {
		for name := range args {
			args[name] = schemaValue(props[name], false)
		}
	}
	every := schemaValue(schema, true).(map[string]any)
	if required, _ := schema["required"].([]any); !slices.Contains(required, any("workspaceId")) {
		delete(every, "workspaceId")
	}
	return append(variants, every)
}

// schemaValue is a value the schema property accepts. With every set, an
// object carries each of its properties, not only the required ones, and a
// number is out of range: the call that reaches a value check a verb runs
// below its authorization.
func schemaValue(property any, every bool) any {
	p, _ := property.(map[string]any)
	if enum, ok := p["enum"].([]any); ok && len(enum) > 0 {
		return enum[0]
	}
	if types, ok := p["type"].([]any); ok && len(types) > 0 {
		p = maps.Clone(p)
		p["type"] = types[0]
	}
	switch {
	case every && (p["type"] == "integer" || p["type"] == "number"):
		return -1
	case every && p["type"] == "array":
		return []any{schemaValue(p["items"], every)}
	case p["type"] != "object":
		return sampleSchemaValue(p)
	}
	props, _ := p["properties"].(map[string]any)
	out := map[string]any{}
	required, _ := p["required"].([]any)
	for _, name := range required {
		out[name.(string)] = schemaValue(props[name.(string)], every)
	}
	if every {
		for name, prop := range props {
			out[name] = schemaValue(prop, every)
		}
	}
	return out
}

// gqlVariant is one document the sweep sends, and the arguments it sets.
type gqlVariant struct {
	document string
	args     []string
}

// gqlArgVariants is field called with its required arguments, then with each
// optional one added, as toolArgVariants calls a tool, then with every one
// (gqlEveryLiteral).
func gqlArgVariants(op, name string, field *graphql.FieldDefinition) []gqlVariant {
	// graphql-go orders a field's arguments at random.
	fieldArgs := slices.SortedFunc(slices.Values(field.Args), func(a, b *graphql.Argument) int {
		return strings.Compare(a.PrivateName, b.PrivateName)
	})
	var required, requiredNames []string
	for _, a := range fieldArgs {
		if _, ok := a.Type.(*graphql.NonNull); ok {
			required = append(required, a.PrivateName+": "+gqlSampleLiteral(a.Type))
			requiredNames = append(requiredNames, a.PrivateName)
		}
	}
	out := []gqlVariant{{gqlOperation(op, name, field), requiredNames}}
	for _, a := range fieldArgs {
		if _, ok := a.Type.(*graphql.NonNull); ok {
			continue
		}
		args := append(slices.Clone(required), a.PrivateName+": "+gqlSampleLiteral(a.Type))
		out = append(out, gqlVariant{op + " { " + name + "(" + strings.Join(args, ", ") + ")" + gqlSelection(field.Type) + " }",
			append(slices.Clone(requiredNames), a.PrivateName)})
	}
	if len(fieldArgs) == 0 {
		return out
	}
	var every, names []string
	for _, a := range fieldArgs {
		every = append(every, a.PrivateName+": "+gqlEveryLiteral(a.Type))
		names = append(names, a.PrivateName)
	}
	return append(out, gqlVariant{op + " { " + name + "(" + strings.Join(every, ", ") + ")" + gqlSelection(field.Type) + " }", names})
}

// gqlEveryLiteral is schemaValue's every for a GraphQL type: an input object
// with each of its fields, a number out of range.
func gqlEveryLiteral(t graphql.Type) string {
	switch x := t.(type) {
	case *graphql.NonNull:
		return gqlEveryLiteral(x.OfType)
	case *graphql.List:
		return "[" + gqlEveryLiteral(x.OfType) + "]"
	case *graphql.InputObject:
		var parts []string
		for _, name := range slices.Sorted(maps.Keys(x.Fields())) {
			parts = append(parts, name+": "+gqlEveryLiteral(x.Fields()[name].Type))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case *graphql.Scalar:
		switch x.Name() {
		case "Int":
			return "-1"
		case "Float":
			return "-1.5"
		}
	}
	return gqlSampleLiteral(t)
}

// TestEveryWriteRefusesACallerWithNoAccessFirst is w22/m1212's sweep: every
// non-read operation is refused before its arguments are judged, or listed in
// notRefusedFirst with the reason.
func TestEveryWriteRefusesACallerWithNoAccessFirst(t *testing.T) {
	swept := newAuthzFirstFixture(t, sweepIdentity).sweep(func(op string) bool { return actionsByOp[op].class != core.OpClassRead })
	checkRefusedFirst(t, swept, false, authorizeFirstSweptWrites)
}

// TestEveryReadRefusesACallerWithNoAccessFirst is the sweep for reads
// (w22/125): every read that names a resource is refused before its
// arguments are judged, or listed in notRefusedFirst with the reason.
func TestEveryReadRefusesACallerWithNoAccessFirst(t *testing.T) {
	swept := newAuthzFirstFixture(t, sweepIdentity).sweep(func(op string) bool { return actionsByOp[op].class == core.OpClassRead })
	checkRefusedFirst(t, swept, true, authorizeFirstSweptReads)
}

// checkRefusedFirst is the sweep's verdict on the operations of one class,
// reads or the rest, from the calls the sweep made to them. A read call that
// names less than every refused call is not held to the order
// (namesWhatARefusalNamed); any other call is.
func checkRefusedFirst(t *testing.T, swept []sweptAuthzCall, reads bool, recorded int) {
	t.Helper()
	byOp := map[string][]sweptAuthzCall{}
	for _, c := range swept {
		byOp[c.op] = append(byOp[c.op], c)
	}
	refused := 0
	for _, op := range slices.Sorted(maps.Keys(actionsByOp)) {
		if (actionsByOp[op].class == core.OpClassRead) != reads {
			continue
		}
		calls := byOp[op]
		var first, judged []sweptAuthzCall
		for _, c := range calls {
			if c.refusedFirst() {
				first = append(first, c)
			}
		}
		for _, c := range calls {
			if c.judgedArgumentsFirst() && (!reads || c.namesWhatARefusalNamed(first)) {
				judged = append(judged, c)
			}
		}
		reason, exempt := notRefusedFirst[op]
		gap, known := judgesArgumentsFirst[op]
		switch {
		case exempt && len(first) > 0 && len(judged) == 0:
			t.Errorf("notRefusedFirst lists %s (%s), but %s was refused first: drop the entry", op, reason, first[0].sent)
		case known && len(judged) == 0:
			t.Errorf("judgesArgumentsFirst lists %s (%s), but every call refused first: drop the entry", op, gap)
		case exempt || known:
		case len(judged) > 0:
			t.Errorf("%s judged its arguments before refusing a caller with no access: %s answered %s", op, judged[0].sent, judged[0].text)
		case len(first) == 0:
			answer := "no call"
			if len(calls) > 0 {
				answer = calls[0].sent + " answered " + calls[0].text
			}
			t.Errorf("%s was never refused: %s; reach it, or list it in notRefusedFirst with the reason", op, answer)
		}
		if len(first) > 0 {
			refused++
		}
	}
	for op := range notRefusedFirst {
		if _, listed := actionOf(op); !listed {
			t.Errorf("notRefusedFirst lists %s, which apiActions does not", op)
		}
	}
	for op := range judgesArgumentsFirst {
		if _, listed := actionOf(op); !listed {
			t.Errorf("judgesArgumentsFirst lists %s, which apiActions does not", op)
		}
	}
	if refused < recorded {
		t.Errorf("the sweep showed %d operations refused first, fewer than the %d recorded: it no longer reaches some", refused, recorded)
	}
	t.Logf("%d operations refused first (reads: %v); %d listed in notRefusedFirst", refused, reads, len(notRefusedFirst))
}

// authorizeFirstRow is one call with a value a placeholder does not reach.
// A row marked missing runs as a caller who may do everything, against a
// target that does not exist: it answers 404, not its arguments' 400.
type authorizeFirstRow struct {
	op, note string
	missing  bool
	call     func(f *authzFirstFixture, op string) sweptAuthzCall
}

func restRow(method, path, body string) func(*authzFirstFixture, string) sweptAuthzCall {
	return func(f *authzFirstFixture, op string) sweptAuthzCall {
		return f.callREST(op, method, strings.ReplaceAll(path, "{ws}", f.ws), strings.ReplaceAll(body, "{ws}", f.ws))
	}
}

func graphQLRow(document string) func(*authzFirstFixture, string) sweptAuthzCall {
	return func(f *authzFirstFixture, op string) sweptAuthzCall { return f.callGraphQL(op, document) }
}

func mcpRow(tool, args string) func(*authzFirstFixture, string) sweptAuthzCall {
	return func(f *authzFirstFixture, op string) sweptAuthzCall {
		var m map[string]any
		if err := json.Unmarshal([]byte(args), &m); err != nil {
			panic(err)
		}
		return f.callMCP(op, tool, m)
	}
}

const (
	missingSession   = "ags-d0000000000000000000"
	missingBlueprint = "exs-d0000000000000000000"
	missingWebhook   = "whk-d0000000000000000000"
)

// authorizeFirstRows are the bad values the sweep's placeholders do not
// reach, one row per case w22/m1212 found. Each is refused before its value
// is judged; reverting the fix a row names fails it.
var authorizeFirstRows = []authorizeFirstRow{
	// w34-routine/232: wait_agent_sessions judged a non-empty ids' values first.
	{op: "MCP wait_agent_sessions", note: "w34-routine/232", call: mcpRow("wait_agent_sessions", `{"ids": ["`+missingSession+`"], "until": "never"}`)},
	{op: "MCP wait_agent_sessions", note: "w34-routine/232", call: mcpRow("wait_agent_sessions", `{"ids": ["`+missingSession+`"], "timeoutSeconds": 0}`)},
	{op: "MCP wait_agent_sessions", note: "w34-routine/232", call: mcpRow("wait_agent_sessions", `{"ids": ["not a session"]}`)},
	// w34-routine/294: a session's tags and an attachment's content.
	{op: "REST PUT /v1/agent-sessions/{id}/tags", note: "w34-routine/294", call: restRow(http.MethodPut, "/v1/agent-sessions/"+missingSession+"/tags", `{"tags": null}`)},
	{op: "MCP upload_agent_attachment", note: "w34-routine/294", call: mcpRow("upload_agent_attachment", `{"name": "a.txt", "contentBase64": "not base64!"}`)},
	// w34-routine/389: GraphQL inputs read before the verb.
	{op: "GQL Mutation.createAgentAutomation", note: "w34-routine/389", call: graphQLRow(`mutation { createAgentAutomation(input: {template: {task: "x", agentConfig: {agent: "x"}, outputSchema: "not json"}}) { id } }`)},
	{op: "GQL Mutation.createAgentAutomation", note: "w34-routine/389", call: graphQLRow(`mutation { createAgentAutomation(input: {triggers: [{type: "schedule", schedule: {frequency: "once", timezone: "UTC", runAt: "not a time"}}]}) { id } }`)},
	{op: "GQL Mutation.updateAgentAutomation", note: "w34-routine/389", call: graphQLRow(`mutation { updateAgentAutomation(id: "aau-d0000000000000000000", input: {template: {task: "x", agentConfig: {agent: "x"}, outputSchema: "not json"}}) { id } }`)},
	{op: "GQL Mutation.createAgentSession", note: "w34-routine/389", call: graphQLRow(`mutation { createAgentSession(repo: "acme/app", agentConfig: {agent: "x", task: "x"}, outputSchema: "not json") { id } }`)},
	{op: "GQL Mutation.steerAgentSession", note: "w34-routine/389", call: graphQLRow(`mutation { steerAgentSession(id: "` + missingSession + `", prompt: "x", outputSchema: "not json") { id } }`)},
	{op: "GQL Mutation.createSandboxSnapshot", note: "w34-routine/389", call: graphQLRow(`mutation { createSandboxSnapshot(sandboxId: "sbx-d0000000000000000000", expiresAt: "not a time") { id } }`)},
	// A deploy's or a build's clearCache and deployMode (w22/m1212).
	{op: "GQL Mutation.triggerDeploy", note: "w22/m1212", call: graphQLRow(`mutation { triggerDeploy(serviceId: "web", clearCache: "sometimes") { id } }`)},
	{op: "GQL Mutation.triggerDeploy", note: "w22/m1212", call: graphQLRow(`mutation { triggerDeploy(serviceId: "web", deployMode: "") { id } }`)},
	{op: "MCP trigger_deploy", note: "w22/m1212", call: mcpRow("trigger_deploy", `{"serviceId": "web", "clearCache": "sometimes"}`)},
	{op: "MCP trigger_deploy", note: "w22/m1212", call: mcpRow("trigger_deploy", `{"serviceId": "web", "deployMode": ""}`)},
	{op: "GQL Mutation.triggerBuild", note: "w22/m1212", call: graphQLRow(`mutation { triggerBuild(buildSourceId: "bds-d0000000000000000000", clearCache: "sometimes") { id } }`)},
	{op: "MCP trigger_build_source_build", note: "w22/m1212", call: mcpRow("trigger_build_source_build", `{"buildSourceId": "bds-d0000000000000000000", "clearCache": "sometimes"}`)},
	// A datastore allow list that names neither form (w22/m1212).
	{op: "GQL Mutation.setDatabaseIpAllowList", note: "w22/m1212", call: graphQLRow(`mutation { setDatabaseIpAllowList(id: "dpg-d0000000000000000000") { id } }`)},
	{op: "GQL Mutation.setKeyValueIpAllowList", note: "w22/m1212", call: graphQLRow(`mutation { setKeyValueIpAllowList(id: "red-d0000000000000000000") { id } }`)},
	// A sandbox port that is not a number, a shared filesystem's name (w22/m1212).
	{op: "REST PUT /v1/sandboxes/{id}/ports/{port}", note: "w22/m1212", call: restRow(http.MethodPut, "/v1/sandboxes/sbx-d0000000000000000000/ports/http", "")},
	{op: "REST DELETE /v1/sandboxes/{id}/ports/{port}", note: "w22/m1212", call: restRow(http.MethodDelete, "/v1/sandboxes/sbx-d0000000000000000000/ports/http", "")},
	{op: "REST POST /v1/shared-filesystems", note: "w22/m1212", call: restRow(http.MethodPost, "/v1/shared-filesystems?ownerId={ws}", `{"name": "Not A Name"}`)},
	// w34-routine/308 and 233: a missing target is 404 whatever else is wrong.
	{op: "MCP preview_blueprint", note: "w34-routine/308", missing: true, call: mcpRow("preview_blueprint", `{"repo": "https://github.com/acme/app", "blueprintId": "`+missingBlueprint+`", "existingResources": "neither"}`)},
	{op: "GQL Query.blueprintPreview", note: "w34-routine/308", missing: true, call: graphQLRow(`query { blueprintPreview(repo: "https://github.com/acme/app", blueprintId: "` + missingBlueprint + `", existingResources: "neither") { __typename } }`)},
	{op: "REST POST /v1/webhooks/{id}/events/{attemptId}/resend", note: "w34-routine/233", missing: true, call: restRow(http.MethodPost, "/v1/webhooks/"+missingWebhook+"/events/whd-d0000000000000000000/resend", `{}`)},
	// Reads (w22/125): GraphQL's webhook list judged its limit first, and the
	// reads the sweep's placeholders do not reach.
	{op: "GQL Query.webhookEndpoints", note: "w22/125", call: graphQLRow(`query { webhookEndpoints(limit: -1) { id } }`)},
	{op: "GQL Query.metrics", note: "w22/125", call: graphQLRow(`query { metrics(query: {name: "cpu", filters: [{field: "RESOURCE", values: ["srv-d0000000000000000000"]}], start: "not a time"}) { __typename } }`)},
	{op: "GQL Query.metricsFilters", note: "w22/125", call: graphQLRow(`query { metricsFilters(query: {filters: [{field: "RESOURCE", values: ["srv-d0000000000000000000"]}], outputFilters: ["instance"], start: "not a time"}) { __typename } }`)},
	{op: "REST POST /v1/blueprints/validate", note: "w22/125", call: restRow(http.MethodPost, "/v1/blueprints/validate", `{"ownerId": "{ws}", "bexYaml": "services: ["}`)},
	// w34-routine/572: a blank pin is refused, after the caller's access.
	{op: "REST POST /v1/blueprints/{id}/approve", note: "w34-routine/572", call: restRow(http.MethodPost, "/v1/blueprints/"+missingBlueprint+"/approve?ownerId={ws}", `{"syncId": ""}`)},
	{op: "GQL Mutation.approveBlueprint", note: "w34-routine/572", call: graphQLRow(`mutation { approveBlueprint(id: "` + missingBlueprint + `", syncId: "") { id } }`)},
	{op: "MCP approve_blueprint", note: "w34-routine/572", call: mcpRow("approve_blueprint", `{"blueprintId": "`+missingBlueprint+`", "syncId": ""}`)},
	{op: "REST POST /v1/blueprints/{id}/sync", note: "w34-routine/572", call: restRow(http.MethodPost, "/v1/blueprints/"+missingBlueprint+"/sync", `{"ownerId": "{ws}", "commitId": ""}`)},
	{op: "GQL Mutation.syncBlueprint", note: "w34-routine/572", call: graphQLRow(`mutation { syncBlueprint(id: "` + missingBlueprint + `", commitId: "") { __typename } }`)},
	{op: "MCP sync_blueprint", note: "w34-routine/572", call: mcpRow("sync_blueprint", `{"id": "`+missingBlueprint+`", "commitId": ""}`)},
	// w34-routine/581: a blank commit, image, build or event type is refused,
	// after the caller's access.
	{op: "REST POST /v1/services/{id}/deploys", note: "w34-routine/581", call: restRow(http.MethodPost, "/v1/services/web/deploys", `{"commitId": ""}`)},
	{op: "GQL Mutation.triggerDeploy", note: "w34-routine/581", call: graphQLRow(`mutation { triggerDeploy(serviceId: "web", commitId: "") { id } }`)},
	{op: "MCP trigger_deploy", note: "w34-routine/581", call: mcpRow("trigger_deploy", `{"serviceId": "web", "imageUrl": "", "buildId": ""}`)},
	{op: "REST POST /v1/build-sources/{buildSourceId}/builds", note: "w34-routine/581", call: restRow(http.MethodPost, "/v1/build-sources/bds-d0000000000000000000/builds", `{"commitId": ""}`)},
	{op: "GQL Mutation.triggerBuild", note: "w34-routine/581", call: graphQLRow(`mutation { triggerBuild(buildSourceId: "bds-d0000000000000000000", commitId: "") { id } }`)},
	{op: "MCP trigger_build_source_build", note: "w34-routine/581", call: mcpRow("trigger_build_source_build", `{"buildSourceId": "bds-d0000000000000000000", "commitId": ""}`)},
	{op: "GQL Query.serviceEvents", note: "w34-routine/581", call: graphQLRow(`query { serviceEvents(serviceId: "web", type: "") { id } }`)},
	{op: "MCP list_service_events", note: "w34-routine/581", call: mcpRow("list_service_events", `{"serviceId": "web", "type": ""}`)},
	// w34-routine/619: a blank run, time, image, group, workspace or session is
	// refused, after the caller's access.
	{op: "MCP cancel_cron_job_run", note: "w34-routine/619", call: mcpRow("cancel_cron_job_run", `{"serviceId": "web", "runId": ""}`)},
	{op: "GQL Mutation.recoverDatabase", note: "w34-routine/619", call: graphQLRow(`mutation { recoverDatabase(id: "dpg-d0000000000000000000", name: "copy", targetTime: "") { id } }`)},
	{op: "MCP recover_postgres", note: "w34-routine/619", call: mcpRow("recover_postgres", `{"postgresId": "dpg-d0000000000000000000", "name": "copy", "targetTime": ""}`)},
	{op: "GQL Mutation.createSandbox", note: "w34-routine/619", call: graphQLRow(`mutation { createSandbox(snapshotId: "", sandboxGroupId: "") { id } }`)},
	{op: "MCP spawn_sandbox", note: "w34-routine/619", call: mcpRow("spawn_sandbox", `{"buildId": "", "sandboxGroupId": ""}`)},
	{op: "REST POST /v1/env-groups/{id}/clone", note: "w34-routine/619", call: restRow(http.MethodPost, "/v1/env-groups/evg-d0000000000000000000/clone", `{"name": "copy", "ownerId": ""}`)},
	{op: "GQL Mutation.cloneEnvGroup", note: "w34-routine/619", call: graphQLRow(`mutation { cloneEnvGroup(id: "evg-d0000000000000000000", name: "copy", ownerId: "") { id } }`)},
	{op: "MCP clone_env_group", note: "w34-routine/619", call: mcpRow("clone_env_group", `{"id": "evg-d0000000000000000000", "name": "copy", "targetWorkspaceId": ""}`)},
	{op: "REST POST /v1/agent-sessions", note: "w34-routine/619", call: restRow(http.MethodPost, "/v1/agent-sessions?ownerId={ws}", `{"resumeSessionId": "", "agentConfig": {"agent": "codex", "task": "x"}}`)},
	{op: "GQL Mutation.createAgentSession", note: "w34-routine/619", call: graphQLRow(`mutation { createAgentSession(repo: "acme/app", agentConfig: {agent: "codex", task: "x"}, parentSessionId: "") { id } }`)},
	{op: "MCP create_agent_session", note: "w34-routine/619", call: mcpRow("create_agent_session", `{"resumeSessionId": "", "parentSessionId": ""}`)},
	// w34-routine/618: a blank environment is refused, after the caller's access.
	{op: "GQL Mutation.createService", note: "w34-routine/618", call: graphQLRow(`mutation { createService(name: "web", type: "web_service", image: "nginx:1.27", environmentId: "") { id } }`)},
	{op: "MCP create_web_service", note: "w34-routine/618", call: mcpRow("create_web_service", `{"name": "web", "image": "nginx:1.27", "runtime": "image", "environmentId": ""}`)},
	{op: "MCP create_static_site", note: "w34-routine/618", call: mcpRow("create_static_site", `{"name": "site", "repo": "https://github.com/acme/app", "buildCommand": "", "environmentId": ""}`)},
	{op: "MCP create_cron_job", note: "w34-routine/618", call: mcpRow("create_cron_job", `{"name": "job", "image": "nginx:1.27", "runtime": "image", "schedule": "0 * * * *", "environmentId": ""}`)},
	{op: "GQL Mutation.createDatabase", note: "w34-routine/618", call: graphQLRow(`mutation { createDatabase(name: "db", environmentId: "") { id } }`)},
	{op: "MCP create_postgres", note: "w34-routine/618", call: mcpRow("create_postgres", `{"name": "db", "environmentId": ""}`)},
	{op: "GQL Mutation.recoverDatabase", note: "w34-routine/618", call: graphQLRow(`mutation { recoverDatabase(id: "dpg-d0000000000000000000", name: "copy", environmentId: "") { id } }`)},
	{op: "MCP recover_postgres", note: "w34-routine/618", call: mcpRow("recover_postgres", `{"postgresId": "dpg-d0000000000000000000", "name": "copy", "environmentId": ""}`)},
	{op: "GQL Mutation.createKeyValue", note: "w34-routine/618", call: graphQLRow(`mutation { createKeyValue(name: "kv", environmentId: "") { id } }`)},
	{op: "MCP create_key_value", note: "w34-routine/618", call: mcpRow("create_key_value", `{"name": "kv", "environmentId": ""}`)},
	{op: "GQL Mutation.createEnvGroup", note: "w34-routine/618", call: graphQLRow(`mutation { createEnvGroup(name: "group", environmentId: "") { id } }`)},
	{op: "MCP create_env_group", note: "w34-routine/618", call: mcpRow("create_env_group", `{"name": "group", "environmentId": ""}`)},
	{op: "GQL Mutation.cloneEnvGroup", note: "w34-routine/618", call: graphQLRow(`mutation { cloneEnvGroup(id: "evg-d0000000000000000000", name: "copy", environmentId: "") { id } }`)},
	{op: "MCP clone_env_group", note: "w34-routine/618", call: mcpRow("clone_env_group", `{"id": "evg-d0000000000000000000", "name": "copy", "environmentId": ""}`)},
	{op: "MCP move_env_group", note: "w34-routine/618", call: mcpRow("move_env_group", `{"id": "evg-d0000000000000000000", "environmentId": ""}`)},
	{op: "GQL Mutation.createSandboxGroup", note: "w34-routine/618", call: graphQLRow(`mutation { createSandboxGroup(name: "group", environmentId: "") { id } }`)},
	{op: "MCP create_sandbox_group", note: "w34-routine/618", call: mcpRow("create_sandbox_group", `{"name": "group", "environmentId": ""}`)},
	{op: "GQL Mutation.setSandboxGroupEnvironment", note: "w34-routine/618", call: graphQLRow(`mutation { setSandboxGroupEnvironment(id: "sbg-d0000000000000000000", environmentId: "") { id } }`)},
	{op: "MCP set_sandbox_group_environment", note: "w34-routine/618", call: mcpRow("set_sandbox_group_environment", `{"id": "sbg-d0000000000000000000", "environmentId": ""}`)},
	// w34-routine/622: a blank repository, branch, project, status or key is
	// refused, after the caller's access.
	{op: "GQL Mutation.createService", note: "w34-routine/622", call: graphQLRow(`mutation { createService(name: "web", type: "web_service", repo: "https://github.com/acme/app", branch: "") { id } }`)},
	{op: "REST POST /v1/blueprints/deploy", note: "w34-routine/622", call: restRow(http.MethodPost, "/v1/blueprints/deploy", `{"ownerId": "{ws}", "bexYaml": "services: []", "repo": "", "branch": ""}`)},
	{op: "MCP deploy", note: "w34-routine/622", call: mcpRow("deploy", `{"bexYaml": "services: []", "repo": "", "branch": ""}`)},
	{op: "GQL Mutation.createBuildSource", note: "w34-routine/622", call: graphQLRow(`mutation { createBuildSource(ownerId: "{ws}", name: "mono", projectId: "", git: {repoUrl: "https://github.com/acme/app", runtime: "node", branch: ""}) { id } }`)},
	{op: "MCP create_build_source", note: "w34-routine/622", call: mcpRow("create_build_source", `{"name": "mono", "projectId": "", "git": {"repoUrl": "https://github.com/acme/app", "runtime": "node", "branch": ""}}`)},
	{op: "GQL Mutation.createEnvironment", note: "w34-routine/622", call: graphQLRow(`mutation { createEnvironment(name: "prod", projectId: "prj-d0000000000000000000", protectedStatus: "") { id } }`)},
	{op: "MCP create_environment", note: "w34-routine/622", call: mcpRow("create_environment", `{"name": "prod", "projectId": "prj-d0000000000000000000", "protectedStatus": ""}`)},
	{op: "REST POST /v1/agent-sessions", note: "w34-routine/622", call: restRow(http.MethodPost, "/v1/agent-sessions?ownerId={ws}", `{"repo": "", "idempotencyKey": "", "agentConfig": {"agent": "codex", "task": "x"}}`)},
	{op: "GQL Mutation.createAgentSession", note: "w34-routine/622", call: graphQLRow(`mutation { createAgentSession(repo: "acme/app", agentConfig: {agent: "codex", task: "x"}, idempotencyKey: "") { id } }`)},
	{op: "MCP create_agent_session", note: "w34-routine/622", call: mcpRow("create_agent_session", `{"repo": "", "idempotencyKey": "", "agentConfig": {"agent": "codex", "task": "x"}}`)},
	{op: "REST POST /v1/agent-sessions/{id}/steer", note: "w34-routine/622", call: restRow(http.MethodPost, "/v1/agent-sessions/"+missingSession+"/steer", `{"prompt": "x", "idempotencyKey": ""}`)},
	{op: "GQL Mutation.steerAgentSession", note: "w34-routine/622", call: graphQLRow(`mutation { steerAgentSession(id: "` + missingSession + `", prompt: "x", idempotencyKey: "") { id } }`)},
	{op: "MCP send_agent_session_message", note: "w34-routine/622", call: mcpRow("send_agent_session_message", `{"id": "`+missingSession+`", "prompt": "x", "idempotencyKey": ""}`)},
	{op: "REST POST /v1/agent-automations", note: "w34-routine/622", call: restRow(http.MethodPost, "/v1/agent-automations?ownerId={ws}", `{"name": "nightly", "template": {"task": "x", "repo": "", "agentConfig": {"agent": "codex"}}}`)},
	{op: "GQL Mutation.createAgentAutomation", note: "w34-routine/622", call: graphQLRow(`mutation { createAgentAutomation(input: {name: "nightly", template: {task: "x", repo: "", agentConfig: {agent: "codex"}}}) { id } }`)},
	{op: "MCP create_agent_automation", note: "w34-routine/622", call: mcpRow("create_agent_automation", `{"name": "nightly", "template": {"task": "x", "repo": "", "agentConfig": {"agent": "codex"}}}`)},
	// The API-key half of w34-routine/233 needs a deployment that scopes keys:
	// apikeys' TestPermissionsUpdateFindsTheKeyBeforeJudgingTheGrant.

	// Fixed before w22/m1212, kept as the evidence their notes closed on.
	{op: "REST POST /v1/services", note: "w34-routine/262", call: restRow(http.MethodPost, "/v1/services",
		`{"ownerId": "{ws}", "type": "static_site", "name": "site", "repo": "https://github.com/acme/app", "serviceDetails": {"routes": [{"type": "rewrite", "source": "/*", "destination": "/index.html", "priority": -1}]}}`)},
	{op: "REST POST /v1/registrycredentials", note: "w34-routine/320", call: restRow(http.MethodPost, "/v1/registrycredentials",
		`{"ownerId": "{ws}", "name": "creds", "registry": "DOCKER", "username": "u", "authToken": "t", "expiresAt": "not a time"}`)},
	{op: "REST PATCH /v1/registrycredentials/{registryCredentialId}", note: "w34-routine/320", missing: true, call: restRow(http.MethodPatch, "/v1/registrycredentials/rgc-d0000000000000000000?ownerId={ws}", `{"expiresAt": "not a time"}`)},
	{op: "GQL Mutation.createRegistryCredential", note: "w34-routine/320", call: graphQLRow(`mutation { createRegistryCredential(registry: "BOGUS", username: "u", authToken: "t") { id } }`)},
	{op: "MCP update_registry_credential", note: "w34-routine/320", missing: true, call: mcpRow("update_registry_credential", `{"id": "rgc-d0000000000000000000", "expiresAt": "not a time"}`)},
	{op: "REST POST /v1/sandboxes", note: "w34-routine/431", call: restRow(http.MethodPost, "/v1/sandboxes", `{"ownerId": "{ws}", "exposedPorts": [{"port": 8080}], "sharedFilesystems": [{"name": "data", "mountPath": "/data"}]}`)},
}

// TestABadValueIsJudgedOnlyAfterTheCallerIsAuthorized runs authorizeFirstRows:
// a caller with no access reads the refusal, and a missing target is 404.
func TestABadValueIsJudgedOnlyAfterTheCallerIsAuthorized(t *testing.T) {
	f := newAuthzFirstFixture(t, sweepIdentity)
	for _, row := range authorizeFirstRows {
		f.authz.set(&fakeChecker{allow: row.missing})
		c := row.call(f, row.op)
		want := "the caller refused first"
		if row.missing {
			want = "404 for the missing target"
		}
		if !c.refusedFirst() {
			t.Errorf("%s (%s): %s answered %s, want %s", row.op, row.note, c.sent, c.text, want)
		}
	}
}
