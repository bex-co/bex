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
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
)

// TestMCPSchemasHaveNoByteArrays guards w6/m398. jsonschema-go infers a
// []byte, json.RawMessage included, as an array of 0-255 integers, but
// encoding/json writes a []byte as a base64 string and a json.RawMessage as the
// JSON it holds. The SDK validates every typed result against the inferred
// output schema, so a tool whose result carried one failed every call that had
// a value there: get_agent_session_transcript refused any transcript with a
// part on production. mcputil.AddTool maps json.RawMessage to any JSON value;
// this fails a tool that reaches the byte-array shape some other way.
func walkBexToolSchemas(t *testing.T, check func(tool, side string, tree any)) {
	t.Helper()
	walkToolSchemas(t, listBexTools(t, fullyWiredServer()).Tools, check)
}

func walkToolSchemas(t *testing.T, tools []*mcp.Tool, check func(tool, side string, tree any)) {
	t.Helper()
	for _, tool := range tools {
		for side, schema := range map[string]any{"input": tool.InputSchema, "output": tool.OutputSchema} {
			if schema == nil {
				continue
			}
			raw, err := json.Marshal(schema)
			if err != nil {
				t.Fatalf("marshal %s schema of %s: %v", side, tool.Name, err)
			}
			var tree any
			if err := json.Unmarshal(raw, &tree); err != nil {
				t.Fatalf("parse %s schema of %s: %v", side, tool.Name, err)
			}
			check(tool.Name, side, tree)
		}
	}
}

func TestMCPSchemasHaveNoByteArrays(t *testing.T) {
	walkBexToolSchemas(t, func(tool, side string, tree any) {
		for _, path := range byteArrays(tree, "") {
			t.Errorf("%s: %s schema at %s is a byte array; a []byte or json.RawMessage never encodes as one", tool, side, path)
		}
	})
}

// byteArrays returns the path of every node in a schema tree whose items are
// integers from 0 to 255: the schema jsonschema-go infers for a []byte.
func byteArrays(node any, path string) []string {
	var found []string
	switch n := node.(type) {
	case map[string]any:
		if items, ok := n["items"].(map[string]any); ok && items["type"] == "integer" && items["minimum"] == 0.0 && items["maximum"] == 255.0 {
			found = append(found, path)
		}
		for key, child := range n {
			found = append(found, byteArrays(child, path+"/"+key)...)
		}
	case []any:
		for _, child := range n {
			found = append(found, byteArrays(child, path)...)
		}
	}
	return found
}

// leakedTagDirectiveRe matches struct-tag directive syntax that callers wrote
// assuming a tag-parsing library (such as invopop/jsonschema) when
// google/jsonschema-go v0.4.3 treats the whole `jsonschema:"..."` tag as a
// literal description string (w5/m600).
var leakedTagDirectiveRe = regexp.MustCompile(`(?:^|,)\s*(?:required|omitempty)\s*(?:,|$)|(?:^|,)enum=|(?:^|,)(?:minimum|maximum|minLength|maxLength|default|pattern|format)=`)

// TestMCPSchemasHaveNoLeakedTagDirectives guards w5/m600: every MCP tool's
// advertised input and output schema descriptions must be plain human text,
// never leaked `required,` / `,enum=...` / `omitempty,` tag directives.
func TestMCPSchemasHaveNoLeakedTagDirectives(t *testing.T) {
	walkBexToolSchemas(t, func(tool, side string, tree any) {
		for _, hit := range leakedTagDirectives(tree, "") {
			t.Errorf("%s: %s schema leaks jsonschema tag directive at %s", tool, side, hit)
		}
	})
}

func leakedTagDirectives(node any, path string) []string {
	var found []string
	walkDescriptions(node, path, func(path, desc string) {
		if leakedTagDirectiveRe.MatchString(desc) {
			found = append(found, path+"/description="+desc)
		}
	})
	return found
}

// walkDescriptions visits every description in a schema tree with the path of
// the node that carries it.
func walkDescriptions(node any, path string, visit func(path, desc string)) {
	switch n := node.(type) {
	case map[string]any:
		if desc, ok := n["description"].(string); ok {
			visit(path, desc)
		}
		for key, child := range n {
			walkDescriptions(child, path+"/"+key, visit)
		}
	case []any:
		for _, child := range n {
			walkDescriptions(child, path, visit)
		}
	}
}

