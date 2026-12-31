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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
)

// Render's MCP server (render-oss/render-mcp-server, cmd/server.go) checks no
// input schema: every argument reaches the tool's handler, which reads it
// through pkg/validate/params.go and answers its own sentence. bex's go-sdk
// checks the advertised schema first and answers `validating "arguments": …`,
// so a tool that shares Render's name would refuse a missing, mistyped or
// off-enum argument in words no agent written against Render expects (w5/208).
// renderArgumentRefusal turns that refusal back into Render's sentence, and
// bexArgumentRefusal words the ones about what only bex takes; any other keeps
// the SDK's text, value redacted.

// renderMCPPin is the embedded upstream pin, parsed once: it says which tools
// share Render's name and how upstream's handler reads each argument.
var renderMCPPin = sync.OnceValues(loadRenderMCPContract)

var (
	// sdkMissingArguments is the SDK's root required-properties refusal.
	sdkMissingArguments = regexp.MustCompile(`^required: missing properties: \[(.*)\]$`)
	sdkQuotedName       = regexp.MustCompile(`"([^"\\]*)"`)
	// sdkArgumentRefusal is a refusal under one argument: the argument, then
	// every nested schema the validator descended into, then the keyword.
	sdkArgumentRefusal = regexp.MustCompile(`^validating /properties/([A-Za-z0-9_]+): ((?:validating /properties/[^:\s]+: )*)([A-Za-z]+): `)
	sdkNestedPath      = regexp.MustCompile(`validating (/properties/[^:\s]+): `)
	// sdkDeclaredRefusal is a refusal the tool's own schema can correct, an
	// undeclared property or a value outside an enum: the schemas the
	// validator descended into, then the keyword. What the caller sent comes
	// only after it.
	sdkDeclaredRefusal = regexp.MustCompile(`^validating "arguments": validating root: ((?:validating /properties/[^:\s]+: )*)(unexpected additional properties |enum: )`)
)

// renderGoTypes is the %T pkg/validate names for upstream's JSON type: mcp-go
// decodes every JSON number as a float64.
var renderGoTypes = map[string]string{"string": "string", "number": "float64", "integer": "float64", "boolean": "bool"}

// renderEnumRefusals is the sentence each Render handler answers for a value
// outside its argument's enum, keyed tool.argument; false falls back to the
// SDK text. Only sentences Render's MCP handler writes itself belong here: an
// argument Render forwards to its REST API unchecked is refused there, as
// `received response code 400: <message>` (w5/210), so bex's tool takes any
// string for it and its handler relays that refusal in its place
// (mcpForwardedEnums): list_log_label_values' label (w6/368), the create
// tools' region (w6/415), runtime, autoDeploy, maxmemoryPolicy and
// persistenceMode (w6/423).
var renderEnumRefusals = map[string]func(value string) (string, bool){
	// pkg/blueprint/tools.go validateCreateBlueprintParams.
	"create_blueprint.existingResources": func(string) (string, bool) {
		return "existingResources must be adopt or create_new", true
	},
	// pkg/service/tools.go listServices: serviceTypeValues keeps its order.
	"list_services.type": func(v string) (string, bool) {
		return fmt.Sprintf("invalid type %q: must be one of web_service, static_site, private_service, background_worker, cron_job", v), true
	},
	"list_services.mode": func(v string) (string, bool) {
		return fmt.Sprintf("invalid mode %q: must be full or compact", v), true
	},
	// pkg/logs/tools.go parseLogDirection, shared by both tools.
	"list_logs.direction":             renderLogDirectionRefusal,
	"list_log_label_values.direction": renderLogDirectionRefusal,
	// pkg/metrics/tools.go.
	"get_metrics.cpuUsageAggregationMethod": func(v string) (string, bool) {
		return fmt.Sprintf("invalid cpuUsageAggregationMethod: %s. Must be one of: AVG, MAX, MIN", v), true
	},
	"get_metrics.aggregateHttpRequestCountsBy": func(v string) (string, bool) {
		return fmt.Sprintf("invalid aggregateBy: %s. Must be one of: host, statusCode", v), true
	},
	// pkg/validate/params.go ServicePlan, KeyValuePlan and PostgresPlan; a
	// datastore's "custom" plan is renderCustomPlans'.
	"create_web_service.plan": renderPlanRefusal("service"),
	"create_cron_job.plan":    renderPlanRefusal("service"),
	"create_key_value.plan":   renderPlanRefusal("Key Value"),
	"create_postgres.plan":    renderPlanRefusal("Postgres"),
}

