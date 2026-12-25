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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Sandbox flags the pinned Render CLI v2.35 sends (w2/m263): each one does what
// Render documents, or is refused by name before any OpenSandbox call.

// recordingUpstream answers creates like OpenSandbox and records the body.
func recordingUpstream(t *testing.T) (*Service, *createRequest) {
	t.Helper()
	got := &createRequest{}
	svc := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(got); err != nil {
			t.Errorf("decode create: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"os-1","status":{"state":"Running"}}`))
	})
	return svc, got
}

func refusingUpstream(t *testing.T) *Service {
	t.Helper()
	return stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a refused create reached OpenSandbox: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != code {
		t.Fatalf("error = %v, want %s", err, code)
	}
}

func TestPlanSizesTheSandbox(t *testing.T) {
	for _, tc := range []struct {
		plan      Plan
		cpu, mem  string
		weightMil string
	}{
		{Plan1C2G, "1", "2Gi", "1211"},
		{Plan2C4G, "2", "4Gi", "2422"},
		{Plan4C8G, "4", "8Gi", "4845"},
		{Plan8C16G, "8", "16Gi", "9689"},
		// Deprecated aliases keep Render's sizes: starter is the 0.5 CPU
		// rung, standard ≡ 1c-2g, pro ≡ 2c-4g.
		{PlanStarter, "500m", "512Mi", "553"},
		{PlanStandard, "1", "2Gi", "1211"},
		{PlanPro, "2", "4Gi", "2422"},
	} {
		t.Run(string(tc.plan), func(t *testing.T) {
			svc, got := recordingUpstream(t)
			sb, err := svc.Create(callerCtx(), CreateRequest{Template: "node", Plan: tc.plan})
			if err != nil {
				t.Fatal(err)
			}
			if got.ResourceLimits.CPU != tc.cpu || got.ResourceLimits.Memory != tc.mem {
				t.Errorf("limits = %+v, want %s/%s", got.ResourceLimits, tc.cpu, tc.mem)
			}
			// Billing follows the resources (weighted compute seconds), so a
			// larger plan accrues proportionally with no pricing entry of its own.
			if got.Metadata[metadataComputeWeight] != tc.weightMil {
				t.Errorf("compute weight = %s, want %s", got.Metadata[metadataComputeWeight], tc.weightMil)
			}
			// The memory meter (w22/m313) bills the same allocated memory, in MiB.
			if want := strconv.FormatInt(memoryMiBOf(tc.mem), 10); got.Metadata[metadataMemoryMiB] != want {
				t.Errorf("memory MiB = %s, want %s", got.Metadata[metadataMemoryMiB], want)
			}
			if sb.Plan != tc.plan || got.Metadata[metadataPlan] != string(tc.plan) {
				t.Errorf("plan echo = %q / metadata %q, want %q", sb.Plan, got.Metadata[metadataPlan], tc.plan)
			}
		})
	}
}

// w6/m565: a size or a recorded weight names the plan of that size, the
// spec-named one before the deprecated alias Render documents with the same
// size, and no plan when none has it. An agent sandbox's plan is the first, and
// the plan a past starter-labelled one ran at is the second.
func TestPlanOfSizeAndOfWeight(t *testing.T) {
	for _, tc := range []struct {
		cpu, memory string
		weight      int64
		want        Plan
	}{
		{"500m", "512Mi", 553, PlanStarter},
		{"1", "2Gi", 1211, Plan1C2G},
		{"2", "4Gi", 2422, Plan2C4G},
		{"4", "8Gi", 4845, Plan4C8G},
		{"8", "16Gi", 9689, Plan8C16G},
		// Quantities, not spellings.
		{"2000m", "4096Mi", 2422, Plan2C4G},
	} {
		if got := planOfSize(tc.cpu, tc.memory); got != tc.want {
			t.Errorf("planOfSize(%s, %s) = %q, want %q", tc.cpu, tc.memory, got, tc.want)
		}
		if got, ok := PlanOfWeight(tc.weight); !ok || got != tc.want {
			t.Errorf("PlanOfWeight(%d) = %q, %v; want %q", tc.weight, got, ok, tc.want)
		}
	}
	for _, size := range [][2]string{{"3", "6Gi"}, {"2", "8Gi"}, {"", ""}, {"bad", "4Gi"}} {
		if got := planOfSize(size[0], size[1]); got != "" {
			t.Errorf("planOfSize(%s, %s) = %q, want none", size[0], size[1], got)
		}
	}
	for _, weight := range []int64{0, 1000, 3634} {
		if got, ok := PlanOfWeight(weight); ok {
			t.Errorf("PlanOfWeight(%d) = %q, want none", weight, got)
		}
	}
}