func TestLeakedTagDirectivesDetection(t *testing.T) {
	tree := map[string]any{
		"properties": map[string]any{
			"badRequired":  map[string]any{"description": "required,the evt- id"},
			"badEnum":      map[string]any{"description": "mode description.,enum=adopt,enum=create_new"},
			"badOmit":      map[string]any{"description": "omitempty,optional field"},
			"badMin":       map[string]any{"description": "count,minimum=1"},
			"cleanEnglish": map[string]any{"description": "required for a native runtime; default 10, format RFC3339"},
		},
	}
	got := leakedTagDirectives(tree, "")
	slices.Sort(got)
	want := []string{
		"/properties/badEnum/description=mode description.,enum=adopt,enum=create_new",
		"/properties/badMin/description=count,minimum=1",
		"/properties/badOmit/description=omitempty,optional field",
		"/properties/badRequired/description=required,the evt- id",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("leakedTagDirectives = %v, want %v", got, want)
	}
}

// A protected environment asks nobody for a confirmation phrase (w8/187): it
// refuses a non-Admin with PROTECTED_ENVIRONMENT_ADMIN_REQUIRED. A sentence that
// names both must therefore say that no phrase is needed, or that confirm is
// ignored.
var (
	protectedPhraseRe = regexp.MustCompile(`(?i)\bprotected\b.*\b(?:phrase|confirm\w*)\b|\b(?:phrase|confirm\w*)\b.*\bprotected\b`)
	noPhraseNeededRe  = regexp.MustCompile(`(?i)\bno (?:confirm(?:ation)? )?phrase\b|\bconfirm is accepted for compatibility and ignored\b`)
)

// protectedPhraseRequests returns the sentences of text that ask for a
// confirmation phrase in a protected environment.
func protectedPhraseRequests(text string) []string {
	var found []string
	for sentence := range strings.SplitSeq(text, ". ") {
		if protectedPhraseRe.MatchString(sentence) && !noPhraseNeededRe.MatchString(sentence) {
			found = append(found, sentence)
		}
	}
	return found
}

// TestMCPToolsAskForNoPhraseInAProtectedEnvironment guards w34-routine/562:
// four tools kept describing the phrase after w8/187 retired it, two of them
// beside a confirm argument that said it was ignored.
func TestMCPToolsAskForNoPhraseInAProtectedEnvironment(t *testing.T) {
	walkBexToolTexts(t, func(tool, where, text string) {
		for _, sentence := range protectedPhraseRequests(text) {
			t.Errorf("%s: %s asks for a confirmation phrase in a protected environment, which asks for none: %q", tool, where, sentence)
		}
	})
}

// walkBexToolTexts visits what tools/list on /mcp says of every tool in words.
func walkBexToolTexts(t *testing.T, visit func(tool, where, text string)) {
	t.Helper()
	walkToolTexts(t, listBexTools(t, fullyWiredServer()).Tools, visit)
}

// walkToolTexts visits each tool's title, its description and every
// description in its two schemas.
func walkToolTexts(t *testing.T, tools []*mcp.Tool, visit func(tool, where, text string)) {
	t.Helper()
	for _, tool := range tools {
		visit(tool.Name, "title", tool.Title)
		visit(tool.Name, "description", tool.Description)
	}
	walkToolSchemas(t, tools, func(tool, side string, tree any) {
		walkDescriptions(tree, side, func(path, desc string) { visit(tool, path, desc) })
	})
}

// bexInternalRe matches what a customer cannot look up in a description: a
// board item, an ADR, a server setting, and the components and Kubernetes
// objects bex runs a resource on.
var bexInternalRe = regexp.MustCompile(`\bw\d+(?:-[a-z]+)?/|\bADR ?\d+|\bBEX_[A-Z_]+|\bCNPG\b|\bCloudNativePG\b|\bLoki\b|\bKubernetes\b|\bApp name\b|\bCR names?\b|\bthe operator\b|\bspec\.[a-z]|\b[Pp]ods?\b`)