// renderCustomPlans is the datastore and the dashboard page pkg/validate's
// KeyValuePlan and PostgresPlan name for a "custom" plan, which Render's MCP
// server does not create. bex answers the same sentence with its own
// dashboard (BEX_DASHBOARD_URL), whose page has the same path.
var renderCustomPlans = map[string]struct{ kind, page string }{
	"create_key_value.plan": {"Key Value", "redis"},
	"create_postgres.plan":  {"Postgres", "database"},
}

// renderNonIntegerRefusals is the sentence each Render handler answers for a
// fractional JSON number rejected by bex's integer schema (w9/m797 / w31/511).
// Render's list_blueprints (pkg/blueprint/tools.go:100-107) and list_logs
// (pkg/logs/tools.go:462-478) check math.Trunc(limit) != limit; list_deploys,
// list_events and create_postgres truncate via int(v) and have no refusal, and
// bex's first two truncate with them (mcputil.TruncatedNumber, w6/476, w6/477).
var renderNonIntegerRefusals = map[string]func(float64) string{
	"list_blueprints.limit": func(float64) string {
		return "limit must be an integer from 1 to 100"
	},
	"list_logs.limit": func(n float64) string {
		return fmt.Sprintf("invalid limit %v: must be a whole number between 1 and 100", n)
	},
}

// renderReadsFirst names, per tool, an argument upstream requires and its
// handler reads before the others, followed by the bex arguments that stand in
// for it, which is why bex's schema leaves it optional: create_web_service and
// create_cron_job's runtime (buildSourceId, image, builder — w9/m798 / w31/525),
// get_metrics' resourceId (the legacy resource array, the project scope), and
// the logs tools' resource (the project scope). A call that sends none of them
// answers that argument's refusal whatever else the schema refused, as Render's
// handler would; with nothing else wrong, bex's handler answers the same
// sentence (w5/209).
var renderReadsFirst = map[string][]string{
	"create_web_service":    {"runtime", "buildSourceId", "image", "builder"},
	"create_cron_job":       {"runtime", "buildSourceId", "image", "builder"},
	"get_metrics":           {"resourceId", "resource", "project", "environment", "region"},
	"list_logs":             {"resource", "project", "environment", "region"},
	"list_log_label_values": {"resource", "project", "environment", "region"},
}

func renderLogDirectionRefusal(v string) (string, bool) {
	return fmt.Sprintf("invalid direction %q: must be one of: backward, forward", v), true
}

func renderPlanRefusal(kind string) func(string) (string, bool) {
	return func(v string) (string, bool) {
		return "invalid " + kind + " plan: " + v, true
	}
}

// renderCustomPlanRefusal is pkg/validate's sentence for a datastore's
// "custom" plan, naming the dashboard page that creates the datastore; false
// when bex has no dashboard origin to name.
func renderCustomPlanRefusal(kind, page, dashboardURL string) (string, bool) {
	url := resourcemeta.Config{DashboardBaseURL: dashboardURL}.DashboardURL("new", page)
	if url == "" {
		return "", false
	}
	return fmt.Sprintf("MCP server doesn't support custom %s plans. If you're looking to create a %s instance with a custom plan, use the dashboard at: %s", kind, kind, url), true
}

