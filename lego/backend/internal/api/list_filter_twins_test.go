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
	"slices"
	"testing"
)

// listTwin names the GraphQL field and the MCP tools that read the same Core
// list as one served Render list operation (w2/m1012). A surface a list does
// not have is recorded with the reason, as listQueryOmissions does for a
// parameter, so a list with no twin is a decision on record and not a gap.
type listTwin struct {
	// graphql is the Query field; mcp is every tool that lists it, Render's
	// own name first.
	graphql string
	mcp     []string
	// noGraphQL and noMCP say why a surface has no twin.
	noGraphQL, noMCP string
	// rest is the request path below /v1 with {id} placeholders filled from
	// restPath; gqlFixed and mcpFixed are the arguments the surface needs
	// besides the filter under test.
	rest string
	// restFixed are query parameters the list needs besides the filter under
	// test; a surface that declares one gets it too.
	restFixed map[string]string
	gqlFixed  map[string]any
	mcpFixed  map[string]any
	// op is the REST operation, which censusEnv.twin fills in.
	op string
}

const (
	noBSEnv      = "bex serves a build source's variables through get_build_source and the build-source env routes; Render's MCP and bex's GraphQL have no list tool for them"
	noOverrides  = "notification overrides are read through get_owner_notification_settings (one object); no list field or tool"
	noRouting    = "static routes and headers are a service's own sub-resource served by list_static_routes/list_static_headers; GraphQL reads them on the service"
	noAuditMCP   = "audit logs are not exposed as an MCP tool: Render's MCP has none and bex's agent surface does not read them"
	noLogStreams = "log streams are one settings object per workspace (logStreamSettings), not a list field"
)

// listTwins is every served Render list operation (servedListHandlers) with
// its twins. TestEveryServedListHasATwinEntry fails when a list is missing,
// when an entry names no real field or tool, and when a recorded absence
// disagrees with a surface that exists.
var listTwins = map[string]listTwin{
	"list-services":   {graphql: "services", mcp: []string{"list_services"}, rest: "services"},
	"list-blueprints": {graphql: "blueprints", mcp: []string{"list_blueprints"}, rest: "blueprints"},
	"list-blueprint-syncs": {graphql: "blueprintSyncs", mcp: []string{"list_blueprint_syncs"}, rest: "blueprints/blp-1/syncs",
		gqlFixed: map[string]any{"id": "blp-1"}, mcpFixed: map[string]any{"id": "blp-1"}},
	"list-build-sources":          {graphql: "buildSources", mcp: []string{"list_build_sources"}, rest: "build-sources"},
	"list-notification-overrides": {noGraphQL: noOverrides, noMCP: noOverrides, rest: "notification-settings/overrides"},
	"list-custom-domains": {graphql: "customDomains", mcp: []string{"list_custom_domains"}, rest: "services/web/custom-domains",
		gqlFixed: map[string]any{"id": "web"}, mcpFixed: map[string]any{"serviceId": "web"}},
	"list-routes":               {mcp: []string{"list_static_routes"}, noGraphQL: noRouting, rest: "services/web/routes", mcpFixed: map[string]any{"serviceId": "web"}},
	"list-headers":              {mcp: []string{"list_static_headers"}, noGraphQL: noRouting, rest: "services/web/headers", mcpFixed: map[string]any{"serviceId": "web"}},
	"list-disks":                {graphql: "disks", mcp: []string{"list_disks"}, rest: "disks"},
	"list-resource-log-streams": {noGraphQL: noLogStreams, noMCP: noLogStreams, rest: "logs/streams/resource"},
	"list-postgres":             {graphql: "databases", mcp: []string{"list_postgres_instances"}, rest: "postgres"},
	"list-key-value":            {graphql: "keyValues", mcp: []string{"list_key_value"}, rest: "key-value"},
	"list-redis":                {graphql: "keyValues", mcp: []string{"list_key_value"}, rest: "redis"},
	"list-env-groups":           {graphql: "envGroups", mcp: []string{"list_env_groups"}, rest: "env-groups"},
	"list-projects":             {graphql: "projects", mcp: []string{"list_projects"}, rest: "projects", restFixed: map[string]string{"ownerId": "tea-a"}},
	"list-environments":         {graphql: "environments", mcp: []string{"list_environments"}, rest: "environments", restFixed: map[string]string{"projectId": "prj-1"}},
	"list-deploys": {graphql: "deploys", mcp: []string{"list_deploys"}, rest: "services/web/deploys",
		gqlFixed: map[string]any{"serviceId": "web"}, mcpFixed: map[string]any{"serviceId": "web"}},
	"list-builds-in-build-source": {graphql: "builds", mcp: []string{"list_build_source_builds"}, rest: "build-sources/bds-1/builds",
		gqlFixed: map[string]any{"buildSourceId": "bds-1"}, mcpFixed: map[string]any{"buildSourceId": "bds-1"}},
	"list-job": {graphql: "jobs", mcp: []string{"list_jobs"}, rest: "services/web/jobs",
		gqlFixed: map[string]any{"serviceId": "web"}, mcpFixed: map[string]any{"serviceId": "web"}},
	"list-events": {graphql: "serviceEvents", mcp: []string{"list_events", "list_service_events"}, rest: "services/web/events",
		gqlFixed: map[string]any{"serviceId": "web"}, mcpFixed: map[string]any{"serviceId": "web"}},
	"list-owners":                  {graphql: "workspaces", mcp: []string{"list_workspaces"}, rest: "owners"},
	"list-owner-audit-logs":        {graphql: "auditLogs", noMCP: noAuditMCP, rest: "owners/tea-a/audit-logs", gqlFixed: map[string]any{"ownerId": "tea-a"}},
	"list-organization-audit-logs": {graphql: "organizationAuditLogs", noMCP: noAuditMCP, rest: "organizations/org-1/audit-logs", gqlFixed: map[string]any{"organizationId": "org-1"}},
	"list-registry-credentials":    {graphql: "registryCredentials", mcp: []string{"list_registry_credentials"}, rest: "registrycredentials"},
	"get-env-vars-for-service": {graphql: "envVars", mcp: []string{"list_env_vars"}, rest: "services/web/env-vars",
		gqlFixed: map[string]any{"serviceId": "web"}, mcpFixed: map[string]any{"serviceId": "web"}},
	"list-secret-files-for-service": {graphql: "secretFiles", mcp: []string{"list_secret_files"}, rest: "services/web/secret-files",
		gqlFixed: map[string]any{"serviceId": "web"}, mcpFixed: map[string]any{"serviceId": "web"}},
	"get-env-vars-for-build-source":      {noGraphQL: noBSEnv, noMCP: noBSEnv, rest: "build-sources/bds-1/env-vars"},
	"list-secret-files-for-build-source": {noGraphQL: noBSEnv, noMCP: noBSEnv, rest: "build-sources/bds-1/secret-files"},
	"list-logs":                          {graphql: "logs", mcp: []string{"list_logs"}, rest: "logs", restFixed: map[string]string{"ownerId": "tea-a", "resource": "web"}},
	"list-logs-values": {graphql: "logLabelValues", mcp: []string{"list_log_label_values"}, rest: "logs/values", restFixed: map[string]string{"ownerId": "tea-a", "resource": "web", "label": "level"},
		gqlFixed: map[string]any{"label": "level"}, mcpFixed: map[string]any{"label": "level"}},
	"list-webhooks": {graphql: "webhookEndpoints", mcp: []string{"list_webhook_endpoints"}, rest: "webhooks"},
	"list-webhook-events": {graphql: "webhookDeliveries", mcp: []string{"list_webhook_deliveries"}, rest: "webhooks/whk-1/events",
		gqlFixed: map[string]any{"endpointId": "whk-1"}, mcpFixed: map[string]any{"id": "whk-1"}},
	"list-sandboxes": {graphql: "sandboxes", mcp: []string{"list_sandboxes"}, rest: "sandboxes", restFixed: map[string]string{"ownerId": "tea-a"}},
	"list-sandbox-executions": {graphql: "sandboxExecutions", mcp: []string{"list_sandbox_executions"}, rest: "sandboxes/sbx-1/execs",
		gqlFixed: map[string]any{"id": "sbx-1"}, mcpFixed: map[string]any{"id": "sbx-1"}},
	"list-sandbox-groups": {graphql: "sandboxGroups", mcp: []string{"list_sandbox_groups"}, rest: "sandbox-groups", restFixed: map[string]string{"ownerId": "tea-a"}},
	"list-sandbox-builds": {graphql: "sandboxImages", mcp: []string{"list_sandbox_images"}, rest: "sandbox-groups/sbg-1/builds",
		gqlFixed: map[string]any{"sandboxGroupId": "sbg-1"}, mcpFixed: map[string]any{"sandboxGroupId": "sbg-1"}},
	"list-sandbox-snapshots": {graphql: "sandboxSnapshots", mcp: []string{"list_sandbox_snapshots"}, rest: "sandbox-groups/sbg-1/snapshots", restFixed: map[string]string{"ownerId": "tea-a"},
		gqlFixed: map[string]any{"sandboxGroupId": "sbg-1"}, mcpFixed: map[string]any{"sandboxGroupId": "sbg-1"}},
}