// TestMCPDescriptionsNameNoBexInternals guards w34-routine/589: tools/list is
// the product's documentation for every agent that connects, and 72 of its
// descriptions cited bex's own board, ADRs, settings and components. Say what
// the tool does, and keep the history in a Go comment beside the text.
// /mcp/cloud-agents serves a subset of these tools.
func TestMCPDescriptionsNameNoBexInternals(t *testing.T) {
	walkBexToolTexts(t, func(tool, where, text string) {
		if hit := bexInternalRe.FindString(text); hit != "" {
			t.Errorf("%s: %s names %q, which means nothing to a customer: %q", tool, where, hit, text)
		}
	})
}

// w34-routine/600: a service keeps the name the user gave it, and only its
// hostname and resource name are slugged from it. The create tools said "a DNS
// label, 1-30 chars", so an agent changed the user's name before sending it.
func TestMCPCreateToolsTakeTheServiceNameTheyDescribe(t *testing.T) {
	nameTexts := map[string]string{}
	walkBexToolTexts(t, func(tool, where, text string) {
		if where == "input/properties/name" {
			nameTexts[tool] = text
		}
	})
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")
	for tool, args := range map[string]map[string]any{
		"create_web_service": {"image": "nginx:1"},
		"create_cron_job":    {"image": "busybox:1.36", "schedule": "0 * * * *"},
		"create_static_site": {"repo": "https://github.com/acme/app", "buildCommand": ""},
	} {
		limit := fmt.Sprintf("at most %d characters", core.MaxLabelLength)
		if text := nameTexts[tool]; strings.Contains(text, "DNS label") || !strings.Contains(text, limit) {
			t.Errorf("%s says of name: %q, want %q and no DNS label", tool, text, limit)
		}
		for name, taken := range map[string]bool{
			"Bad_Name qa":                              true,
			strings.Repeat("n", core.MaxLabelLength):   true,
			strings.Repeat("n", core.MaxLabelLength+1): false,
		} {
			call := maps.Clone(args)
			call["name"], call["dryRun"] = name, true
			if refused, text := callResult(t, cs, tool, call); refused == taken {
				t.Errorf("%s with name %q: refused = %v, want %v: %s", tool, name, refused, !taken, text)
			}
		}
	}
}

// TestGraphQLDescriptionsNameNoBexInternals is the same guard for the
// descriptions and deprecation reasons GraphQL introspection answers.
func TestGraphQLDescriptionsNameNoBexInternals(t *testing.T) {
	texts := 0
	walkGraphQLTexts(servedIntrospection(t), "", func(path, text string) {
		texts++
		if hit := bexInternalRe.FindString(text); hit != "" {
			t.Errorf("%s names %q, which means nothing to a customer: %q", path, hit, text)
		}
	})
	if texts == 0 {
		t.Fatal("introspection answered no description; the guard would be vacuous")
	}
}

// walkGraphQLTexts visits every description and deprecation reason of an
// introspection answer with the dotted names that lead to it.
func walkGraphQLTexts(node any, path string, visit func(path, text string)) {
	switch n := node.(type) {
	case map[string]any:
		if name, ok := n["name"].(string); ok {
			path = strings.TrimPrefix(path+"."+name, ".")
		}
		for _, key := range []string{"description", "deprecationReason"} {
			if text, ok := n[key].(string); ok && text != "" {
				visit(path, text)
			}
		}
		for _, child := range n {
			walkGraphQLTexts(child, path, visit)
		}
	case []any:
		for _, child := range n {
			walkGraphQLTexts(child, path, visit)
		}
	}
}

func TestBexInternalDetection(t *testing.T) {
	for text, want := range map[string]string{
		"without any writes — zero side effects (w2/m29)":              "w2/",
		"restricted to workspace Admins (w34-routine/562)":             "w34-routine/",
		"the disk attached to a service (ADR082)":                      "ADR082",
		"With BEX_LOKI_URL configured, lines survive":                  "BEX_LOKI_URL",
		"the service id (bex App name)":                                "App name",
		"during CNPG's pg_upgrade":                                     "CNPG",
		"served from the request-log store (Loki)":                     "Loki",
		"KeyValue CR names":                                            "CR names",
		"everything the operator derived from it":                      "the operator",
		"its fixed spec.replicas count":                                "spec.r",
		"the service's pods roll":                                      "pods",
		"not a platform-reserved name such as BEX_* or PATH":           "",
		"the GitHub App is not configured on this bex deployment":      "",
		"preview the resolved spec without any writes":                 "",
		"src/**, w/o a leading slash; may operate the database":        "",
		"the service id (srv-…, or crn-… for a cron job), as returned": "",
	} {
		if got := bexInternalRe.FindString(text); got != want {
			t.Errorf("%q: found %q, want %q", text, got, want)
		}
	}
}