// renderArgumentRefusal returns the sentence Render's server answers for the
// call whose arguments the SDK refused with sdkText, or false when the tool is
// bex's own or Render has no sentence for this refusal. args are the call's
// arguments as the handler would have received them; dashboardURL is bex's
// dashboard origin.
//
// noWorkspace is nil for a call bound to a workspace. For one that names none
// from a caller with several (w37/m971), it is the refusal the call answers
// where Render's handler takes every argument the SDK refused and goes on to
// read the workspace: one it reads after the workspace, a value it forwards
// to its REST API unchecked, a type bex's schema alone refuses, or a refusal
// of no argument.
func renderArgumentRefusal(tool string, args json.RawMessage, sdkText, dashboardURL string, noWorkspace error) (string, bool) {
	rest, ok := strings.CutPrefix(sdkText, `validating "arguments": validating root: `)
	if !ok {
		return "", false
	}
	pin, err := renderMCPPin()
	if err != nil {
		return "", false
	}
	up, ok := pin.Tool(tool)
	if !ok {
		return "", false
	}
	// reads reports whether Render's handler reads arg before the answer:
	// any argument with a workspace bound, only those it reads first without.
	reads := func(arg string) bool { return noWorkspace == nil || mcpReadsBeforeWorkspace(tool, arg) }
	// readsPast is the answer where Render's handler reads past the refusal.
	readsPast := func() (string, bool) {
		if noWorkspace == nil {
			return "", false
		}
		return noWorkspace.Error(), true
	}
	var values map[string]json.RawMessage
	_ = json.Unmarshal(args, &values)
	if arg, ok := renderUnsentFirstArgument(tool, values, rest); ok && reads(arg) {
		return renderMissingArgument(tool, arg), true
	}
	if sentence, ok := renderCreateToolRefusal(tool, values, rest); ok {
		return sentence, true
	}
	if m := sdkMissingArguments.FindStringSubmatch(rest); m != nil {
		var missing []string
		for _, name := range sdkQuotedName.FindAllStringSubmatch(m[1], -1) {
			if slices.Contains(up.Required, name[1]) && reads(name[1]) {
				missing = append(missing, name[1])
			}
		}
		// Render's handler names the first argument it reads
		// (mcpReadBeforeWorkspace records that order); fall back to the SDK's
		// order for tools outside it.
		for _, arg := range mcpReadBeforeWorkspace[tool] {
			if slices.Contains(missing, arg) {
				return renderMissingArgument(tool, arg), true
			}
		}
		if len(missing) > 0 {
			return renderMissingArgument(tool, missing[0]), true
		}
		return readsPast()
	}
	if tool == "approve_blueprint" && strings.HasPrefix(rest, "validating /properties/manualEnvVars: ") {
		if sentence, ok := apps.ManualEnvVarsRefusal(values["manualEnvVars"]); ok {
			return sentence, true
		}
	}
	m := sdkArgumentRefusal.FindStringSubmatch(rest)
	if m == nil {
		return readsPast()
	}
	arg, keyword := m[1], m[3]
	if !reads(arg) {
		return readsPast()
	}
	want, ok := up.ArgTypes[arg]
	if !ok {
		return "", false // a bex stand-in for an argument read first keeps bex's refusal
	}
	sub := ""
	if nested := sdkNestedPath.FindAllStringSubmatch(m[2], -1); len(nested) > 0 {
		sub = strings.TrimPrefix(nested[len(nested)-1][1], "/properties/"+arg)
	}
	value := values[arg]

	switch {
	case arg == "envVars" && (keyword == "type" || keyword == "required"):
		// pkg/validate EnvVars refuses a list or an entry it cannot read with
		// one sentence, whatever is wrong with it.
		return "parameter envVars is not of expected type", true
	case sub == "" && keyword == "type":
		if renderAcceptsType(value, want.Type) {
			if refusal, ok := renderNonIntegerRefusals[tool+"."+arg]; ok {
				var n float64
				if json.Unmarshal(value, &n) == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && math.Trunc(n) != n {
					return refusal(n), true
				}
			}
			return readsPast() // only bex's narrower schema refuses it
		}
		if want.Type == "array" {
			return renderParameterError(tool, arg, fmt.Sprintf("parameter %s is not a valid array", arg)), true
		}
		goType, ok := renderGoTypes[want.Type]
		if !ok {
			return "", false
		}
		if tool == "get_service" {
			// RequireString's words too, null included (w37/105). A call that
			// names its workspace met the gate's first (mcpMistypedResource).
			return fmt.Sprintf("argument %q is not a string", arg), true
		}
		return renderParameterError(tool, arg, fmt.Sprintf("parameter %s is not of expected type: %s", arg, goType)), true
	case sub == "/items" && keyword == "type" && want.Type == "array":
		if tool == "get_metrics" && arg == "metricTypes" {
			return "metricTypes must be an array of strings", true
		}
		return fmt.Sprintf("parameter %s is not of expected type", arg), true
	case sub == "" && keyword == "enum":
		var s string
		if json.Unmarshal(value, &s) != nil {
			return "", false
		}
		if custom, ok := renderCustomPlans[tool+"."+arg]; ok && s == "custom" {
			return renderCustomPlanRefusal(custom.kind, custom.page, dashboardURL)
		}
		if refusal, ok := renderEnumRefusals[tool+"."+arg]; ok {
			return refusal(s)
		}
		return readsPast() // Render forwards the value to its REST API unchecked
	}
	return "", false
}