// w7/063: the agent template's driver cannot start without a session's env,
// which a public create cannot set, so the public create refuses it as an
// unknown template before reaching OpenSandbox.
func TestPublicCreateRefusesASessionOnlyTemplate(t *testing.T) {
	svc := refusingUpstream(t)
	svc.Templates["agent"] = Template{Image: "agent:1", Entrypoint: []string{"bex-agent-driver"}, SessionOnly: true}
	_, err := svc.Create(callerCtx(), CreateRequest{Template: "agent"})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "unknown template") || strings.Contains(err.Error(), "agent") {
		t.Fatalf("public create of a session-only template = %v, want 400 unknown template, naming neither it nor any session-only template", err)
	}
}

func TestOmittedPlanKeepsTheTemplateSize(t *testing.T) {
	svc, got := recordingUpstream(t)
	svc.Templates["agent"] = Template{Image: "agent:1", Entrypoint: []string{"sh"}, CPU: "2", Memory: "4Gi"}
	svc.DefaultPlan = PlanStarter
	sb, err := svc.Create(callerCtx(), CreateRequest{Template: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ResourceLimits.CPU != "2" || got.ResourceLimits.Memory != "4Gi" || sb.Plan != PlanStarter {
		t.Errorf("limits = %+v plan %q, want the template's 2/4Gi labelled with the default plan", got.ResourceLimits, sb.Plan)
	}
}

// w8/247: a sandbox created with no plan is Render's default, 1c-2g, in name,
// size and meter weight. bex answered the deprecated starter (0.5 CPU, 512 MiB),
// a name the CLI's own help no longer lists. A named plan, the deprecated ones
// included, is still what was asked for.
func TestOmittedPlanIsRendersDefault(t *testing.T) {
	if DefaultPlan != Plan1C2G {
		t.Fatalf("DefaultPlan = %q, want Render's default 1c-2g", DefaultPlan)
	}
	cpu, memory, ok := PlanLimits(DefaultPlan)
	if !ok || cpu != "1" || memory != "2Gi" {
		t.Fatalf("the default plan's limits = %s / %s (known %v), want 1 CPU and 2Gi", cpu, memory, ok)
	}
	// Wired as cmd/api wires it: the default template is the default plan's
	// size, and the default plan labels a create that names none.
	svc, got := recordingUpstream(t)
	svc.Templates["base"] = Template{Image: "alpine:3", Entrypoint: []string{"sleep", "infinity"}, CPU: cpu, Memory: memory}
	svc.DefaultTemplate, svc.DefaultPlan = "base", DefaultPlan
	sb, err := svc.Create(callerCtx(), CreateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if sb.Plan != Plan1C2G || got.Metadata[metadataPlan] != "1c-2g" {
		t.Errorf("plan = %q / metadata %q, want 1c-2g", sb.Plan, got.Metadata[metadataPlan])
	}
	if got.ResourceLimits.CPU != "1" || got.ResourceLimits.Memory != "2Gi" {
		t.Errorf("limits = %+v, want 1 CPU and 2Gi", got.ResourceLimits)
	}
	named, gotNamed := recordingUpstream(t)
	named.Templates["base"] = svc.Templates["base"]
	named.DefaultTemplate, named.DefaultPlan = "base", DefaultPlan
	explicit, err := named.Create(callerCtx(), CreateRequest{Plan: Plan1C2G})
	if err != nil {
		t.Fatal(err)
	}
	if gotNamed.Metadata[metadataComputeWeight] != got.Metadata[metadataComputeWeight] || gotNamed.Metadata[metadataMemoryMiB] != got.Metadata[metadataMemoryMiB] || explicit.Plan != sb.Plan {
		t.Errorf("an omitted plan is metered as weight %s / %s MiB, an explicit 1c-2g as %s / %s MiB; want the same",
			got.Metadata[metadataComputeWeight], got.Metadata[metadataMemoryMiB], gotNamed.Metadata[metadataComputeWeight], gotNamed.Metadata[metadataMemoryMiB])
	}
	starter, gotStarter := recordingUpstream(t)
	starter.Templates["base"] = svc.Templates["base"]
	starter.DefaultTemplate, starter.DefaultPlan = "base", DefaultPlan
	old, err := starter.Create(callerCtx(), CreateRequest{Plan: PlanStarter})
	if err != nil {
		t.Fatal(err)
	}
	if old.Plan != PlanStarter || gotStarter.ResourceLimits.CPU != "500m" || gotStarter.ResourceLimits.Memory != "512Mi" {
		t.Errorf("--plan starter = %q with limits %+v, want it still accepted at its own size", old.Plan, gotStarter.ResourceLimits)
	}
}

func TestUnknownPlanIsRefusedWithTheAcceptedNames(t *testing.T) {
	_, err := refusingUpstream(t).Create(callerCtx(), CreateRequest{Template: "node", Plan: "2c-2g"})
	wantCode(t, err, "invalid_sandbox_plan")
	if !strings.Contains(err.Error(), "unknown sandbox plan;") || strings.Contains(err.Error(), "2c-2g") {
		t.Errorf("message %q does not call the plan unknown, or repeats it (ADR006, w22/m1214)", err.Error())
	}
	for _, name := range []string{"1c-2g", "2c-4g", "4c-8g", "8c-16g", "starter", "standard", "pro"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("message %q does not list %s", err.Error(), name)
		}
	}
}

// Render's 16c-32g, 32c-64g and 32c-128g are refused by name, with the size no
// bex sandbox node has, on REST, GraphQL and MCP alike: Render's
// invalid_sandbox_plan with the accepted plans, never "unknown", and nothing
// reaches OpenSandbox (w41/001).
func TestRenderPlansWithoutANodeAreRefusedByNameOnEverySurface(t *testing.T) {
	svc := refusingUpstream(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	client := mcpClient(t, svc)
	for plan, size := range map[Plan]string{
		"16c-32g":  "16 CPUs and 32 GB",
		"32c-64g":  "32 CPUs and 64 GB",
		"32c-128g": "32 CPUs and 128 GB",
	} {
		if ValidPlan(plan) {
			t.Errorf("%s is accepted, so the refusal below can never answer it", plan)
		}
		wantMessage := func(surface, message string) {
			t.Helper()
			for _, want := range []string{
				fmt.Sprintf("sandbox plan %q is not available on bex yet", plan),
				size, "no sandbox node of that size",
				"use one of 1c-2g, 2c-4g, 4c-8g, 8c-16g, starter, standard, pro",
			} {
				if !strings.Contains(message, want) {
					t.Errorf("%s --plan %s: message %q does not say %q", surface, plan, message, want)
				}
			}
			if strings.Contains(message, "unknown") {
				t.Errorf("%s --plan %s: message %q calls Render's plan unknown", surface, plan, message)
			}
		}

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes",
			strings.NewReader(`{"template":"node","plan":"`+string(plan)+`"}`)).WithContext(callerCtx()))
		var rest struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Params  map[string]any `json:"params"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &rest)
		if rec.Code != http.StatusBadRequest || rest.Code != CodeInvalidSandboxPlan {
			t.Errorf("REST --plan %s = %d %s, want 400 %s", plan, rec.Code, rec.Body, CodeInvalidSandboxPlan)
		}
		if supported, _ := json.Marshal(rest.Params["supported"]); string(supported) != `["1c-2g","2c-4g","4c-8g","8c-16g","starter","standard","pro"]` {
			t.Errorf("REST --plan %s: params.supported = %s, want the accepted plans", plan, supported)
		}
		wantMessage("REST", rest.Message)

		res := graphql.Do(graphql.Params{
			Schema:         schema,
			RequestString:  `mutation($p: String) { createSandbox(template: "node", plan: $p) { id } }`,
			VariableValues: map[string]any{"p": string(plan)},
			Context:        callerCtx(),
		})
		if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != CodeInvalidSandboxPlan {
			t.Fatalf("GraphQL --plan %s = %#v, want %s", plan, res.Errors, CodeInvalidSandboxPlan)
		}
		wantMessage("GraphQL", res.Errors[0].Message)

		toolRes, err := client.CallTool(callerCtx(), &mcp.CallToolParams{
			Name: "spawn_sandbox", Arguments: map[string]any{"template": "node", "plan": string(plan)},
		})
		if err != nil {
			t.Fatal(err)
		}
		text := toolRes.Content[0].(*mcp.TextContent).Text
		if !toolRes.IsError || !strings.HasPrefix(text, CodeInvalidSandboxPlan+": ") {
			t.Errorf("MCP --plan %s = %q, want a %s refusal", plan, text, CodeInvalidSandboxPlan)
		}
		wantMessage("MCP", text)
	}
}

// TestIdleTimeout pins Render's idleTimeoutSeconds contract (w2/m278): an
// omitted value is 900 s, 0 disables idle suspension, 60–86400 is honored
// (60 since Render CLI v2.41.0, w8/m783), and the value is stamped where the
// idle sweeper reads it and reported back.
func TestIdleTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       string
	}{
		{"omitted defaults to 900", `{"template":"node"}`, "900"},
		{"zero disables idle suspension", `{"template":"node","idleTimeoutSeconds":0}`, "0"},
		{"minimum", `{"template":"node","idleTimeoutSeconds":60}`, "60"},
		{"maximum", `{"template":"node","idleTimeoutSeconds":86400}`, "86400"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, got := recordingUpstream(t)
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes",
				strings.NewReader(tc.body)).WithContext(callerCtx()))
			if rec.Code != http.StatusCreated {
				t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
			}
			if got.Metadata[metadataIdleTimeout] != tc.want {
				t.Errorf("stamped idle timeout = %q, want %s", got.Metadata[metadataIdleTimeout], tc.want)
			}
			if !strings.Contains(rec.Body.String(), `"idleTimeoutSeconds":`+tc.want+`,`) {
				t.Errorf("detail %s does not report idleTimeoutSeconds %s", rec.Body.String(), tc.want)
			}
		})
	}
	for _, idle := range []int{59, 86401, -1, 1} {
		_, err := refusingUpstream(t).Create(callerCtx(), CreateRequest{Template: "node", IdleTimeoutSeconds: &idle})
		wantCode(t, err, CodeInvalidIdleTimeoutSeconds)
	}
}

// TestIdleTimeoutAgreesAcrossGraphQLAndMCP: GraphQL and MCP create through
// the same resolve, so an omitted value is 900, an explicit one is honored
// and reported on both, and 59 is Render's invalid_idle_timeout_seconds on
// both (w8/424).
func TestIdleTimeoutAgreesAcrossGraphQLAndMCP(t *testing.T) {
	svc, got := recordingUpstream(t)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, want string }{
		{`template: "node"`, "900"},
		{`template: "node", idleTimeoutSeconds: 600`, "600"},
		{`template: "node", idleTimeoutSeconds: 60`, "60"},
		{`template: "node", idleTimeoutSeconds: 0`, "0"},
	} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: `mutation { createSandbox(` + tc.args + `) { id idleTimeoutSeconds } }`,
			Context:       callerCtx(),
		})
		if len(res.Errors) != 0 {
			t.Fatalf("GraphQL %s: %#v", tc.args, res.Errors)
		}
		raw, _ := json.Marshal(res.Data)
		if !strings.Contains(string(raw), `"idleTimeoutSeconds":`+tc.want) || got.Metadata[metadataIdleTimeout] != tc.want {
			t.Errorf("GraphQL %s = %s (stamped %q), want %s", tc.args, raw, got.Metadata[metadataIdleTimeout], tc.want)
		}
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { createSandbox(template: "node", idleTimeoutSeconds: 59) { id } }`,
		Context:       callerCtx(),
	})
	if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != CodeInvalidIdleTimeoutSeconds || res.Errors[0].Extensions["minimumNonZero"] != 60 {
		t.Fatalf("GraphQL refusal = %#v", res.Errors)
	}

	client := mcpClient(t, svc)
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"template": "node"}, "900"},
		{map[string]any{"template": "node", "idleTimeoutSeconds": 1800}, "1800"},
		{map[string]any{"template": "node", "idleTimeoutSeconds": 60}, "60"},
		{map[string]any{"template": "node", "idleTimeoutSeconds": 0}, "0"},
	} {
		toolRes, err := client.CallTool(callerCtx(), &mcp.CallToolParams{Name: "spawn_sandbox", Arguments: tc.args})
		if err != nil || toolRes.IsError {
			t.Fatalf("MCP %v: %v %#v", tc.args, err, toolRes)
		}
		raw, _ := json.Marshal(toolRes.StructuredContent)
		if !strings.Contains(string(raw), `"idleTimeoutSeconds":`+tc.want) || got.Metadata[metadataIdleTimeout] != tc.want {
			t.Errorf("MCP %v = %s (stamped %q), want %s", tc.args, raw, got.Metadata[metadataIdleTimeout], tc.want)
		}
	}
	toolRes, err := client.CallTool(callerCtx(), &mcp.CallToolParams{
		Name: "spawn_sandbox", Arguments: map[string]any{"template": "node", "idleTimeoutSeconds": 59},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !toolRes.IsError || !strings.Contains(toolRes.Content[0].(*mcp.TextContent).Text, CodeInvalidIdleTimeoutSeconds) {
		t.Fatalf("MCP refusal = %#v", toolRes.Content)
	}
}

func mcpClient(t *testing.T, svc *Service) *mcp.ClientSession {
	t.Helper()
	return mcpClientAs(t, svc, callerCtx())
}

// mcpClientAs is mcpClient for the caller ctx names: every tool call on the
// session runs as that identity.
func mcpClientAs(t *testing.T, svc *Service, ctx context.Context) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// A deployment that cannot keep imported images answers a create naming one
// 503 by name, never "unknown field" (w2/m358); the raw `image` key is not a
// Render field and stays a decode error.
func TestImageCreateFieldsWithoutImagesAreUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"--image by id", `{"template":"node","buildId":"sbb-aaaaaaaaaaaaaaaaaaaa"}`, CodeSandboxImagesUnavailable, http.StatusServiceUnavailable},
		{"--image by name", `{"template":"node","buildName":"python"}`, CodeSandboxImagesUnavailable, http.StatusServiceUnavailable},
		{"raw image ref", `{"image":"python:3.13"}`, "unknown field", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			refusingUpstream(t).RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(tc.body)).WithContext(callerCtx()))
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("= %d %s, want %d %s", rec.Code, rec.Body.String(), tc.status, tc.want)
			}
		})
	}
}