func TestProtectedPhraseRequestDetection(t *testing.T) {
	for _, tc := range []struct {
		text string
		asks bool
	}{
		// The four texts w34-routine/562 found.
		{"Returns the services. A change to an EXISTING service that belongs to a protectedStatus=protected Environment (w6/m19) requires confirm — retry with the phrase from the error message. bex extension.", true},
		{"A database in a PROTECTED environment requires the exact confirmation phrase the refusal names.", true},
		{"exact confirmation phrase returned when a protected environment blocks a durability, eviction or rename change", true},
		{"exact confirmation phrase returned by a protected-environment error when the sync overrides an existing service", true},

		{"In a protectedStatus=protected Environment only a workspace Admin may delete (w8/187); no confirm phrase is needed.", false},
		{"In a protectedStatus=protected environment only a workspace Admin may suspend; confirm is accepted for compatibility and ignored.", false},
		{"Confirm with the user before you delete it. In a protected environment only a workspace Admin may.", false},
		{"exact confirmation phrase returned by a KEY_VALUE_RESTART_CONFIRMATION_REQUIRED refusal", false},
	} {
		if got := protectedPhraseRequests(tc.text); (len(got) > 0) != tc.asks {
			t.Errorf("protectedPhraseRequests(%q) = %q, want asks=%v", tc.text, got, tc.asks)
		}
	}
}

// declaredNullableSuffixes are the input properties a tool may advertise as
// ["null", T] by declaring them (mcputil.NullableEnvVarValue,
// mcputil.NullableSecretFileContent, mcputil.NullableProps): an env-var entry's
// value and a secret-file entry's content, where null means "no value" beside
// generateValue, delete or fromName (w33/m803, w2/m1036). Render's tools pin
// types no shared argument nullable, except where mcpAcceptedTypeDivergences
// records that Render's handler reads null as omitted.
var declaredNullableSuffixes = []string{
	"/properties/envVars/items/properties/value",
	"/properties/secretFiles/items/properties/content",
}

// declaredNullableTools are the bex-only tools whose own contract gives a
// top-level or nested null a meaning of its own: "tool/path".
var declaredNullableTools = map[string]string{
	"set_env_var":                   "/properties/value",
	"set_env_group_var":             "/properties/value",
	"update_agent_environment":      "/properties/agentModelMonthlySpendCapUsd /properties/automationsGithubCliEnabled",
	"update_agent_session":          "/properties/agentConfig/properties/githubCli",
	"set_sandbox_group_environment": "/properties/environmentId",
	// A null address or tax ID removes it, as an omitted one does (w2/125).
	"update_billing_info": "/properties/address /properties/taxId",
}

// TestMCPSchemasHaveNoUndeclaredNullableProperties guards w9/m797 (w31/406) and
// w2/m1037: no input property on /mcp or /mcp/cloud-agents, required or
// optional, may advertise "null" in its JSON Schema type unless its tool
// declares it nullable, so an explicit null is a type error and never a silent
// omission (create_key_value public: null beside an allowlist published a
// store). approve_blueprint.manualEnvVars must also advertise required non-null
// value and the serviceType enum.
func TestMCPSchemasHaveNoUndeclaredNullableProperties(t *testing.T) {
	for endpoint, tools := range listedTools(t) {
		for _, tool := range tools {
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatalf("%s %s: marshal: %v", endpoint, tool.Name, err)
			}
			var tree any
			if err := json.Unmarshal(raw, &tree); err != nil {
				t.Fatalf("%s %s: unmarshal: %v", endpoint, tool.Name, err)
			}
			for _, hit := range nullableProps(tree, "") {
				_, divergence := mcpAcceptedTypeDivergences[tool.Name+"."+strings.TrimPrefix(hit, "/properties/")]
				declared := slices.Contains(strings.Fields(declaredNullableTools[tool.Name]), hit)
				if !divergence && !declared && !slices.ContainsFunc(declaredNullableSuffixes, func(s string) bool { return strings.HasSuffix(hit, s) }) {
					t.Errorf("%s %s: property %s advertises a nullable type its tool did not declare", endpoint, tool.Name, hit)
				}
			}
			if endpoint == "/mcp" && tool.Name == "approve_blueprint" {
				assertApproveBlueprintManualEnvVarsSchema(t, raw)
			}
		}
	}
}

