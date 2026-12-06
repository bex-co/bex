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
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
)

// Render's MCP server (render-oss/render-mcp-server, cmd/server.go) checks no
// input schema: every argument reaches the tool's handler, which reads it
// through pkg/validate/params.go and answers its own sentence. bex's go-sdk
// checks the advertised schema first and answers `validating "arguments": …`,
// so a tool that shares Render's name would refuse a missing, mistyped or
// off-enum argument in words no agent written against Render expects (w5/208).
// renderArgumentRefusal turns that refusal back into Render's sentence; a
// refusal it has no sentence for keeps the SDK's text, value redacted.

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
)

// renderGoTypes is the %T pkg/validate names for upstream's JSON type: mcp-go
// decodes every JSON number as a float64.
var renderGoTypes = map[string]string{"string": "string", "number": "float64", "integer": "float64", "boolean": "bool"}

// renderEnumRefusals is the sentence each Render handler answers for a value
// outside its argument's enum, keyed tool.argument; false falls back to the
// SDK text. Only sentences Render's MCP handler writes itself belong here: an
// argument Render forwards to its REST API unchecked (region, runtime,
// autoDeploy, maxmemoryPolicy, persistenceMode, list_log_label_values' label)
// is refused there, as `received response code 400: <message>`, in words this
// pin does not record (w5/210).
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
// list_events and create_postgres truncate via int(v) and have no refusal.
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
func renderArgumentRefusal(tool string, args json.RawMessage, sdkText, dashboardURL string) (string, bool) {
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
	var values map[string]json.RawMessage
	_ = json.Unmarshal(args, &values)
	if arg, ok := renderUnsentFirstArgument(tool, values, rest); ok {
		return renderMissingArgument(tool, arg), true
	}
	if m := sdkMissingArguments.FindStringSubmatch(rest); m != nil {
		// Render's handler names the first argument it reads; the SDK lists
		// every missing one, in bex's schema order.
		for _, name := range sdkQuotedName.FindAllStringSubmatch(m[1], -1) {
			if slices.Contains(up.Required, name[1]) {
				return renderMissingArgument(tool, name[1]), true
			}
		}
		return "", false
	}
	if tool == "approve_blueprint" && strings.HasPrefix(rest, "validating /properties/manualEnvVars: ") {
		if sentence, ok := renderManualEnvVarsRefusal(values["manualEnvVars"]); ok {
			return sentence, true
		}
	}
	m := sdkArgumentRefusal.FindStringSubmatch(rest)
	if m == nil {
		return "", false
	}
	arg, keyword := m[1], m[3]
	want, ok := up.ArgTypes[arg]
	if !ok {
		return "", false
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
			return "", false // only bex's narrower schema refuses it
		}
		if want.Type == "array" {
			return renderParameterError(tool, arg, fmt.Sprintf("parameter %s is not a valid array", arg)), true
		}
		goType, ok := renderGoTypes[want.Type]
		if !ok {
			return "", false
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

// renderMissingArgument is Render's refusal of a required argument the call
// left out.
func renderMissingArgument(tool, arg string) string {
	if tool == "update_environment_variables" && arg == "envVars" {
		return "Environment variables are required" // pkg/service/tools.go updateEnvVars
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

// manualEnvVarFields mirrors pinned upstream render-oss/render-mcp-server@b9c331b
// pkg/blueprint/approve.go:39-67.
var manualEnvVarFields = []string{"serviceType", "serviceName", "key", "value"}

// renderManualEnvVarsRefusal translates any schema refusal under
// approve_blueprint.manualEnvVars into Render's exact value-free and
// field-name-free sentence (render-mcp-server pkg/blueprint/approve.go:39-67
// and pkg/validate/params.go:56-71, w9/m797).
func renderManualEnvVarsRefusal(raw json.RawMessage) (string, bool) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(raw, &rawItems); err != nil || rawItems == nil {
		return "parameter manualEnvVars is not a valid array", true
	}
	entries := make([]map[string]json.RawMessage, len(rawItems))
	for i, item := range rawItems {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(item, &m); err != nil || m == nil {
			return "parameter manualEnvVars is not of expected type", true
		}
		entries[i] = m
	}
	for i, entry := range entries {
		// Never include supplied field names or values in validation errors.
		for field := range entry {
			if !slices.Contains(manualEnvVarFields, field) {
				return fmt.Sprintf("manualEnvVars[%d] contains an unsupported field; use %s", i, strings.Join(manualEnvVarFields, ", ")), true
			}
		}
		var serviceType string
		for _, field := range manualEnvVarFields {
			var v any
			var s string
			var ok bool
			if rawVal, present := entry[field]; present && json.Unmarshal(rawVal, &v) == nil {
				s, ok = v.(string)
			}
			if !ok {
				return fmt.Sprintf("manualEnvVars[%d].%s is required and must be a string", i, field), true
			}
			if field != "value" && s == "" {
				return fmt.Sprintf("manualEnvVars[%d].%s cannot be empty", i, field), true
			}
			if field == "serviceType" {
				serviceType = s
			}
		}
		if !slices.Contains(apps.ManualEnvVarServiceTypes, serviceType) {
			return fmt.Sprintf("manualEnvVars[%d].serviceType must be one of: %s", i, strings.Join(apps.ManualEnvVarServiceTypes, ", ")), true
		}
	}
	return "", false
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
