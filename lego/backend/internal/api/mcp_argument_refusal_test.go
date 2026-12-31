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
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestMCPArgumentRefusalsAnswerRendersSentence is w5/208: Render's MCP server
// checks no input schema, so its handler answers a missing, mistyped or
// off-enum argument in pkg/validate's or its own words, and a tool sharing
// Render's name answers that whole sentence where the SDK's schema check
// refused the call. Each want is upstream's text at the pinned commit.
func TestMCPArgumentRefusalsAnswerRendersSentence(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	srv.DashboardURL = testDashboardURL
	cs := mcpSessionAs(t, srv, "user-1")
	repo := "https://github.com/acme/app"
	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
		want string
	}{
		// The note's three create_blueprint calls (pkg/validate/params.go,
		// pkg/blueprint/tools.go validateCreateBlueprintParams).
		{"missing", "create_blueprint", map[string]any{}, "required parameter not present: repoUrl"},
		{"mistyped", "create_blueprint", map[string]any{"repoUrl": 1}, "parameter repoUrl is not of expected type: string"},
		{"off-enum", "create_blueprint", map[string]any{"repoUrl": repo, "existingResources": "keep"}, "existingResources must be adopt or create_new"},
		{"mistyped bool", "create_blueprint", map[string]any{"repoUrl": repo, "autoSync": "yes"}, "parameter autoSync is not of expected type: bool"},
		{"null", "trigger_deploy", map[string]any{"serviceId": nil}, "parameter serviceId is not of expected type: string"},
		// get_service's handler, alone in Render's server, reads its argument
		// with mcp-go's RequireString (pkg/service/tools.go), which refuses a
		// null as any other value that is no string (w37/105).
		{"missing", "get_service", map[string]any{}, `required argument "serviceId" not found`},
		{"null", "get_service", map[string]any{"serviceId": nil}, `argument "serviceId" is not a string`},
		{"number", "get_service", map[string]any{"serviceId": 7}, `argument "serviceId" is not a string`},
		{"object", "get_service", map[string]any{"serviceId": map[string]any{"id": "srv-x"}}, `argument "serviceId" is not a string`},
		// A JSON number is a float64 to mcp-go, and a bex union type still
		// refuses what Render's reader refuses.
		{"number as string", "list_deploys", map[string]any{"serviceId": "web", "limit": "5"}, "parameter limit is not of expected type: float64"},
		{"union", "trigger_deploy", map[string]any{"serviceId": "web", "clearCache": 123}, "parameter clearCache is not of expected type: bool"},
		// Arrays: OptionalToolArrayParam and its items.
		{"not an array", "list_logs", map[string]any{"resource": "web"}, "parameter resource is not a valid array"},
		{"array item", "list_logs", map[string]any{"resource": []any{1}}, "parameter resource is not of expected type"},
		// validate.EnvVars has one sentence for any list it cannot read, and
		// updateEnvVars its own for none.
		{"envVars entry", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": []any{map[string]any{"key": 1, "value": "x"}}}, "parameter envVars is not of expected type"},
		{"envVars string", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": "A=1"}, "parameter envVars is not of expected type"},
		{"envVars null", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": nil}, "parameter envVars is not of expected type"},
		{"envVars missing", "update_environment_variables", map[string]any{"serviceId": "web"}, "Environment variables are required"},
		{"deploy null", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": []any{map[string]any{"key": "A", "value": "1"}}, "deploy": nil}, "parameter deploy is not of expected type: bool"},
		// Non-nullable upstream pointer/slice arguments reject explicit null in
		// Render's exact words across all 10 shared Render tools (w9/m797 / w31/504).
		{"list_blueprints limit null", "list_blueprints", map[string]any{"limit": nil}, "parameter limit is not of expected type: float64"},
		{"create_blueprint branch null", "create_blueprint", map[string]any{"repoUrl": repo, "branch": nil}, "parameter branch is not of expected type: string"},
		{"create_blueprint autoSync null", "create_blueprint", map[string]any{"repoUrl": repo, "autoSync": nil}, "parameter autoSync is not of expected type: bool"},
		{"update_blueprint autoSync null", "update_blueprint", map[string]any{"blueprintId": "exs-1", "autoSync": nil}, "parameter autoSync is not of expected type: bool"},
		{"approve_blueprint manualEnvVars null", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": nil}, "parameter manualEnvVars is not a valid array"},
		{"create_postgres diskSizeGb null", "create_postgres", map[string]any{"name": "pg", "plan": "free", "diskSizeGb": nil}, "parameter diskSizeGb is not of expected type: float64"},
		{"get_metrics metricTypes null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": nil}, "metricTypes parameter error: parameter metricTypes is not a valid array"},
		{"get_metrics resolution null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "resolution": nil}, "resolution parameter error: parameter resolution is not of expected type: float64"},
		{"get_metrics quantile null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"http_latency"}, "httpLatencyQuantile": nil}, "httpLatencyQuantile parameter error: parameter httpLatencyQuantile is not of expected type: float64"},
		{"list_events startTime null", "list_events", map[string]any{"serviceId": "web", "startTime": nil}, "parameter startTime is not of expected type: string"},
		{"list_events eventTypes null", "list_events", map[string]any{"serviceId": "web", "eventTypes": nil}, "parameter eventTypes is not a valid array"},
		// A time bound sent null is the type refusal, not an omitted bound; "" and a
		// malformed value reach the handler and are refused there (w2/m1010).
		{"list_logs startTime null", "list_logs", map[string]any{"resource": []string{"web"}, "startTime": nil}, "parameter startTime is not of expected type: string"},
		{"list_logs endTime null", "list_logs", map[string]any{"resource": []string{"web"}, "endTime": nil}, "parameter endTime is not of expected type: string"},
		{"list_log_label_values startTime null", "list_log_label_values", map[string]any{"label": "level", "resource": []string{"web"}, "startTime": nil}, "parameter startTime is not of expected type: string"},
		{"get_metrics startTime null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "startTime": nil}, "startTime parameter error: parameter startTime is not of expected type: string"},
		{"get_metrics endTime null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "endTime": nil}, "endTime parameter error: parameter endTime is not of expected type: string"},
		{"get_metrics startTime empty", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "startTime": ""}, `invalid startTime format, expected RFC3339: parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`},
		{"get_metrics endTime malformed", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "endTime": "yesterday"}, `invalid endTime format, expected RFC3339: parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`},
		{"list_logs resource null", "list_logs", map[string]any{"resource": nil}, "parameter resource is not a valid array"},
		{"list_logs level null", "list_logs", map[string]any{"resource": []string{"web"}, "level": nil}, "parameter level is not a valid array"},
		{"list_log_label_values resource null", "list_log_label_values", map[string]any{"label": "level", "resource": nil}, "parameter resource is not a valid array"},
		// approve_blueprint manualEnvVars item refusals (w9/m797 / w31/505, w31/515):
		// value-free and field-name-free sentences matching pkg/blueprint/approve.go.
		{"manualEnvVars empty obj", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{}}}, "manualEnvVars[0].serviceType is required and must be a string"},
		{"manualEnvVars missing value", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K"}}}, "manualEnvVars[0].value is required and must be a string"},
		{"manualEnvVars null value", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": nil}}}, "manualEnvVars[0].value is required and must be a string"},
		{"manualEnvVars int value", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": 123}}}, "manualEnvVars[0].value is required and must be a string"},
		{"manualEnvVars extra field", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "V", "extraSecretField": "x"}}}, "manualEnvVars[0] contains an unsupported field; use serviceType, serviceName, key, value"},
		{"manualEnvVars second item extra field", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "V"},
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K2", "value": "V2", "sync": false},
		}}, "manualEnvVars[1] contains an unsupported field; use serviceType, serviceName, key, value"},
		{"manualEnvVars empty serviceType", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "", "serviceName": "a", "key": "K", "value": "V"}}}, "manualEnvVars[0].serviceType cannot be empty"},
		{"manualEnvVars invalid serviceType", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "workflow", "serviceName": "a", "key": "K", "value": "V"}}}, "manualEnvVars[0].serviceType must be one of: web, pserv, worker, cron, buildSource"},
		{"manualEnvVars non-object item", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{"bad"}}, "parameter manualEnvVars is not of expected type"},
		// What the input schema lets through, approve_blueprint's handler
		// refuses in the same words (w34-routine/528): an empty serviceName
		// or key, and an entry repeating an earlier one's resource and key,
		// read in order even when a later entry fails the schema.
		{"manualEnvVars empty serviceName", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "", "key": "K", "value": "V"}}}, "manualEnvVars[0].serviceName cannot be empty"},
		{"manualEnvVars empty key", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "", "value": "V"}}}, "manualEnvVars[0].key cannot be empty"},
		{"manualEnvVars duplicate", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "V"},
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "W"},
		}}, "manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key"},
		{"manualEnvVars duplicate before a schema refusal", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "V"},
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "W"},
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "L", "value": "V", "extraSecretField": "x"},
		}}, "manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key"},
		// Fractional limit refusals on list_blueprints and list_logs (w9/m797 / w31/511).
		{"list_blueprints fractional limit", "list_blueprints", map[string]any{"limit": 1.5}, "limit must be an integer from 1 to 100"},
		{"list_logs fractional limit", "list_logs", map[string]any{"resource": []string{"web"}, "limit": 1.5}, "invalid limit 1.5: must be a whole number between 1 and 100"},
		{"list_logs fractional limit no resource", "list_logs", map[string]any{"limit": 1.5}, "required parameter not present: resource"},
		// list_services mode type/enum edge cases (mode: "" succeeds, tested below).
		{"list mode null", "list_services", map[string]any{"mode": nil}, "parameter mode is not of expected type: string"},
		{"list mode int", "list_services", map[string]any{"mode": 123}, "parameter mode is not of expected type: string"},
		{"list type empty", "list_services", map[string]any{"type": ""}, `invalid type "": must be one of web_service, static_site, private_service, background_worker, cron_job`},
		// get_metrics puts "<arg> parameter error: " in front.
		{"metrics missing", "get_metrics", map[string]any{"resourceId": "web"}, "metricTypes parameter error: required parameter not present: metricTypes"},
		{"metrics mistyped", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "resolution": "60"}, "resolution parameter error: parameter resolution is not of expected type: float64"},
		{"metrics item", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []any{1}}, "metricTypes must be an array of strings"},
		// The handler sentences of renderEnumRefusals.
		{"service type", "list_services", map[string]any{"type": "worker"}, `invalid type "worker": must be one of web_service, static_site, private_service, background_worker, cron_job`},
		{"list mode", "list_services", map[string]any{"mode": "tiny"}, `invalid mode "tiny": must be full or compact`},
		{"direction", "list_logs", map[string]any{"resource": []string{"web"}, "direction": "sideways"}, `invalid direction "sideways": must be one of: backward, forward`},
		{"aggregation", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "cpuUsageAggregationMethod": "P99"}, "invalid cpuUsageAggregationMethod: P99. Must be one of: AVG, MAX, MIN"},
		{"service plan", "create_web_service", map[string]any{"name": "w", "runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start", "plan": "huge"}, "invalid service plan: huge"},
		{"service plan docker", "create_web_service", map[string]any{"name": "w", "runtime": "docker", "plan": "huge"}, "invalid service plan: huge"},
		{"key value plan", "create_key_value", map[string]any{"name": "kv", "plan": "huge"}, "invalid Key Value plan: huge"},
		// A datastore's custom plan names the dashboard page, bex's own
		// (w5/209).
		{"custom postgres plan", "create_postgres", map[string]any{"name": "pg", "plan": "custom"}, "MCP server doesn't support custom Postgres plans. If you're looking to create a Postgres instance with a custom plan, use the dashboard at: " + testDashboardURL + "/new/database"},
		{"custom key value plan", "create_key_value", map[string]any{"name": "kv", "plan": "custom"}, "MCP server doesn't support custom Key Value plans. If you're looking to create a Key Value instance with a custom plan, use the dashboard at: " + testDashboardURL + "/new/redis"},
		// Render's handlers read get_metrics' resourceId and the logs tools'
		// resource before anything else, where bex's schema leaves them
		// optional for its stand-ins (w5/209): the handler's refusal, and
		// the schema's when it refused something else, are Render's.
		{"metrics no resource", "get_metrics", map[string]any{"metricTypes": []string{"cpu_usage"}}, "resourceId parameter error: required parameter not present: resourceId"},
		{"metrics no resource, no types", "get_metrics", map[string]any{"metricTypes": []string{}}, "resourceId parameter error: required parameter not present: resourceId"},
		{"metrics nothing", "get_metrics", map[string]any{}, "resourceId parameter error: required parameter not present: resourceId"},
		{"metrics legacy resource", "get_metrics", map[string]any{"resource": []string{"web"}}, "metricTypes parameter error: required parameter not present: metricTypes"},
		{"logs no resource", "list_logs", map[string]any{"startTime": "yesterday"}, "required parameter not present: resource"},
		{"logs no resource, bad direction", "list_logs", map[string]any{"direction": "sideways"}, "required parameter not present: resource"},
		{"label values no resource", "list_log_label_values", map[string]any{"label": "level"}, "required parameter not present: resource"},
		{"label values forwarded label", "list_log_label_values", map[string]any{"label": "region"}, "required parameter not present: resource"},
		{"label values nothing", "list_log_label_values", map[string]any{}, "required parameter not present: label"},
		{"label values mistyped label", "list_log_label_values", map[string]any{"label": 1}, "parameter label is not of expected type: string"},
		// bex's project, environment and region stand-ins answer what Render's
		// REST read answers for them, with no "bad request: " lead (w6/337),
		// and the logs tools relay it as they relay the read's other
		// refusals (w6/381).
		{"metrics region alone", "get_metrics", map[string]any{"region": "oregon", "metricTypes": []string{"cpu_usage"}}, "filtering metrics by region requires a project or environment filter"},
		{"metrics region beside a resource", "get_metrics", map[string]any{"resourceId": "web", "region": "oregon", "metricTypes": []string{"cpu_usage"}}, "filtering metrics by region requires a project or environment filter"},
		{"logs region alone", "list_logs", map[string]any{"region": "oregon"}, "received response code 400: region requires project"},
		{"logs environment alone", "list_logs", map[string]any{"environment": "evm-x", "region": "oregon"}, "received response code 400: environment requires project"},
		{"label values region beside a resource", "list_log_label_values", map[string]any{"label": "level", "resource": []string{"web"}, "region": "oregon"}, "received response code 400: region requires project"},
		// Render reads runtime first on create_web_service and create_cron_job
		// (pkg/service/tools.go:276-280,667-671); bex relaxes runtime in the
		// schema only for its buildSourceId/image/builder stand-ins (w9/m798 / w31/525).
		{"web no runtime bare repo", "create_web_service", map[string]any{"name": "w", "repo": repo}, "required parameter not present: runtime"},
		{"web no runtime nothing", "create_web_service", map[string]any{}, "required parameter not present: runtime"},
		{"web no runtime bad plan", "create_web_service", map[string]any{"name": "w", "repo": repo, "plan": "huge"}, "required parameter not present: runtime"},
		{"web no runtime dockerfilePath", "create_web_service", map[string]any{"name": "w", "repo": repo, "dockerfilePath": "Dockerfile"}, "required parameter not present: runtime"},
		{"web no runtime blank buildSourceId", "create_web_service", map[string]any{"name": "w", "repo": repo, "buildSourceId": "   "}, "required parameter not present: runtime"},
		{"cron no runtime bare repo", "create_cron_job", map[string]any{"name": "c", "schedule": "0 * * * *", "repo": repo}, "required parameter not present: runtime"},
		{"cron no runtime nothing", "create_cron_job", map[string]any{}, "required parameter not present: runtime"},
		{"cron no runtime missing schedule", "create_cron_job", map[string]any{"name": "c", "repo": repo}, "required parameter not present: runtime"},
		{"cron no runtime bad plan", "create_cron_job", map[string]any{"name": "c", "schedule": "0 * * * *", "repo": repo, "plan": "huge"}, "required parameter not present: runtime"},
		{"cron no runtime dockerfilePath", "create_cron_job", map[string]any{"name": "c", "schedule": "0 * * * *", "repo": repo, "dockerfilePath": "Dockerfile"}, "required parameter not present: runtime"},
		{"cron no runtime blank image", "create_cron_job", map[string]any{"name": "c", "schedule": "0 * * * *", "image": "  "}, "required parameter not present: runtime"},
		{"web image stand-in bad plan", "create_web_service", map[string]any{"name": "w", "image": "nginx:1", "plan": "huge"}, "invalid service plan: huge"},
		{"cron image stand-in missing schedule", "create_cron_job", map[string]any{"name": "c", "image": "nginx:1"}, "required parameter not present: schedule"},
		// Native runtimes require buildCommand then startCommand before repo,
		// plan, schedule or name (render-mcp-server validatedNativeCommands);
		// static sites require buildCommand first (createValidatedStaticSiteRequest);
		// cron schedules answer validate.CronSchedule (w37/022).
		{"web native no buildCommand", "create_web_service", map[string]any{"name": "w", "runtime": "node"}, "required parameter not present: buildCommand"},
		{"web native no buildCommand with repo and start", "create_web_service", map[string]any{"name": "w", "repo": repo, "runtime": "node", "startCommand": "npm start"}, "required parameter not present: buildCommand"},
		{"web native no buildCommand before bad plan", "create_web_service", map[string]any{"name": "w", "runtime": "node", "plan": "huge"}, "required parameter not present: buildCommand"},
		{"web native no buildCommand before missing name", "create_web_service", map[string]any{"runtime": "python"}, "required parameter not present: buildCommand"},
		{"web native no startCommand", "create_web_service", map[string]any{"name": "w", "runtime": "node", "buildCommand": "npm ci"}, "required parameter not present: startCommand"},
		{"web native empty buildCommand no startCommand", "create_web_service", map[string]any{"name": "w", "runtime": "go", "buildCommand": ""}, "required parameter not present: startCommand"},
		{"web native no startCommand before repo", "create_web_service", map[string]any{"name": "w", "runtime": "rust", "buildCommand": "cargo build"}, "required parameter not present: startCommand"},
		{"web native no startCommand before bad plan", "create_web_service", map[string]any{"name": "w", "runtime": "ruby", "buildCommand": "bundle install", "plan": "huge"}, "required parameter not present: startCommand"},
		{"web native null buildCommand", "create_web_service", map[string]any{"name": "w", "runtime": "elixir", "buildCommand": nil, "startCommand": "mix run"}, "parameter buildCommand is not of expected type: string"},
		{"web native null startCommand", "create_web_service", map[string]any{"name": "w", "runtime": "node", "buildCommand": "npm ci", "startCommand": nil}, "parameter startCommand is not of expected type: string"},
		{"cron native no buildCommand", "create_cron_job", map[string]any{"name": "c", "runtime": "node", "schedule": "0 * * * *"}, "required parameter not present: buildCommand"},
		{"cron native no buildCommand before bad schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "node", "schedule": "every day"}, "required parameter not present: buildCommand"},
		{"cron native no buildCommand before missing schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "node"}, "required parameter not present: buildCommand"},
		{"cron native no startCommand", "create_cron_job", map[string]any{"name": "c", "runtime": "node", "buildCommand": "", "schedule": "0 * * * *"}, "required parameter not present: startCommand"},
		{"cron native no startCommand before bad schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "node", "buildCommand": "npm ci", "schedule": "every day"}, "required parameter not present: startCommand"},
		{"cron native no startCommand before missing schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "node", "buildCommand": "npm ci"}, "required parameter not present: startCommand"},
		{"static site no buildCommand", "create_static_site", map[string]any{"name": "s", "repo": repo}, "required parameter not present: buildCommand"},
		{"static site nothing", "create_static_site", map[string]any{}, "required parameter not present: buildCommand"},
		{"static site no buildCommand before mistyped name", "create_static_site", map[string]any{"name": 7}, "required parameter not present: buildCommand"},
		{"static site null buildCommand", "create_static_site", map[string]any{"name": "s", "buildCommand": nil}, "parameter buildCommand is not of expected type: string"},
		{"cron bad schedule docker", "create_cron_job", map[string]any{"name": "c", "runtime": "docker", "schedule": "every day"}, `invalid schedule expression "every day": expected exactly 5 fields, found 2: [every day] (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"cron bad schedule native", "create_cron_job", map[string]any{"name": "c", "runtime": "node", "buildCommand": "", "startCommand": "node job.js", "schedule": "every day"}, `invalid schedule expression "every day": expected exactly 5 fields, found 2: [every day] (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"cron bad schedule before bad plan", "create_cron_job", map[string]any{"name": "c", "runtime": "docker", "schedule": "every day", "plan": "huge"}, `invalid schedule expression "every day": expected exactly 5 fields, found 2: [every day] (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"cron bad schedule before missing name", "create_cron_job", map[string]any{"runtime": "docker", "schedule": "every day"}, `invalid schedule expression "every day": expected exactly 5 fields, found 2: [every day] (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"cron empty schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "docker", "schedule": ""}, `invalid schedule expression "": empty spec string (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"cron out-of-range schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "docker", "schedule": "99 99 * * *"}, `invalid schedule expression "99 99 * * *": end of range (99) above maximum (59): 99 (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"cron sunday 7 schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "image", "image": "busybox:1.36", "schedule": "0 0 * * 7"}, `invalid schedule expression "0 0 * * 7": end of range (7) above maximum (6): 7 (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"cron zero step schedule", "create_cron_job", map[string]any{"name": "c", "runtime": "docker", "schedule": "*/0 * * * *"}, `invalid schedule expression "*/0 * * * *": step of range should be a positive number: */0 (expected 5 fields: minute hour day-of-month month day-of-week)`},
		// Render resolves workspaceId through pkg/validate before the tool
		// runs.
		{"workspaceId number", "list_services", map[string]any{"workspaceId": 1}, "parameter workspaceId is not of expected type: string"},
		{"workspaceId null", "get_service", map[string]any{"serviceId": "web", "workspaceId": nil}, "parameter workspaceId is not of expected type: string"},
		{"workspaceId blank", "list_services", map[string]any{"workspaceId": ""}, "workspaceId cannot be empty"},
		// Render forwards list_log_label_values' label to its REST read,
		// whose refusal its handler relays (read live 2026-12-24, w6/368):
		// the schema takes any string, and bex's handler answers the same.
		{"forwarded label", "list_log_label_values", map[string]any{"label": "region", "resource": []string{"web"}}, "received response code 400: invalid label: region"},
		// Render's handler requires the native commands for every runtime
		// but docker, one outside Render's included, and forwards the
		// runtime to its REST create, whose refusal it relays (read live
		// 2026-12-26, w6/423).
		{"runtime outside Render's", "create_web_service", map[string]any{"name": "w", "runtime": "cobol"}, "required parameter not present: buildCommand"},
		{"runtime outside Render's beside a bad plan", "create_web_service", map[string]any{"name": "w", "runtime": "cobol", "plan": "bogus"}, "required parameter not present: buildCommand"},
		{"forwarded runtime", "create_web_service", map[string]any{"name": "w", "runtime": "cobol", "buildCommand": "", "startCommand": "x"}, "received response code 400: invalid runtime: cobol. valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]"},
		// Render has no sentence for these, so the SDK's text stays, with
		// the value redacted: a disk size only bex's integer schema refuses, a
		// bex-only argument and a bex-only tool.
		{"bex narrower", "create_postgres", map[string]any{"name": "d", "plan": "free", "diskSizeGb": 1.5}, `validating "arguments": validating root: validating /properties/diskSizeGb: type: the value has type "number", want "integer"`},
		{"bex argument", "create_web_service", map[string]any{"name": "w", "runtime": "image", "image": "nginx", "dryRun": "yes"}, `validating "arguments": validating root: validating /properties/dryRun: type: the value has type "string", want "boolean"`},
		{"bex tool missing", "get_agent_session", map[string]any{}, `validating "arguments": validating root: required: missing properties: ["id"]`},
		{"bex tool mistyped", "update_agent_environment", map[string]any{"agentModelMonthlySpendCapUsd": "x"}, `validating "arguments": validating root: validating /properties/agentModelMonthlySpendCapUsd: type: the value has type "string", want one of "null, number"`},
	} {
		t.Run(tc.name+" "+tc.tool, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("protocol error: %v", err)
			}
			if !res.IsError || len(res.Content) != 1 {
				t.Fatalf("isError=%v content=%d, want one refusal", res.IsError, len(res.Content))
			}
			text, _ := res.Content[0].(*mcp.TextContent)
			if text == nil || text.Text != tc.want {
				t.Errorf("refusal = %+v\nwant      %q", res.Content[0], tc.want)
			}
		})
	}
}

const testDashboardURL = "https://dashboard.bex.example"

// TestRenderEnumRefusalsNameAPinnedEnum keeps renderEnumRefusals,
// renderCustomPlans and renderReadsFirst on the pin: a key whose tool or
// argument upstream renamed, or whose argument lost its enum or its
// requirement, would never fire again and is stale.
func TestRenderEnumRefusalsNameAPinnedEnum(t *testing.T) {
	pin, err := renderMCPPin()
	if err != nil {
		t.Fatal(err)
	}
	keys := slices.Collect(maps.Keys(renderEnumRefusals))
	for key := range renderCustomPlans {
		keys = append(keys, key)
	}
	for _, key := range keys {
		tool, arg, _ := strings.Cut(key, ".")
		up, ok := pin.Tool(tool)
		if !ok || len(up.ArgTypes[arg].Enum) == 0 {
			t.Errorf("%s: the pin has no enum for it", key)
		}
	}
	for tool, names := range renderReadsFirst {
		up, ok := pin.Tool(tool)
		if !ok || !slices.Contains(up.Required, names[0]) {
			t.Errorf("renderReadsFirst[%s]: the pin does not require %s", tool, names[0])
		}
	}
	for key := range renderNonIntegerRefusals {
		tool, arg, _ := strings.Cut(key, ".")
		up, ok := pin.Tool(tool)
		if !ok || (up.ArgTypes[arg].Type != "integer" && up.ArgTypes[arg].Type != "number") {
			t.Errorf("renderNonIntegerRefusals[%s]: pin type = %q, want integer or number", key, up.ArgTypes[arg].Type)
		}
	}
	// list_services' sentence lists upstream's service types.
	up, _ := pin.Tool("list_services")
	got, _ := renderEnumRefusals["list_services.type"]("x")
	for _, v := range up.ArgTypes["type"].Enum {
		if !strings.Contains(got, v) {
			t.Errorf("list_services.type sentence %q omits the pinned %q", got, v)
		}
	}
}

// TestRenderArgumentRefusalLeavesOtherTextAlone: a handler's own refusal, a
// refusal outside the SDK's root shape and an unknown tool keep their text.
func TestRenderArgumentRefusalLeavesOtherTextAlone(t *testing.T) {
	args := json.RawMessage(`{"existingResources":"keep"}`)
	for _, tc := range []struct{ tool, text string }{
		{"create_blueprint", "existingResources must be adopt or create_new"},
		{"create_blueprint", `validating "arguments": unmarshaling arguments: unexpected end of JSON input`},
		{"create_blueprint", `validating "arguments": validating root: validating /properties/existingResources: unexpected additional properties ["x"]`},
		{"no_such_tool", `validating "arguments": validating root: required: missing properties: ["repoUrl"]`},
		{"create_blueprint", `validating "arguments": validating root: required: missing properties: ["notUpstream"]`},
	} {
		if got, ok := renderArgumentRefusal(tc.tool, args, tc.text, testDashboardURL, nil); ok {
			t.Errorf("%s %q => %q, want it left alone", tc.tool, tc.text, got)
		}
	}
	// With no dashboard to name, a custom plan keeps the SDK's text.
	custom := `validating "arguments": validating root: validating /properties/plan: enum: the value is not allowed`
	if got, ok := renderArgumentRefusal("create_postgres", json.RawMessage(`{"name":"pg","plan":"custom"}`), custom, "", nil); ok {
		t.Errorf("custom plan with no dashboard => %q, want it left alone", got)
	}
}

// TestRenderArgumentRefusalWithNoWorkspace: for a call that names no workspace
// (w37/m971), a refusal Render's handler would read past answers the
// no-workspace refusal, and one it makes first keeps Render's sentence or the
// SDK's text, as with a workspace.
func TestRenderArgumentRefusalWithNoWorkspace(t *testing.T) {
	noWorkspace := errors.New("no workspace")
	const root = `validating "arguments": validating root: `
	for _, tc := range []struct {
		tool, args, text string
		want             string // "" keeps the SDK's text
	}{
		// A type Render's handler takes: a fraction for a number it reads
		// as a float64, which only a bex integer schema would refuse.
		{"get_metrics", `{"resourceId":"srv-x","resolution":1.5}`, root + `validating /properties/resolution: type: 1.5 has type "number", want "integer"`, "no workspace"},
		// list_blueprints refuses a fraction itself.
		{"list_blueprints", `{"limit":1.5}`, root + `validating /properties/limit: type: 1.5 has type "number", want "integer"`, "limit must be an integer from 1 to 100"},
		// A value Render forwards to its API, and one it reads after the workspace.
		{"create_web_service", `{"name":"web","runtime":"docker","region":"mars"}`, root + `validating /properties/region: enum: "mars" not in [...]`, "no workspace"},
		{"create_key_value", `{"name":"kv","plan":"bogus"}`, root + `validating /properties/plan: enum: "bogus" not in [...]`, "no workspace"},
		// A missing argument Render reads after the workspace, and one it reads first.
		{"create_key_value", `{}`, root + `required: missing properties: ["plan"]`, "no workspace"},
		{"create_key_value", `{}`, root + `required: missing properties: ["plan", "name"]`, "required parameter not present: name"},
		// list_log_label_values' resource is read after the workspace, so a
		// call without it answers label's refusals, and otherwise the sentence.
		{"list_log_label_values", `{}`, root + `required: missing properties: ["label"]`, "required parameter not present: label"},
		{"list_log_label_values", `{"label":"level"}`, root + `required: missing properties: ["resource"]`, "no workspace"},
		// get_metrics' resourceId is read first, as are its stand-ins.
		{"get_metrics", `{"metricTypes":[7]}`, root + `validating /properties/metricTypes: validating /properties/metricTypes/items: type: 7 has type "integer", want "string"`, "resourceId parameter error: required parameter not present: resourceId"},
		{"get_metrics", `{"resource":[7]}`, root + `validating /properties/resource: validating /properties/resource/items: type: 7 has type "integer", want "string"`, ""},
		// A refusal of no argument in particular.
		{"create_web_service", `{"name":"web","runtime":"docker"}`, root + `unexpected additional properties ["x"]`, "no workspace"},
	} {
		got, ok := renderArgumentRefusal(tc.tool, json.RawMessage(tc.args), tc.text, testDashboardURL, noWorkspace)
		if tc.want == "" {
			if ok {
				t.Errorf("%s %s => %q, want the SDK's text kept", tc.tool, tc.args, got)
			}
			continue
		}
		if !ok || got != tc.want {
			t.Errorf("%s %s => %q %t, want %q", tc.tool, tc.args, got, ok, tc.want)
		}
	}
}

// TestMCPResourceRefusalsLeaveRESTAlone: Render's MCP sentence for a call
// naming no resource is MCP's only (w5/209); REST answers its own live API's
// sentence (w6/337).
func TestMCPResourceRefusalsLeaveRESTAlone(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	id := core.Identity{Subject: "user-1", Method: "session"}
	for _, tc := range []struct{ path, want string }{
		{"/v1/logs", "must specify at least one resource in filters"},
		{"/v1/metrics/cpu", "must specify at least one required filter"},
	} {
		status, body := restAs(t, srv, id, http.MethodGet, tc.path, "")
		if status != http.StatusBadRequest || body["message"] != tc.want {
			t.Errorf("GET %s = %d %v, want 400 %q", tc.path, status, body, tc.want)
		}
	}
}

// TestMCPListServicesEmptyModeDefaultsToFull verifies w9/m797 (w31/505 pt. 2):
// list_services(mode: "") returns the full service list with isError: false,
// matching render-mcp-server pkg/service/tools.go:96-102, while tools/list
// still advertises enum ["full", "compact"].
func TestMCPListServicesEmptyModeDefaultsToFull(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")

	callText := func(args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_services", Arguments: args})
		if err != nil {
			t.Fatalf("list_services %v: protocol error: %v", args, err)
		}
		if res.IsError || len(res.Content) != 1 {
			t.Fatalf("list_services %v => isError=%v content=%+v, want full service list", args, res.IsError, res.Content)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	wantFull := callText(map[string]any{})
	if got := callText(map[string]any{"mode": ""}); got != wantFull {
		t.Errorf("list_services(mode: \"\") = %s, want full list %s", got, wantFull)
	}
	if got := callText(map[string]any{"mode": "full"}); got != wantFull {
		t.Errorf("list_services(mode: \"full\") = %s, want full list %s", got, wantFull)
	}

	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var found bool
	for _, tool := range listed.Tools {
		if tool.Name != "list_services" {
			continue
		}
		found = true
		raw, _ := json.Marshal(tool.InputSchema)
		var sch struct {
			Properties struct {
				Mode struct {
					Enum []string `json:"enum"`
				} `json:"mode"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &sch); err != nil {
			t.Fatalf("decode list_services schema: %v", err)
		}
		if !slices.Equal(sch.Properties.Mode.Enum, []string{"full", "compact"}) {
			t.Errorf("list_services.mode.enum = %v, want [full compact]", sch.Properties.Mode.Enum)
		}
	}
	if !found {
		t.Fatal("list_services missing from tools/list")
	}
}

// TestMCPCreateRuntimeStandInsSucceed verifies w9/m798 (w31/525) positive
// controls: omitting runtime on create_web_service and create_cron_job still
// works when a bex stand-in (image, builder, or buildSourceId) is provided.
func TestMCPCreateRuntimeStandInsSucceed(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")
	repo := "https://github.com/acme/app"

	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
	}{
		{"web image", "create_web_service", map[string]any{"name": "w-img", "image": "nginx:1", "dryRun": true}},
		{"web docker", "create_web_service", map[string]any{"name": "w-dock", "repo": repo, "runtime": "docker", "dryRun": true}},
		{"web buildpack", "create_web_service", map[string]any{"name": "w-bp", "repo": repo, "builder": "buildpack", "dryRun": true}},
		{"web native empty buildCommand", "create_web_service", map[string]any{"name": "w-nat", "repo": repo, "runtime": "node", "buildCommand": "", "startCommand": "node server.js", "dryRun": true}},
		{"cron image", "create_cron_job", map[string]any{"name": "c-img", "schedule": "0 * * * *", "image": "busybox:1.36", "dryRun": true}},
		{"cron docker", "create_cron_job", map[string]any{"name": "c-dock", "schedule": "0 * * * *", "repo": repo, "runtime": "docker", "dryRun": true}},
		{"cron buildpack", "create_cron_job", map[string]any{"name": "c-bp", "schedule": "0 * * * *", "repo": repo, "builder": "buildpack", "dryRun": true}},
		{"cron native empty buildCommand", "create_cron_job", map[string]any{"name": "c-nat", "schedule": "0 * * * *", "repo": repo, "runtime": "node", "buildCommand": "", "startCommand": "node job.js", "dryRun": true}},
		{"static empty buildCommand", "create_static_site", map[string]any{"name": "s-empty", "repo": repo, "buildCommand": "", "dryRun": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("%s: protocol error: %v", tc.tool, err)
			}
			if res.IsError {
				t.Fatalf("%s(%v) unexpectedly errored: %+v", tc.tool, tc.args, res.Content)
			}
		})
	}

	// buildSourceId passes the runtime guard and reaches build-source resolution
	// (no store configured here => build-source lookup refusal, never errNoRuntime).
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"create_web_service", map[string]any{"name": "w-bds", "buildSourceId": "bds-123", "dryRun": true}},
		{"create_cron_job", map[string]any{"name": "c-bds", "schedule": "0 * * * *", "buildSourceId": "bds-123", "dryRun": true}},
	} {
		t.Run(tc.tool+" buildSourceId", func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("%s: protocol error: %v", tc.tool, err)
			}
			if len(res.Content) > 0 {
				if text, ok := res.Content[0].(*mcp.TextContent); ok && strings.Contains(text.Text, "required parameter not present: runtime") {
					t.Fatalf("%s with buildSourceId hit runtime guard: %q", tc.tool, text.Text)
				}
			}
		})
	}
}

// TestMCPRelaxedUpstreamRequiredArgsAreGuarded is w9/m798's parity guard:
// every shared Render MCP tool that relaxes an upstream-required argument in
// its JSON Schema must either be registered in renderReadsFirst AND enforce
// Render's exact missing-argument refusal in its handler, or record a
// documented exception here (which fails if it ever goes stale).
func TestMCPRelaxedUpstreamRequiredArgsAreGuarded(t *testing.T) {
	pin, err := renderMCPPin()
	if err != nil {
		t.Fatal(err)
	}
	// Documented exceptions where relaxing an upstream-required argument is
	// intentionally not refused by the handler. Empty since w37/022 required
	// buildCommand on create_static_site, matching Render's pin.
	relaxedExceptions := map[string]string{}
	// Minimal valid arguments satisfying every OTHER bex-required property on
	// each renderReadsFirst tool, so schema validation passes and the tool's
	// own handler must return Render's missing-argument sentence.
	handlerProbes := map[string]map[string]any{
		"create_web_service":    {"name": "probe", "repo": "https://github.com/acme/app"},
		"create_cron_job":       {"name": "probe", "schedule": "0 * * * *", "repo": "https://github.com/acme/app"},
		"get_metrics":           {"metricTypes": []string{"cpu_usage"}},
		"list_logs":             {},
		"list_log_label_values": {"label": "level"},
	}

	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")

	seenRelaxed := map[string]bool{}
	for _, bt := range enumerateBexTools(t) {
		up, ok := pin.Tool(bt.Name)
		if !ok {
			continue
		}
		for _, req := range up.Required {
			if slices.Contains(bt.Required, req) {
				continue
			}
			key := bt.Name + "." + req
			seenRelaxed[key] = true
			if _, ok := relaxedExceptions[key]; ok {
				continue
			}
			names, ok := renderReadsFirst[bt.Name]
			if !ok || len(names) == 0 || names[0] != req {
				t.Errorf("%s relaxes upstream-required %q without registering it first in renderReadsFirst (or documenting an exception)", bt.Name, req)
				continue
			}
			for _, standIn := range names[1:] {
				if !slices.Contains(bt.Args, standIn) {
					t.Errorf("renderReadsFirst[%s] names unknown stand-in %q", bt.Name, standIn)
				}
			}
			probe, ok := handlerProbes[bt.Name]
			if !ok {
				t.Errorf("renderReadsFirst[%s] has no handler probe in TestMCPRelaxedUpstreamRequiredArgsAreGuarded", bt.Name)
				continue
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: bt.Name, Arguments: probe})
			if err != nil {
				t.Fatalf("%s(%v): protocol error: %v", bt.Name, probe, err)
			}
			want := renderMissingArgument(bt.Name, req)
			var got string
			if len(res.Content) > 0 {
				if tc, ok := res.Content[0].(*mcp.TextContent); ok {
					got = tc.Text
				}
			}
			if !res.IsError || got != want {
				t.Errorf("%s handler probe %v => isError=%v text=%q, want %q", bt.Name, probe, res.IsError, got, want)
			}
		}
	}
	for key := range relaxedExceptions {
		if !seenRelaxed[key] {
			t.Errorf("relaxedExceptions[%q] is stale (no longer relaxed vs pin); remove it", key)
		}
	}
}

// TestMCPCreateRefusalsLeaveRESTAndGraphQLUnchanged pins w37/022's boundary:
// only MCP requires buildCommand on native/static creates and answers Render's
// validate.CronSchedule sentence. REST and GraphQL still accept native and
// static creates without buildCommand, keep resolveBuildStrategy's startCommand
// wording, and keep the coded SCHEDULE_INVALID refusal.
func TestMCPCreateRefusalsLeaveRESTAndGraphQLUnchanged(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	id := core.Identity{Subject: "user-1", Method: "session"}
	const repo = "https://github.com/acme/app"

	// REST: native without buildCommand succeeds (dryRun answers 200).
	status, body := restAs(t, srv, id, http.MethodPost, "/v1/services",
		`{"type":"web_service","name":"rest-nat","repo":"`+repo+`","dryRun":true,"serviceDetails":{"runtime":"node","envSpecificDetails":{"startCommand":"node server.js"}}}`)
	if status != http.StatusOK {
		t.Fatalf("REST native without buildCommand = %d %v, want 200", status, body)
	}
	// REST: static site without buildCommand succeeds.
	status, body = restAs(t, srv, id, http.MethodPost, "/v1/services",
		`{"type":"static_site","name":"rest-static","repo":"`+repo+`","dryRun":true,"serviceDetails":{"publishPath":"dist"}}`)
	if status != http.StatusOK {
		t.Fatalf("REST static without buildCommand = %d %v, want 200", status, body)
	}
	// REST: native without startCommand keeps resolveBuildStrategy's refusal.
	status, body = restAs(t, srv, id, http.MethodPost, "/v1/services",
		`{"type":"web_service","name":"rest-nostart","repo":"`+repo+`","serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci"}}}`)
	if status != http.StatusBadRequest || !strings.Contains(toString(body["message"]), "native runtime node requires startCommand") {
		t.Fatalf("REST native without startCommand = %d %v, want 400 native runtime node requires startCommand", status, body)
	}
	// REST: invalid cron schedule keeps coded SCHEDULE_INVALID.
	status, body = restAs(t, srv, id, http.MethodPost, "/v1/services",
		`{"type":"cron_job","name":"rest-cron","repo":"`+repo+`","schedule":"every day","serviceDetails":{"runtime":"docker"}}`)
	if status != http.StatusBadRequest || !strings.Contains(toString(body["message"]), "schedule must be a valid 5-field cron expression") {
		t.Fatalf("REST bad cron schedule = %d %v, want 400 SCHEDULE_INVALID wording", status, body)
	}

	// GraphQL: native without buildCommand succeeds.
	out := graphqlDo(t, srv, id, `mutation { createService(name:"gql-nat", type:"web_service", repo:"`+repo+`", runtime:"node", startCommand:"node server.js", dryRun:true) { name } }`)
	if out["errors"] != nil {
		t.Fatalf("GraphQL native without buildCommand errors = %v", out["errors"])
	}
	// GraphQL: static site without buildCommand succeeds.
	out = graphqlDo(t, srv, id, `mutation { createService(name:"gql-static", type:"static_site", repo:"`+repo+`", publishPath:"dist", dryRun:true) { name } }`)
	if out["errors"] != nil {
		t.Fatalf("GraphQL static without buildCommand errors = %v", out["errors"])
	}
	// GraphQL: native without startCommand keeps resolveBuildStrategy's refusal.
	out = graphqlDo(t, srv, id, `mutation { createService(name:"gql-nostart", type:"web_service", repo:"`+repo+`", runtime:"node", buildCommand:"npm ci") { name } }`)
	if errs, _ := json.Marshal(out["errors"]); !strings.Contains(string(errs), "native runtime node requires startCommand") {
		t.Fatalf("GraphQL native without startCommand = %s, want native runtime node requires startCommand", errs)
	}
	// GraphQL: invalid cron schedule keeps coded SCHEDULE_INVALID.
	out = graphqlDo(t, srv, id, `mutation { createService(name:"gql-cron", type:"cron_job", repo:"`+repo+`", runtime:"docker", schedule:"every day") { name } }`)
	if errs, _ := json.Marshal(out["errors"]); !strings.Contains(string(errs), "SCHEDULE_INVALID") || !strings.Contains(string(errs), "schedule must be a valid 5-field cron expression") {
		t.Fatalf("GraphQL bad cron schedule = %s, want SCHEDULE_INVALID", errs)
	}
}

func toString(v any) string {
	s, _ := v.(string)
	return s
}

// A tools/call whose arguments are a JSON value but no object (w37/083). On
// /mcp it is read as one with no arguments, as Render's tools read it: run
// in-process at render-mcp-server 7466ded, every tool answered "x", [1], 1,
// true and a JSON object written as a string as it answers {}. A tool that
// needs an argument refuses it as missing, in Render's words on a tool Render
// serves, and a read runs.
// A write tool that needs none still answers "invalid arguments", as every
// tool did before. /mcp/cloud-agents refuses it as Devin's MCP server does,
// -32602 before it looks the tool up (mcp.deepwiki.com, 2026-12-29).
func TestMCPArgumentsThatAreNoObject(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	endpoints := mcpServedEndpoints(srv)
	call := func(path, params string) string {
		return mcpAnswered(path, postMCP(t, endpoints[path].h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+params+`}`, nil))
	}
	toolError := func(text string) string {
		encoded, _ := json.Marshal(text)
		return `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":` + string(encoded) + `}],"isError":true}}`
	}
	const devin = `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"Invalid request parameters","data":""}}`
	ran := call("/mcp", `{"name":"list_workspaces","arguments":{}}`)
	if !strings.HasPrefix(ran, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"[`) || strings.Contains(ran, `"isError"`) {
		t.Fatalf("list_workspaces {} = %q, want the workspaces", ran)
	}
	answers := map[string]string{
		"list_workspaces": ran,
		"get_service":     toolError(`required argument "serviceId" not found`),
		"trigger_deploy":  toolError("required parameter not present: serviceId"),
		// A write only bex serves refuses it as missing in the go-sdk's words.
		"delete_service": toolError(`validating "arguments": validating root: required: missing properties: ["serviceId"]`),
		"no_such":        `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"tool 'no_such' not found: tool not found"}}`,
	}
	for _, tool := range []string{"leave_workspace", "remove_payment_method", "disconnect_slack_notifications", "update_billing_info"} {
		answers[tool] = toolError("invalid arguments")
	}
	for _, args := range []string{`"x"`, `""`, `"{\"serviceId\":\"srv-d4f1rst0000000000000\"}"`, `[1]`, `[]`, `[{"serviceId":"srv-d4f1rst0000000000000"}]`, `1`, `1.5`, `-0`, `true`, `false`} {
		for tool, want := range answers {
			for _, params := range []string{
				`{"name":"` + tool + `","arguments":` + args + `}`,
				// Keys in another case, and the last of two, as mcp-go reads them.
				`{"NAME":"` + tool + `","ARGUMENTS":` + args + `}`,
				`{"name":"` + tool + `","arguments":{},"arguments":` + args + `}`,
			} {
				if got := call("/mcp", params); got != want {
					t.Errorf("/mcp %s = %q, want %q", params, got, want)
				}
			}
		}
		for _, tool := range []string{"list_agent_sessions", "create_agent_session", "list_workspaces", "get_service", "no_such", ""} {
			params := `{"name":"` + tool + `","arguments":` + args + `}`
			if got := call(cloudAgentsMountPath, params); got != devin {
				t.Errorf("%s %s = %q, want Devin's %q", cloudAgentsMountPath, params, got, devin)
			}
		}
	}
	// null and {} are no arguments to Devin too, and the last of two wins.
	for _, params := range []string{`{"name":"list_workspaces","arguments":null}`, `{"name":"list_workspaces"}`, `{"name":"list_workspaces","arguments":"x","arguments":{}}`} {
		if got := call("/mcp", params); got != ran {
			t.Errorf("/mcp %s = %q, want what {} answers", params, got)
		}
		if got := call(cloudAgentsMountPath, params); !strings.HasPrefix(got, `{"jsonrpc":"2.0","id":1,"result":{"content":[`) {
			t.Errorf("%s %s = %q, want the tool's result", cloudAgentsMountPath, params, got)
		}
	}
	if got, want := call(cloudAgentsMountPath, `{"name":"get_service","arguments":{}}`), `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"Unknown tool: 'get_service'"}],"isError":true}}`; got != want {
		t.Errorf("%s get_service {} = %q, want Devin's unknown tool %q", cloudAgentsMountPath, got, want)
	}
	// An id the go-sdk cannot keep is answered as Devin's server writes it
	// back (w37/087), and one Devin's transport reads as no request's id is a
	// notification's: 202 and no body (w37/m1154).
	if got := mcpAnswered(cloudAgentsMountPath, postMCP(t, endpoints[cloudAgentsMountPath].h, `{"jsonrpc":"2.0","id":"<a>","method":"tools/call","params":{"name":"list_workspaces","arguments":"x"}}`, nil)); got != strings.Replace(devin, `"id":1`, `"id":"<a>"`, 1) {
		t.Errorf("%s with an id in markup = %q", cloudAgentsMountPath, got)
	}
	if rec := postMCP(t, endpoints[cloudAgentsMountPath].h, `{"jsonrpc":"2.0","id":{"b":1,"a":"<"},"method":"tools/call","params":{"name":"list_workspaces","arguments":"x"}}`, nil); rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Errorf("%s with an object id = %d %q, want Devin's 202", cloudAgentsMountPath, rec.Code, rec.Body.String())
	}
}

// The gates meet a call whose arguments are no object as they meet {}
// (w37/083): a caller with several workspaces is asked which one, and a token
// that may only read is refused a write, before a write tool that needs no
// argument would answer "invalid arguments".
func TestMCPArgumentsThatAreNoObjectMeetEveryGate(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	for _, tc := range []struct {
		name  string
		id    core.Identity
		tools []string
	}{
		{"several workspaces", core.Identity{Subject: "person", Method: "session", Human: true},
			[]string{"list_services", "trigger_deploy", "get_service", "leave_workspace", "remove_payment_method", "disconnect_slack_notifications", "update_notification_settings"}},
		{"read only", core.Identity{Subject: "solo", ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead},
			[]string{"leave_workspace", "disconnect_slack_notifications", "update_notification_settings", "trigger_deploy"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cs := mcpSessionIdentity(t, srv, tc.id)
			answer := func(tool string, args any) string {
				res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
				if err != nil {
					return "error: " + err.Error()
				}
				return fmt.Sprintf("isError=%t %s", res.IsError, mcpText(res))
			}
			for _, tool := range tc.tools {
				want := answer(tool, map[string]any{})
				if strings.Contains(want, "invalid arguments") || !strings.HasPrefix(want, "isError=true") {
					t.Fatalf("%s {} = %s, want a gate's refusal", tool, want)
				}
				for _, args := range []any{"x", []any{1}, 1, true} {
					if got := answer(tool, args); got != want {
						t.Errorf("%s %v = %s, want what {} answers: %s", tool, args, got, want)
					}
				}
			}
		})
	}
}