// nullableProps returns the path of every property in a schema tree (root,
// nested objects, array items and $defs) whose type union includes "null".
func nullableProps(node any, path string) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var found []string
	props, _ := m["properties"].(map[string]any)
	for name, child := range props {
		p := path + "/properties/" + name
		if prop, ok := child.(map[string]any); ok {
			if types, ok := prop["type"].([]any); ok && slices.Contains(types, any("null")) {
				found = append(found, p)
			}
		}
		found = append(found, nullableProps(child, p)...)
	}
	if items, ok := m["items"]; ok {
		found = append(found, nullableProps(items, path+"/items")...)
	}
	if defs, ok := m["$defs"].(map[string]any); ok {
		for name, child := range defs {
			found = append(found, nullableProps(child, path+"/$defs/"+name)...)
		}
	}
	return found
}

func assertApproveBlueprintManualEnvVarsSchema(t *testing.T, raw []byte) {
	t.Helper()
	var doc struct {
		Properties struct {
			ManualEnvVars struct {
				Type  any `json:"type"`
				Items struct {
					Required   []string `json:"required"`
					Properties struct {
						ServiceType struct {
							Type any      `json:"type"`
							Enum []string `json:"enum"`
						} `json:"serviceType"`
						Value struct {
							Type any `json:"type"`
						} `json:"value"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"manualEnvVars"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode approve_blueprint schema: %v", err)
	}
	m := doc.Properties.ManualEnvVars
	if m.Type != "array" {
		t.Errorf("approve_blueprint.manualEnvVars.type = %v, want \"array\"", m.Type)
	}
	wantReq := []string{"key", "serviceName", "serviceType", "value"}
	gotReq := slices.Clone(m.Items.Required)
	slices.Sort(gotReq)
	if !slices.Equal(gotReq, wantReq) {
		t.Errorf("approve_blueprint.manualEnvVars.items.required = %v, want %v", gotReq, wantReq)
	}
	if m.Items.Properties.Value.Type != "string" {
		t.Errorf("approve_blueprint.manualEnvVars.items.properties.value.type = %v, want \"string\"", m.Items.Properties.Value.Type)
	}
	wantEnum := []string{"web", "pserv", "worker", "cron", "buildSource"}
	if !slices.Equal(m.Items.Properties.ServiceType.Enum, wantEnum) {
		t.Errorf("approve_blueprint.manualEnvVars.items.properties.serviceType.enum = %v, want %v", m.Items.Properties.ServiceType.Enum, wantEnum)
	}
}

// TestMCPSchemasHaveNoUntypedInputProperties guards w34-routine/546 (w36/m836):
// every input property advertised by every MCP tool on /mcp and
// /mcp/cloud-agents must declare a JSON Schema type constraint (type, anyOf,
// oneOf, allOf, enum, const, or $ref), and trigger_build_source_build.clearCache
// must declare ["boolean", "string"] matching trigger_deploy.
func TestMCPSchemasHaveNoUntypedInputProperties(t *testing.T) {
	sawTriggerBuild := false
	walkListedInputSchemas(t, func(endpoint, tool string, schema map[string]any) {
		walkSchemaProperties(schema, "", func(path string, property map[string]any) {
			if !hasSchemaTypeConstraint(property) {
				t.Errorf("%s %s: input schema property %s has no JSON Schema type constraint", endpoint, tool, path)
			}
		})
		if endpoint == "/mcp" && tool == "trigger_build_source_build" {
			sawTriggerBuild = true
			props, _ := schema["properties"].(map[string]any)
			cc, _ := props["clearCache"].(map[string]any)
			types, _ := cc["type"].([]any)
			if len(types) != 2 || types[0] != "boolean" || types[1] != "string" {
				t.Errorf("trigger_build_source_build.clearCache.type = %#v, want [\"boolean\", \"string\"]", cc["type"])
			}
		}
	})
	if !sawTriggerBuild {
		t.Fatal("trigger_build_source_build was not found on /mcp")
	}
}

// listedTools is what tools/list answers on each of the composed server's MCP
// endpoints.
func listedTools(t *testing.T) map[string][]*mcp.Tool {
	t.Helper()
	srv := fullyWiredServer()
	cloudAgents, err := toolsetSession(t, srv, ToolsetCloudAgents).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list cloud-agents tools: %v", err)
	}
	return map[string][]*mcp.Tool{
		"/mcp":               listBexTools(t, srv).Tools,
		cloudAgentsMountPath: cloudAgents.Tools,
	}
}

// walkListedInputSchemas visits the input schema of every tool the composed
// server lists on each of its MCP endpoints.
func walkListedInputSchemas(t *testing.T, visit func(endpoint, tool string, schema map[string]any)) {
	t.Helper()
	for endpoint, tools := range listedTools(t) {
		for _, tool := range tools {
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatalf("%s %s: marshal: %v", endpoint, tool.Name, err)
			}
			var schema map[string]any
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatalf("%s %s: parse: %v", endpoint, tool.Name, err)
			}
			visit(endpoint, tool.Name, schema)
		}
	}
}

func hasSchemaTypeConstraint(m map[string]any) bool {
	for _, key := range []string{"type", "anyOf", "oneOf", "allOf", "enum", "const", "$ref"} {
		if _, ok := m[key]; ok {
			return true
		}
	}
	return false
}

// TestMCPExplicitNullIsATypeError pins w2/m1037 t003: an explicit null on an
// argument that is not declared nullable is a schema type error and reaches no
// handler, never an omitted argument. create_key_value public:null beside an
// ipAllowList used to publish the store; a null limit or resolution on the
// datastore log and metric tools read as unset.
func TestMCPExplicitNullIsATypeError(t *testing.T) {
	cs := mcpSessionAs(t, fullyWiredServer(), "user-1")
	for _, tc := range []struct {
		tool string
		args map[string]any
		prop string
	}{
		{"create_key_value", map[string]any{"name": "kv", "public": nil, "ipAllowList": []any{"10.0.0.0/8"}}, "public"},
		{"get_postgres_logs", map[string]any{"postgresId": "dpg-abc", "limit": nil}, "limit"},
		{"get_key_value_logs", map[string]any{"keyValueId": "red-abc", "limit": nil}, "limit"},
		{"get_datastore_metrics", map[string]any{"datastoreId": "dpg-abc", "metricType": "cpu", "resolution": nil}, "resolution"},
		{"get_metrics", map[string]any{"resourceId": "srv-abc", "metricTypes": []any{"cpu_usage"}, "resolutionSeconds": nil}, "resolutionSeconds"},
	} {
		t.Run(tc.tool+"."+tc.prop, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			text := ""
			if err != nil {
				text = err.Error()
			} else if res.IsError {
				for _, c := range res.Content {
					if tx, ok := c.(*mcp.TextContent); ok {
						text += tx.Text
					}
				}
			} else {
				t.Fatalf("null %s was accepted: %+v", tc.prop, res)
			}
			if !strings.Contains(text, tc.prop) || !strings.Contains(text, "type") {
				t.Errorf("answer = %q, want a type error naming %s", text, tc.prop)
			}
		})
	}
}

// TestMCPEveryArgumentHasADescription guards w34-routine/564 and 567:
// tools/list is all an agent has to pick a value from, so every argument of
// every tool on /mcp and /mcp/cloud-agents says what it is, and so does every
// key inside an object or list argument, at any depth. There is no exception
// list: describe the argument in its struct's jsonschema tag.
func TestMCPEveryArgumentHasADescription(t *testing.T) {
	arguments, nested := 0, 0
	walkListedInputSchemas(t, func(endpoint, tool string, schema map[string]any) {
		walkSchemaProperties(schema, "", func(path string, property map[string]any) {
			arguments++
			if strings.ContainsAny(path, ".[") {
				nested++
			}
			if description, _ := property["description"].(string); strings.TrimSpace(description) == "" {
				t.Errorf("%s %s: argument %s has no description", endpoint, tool, path)
			}
		})
	})
	if arguments == nested || nested == 0 {
		t.Fatalf("walked %d arguments, %d of them inside another; the guard would be vacuous", arguments, nested)
	}
}

// TestMCPNestedArgumentsStateTheirLimits holds the limits and accepted values
// that descriptions inside object arguments spell out to what the code
// enforces: an agent reads only the description (w34-routine/567).
func TestMCPNestedArgumentsStateTheirLimits(t *testing.T) {
	name := fmt.Sprintf("at most %d letters", validation.DNS1123SubdomainMaxLength)
	value := fmt.Sprintf("at most %d bytes", core.MaxEnvEntryBytes-1)
	content := fmt.Sprintf("at most %d MiB", corev1.MaxSecretSize>>20)
	scopes := []string{deploys.BuildDeployScopeAutoDeployOnly, deploys.BuildDeployScopeNone, deploys.BuildDeployScopeCustom}
	var levels []string
	for _, area := range core.KeyPermissionCatalog {
		for _, permission := range area.Permissions {
			for _, level := range permission.Levels {
				levels = append(levels, string(level.Level))
			}
		}
	}
	want := map[string]map[string][]string{
		"patch_service_environment":   {"envVars[].key": {name}, "envVars[].value": {value}, "secretFiles[].name": {name}, "secretFiles[].content": {content}},
		"patch_env_group_environment": {"envVars[].key": {name}, "envVars[].value": {value}, "secretFiles[].name": {name}, "secretFiles[].content": {content}},
		"create_env_group":            {"envVars[].key": {name}, "envVars[].value": {value}, "secretFiles[].name": {name}, "secretFiles[].content": {content}},
		"update_env_group_vars":       {"envVars[].key": {name}, "envVars[].value": {value}},
		"create_build_source":         {"git.region": append([]string{"default " + resourcemeta.DefaultRegion}, resourcemeta.RenderRegions...)},
		"update_build_source":         {"git.region": resourcemeta.RenderRegions},
		"trigger_build_source_build":  {"deploy.serviceScope": scopes},
		"create_api_key":              {"permissions.grants[].level": levels},
		"update_api_key_permissions":  {"permissions.grants[].level": levels},
	}
	requireArgumentsState(t, want)
}

// TestMCPArgumentsStateWhatTheyReach holds the descriptions of arguments whose
// effect goes past what their name suggests, where an agent that has only the
// description causes an outage or gets the opposite of what it asked for
// (w34-routine/585): an environment's inbound IP rules also decide who reaches
// its websites, and a webhook's empty eventTypes subscribes to everything.
func TestMCPArgumentsStateWhatTheyReach(t *testing.T) {
	rules := []string{"web services", "static sites", "Postgres", "Key Value", "[] blocks every visitor to its websites and every external datastore connection"}
	events := []string{"an empty list means every event type", "set enabled to false"}
	requireArgumentsState(t, map[string]map[string][]string{
		"create_environment":      {"ipAllowList": rules},
		"update_environment":      {"ipAllowList": rules},
		"create_webhook_endpoint": {"eventTypes": events},
		"update_webhook_endpoint": {"eventTypes": events},
		"get_metrics":             {"resourceId": {"srv-", "crn-", "dpg-", "red-"}},
	})
}

// TestMCPReadsStateWhatTheirAnswerLeavesOut: called with an API key,
// list_api_keys reads empty in a workspace full of keys, and
// get_workspace_limits counts no Free service. An agent that is not told so
// reports there are none (w34-routine/607).
func TestMCPReadsStateWhatTheirAnswerLeavesOut(t *testing.T) {
	requireDescriptionsState(t, map[string][]string{
		"list_api_keys":        {"a call made with one answers an empty list", "No role lists another member's keys"},
		"get_workspace_limits": {"freeUsed and freeLimit count Free Postgres and Free Key Value datastores", "on services both always read 0"},
	})
}

// TestMCPKeyValueSuspensionStatesWhatItKeeps: suspend_keyvalue said it preserved
// the store's data volume, and an agent that trusted it lost every key of a Free
// store, which has none (w34-routine/597). Both tools say what each persistence
// mode keeps, as the dashboard's suspend dialog does.
func TestMCPKeyValueSuspensionStatesWhatItKeeps(t *testing.T) {
	requireDescriptionsState(t, map[string][]string{
		"suspend_keyvalue": {
			"journal_snapshot keeps writes up to about the last second",
			"snapshot keeps data up to the last snapshot",
			"off, which a free store in memory (inMemory on the answer) always is, DELETES EVERY KEY",
		},
		"resume_keyvalue": {
			"with journal_snapshot, writes up to about the last second",
			"with snapshot, data up to the last snapshot",
			"with off, which a free store in memory (inMemory on the answer) always is, no keys at all",
		},
	})
}

// requireDescriptionsState fails unless every /mcp tool in want is listed with
// a description containing each of its strings. It empties want as it goes.
func requireDescriptionsState(t *testing.T, want map[string][]string) {
	t.Helper()
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		for _, stated := range want[tool.Name] {
			if !strings.Contains(tool.Description, stated) {
				t.Errorf("%s = %q, want it to state %q", tool.Name, tool.Description, stated)
			}
		}
		delete(want, tool.Name)
	}
	if len(want) > 0 {
		t.Errorf("not listed: %v", want)
	}
}

// requireArgumentsState fails unless every argument path of every /mcp tool in
// want is listed with a description containing each of its strings. It empties
// want as it goes.
func requireArgumentsState(t *testing.T, want map[string]map[string][]string) {
	t.Helper()
	walkListedInputSchemas(t, func(endpoint, tool string, schema map[string]any) {
		if endpoint != "/mcp" {
			return
		}
		walkSchemaProperties(schema, "", func(path string, property map[string]any) {
			description, _ := property["description"].(string)
			for _, stated := range want[tool][path] {
				if !strings.Contains(description, stated) {
					t.Errorf("%s %s = %q, want it to state %q", tool, path, description, stated)
				}
			}
			delete(want[tool], path)
		})
		if len(want[tool]) == 0 {
			delete(want, tool)
		}
	})
	if len(want) > 0 {
		t.Errorf("not listed: %v", want)
	}
}

// walkSchemaProperties calls visit for every property a schema declares, at any
// depth, with its path as a caller writes it: image.credential.name, or
// envVars[].key for a key of a list's items.
func walkSchemaProperties(node any, path string, visit func(path string, property map[string]any)) {
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			walkSchemaProperties(child, path, visit)
		}
	case map[string]any:
		if properties, ok := n["properties"].(map[string]any); ok {
			for name, child := range properties {
				childPath := strings.TrimPrefix(path+"."+name, ".")
				property, _ := child.(map[string]any)
				visit(childPath, property)
				walkSchemaProperties(child, childPath, visit)
			}
		}
		for _, keyword := range []string{"items", "prefixItems"} {
			walkSchemaProperties(n[keyword], path+"[]", visit)
		}
		walkSchemaProperties(n["additionalProperties"], path+"{}", visit)
		for _, keyword := range []string{"anyOf", "oneOf", "allOf"} {
			walkSchemaProperties(n[keyword], path, visit)
		}
		if defs, ok := n["$defs"].(map[string]any); ok {
			for name, child := range defs {
				walkSchemaProperties(child, "$defs."+name, visit)
			}
		}
	}
}

func TestWalkSchemaProperties(t *testing.T) {
	const schema = `{
		"properties": {
			"name": {"type": "string"},
			"git": {"properties": {"filter": {"properties": {"paths": {"type": "array", "items": {"type": "string"}}}}}},
			"envVars": {"type": "array", "items": {"properties": {"key": {"type": "string"}}}},
			"labels": {"additionalProperties": {"properties": {"value": {"type": "string"}}}},
			"target": {"anyOf": [{"properties": {"id": {"type": "string"}}}, {"type": "null"}]},
			"grant": {"$ref": "#/$defs/Grant"}
		},
		"$defs": {"Grant": {"properties": {"level": {"type": "string"}}}}
	}`
	var tree any
	if err := json.Unmarshal([]byte(schema), &tree); err != nil {
		t.Fatal(err)
	}
	var got []string
	walkSchemaProperties(tree, "", func(path string, _ map[string]any) { got = append(got, path) })
	slices.Sort(got)
	want := []string{
		"$defs.Grant.level", "envVars", "envVars[].key", "git", "git.filter", "git.filter.paths",
		"grant", "labels", "labels{}.value", "name", "target", "target.id",
	}
	if !slices.Equal(got, want) {
		t.Errorf("walked %q, want %q", got, want)
	}
}