// renderUnsentFirstArgument returns the renderReadsFirst argument of a call
// that sends neither it nor a stand-in, unless the schema refused an argument
// Render reads before it: list_log_label_values reads label, for presence and
// type, first.
func renderUnsentFirstArgument(tool string, values map[string]json.RawMessage, refusal string) (string, bool) {
	names, ok := renderReadsFirst[tool]
	if !ok {
		return "", false
	}
	for _, name := range names {
		if _, sent := values[name]; sent {
			return "", false
		}
	}
	if tool == "list_log_label_values" {
		if m := sdkMissingArguments.FindStringSubmatch(refusal); m != nil && strings.Contains(m[1], `"label"`) {
			return "", false
		}
		if strings.HasPrefix(refusal, "validating /properties/label: type: ") {
			return "", false
		}
	}
	return names[0], true
}

// renderCreateToolRefusal enforces the argument-check order of Render's three
// service create tools (pkg/service/tools.go, w37/022) when the SDK refused a
// later argument (missing name/schedule, bad plan, bad startCommand, etc.):
//   - create_static_site reads buildCommand first.
//   - create_web_service and create_cron_job with any runtime but docker
//     (and bex's image) read buildCommand then startCommand right after
//     runtime (apps.MCPRuntimeTakesNativeCommands).
//   - create_cron_job checks schedule (present, string, then robfig/cron)
//     before plan, region and name.
func renderCreateToolRefusal(tool string, values map[string]json.RawMessage, rest string) (string, bool) {
	switch tool {
	case "create_static_site":
		return requiredJSONString(tool, values, "buildCommand")
	case "create_web_service", "create_cron_job":
		if rt, ok := jsonStringValue(values["runtime"]); ok {
			bds, _ := jsonStringValue(values["buildSourceId"])
			image, _ := jsonStringValue(values["image"])
			builder, _ := jsonStringValue(values["builder"])
			if apps.MCPRuntimeTakesNativeCommands(rt, bds, image, builder) {
				if msg, bad := requiredJSONString(tool, values, "buildCommand"); bad {
					return msg, true
				}
				if msg, bad := requiredJSONString(tool, values, "startCommand"); bad {
					return msg, true
				}
			}
		}
		if tool == "create_web_service" && !refusalPrecedesHealthCheckPath(rest) {
			if path, ok := jsonStringValue(values["healthCheckPath"]); ok {
				if err := apps.CheckMCPHealthCheckPath(path); err != nil {
					return err.Error(), true
				}
			}
		}
		if tool == "create_cron_job" && !refusalPrecedesCronSchedule(rest) {
			if msg, bad := requiredJSONString(tool, values, "schedule"); bad {
				return msg, true
			}
			if sched, ok := jsonStringValue(values["schedule"]); ok {
				if err := apps.CheckMCPCronSchedule(sched); err != nil {
					return err.Error(), true
				}
			}
		}
	}
	return "", false
}