// listUpstream lists one sandbox per status, all owned by the caller.
func listUpstream(t *testing.T) *Service {
	t.Helper()
	return stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			return
		}
		var items []map[string]any
		for _, state := range []string{"Running", "Paused", "Creating", "Terminated"} {
			items = append(items, map[string]any{
				"id": "os-" + strings.ToLower(state),
				"metadata": map[string]string{
					metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
					metadataNetworkPolicy: string(NetworkPolicyDenyAll),
				},
				"status": map[string]string{"state": state},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	})
}

func listStatuses(t *testing.T, mux *http.ServeMux, query string) (int, []string, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/sandboxes"+query, nil).WithContext(callerCtx()))
	var envelopes []SandboxEnvelope
	_ = json.Unmarshal(rec.Body.Bytes(), &envelopes)
	var out []string
	for _, e := range envelopes {
		out = append(out, string(e.Sandbox.Status))
	}
	return rec.Code, out, rec.Body.String()
}

func TestListNeverIgnoresAFilter(t *testing.T) {
	svc := listUpstream(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// The fixture must actually list through the upstream decoder.
	if code, got, body := listStatuses(t, mux, ""); code != http.StatusOK || strings.Join(got, ",") != "running,suspended,creating" {
		t.Fatalf("default list = %d %v (%s), want every status but terminated", code, got, body)
	}
	for query, want := range map[string]string{
		"?status=running":                   "running",
		"?status=running&status=creating":   "running,creating",
		"?status=running,suspended":         "running,suspended",
		"?status=terminated":                "terminated",
		"?status=suspending":                "",
		"?status=creating,running,errored,": "running,creating",
	} {
		code, got, body := listStatuses(t, mux, query)
		if code != http.StatusOK || strings.Join(got, ",") != want {
			t.Errorf("list%s = %d %v (%s), want [%s]", query, code, got, body, want)
		}
	}
	if code, _, body := listStatuses(t, mux, "?status=sleeping"); code != http.StatusBadRequest || !strings.Contains(body, "SANDBOX_STATUS_INVALID") || !strings.Contains(body, `"message":"invalid status \"sleeping\""`) {
		t.Errorf("unknown status = %d %s, want 400 SANDBOX_STATUS_INVALID, Render's sentence", code, body)
	}
	// A group filter this deployment cannot apply (no group store) is refused
	// rather than answered with the unfiltered list; a malformed one is a 400
	// naming Render's code. (The filter itself is covered in groups_test.go.)
	if code, _, body := listStatuses(t, mux, "?sandboxGroupId=sbg-aaaaaaaaaaaaaaaaaaag"); code != http.StatusServiceUnavailable || errCode(body) != CodeSandboxGroupsUnavailable {
		t.Errorf("group filter without a group store = %d %s, want 503", code, body)
	}
	if code, _, body := listStatuses(t, mux, "?sandboxGroupId=nope"); code != http.StatusBadRequest || !strings.Contains(body, CodeInvalidSandboxGroupID) {
		t.Errorf("malformed group filter = %d %s, want 400 %s", code, body, CodeInvalidSandboxGroupID)
	}
}

// Without the control-plane store a create that names a group is refused, not
// created outside any group, and an unnamed create still works with no limit.
func TestCreateNamingAGroupNeedsTheGroupStore(t *testing.T) {
	var created int
	svc := stubServer(t, func(w http.ResponseWriter, _ *http.Request) {
		created++
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"os-1","status":{"state":"Running"}}`))
	})
	svc.DefaultTemplate = "node"
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(body)).WithContext(callerCtx()))
		return rec
	}
	if rec := post(`{"sandboxGroupId":"sbg-aaaaaaaaaaaaaaaaaaag"}`); rec.Code != http.StatusServiceUnavailable || created != 0 {
		t.Fatalf("create naming a group = %d %s (created %d), want a 503 before anything is created", rec.Code, rec.Body, created)
	}
	if rec := post(`{}`); rec.Code != http.StatusCreated || created != 1 || strings.Contains(rec.Body.String(), "sandboxGroupId") {
		t.Fatalf("unnamed create without a store = %d %s (created %d), want a plain create", rec.Code, rec.Body, created)
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/v1/sandbox-groups"},
		{http.MethodPost, "/v1/sandbox-groups"},
		{http.MethodGet, "/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaag"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(route.method, route.path, strings.NewReader(`{"name":"x"}`)).WithContext(callerCtx()))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s without a group store = %d %s, want 503", route.method, route.path, rec.Code, rec.Body)
		}
	}
}

func TestListStatusFilterAgreesAcrossGraphQLAndMCP(t *testing.T) {
	svc := listUpstream(t)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlStatuses := func(query string) ([]string, []string) {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: callerCtx()})
		var codes []string
		for _, e := range res.Errors {
			codes = append(codes, e.Extensions["code"].(string))
		}
		var out []string
		if data, ok := res.Data.(map[string]any); ok {
			list, _ := data["sandboxes"].([]any)
			for _, item := range list {
				out = append(out, item.(map[string]any)["status"].(string))
			}
		}
		return out, codes
	}
	if got, _ := gqlStatuses(`{ sandboxes { status } }`); strings.Join(got, ",") != "running,suspended,creating" {
		t.Errorf("GraphQL default = %v", got)
	}
	if got, _ := gqlStatuses(`{ sandboxes(status: ["suspended"]) { status } }`); strings.Join(got, ",") != "suspended" {
		t.Errorf("GraphQL status filter = %v", got)
	}
	if _, codes := gqlStatuses(`{ sandboxes(status: ["sleeping"]) { status } }`); len(codes) != 1 || codes[0] != "SANDBOX_STATUS_INVALID" {
		t.Errorf("GraphQL unknown status codes = %v", codes)
	}

	client := mcpClient(t, svc)
	call := func(args map[string]any) (*mcp.CallToolResult, []string) {
		res, err := client.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_sandboxes", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out listSandboxesResult
		_ = json.Unmarshal(raw, &out)
		var statuses []string
		for _, sb := range out.Sandboxes {
			statuses = append(statuses, string(sb.Status))
		}
		return res, statuses
	}
	if _, got := call(map[string]any{"status": []string{"running", "creating"}}); strings.Join(got, ",") != "running,creating" {
		t.Errorf("MCP status filter = %v", got)
	}
	if res, _ := call(map[string]any{"status": []string{"sleeping"}}); !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "SANDBOX_STATUS_INVALID") {
		t.Errorf("MCP unknown status = %#v", res.Content)
	}
}

// The pinned OpenAPI (list-sandboxes) gives `limit` a default of 20, a minimum of
// 1 and a maximum of 100. bex pages by the repo's policy (core.PageParams): the
// default is 20, with or without a cursor, as on Render (w10/m377), and a value
// outside 1..100 is clamped, never refused. Whether Render clamps or refuses a
// 101 is not in the OpenAPI (w22/001, ADR104 D7).
func TestListLimitIsClampedToOneHundredAndAnUnpagedListGetsRendersFirstPage(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []map[string]any
		for i := range 130 {
			items = append(items, map[string]any{
				"id": fmt.Sprintf("os-%03d", i),
				"metadata": map[string]string{
					metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
					metadataNetworkPolicy: string(NetworkPolicyDenyAll),
				},
				"status": map[string]string{"state": "Running"},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	}))
	t.Cleanup(up.Close)
	svc := &Service{Base: &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}}, Client: NewClient(up.URL)}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for query, want := range map[string]int{
		"":               20,  // no limit or cursor: Render's first page (w10/m377)
		"?limit=1":       1,   // minimum
		"?limit=100":     100, // the maximum is accepted
		"?limit=101":     100, // above it is clamped, not refused
		"?limit=100000":  100,
		"?limit=0":       1,  // below the minimum clamps up
		"?limit=junk":    20, // present but unparseable: the paged default
		"?cursor=os-129": 20, // a cursor alone pages at the default (newest first; equal times fall back to the id, descending)
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/sandboxes"+query, nil).WithContext(callerCtx()))
		var envelopes []SandboxEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &envelopes); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("list %q = %d %s", query, rec.Code, rec.Body.String())
		}
		if len(envelopes) != want {
			t.Errorf("list %q returned %d sandboxes, want %d", query, len(envelopes), want)
		}
	}
}

// w32/015: Render lists sandboxes newest first ("Lists sandboxes in the
// specified workspace, newest first", render.com/docs/sandboxes); OpenSandbox
// lists them oldest first. REST, GraphQL and MCP share listFiltered's order,
// and a REST cursor pages through it without skipping or repeating one.
func TestListIsNewestFirstAndPagesInThatOrder(t *testing.T) {
	base := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []map[string]any
		// Oldest first, as OpenSandbox answers; os-c and os-d were created in
		// the same second, so the id decides.
		for i, id := range []string{"os-a", "os-b", "os-c", "os-d"} {
			created := base.Add(time.Duration(min(i, 2)) * time.Hour)
			items = append(items, map[string]any{
				"id": id, "createdAt": created,
				"metadata": map[string]string{
					metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
					metadataNetworkPolicy: string(NetworkPolicyDenyAll),
				},
				"status": map[string]string{"state": "Running"},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	}))
	t.Cleanup(up.Close)
	svc := &Service{Base: &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}}, Client: NewClient(up.URL)}

	boxes, err := svc.listFiltered(callerCtx(), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, box := range boxes {
		ids = append(ids, box.ID)
	}
	if got := strings.Join(ids, ","); got != "os-d,os-c,os-b,os-a" {
		t.Fatalf("list order = %s, want newest first: os-d,os-c,os-b,os-a", got)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for query, want := range map[string]string{
		"":                       "os-d,os-c,os-b,os-a",
		"?limit=2":               "os-d,os-c",
		"?cursor=os-c&limit=2":   "os-b,os-a",
		"?cursor=os-a&limit=2":   "",
		"?cursor=os-zzz&limit=2": "", // an unknown cursor ends the list
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/sandboxes"+query, nil).WithContext(callerCtx()))
		var envelopes []SandboxEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &envelopes); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("list %q = %d %s", query, rec.Code, rec.Body.String())
		}
		var got []string
		for _, e := range envelopes {
			got = append(got, e.Sandbox.ID)
			if e.Cursor != e.Sandbox.ID {
				t.Errorf("list %q: cursor %q for %s", query, e.Cursor, e.Sandbox.ID)
			}
		}
		if strings.Join(got, ",") != want {
			t.Errorf("list %q = %v, want %s", query, got, want)
		}
	}
}