// TestEveryServedListHasATwinEntry is w2/m1012 t001: the census compares
// surfaces only for lists it knows the twins of, so a served list without an
// entry, an entry naming a field or tool that does not exist, and an absence
// recorded for a surface that has one each fail here.
func TestEveryServedListHasATwinEntry(t *testing.T) {
	for op := range servedListHandlers {
		if _, ok := listTwins[op]; !ok {
			t.Errorf("served list %s has no entry in listTwins", op)
		}
	}
	schema, err := fullyWiredServer().newSchema()
	if err != nil {
		t.Fatal(err)
	}
	fields := schema.QueryType().Fields()
	var tools []string
	for _, bt := range enumerateBexTools(t) {
		tools = append(tools, bt.Name)
	}
	for op, tw := range listTwins {
		if _, ok := servedListHandlers[op]; !ok {
			t.Errorf("listTwins entry %s is not a served list", op)
		}
		if tw.rest == "" {
			t.Errorf("%s: no REST path", op)
		}
		if (tw.graphql == "") == (tw.noGraphQL == "") {
			t.Errorf("%s: name a GraphQL field or say why there is none, not both or neither", op)
		}
		if (len(tw.mcp) == 0) == (tw.noMCP == "") {
			t.Errorf("%s: name an MCP tool or say why there is none, not both or neither", op)
		}
		if tw.graphql != "" {
			if _, ok := fields[tw.graphql]; !ok {
				t.Errorf("%s: GraphQL field %q does not exist", op, tw.graphql)
			}
		}
		for _, tool := range tw.mcp {
			if !slices.Contains(tools, tool) {
				t.Errorf("%s: MCP tool %q does not exist", op, tool)
			}
		}
	}
}