func jsonStringValue(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

func requiredJSONString(tool string, values map[string]json.RawMessage, arg string) (string, bool) {
	raw, sent := values[arg]
	if !sent {
		return renderMissingArgument(tool, arg), true
	}
	if _, ok := jsonStringValue(raw); !ok {
		return renderParameterError(tool, arg, fmt.Sprintf("parameter %s is not of expected type: string", arg)), true
	}
	return "", false
}

// refusalPrecedesCronSchedule reports whether rest is an SDK property refusal
// of an argument create_cron_job's Render handler reads before schedule.
func refusalPrecedesCronSchedule(rest string) bool {
	m := sdkArgumentRefusal.FindStringSubmatch(rest)
	if m == nil {
		return false
	}
	switch m[1] {
	case "runtime", "buildCommand", "startCommand", "dockerfilePath", "dockerContext", "dockerCommand":
		return true
	}
	return false
}

// refusalPrecedesHealthCheckPath reports whether rest is an SDK property
// refusal of an argument create_web_service's Render handler checks before
// healthCheckPath (#318, 01fc094): the runtime's, then plan; region it
// forwards unchecked.
func refusalPrecedesHealthCheckPath(rest string) bool {
	if refusalPrecedesCronSchedule(rest) {
		return true
	}
	m := sdkArgumentRefusal.FindStringSubmatch(rest)
	return m != nil && m[1] == "plan"
}

// renderMissingArgument is Render's refusal of a required argument the call
// left out.
func renderMissingArgument(tool, arg string) string {
	if tool == "update_environment_variables" && arg == "envVars" {
		return "Environment variables are required" // pkg/service/tools.go updateEnvVars
	}
	if tool == "get_service" {
		// Its handler reads serviceId with mcp-go's RequireString, not
		// pkg/validate (pkg/service/tools.go at 7466ded, w37/083).
		return fmt.Sprintf("required argument %q not found", arg)
	}
	return renderParameterError(tool, arg, "required parameter not present: "+arg)
}

// renderParameterError puts the lead get_metrics' handler writes in front of
// every pkg/validate error (pkg/metrics/tools.go); every other tool answers
// the error alone.
func renderParameterError(tool, arg, sentence string) string {
	if tool == "get_metrics" {
		return arg + " parameter error: " + sentence
	}
	return sentence
}

// renderAcceptsType reports whether the go type pkg/validate reads for an
// upstream argument of JSON type want holds the JSON value: mcp-go decodes a
// JSON number, integral or not, as a float64. A null holds none of them.
func renderAcceptsType(value json.RawMessage, want string) bool {
	var v any
	if json.Unmarshal(value, &v) != nil {
		return false
	}
	switch v.(type) {
	case string:
		return want == "string"
	case float64:
		return want == "number" || want == "integer"
	case bool:
		return want == "boolean"
	case []any:
		return want == "array"
	}
	return false
}

// bexArgumentRefusal is what a bex-only tool answers for an argument its input
// schema does not declare or a value outside an enum (w34-routine/561), and a
// tool that shares Render's name for the same fault in an argument bex added
// to it (list_logs' textMode, create_web_service's type; w34-routine/587): the
// names or values the refused part of the schema takes, in the words Render's
// approve_blueprint uses for a nested field. They are public in tools/list;
// the name or value the caller sent may be a secret and is never repeated
// (redactArgumentValue). False for any other refusal, an argument Render's
// tool takes too, or a schema that cannot be read.
func bexArgumentRefusal(ctx context.Context, registry *mcpToolRegistry, call *mcp.CallToolRequest, sdkText string) (string, bool) {
	m := sdkDeclaredRefusal.FindStringSubmatch(sdkText)
	if m == nil {
		return "", false
	}
	path := ""
	if nested := sdkNestedPath.FindAllStringSubmatch(m[1], -1); len(nested) > 0 {
		path = nested[len(nested)-1][1]
	}
	pin, err := renderMCPPin()
	if err != nil {
		return "", false
	}
	if up, shared := pin.Tool(call.Params.Name); shared {
		arg, _, _ := strings.Cut(strings.TrimPrefix(path, "/properties/"), "/")
		if _, renders := up.ArgTypes[arg]; renders || arg == "" {
			return "", false
		}
	}
	tool, ok := registry.lookup(ctx, call)
	if !ok {
		return "", false
	}
	var root jsonschema.Schema
	if raw, err := json.Marshal(listedInputSchema(tool)); err != nil || json.Unmarshal(raw, &root) != nil {
		return "", false
	}
	schema, field := schemaAt(&root, path)
	switch {
	case schema == nil:
		return "", false
	case m[2] == "enum: ":
		values := make([]string, len(schema.Enum))
		for i, v := range schema.Enum {
			values[i] = fmt.Sprint(v)
		}
		return field + " must be one of " + strings.Join(values, ", "), true
	case field != "":
		return field + " contains an unsupported field; use " + declaredFields(schema), true
	case len(schema.Properties) == 0:
		return "unknown argument; " + call.Params.Name + " takes no arguments", true
	}
	return "unknown argument; " + call.Params.Name + " takes " + declaredFields(schema), true
}

// schemaAt follows path, the SDK's name for a schema nested in root
// ("/properties/envVars/items"), and returns that schema and the argument it
// describes ("envVars[]"), or nil when root has no such schema.
func schemaAt(root *jsonschema.Schema, path string) (schema *jsonschema.Schema, field string) {
	schema = root
	steps := strings.Split(path, "/")[1:]
	for i := 0; i < len(steps) && schema != nil; i++ {
		switch {
		case steps[i] == "properties" && i+1 < len(steps):
			i++
			schema = schema.Properties[steps[i]]
			field += "." + steps[i]
		case steps[i] == "items":
			schema = schema.Items
			field += "[]"
		default:
			return nil, ""
		}
	}
	return schema, strings.TrimPrefix(field, ".")
}

// declaredFields lists the properties an object schema declares, the required
// ones first and marked.
func declaredFields(schema *jsonschema.Schema) string {
	var required, optional []string
	for _, name := range slices.Sorted(maps.Keys(schema.Properties)) {
		if slices.Contains(schema.Required, name) {
			required = append(required, name+" (required)")
		} else {
			optional = append(optional, name)
		}
	}
	return strings.Join(append(required, optional...), ", ")
}
