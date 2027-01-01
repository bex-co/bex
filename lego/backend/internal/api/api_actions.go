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
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// apiAction is one row of apiActions: something a caller can do, what it
// requires of an OAuth token and of an API key, and the operations it is
// called by. An operation id is a stable name:
//
//	REST <ServeMux pattern>     e.g. "REST GET /v1/services/{id}"
//	GQL Query.<field> / GQL Mutation.<field>
//	MCP <tool name>
type apiAction struct {
	// class is what a delegated OAuth token's scopes must reach: core.OpClassRead,
	// OpClassWrite, OpClassSensitive (a secret's value or a customer's data) or
	// OpClassMint (what no app a person connected over OAuth may do: issue a durable
	// credential or membership, open a shell; ADR012 § 7).
	class string
	// writeScope marks a read whose verb asks for a role relation that also gates
	// writes (core.RelCanOperate, RelCanCreate, RelCanManage and the like): a token
	// needs bex.write for it beside bex.read (the user's decision of 2026-12-28,
	// w36/050). TestReadsBehindAWriteRelationSaySo holds it to what the verbs ask.
	writeScope bool
	// key is every catalog action a scoped API key must hold, in the order a
	// refusal names them, or one marker: core.KeyAnyGrant or core.KeyNoGrant.
	key []core.KeyAction
	// orKey is each other set of actions that is enough without key.
	orKey [][]core.KeyAction
	// buildSourceKey is what replaces key when the target is a build source: the
	// row's /v1/build-sources routes, and its GraphQL and MCP operations given a
	// bds-… serviceId.
	buildSourceKey []core.KeyAction
	// keyWithAll marks a core.KeyNoGrant action a key with All can use, so a
	// scoped key refused it is told to create one (w34-routine/555). Any other
	// KeyNoGrant action refuses every key or has nothing to give one: the mint
	// gate (core.Base.AuthorizeMintClass), a browser session (Git and Slack
	// connect, account deletion, the router's keys), a signed-in person (the
	// account, SSH keys, push devices and the push inbox), or a membership no key
	// holds (organizations, whose list is always empty for a key, and leaving a
	// workspace). Check what a key with All reads before setting it.
	keyWithAll bool
	// organizationKey marks what an organization's audit-log key may call (w1/m657,
	// ADR115 D11): "read-only access to audit logs for your organization and all of
	// its workspaces". That key's grant covers no catalog action, so it is refused
	// everything else, a new operation included; the two verbs decide by its org
	// (core.Base.AuthorizeOrganizationAuditLog, AuthorizeWorkspaceAuditLog).
	organizationKey bool
	// ops is every operation that does this, REST first, then GraphQL, then MCP.
	ops []string
	// differs is set when another surface's form of the same action requires
	// something else. TestActionFormsThatDifferSayWhy finds such pairs.
	differs difference
}

// difference is why a row does not require what the row of from does.
type difference struct{ from, why string }

// blueprintApplyKey is the write of every resource kind a Blueprint can create
// or change, less build sources (see the Blueprints section).
var blueprintApplyKey = []core.KeyAction{
	core.KeyBlueprintsManage, core.KeyServicesManage, core.KeyServicesEnvSet, core.KeyPostgresManage,
	core.KeyKeyValueManage, core.KeyEnvGroupsManage, core.KeyEnvGroupsValuesSet, core.KeyProjectsManage,
}

// apiActions is what every operation requires, on REST, GraphQL and MCP, and
// the only place it is written. An operation no row lists fails
// TestEveryOperationHasAnAction and, at runtime, closed (actionOf). To add one,
// add it to its action's row, or write a new row and choose its class and key.
// A row that lets an issued token or key reach more fails TestTokenReach: that
// is the user's decision.
//
// How class is chosen: what changes state is a write whatever its HTTP method or
// name says, a secret's value and anything that hands it over are sensitive, and
// what outlives the caller's consent is mint (ADR012 § 7).
//
// How key is chosen (docs/ADR024-members.md § An API key carries a chosen set of
// permissions):
//
//   - the action Render's table names for the endpoint (GET /v1/services is
//     "View services and their configuration");
//   - an operation that reveals a secret's value needs the secret's own view, not
//     the resource's, and so does a write that reveals one;
//   - an operation whose verb is Admin-only needs an action only an Admin can
//     grant, since a key's relation checks run on its creator's role
//     (key_permission_admin_test.go), and a preview needs what the write it
//     previews needs;
//   - an operation that changes two areas needs both;
//   - a bex surface Render's table does not list takes the action of the area
//     Render's docs place it in (custom domains and disks are a service's
//     configuration, registry credentials and plan settings the workspace's), or
//     one of bex's own areas (Cloud agents, Git);
//   - a read Render's table lists under two areas takes either: key and orKey;
//   - core.KeyAnyGrant: any key may call it, since it names the caller, its
//     workspace or the platform's catalogs;
//   - core.KeyNoGrant: no catalog permission covers it (API, SSH and deploy-hook
//     credentials, invites, the browser's connect flows, the account,
//     organizations, push devices), so only a key with All reaches it, and then
//     only past its own gates.
//
// A need that depends on the arguments is not in the table. The row says what
// every call needs, and a comment names the service method that asks for the rest.
//
// A field that names a person by email inside an operation that reads something
// else answers null, not a refusal, for a key without core.KeyWorkspaceMembers, the
// permission that lists the workspace's people (w1/m756).
var apiActions = []apiAction{

	// --- Services ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{
		"REST GET /v1/cron-jobs/{id}/runs", "REST GET /v1/services/{id}/runs", "GQL Query.cronJobRuns", "MCP list_cron_job_runs",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesJobs}, ops: []string{
		"REST POST /v1/cron-jobs/{id}/runs", "REST POST /v1/services/{id}/runs", "GQL Mutation.runCronJob", "MCP run_cron_job",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesJobs}, ops: []string{
		"REST DELETE /v1/cron-jobs/{id}/runs", "REST POST /v1/cron-jobs/{id}/runs/{runId}/cancel", "REST DELETE /v1/services/{id}/runs",
		"REST POST /v1/services/{id}/runs/{runId}/cancel",
		"GQL Mutation.cancelCronJobRun",
		"MCP cancel_cron_job_run",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{
		"REST GET /v1/cron-jobs/{id}/runs/{runId}", "REST GET /v1/services/{id}/runs/{runId}", "GQL Query.cronJobRun", "MCP get_cron_job_run",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/disks", "GQL Query.disks", "MCP list_disks"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST POST /v1/disks", "GQL Mutation.addDisk", "MCP add_disk"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/disks/{diskId}", "GQL Query.disk", "MCP get_disk"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST PATCH /v1/disks/{diskId}", "GQL Mutation.updateDisk", "MCP update_disk"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST DELETE /v1/disks/{diskId}", "GQL Mutation.deleteDisk", "GQL Mutation.removeDisk", "MCP delete_disk"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{
		"REST GET /v1/disks/{diskId}/snapshots", "GQL Query.diskSnapshotHealth", "GQL Query.diskSnapshots", "MCP list_disk_snapshots",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST POST /v1/disks/{diskId}/snapshots/restore", "GQL Mutation.restoreDiskSnapshot", "MCP restore_disk_snapshot",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{
		"REST GET /v1/notification-settings/overrides", "REST GET /v1/services", "GQL Query.services", "MCP list_services",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{
		"REST GET /v1/notification-settings/overrides/services/{id}", "REST GET /v1/services/{id}", "GQL Query.server", "GQL Query.service", "MCP get_service",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST PATCH /v1/notification-settings/overrides/services/{id}", "REST PATCH /v1/services/{id}",
		"GQL Mutation.setAutoDeploy", "GQL Mutation.setAutoDeployTrigger", "GQL Mutation.setBranch", "GQL Mutation.setBuildCommand",
		"GQL Mutation.setBuildFilter", "GQL Mutation.setCacheProfile", "GQL Mutation.setDisplayName", "GQL Mutation.setDockerContext",
		"GQL Mutation.setDockerfilePath", "GQL Mutation.setHealthCheckPath", "GQL Mutation.setImage",
		"GQL Mutation.setMaintenanceMode", "GQL Mutation.setMaxShutdownDelay", "GQL Mutation.setNotificationsToSend", "GQL Mutation.setNotifyOnFail",
		"GQL Mutation.setPort", "GQL Mutation.setPreDeployCommand", "GQL Mutation.setPreviewNotificationsEnabled", "GQL Mutation.setPublishPath",
		"GQL Mutation.setRegistryCredential", "GQL Mutation.setRepo", "GQL Mutation.setRootDir", "GQL Mutation.setRuntime",
		"GQL Mutation.setServiceIpAllowList", "GQL Mutation.setStartCommand", "GQL Mutation.setSubdomainPolicy", "GQL Mutation.updateCronJob",
		"GQL Mutation.updateServicePlan",
		"MCP update_service",
	}, differs: difference{from: "GQL Mutation.linkBuildSource", why: "linking a build source is one field of this patch; apps.Service.requireLinkKeyGrants asks for buildsources.manage when a request sets it"}},
	// A create asks for its own area here, so a plain one works with a single-area
	// read_write key, and the service asks for the rest ahead of any lookup or write
	// (w34-routine/061, w36/m839). apps.Service.Create: core.KeyServicesEnvSet (envVars,
	// secretFiles), core.KeyBuildSourcesManage (buildSourceId), core.KeyEnvGroupsManage
	// and core.KeyEnvGroupsValues (envGroups, w34-routine/083) and core.KeyProjectsMove
	// (an explicit environmentId, not the database environment DeployPostgresAdminApp
	// inherits).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST POST /v1/services", "GQL Mutation.createService", "MCP create_cron_job", "MCP create_static_site", "MCP create_web_service",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST DELETE /v1/services/{id}", "GQL Mutation.deleteService", "MCP delete_service"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/autoscaling", "GQL Query.autoscalingConfig", "MCP get_autoscaling"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST PUT /v1/services/{id}/autoscaling", "GQL Mutation.setAutoscaling"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST DELETE /v1/services/{id}/autoscaling", "GQL Mutation.disableAutoscaling", "MCP disable_autoscaling",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST POST /v1/services/{id}/cache/purge", "GQL Mutation.purgeServiceCache"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{
		"REST GET /v1/services/{id}/custom-domains", "GQL Query.customDomainCountsByService", "GQL Query.customDomains", "MCP list_custom_domains",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST POST /v1/services/{id}/custom-domains", "GQL Mutation.addCustomDomain", "MCP add_custom_domain",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/custom-domains/{name}", "GQL Query.customDomain", "MCP get_custom_domain"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST DELETE /v1/services/{id}/custom-domains/{name}", "GQL Mutation.deleteCustomDomain", "MCP delete_custom_domain",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST POST /v1/services/{id}/custom-domains/{name}/verify", "GQL Mutation.verifyCustomDomain", "MCP verify_custom_domain",
	}},
	// A shell reads every variable and secret file, so it needs services.env.view beside
	// services.jobs (w33/m974). Its ticket lasts 90 seconds and the shell it opens has no
	// time limit, so an app a person connected over OAuth mints none, as on Render: the
	// verbs take the export class (ADR012 § 7), and ask can_view_sensitive (a shell is
	// printenv), which holds bex's own clients to bex.sensitive beside bex.write.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyServicesJobs, core.KeyServicesEnv}, ops: []string{
		"REST POST /v1/services/{id}/ephemeral-shell", "REST POST /v1/services/{id}/shell-ticket", "GQL Mutation.createShellSession",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/headers", "MCP list_static_headers"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST POST /v1/services/{id}/headers", "REST PUT /v1/services/{id}/headers", "REST DELETE /v1/services/{id}/headers/{headerId}",
		"GQL Mutation.setStaticHeaders",
		"MCP update_static_headers",
	}},
	// An instance's deployId (ServiceInstance.deployId, w33/m1049) answers null, not a
	// refusal, for a key without View deploys, their status, and history
	// (core.KeyDeploysView) and for a member without can_view_activity (Billing); the rest
	// of the list is this row's (apps.Service.ListInstanceDeploys).
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/instances", "GQL Query.serviceInstances"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/jobs", "GQL Query.jobs", "MCP list_jobs"}},
	// A job's command runs with the service's variables and secret files, so a person's
	// token needs bex.sensitive. A key needs services.jobs alone, as Render's table says (ADR118).
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyServicesJobs}, ops: []string{"REST POST /v1/services/{id}/jobs", "GQL Mutation.createJob", "MCP create_job"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/jobs/{jobId}", "GQL Query.job", "MCP get_job"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesJobs}, ops: []string{"REST POST /v1/services/{id}/jobs/{jobId}/cancel", "GQL Mutation.cancelJob", "MCP cancel_job"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/outbound-ips", "MCP get_service_outbound_ips"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST POST /v1/services/{id}/restart", "GQL Mutation.restartServer", "MCP restart_service"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST POST /v1/services/{id}/resume", "GQL Mutation.resumeService", "MCP resume_service"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"REST GET /v1/services/{id}/routes", "MCP list_static_routes"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{
		"REST POST /v1/services/{id}/routes", "REST PUT /v1/services/{id}/routes", "REST PATCH /v1/services/{id}/routes/{routeId}",
		"REST DELETE /v1/services/{id}/routes/{routeId}",
		"GQL Mutation.setStaticRoutes",
		"MCP update_static_routes",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST POST /v1/services/{id}/scale", "GQL Mutation.scaleService", "MCP scale_service"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesManage}, ops: []string{"REST POST /v1/services/{id}/suspend", "GQL Mutation.suspendService", "MCP suspend_service"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"GQL Query.defaultDataCenter"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"GQL Query.instanceTypes"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"GQL Query.owner"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"GQL Query.serverActions"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyServicesView}, ops: []string{"GQL Query.serviceNameAvailable"}},

	// --- Environment variables and secret files ---

	// Each row's own key actions are for a service, and buildSourceKey's for a build
	// source: REST names one by its /v1/build-sources route, GraphQL and MCP by a bds-…
	// serviceId (w36/m835, w34-routine/051). A build source's writes are staged on every
	// surface, so none needs deploys.run.

	// envVars and secretFiles return envelopes the dispatch gate does not also charge for
	// a nested secret (graphqlKeyGrantChecksFrom).
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyServicesEnv}, buildSourceKey: []core.KeyAction{core.KeyBuildSourcesEnv}, ops: []string{
		"REST GET /v1/services/{id}/env-vars", "REST GET /v1/services/{id}/env-vars/{key}", "REST GET /v1/services/{id}/secret-files",
		"REST GET /v1/services/{id}/secret-files/{name}", "REST GET /v1/build-sources/{buildSourceId}/env-vars",
		"REST GET /v1/build-sources/{buildSourceId}/env-vars/{envVarKey}", "REST GET /v1/build-sources/{buildSourceId}/secret-files",
		"REST GET /v1/build-sources/{buildSourceId}/secret-files/{envVarKey}",
		"GQL Query.envVars", "GQL Query.secretFiles",
		"MCP get_env_var", "MCP get_secret_file", "MCP list_env_vars", "MCP list_secret_files",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesEnvSet, core.KeyDeploysRun}, buildSourceKey: []core.KeyAction{core.KeyBuildSourcesEnvSet}, ops: []string{
		"REST PUT /v1/build-sources/{buildSourceId}/env-vars", "REST PUT /v1/build-sources/{buildSourceId}/env-vars/{envVarKey}",
		"REST DELETE /v1/build-sources/{buildSourceId}/env-vars/{envVarKey}", "REST PUT /v1/build-sources/{buildSourceId}/secret-files",
		"REST PUT /v1/build-sources/{buildSourceId}/secret-files/{envVarKey}",
		"REST DELETE /v1/build-sources/{buildSourceId}/secret-files/{envVarKey}",
		"GQL Mutation.deleteEnvVar", "GQL Mutation.deleteSecretFile", "GQL Mutation.setEnvVar", "GQL Mutation.setEnvVars", "GQL Mutation.setSecretFile",
		"MCP delete_env_var", "MCP delete_secret_file", "MCP set_env_var", "MCP set_secret_file", "MCP update_env_vars",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesEnvSet}, ops: []string{
		"REST PUT /v1/services/{id}/env-vars", "REST PUT /v1/services/{id}/env-vars/{key}", "REST DELETE /v1/services/{id}/env-vars/{key}",
		"REST PUT /v1/services/{id}/secret-files", "REST PUT /v1/services/{id}/secret-files/{name}",
		"REST DELETE /v1/services/{id}/secret-files/{name}",
	}, differs: difference{from: "GQL Mutation.setEnvVar", why: "REST saves without deploying, as Render's API does (secrets.WithStagedWrite); the GraphQL and MCP forms roll the service at once, so they need deploys.run too (w34-routine/078)"}},
	// A coherent patch, and update_environment_variables (which accepts deploy: false,
	// Render MCP #293), ask for the env-set action alone, so save_only and deploy: false
	// work with services_env alone. When the save deploys or rebuilds a service,
	// secrets.Service.PatchEnvironment asks for core.KeyDeploysRun before any write, and
	// deploys.Service.Rebuild asks again (w34-routine/078). A build source's rebuild asks
	// for core.KeyBuildSourcesBuild after the save (secrets.Service.buildAfterSave).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesEnvSet}, buildSourceKey: []core.KeyAction{core.KeyBuildSourcesEnvSet}, ops: []string{
		"REST PATCH /v1/services/{id}/environment", "REST PATCH /v1/build-sources/{buildSourceId}/environment",
		"GQL Mutation.patchServiceEnvironment",
		"MCP patch_service_environment",
	}},
	// Render's names-only read (w5/205) still reads the service's environment under
	// can_view_sensitive, as REST's env-vars list and GraphQL envVarKeys do.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyServicesEnv}, ops: []string{"MCP list_environment_variables"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyServicesEnvSet}, ops: []string{
		"MCP update_environment_variables",
	}, differs: difference{from: "MCP patch_service_environment", why: "Render's tool updates a service only: a build source's id is refused before the lookup (secrets.updateEnvVarsServiceID, w36/m835)"}},

	// --- Deploys ---

	// Mint, a GET included: it reveals or creates an unguessable trigger URL.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/services/{id}/deploy-hook", "GQL Query.deployHook", "MCP get_deploy_hook"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST POST /v1/services/{id}/deploy-hook/regenerate", "GQL Mutation.regenerateDeployHook", "MCP regenerate_deploy_hook",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyDeploysView}, ops: []string{"REST GET /v1/services/{id}/deploys", "GQL Query.deploys", "MCP list_deploys"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyDeploysRun}, ops: []string{"REST POST /v1/services/{id}/deploys", "GQL Mutation.triggerDeploy", "MCP trigger_deploy"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyDeploysView}, ops: []string{"REST GET /v1/services/{id}/deploys/{deployId}", "GQL Query.deploy", "MCP get_deploy"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyDeploysRun}, ops: []string{
		"REST POST /v1/services/{id}/deploys/{deployId}/cancel", "GQL Mutation.cancelDeploy", "MCP cancel_deploy",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyDeploysRollback}, ops: []string{"REST POST /v1/services/{id}/rollback", "GQL Mutation.rollbackService", "MCP rollback_deploy"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyDeploysView}, ops: []string{"GQL Query.deployActions"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyDeploysRollback}, ops: []string{"GQL Query.rollbackComparison"}},

	// --- Build sources ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBuildSourcesView}, ops: []string{"REST GET /v1/build-sources", "GQL Query.buildSources", "MCP list_build_sources"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBuildSourcesManage}, ops: []string{"REST POST /v1/build-sources", "GQL Mutation.createBuildSource", "MCP create_build_source"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBuildSourcesView}, ops: []string{"REST GET /v1/build-sources/{buildSourceId}", "GQL Query.buildSource", "MCP get_build_source"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBuildSourcesManage}, ops: []string{
		"REST PATCH /v1/build-sources/{buildSourceId}", "GQL Mutation.updateBuildSource", "MCP update_build_source",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBuildSourcesManage}, ops: []string{
		"REST DELETE /v1/build-sources/{buildSourceId}", "GQL Mutation.deleteBuildSource", "MCP delete_build_source",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBuildSourcesView}, ops: []string{
		"REST GET /v1/build-sources/{buildSourceId}/builds", "GQL Query.builds", "MCP list_build_source_builds",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBuildSourcesBuild}, ops: []string{
		"REST POST /v1/build-sources/{buildSourceId}/builds", "GQL Mutation.triggerBuild", "MCP trigger_build_source_build",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBuildSourcesView}, ops: []string{
		"REST GET /v1/build-sources/{buildSourceId}/builds/{buildId}", "GQL Query.build", "MCP get_build_source_build",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBuildSourcesManage, core.KeyServicesManage}, ops: []string{
		"REST POST /v1/build-sources/{buildSourceId}/services", "GQL Mutation.linkServicesToBuildSource",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBuildSourcesManage, core.KeyServicesManage}, ops: []string{"GQL Mutation.linkBuildSource", "MCP link_service_to_build_source"}},

	// --- Environment groups ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyEnvGroupsView}, ops: []string{"REST GET /v1/env-groups", "GQL Query.envGroups", "MCP list_env_groups"}},
	// Creating an empty group works with env_groups: read_write alone. When the request
	// sets envVars or secretFiles, links serviceIds or names an environmentId,
	// envgroups.Service.CreateEnvGroup asks for core.KeyEnvGroupsValuesSet,
	// core.KeyServicesManage and core.KeyProjectsMove ahead of the first lookup or write
	// (w34-routine/056).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsManage}, ops: []string{"REST POST /v1/env-groups", "GQL Mutation.createEnvGroup", "MCP create_env_group"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyEnvGroupsView}, ops: []string{"REST GET /v1/env-groups/{id}", "GQL Query.envGroup", "MCP get_env_group"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsManage}, ops: []string{"REST PATCH /v1/env-groups/{id}", "GQL Mutation.renameEnvGroup", "MCP rename_env_group"}},
	// Deleting an unlinked group works with env_groups: read_write alone. When services or
	// build sources link it, envgroups.Service.DeleteEnvGroup asks for
	// core.KeyServicesManage, core.KeyBuildSourcesManage and, when a linked service will
	// roll out, core.KeyDeploysRun inside WithEnvGroupContentLock, ahead of deleting the
	// row (w34-routine/080).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsManage}, ops: []string{"REST DELETE /v1/env-groups/{id}", "GQL Mutation.deleteEnvGroup", "MCP delete_env_group"}},
	// A clone always copies the source's secrets, and on REST returns them, so it is
	// sensitive and needs all three (w34-routine/056, w34-routine/210).
	// envgroups.Service.CloneEnvGroup asks for core.KeyProjectsMove too when environmentId
	// is set.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyEnvGroupsManage, core.KeyEnvGroupsValues, core.KeyEnvGroupsValuesSet}, ops: []string{
		"REST POST /v1/env-groups/{id}/clone", "GQL Mutation.cloneEnvGroup", "MCP clone_env_group",
	}},
	// save_only works with env_group_values alone. When the save deploys or rebuilds,
	// envgroups.Service.PatchEnvironment asks for core.KeyDeploysRun before any write. The
	// single-item writes and the replace-all below always roll linked services, so they
	// ask for it whenever the group has one (w34-routine/078).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsValuesSet}, ops: []string{
		"REST PATCH /v1/env-groups/{id}/contents", "GQL Mutation.patchEnvGroupEnvironment", "MCP patch_env_group_environment",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsValuesSet}, ops: []string{
		"REST PUT /v1/env-groups/{id}/env-vars", "GQL Mutation.setEnvGroupVars", "MCP update_env_group_vars",
	}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyEnvGroupsValues}, ops: []string{
		"REST GET /v1/env-groups/{id}/env-vars/{key}", "GQL Query.envGroupVar", "MCP get_env_group_var",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsValuesSet}, ops: []string{
		"REST PUT /v1/env-groups/{id}/env-vars/{key}", "GQL Mutation.setEnvGroupVar", "MCP set_env_group_var",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsValuesSet}, ops: []string{
		"REST DELETE /v1/env-groups/{id}/env-vars/{key}", "GQL Mutation.deleteEnvGroupVar", "MCP delete_env_group_var",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsMove}, ops: []string{"REST PATCH /v1/env-groups/{id}/environment", "GQL Mutation.moveEnvGroup", "MCP move_env_group"}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyEnvGroupsValues}, ops: []string{
		"REST GET /v1/env-groups/{id}/secret-files/{name}", "GQL Query.envGroupSecretFile", "MCP get_env_group_secret_file",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsValuesSet}, ops: []string{
		"REST PUT /v1/env-groups/{id}/secret-files/{name}", "GQL Mutation.setEnvGroupSecretFile", "MCP set_env_group_secret_file",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsValuesSet}, ops: []string{
		"REST DELETE /v1/env-groups/{id}/secret-files/{name}", "GQL Mutation.deleteEnvGroupSecretFile", "MCP delete_env_group_secret_file",
	}},
	// Linking materializes every value of the group in workloads the caller controls, so
	// it is sensitive and needs core.KeyEnvGroupsValues (w34-routine/083); unlinking never
	// does. None of the three asks for deploys.run, so NO_DEPLOY and targets that are
	// suspended or have Auto-Deploy off work without it: envgroups.Service.LinkService and
	// UnlinkService ask for core.KeyDeploysRun (and core.KeyBuildSourcesBuild for a build
	// source's BUILD_AND_DEPLOY) before they change the App CR or the links whenever the
	// deploy mode rolls or rebuilds.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyEnvGroupsManage, core.KeyEnvGroupsValues, core.KeyServicesManage}, buildSourceKey: []core.KeyAction{core.KeyBuildSourcesManage, core.KeyEnvGroupsManage, core.KeyEnvGroupsValues}, ops: []string{
		"REST POST /v1/env-groups/{id}/services/{serviceId}", "REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}",
		"GQL Mutation.linkEnvGroup",
		"MCP link_env_group",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyEnvGroupsManage, core.KeyServicesManage}, buildSourceKey: []core.KeyAction{core.KeyEnvGroupsManage, core.KeyBuildSourcesManage}, ops: []string{
		"REST DELETE /v1/env-groups/{id}/services/{serviceId}", "GQL Mutation.unlinkEnvGroup", "MCP unlink_env_group",
	}},
	// The build source's actions of unlink_env_group, in the order this route's refusal
	// names them.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBuildSourcesManage, core.KeyEnvGroupsManage}, ops: []string{
		"REST DELETE /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyEnvGroupsView}, ops: []string{"GQL Query.envGroupActions"}},

	// --- Postgres ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{"REST GET /v1/postgres", "GQL Query.databases", "MCP list_postgres_instances"}},
	// postgres.Service.CreatePostgres also asks for core.KeyProjectsMove when
	// environmentId is set (w34-routine/061).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"REST POST /v1/postgres", "GQL Mutation.createDatabase", "MCP create_postgres"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{"REST GET /v1/postgres/{id}", "GQL Query.database", "MCP get_postgres"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{
		"REST PATCH /v1/postgres/{id}",
		"GQL Mutation.renameDatabase", "GQL Mutation.setDatabasePublic", "GQL Mutation.setDatabaseReadReplicas",
		"GQL Mutation.updateDatabaseConnectionPool", "GQL Mutation.updateDatabaseDatadogAPIKey", "GQL Mutation.updateDatabaseDiskAutoscaling",
		"GQL Mutation.updateDatabaseDiskSize", "GQL Mutation.updateDatabaseHighAvailability", "GQL Mutation.updateDatabasePasswordEncryption",
		"GQL Mutation.updateDatabasePlan",
		"MCP update_postgres",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"REST DELETE /v1/postgres/{id}", "GQL Mutation.deleteDatabase"}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyPostgresCredentials}, ops: []string{"REST GET /v1/postgres/{id}/connection-info", "GQL Query.databaseConnectionInfo"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresCredentials}, ops: []string{
		"REST GET /v1/postgres/{id}/credentials", "GQL Query.databaseCredentials", "MCP list_postgres_credentials",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyPostgresCredentialsManage}, ops: []string{
		"REST POST /v1/postgres/{id}/credentials", "GQL Mutation.createDatabaseCredential", "MCP create_postgres_credential",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyPostgresCredentialsManage}, ops: []string{
		"REST DELETE /v1/postgres/{id}/credentials/{user}", "GQL Mutation.deleteDatabaseCredential", "MCP delete_postgres_credential",
	}},
	// An export's download URL hands over the database.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyPostgresExports}, ops: []string{"REST GET /v1/postgres/{id}/export", "GQL Query.databaseExports", "MCP list_postgres_exports"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresExportsCreate}, ops: []string{
		"REST POST /v1/postgres/{id}/export", "GQL Mutation.createDatabaseExport", "MCP create_postgres_export",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"REST POST /v1/postgres/{id}/failover", "GQL Mutation.failoverDatabase", "MCP failover_postgres"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{
		"REST GET /v1/postgres/{id}/ip-allow-list", "GQL Query.databaseIpAllowList", "MCP get_postgres_ip_allow_list",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"REST PUT /v1/postgres/{id}/ip-allow-list", "GQL Mutation.setDatabaseIpAllowList"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringLogs}, ops: []string{"REST GET /v1/postgres/{id}/logs", "GQL Query.databaseLogs", "MCP get_postgres_logs"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{
		"REST GET /v1/postgres/{id}/observed-parameters", "REST GET /v1/postgres/{id}/parameter-overrides",
		"GQL Query.databaseParameterOverrides",
		"MCP list_postgres_parameter_overrides",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{
		"REST GET /v1/postgres/{id}/parameter-overrides/available", "REST GET /v1/postgres/{id}/parameters",
		"GQL Query.databaseParameterSpec",
		"MCP list_postgres_parameters",
	}},
	// Live query text can carry the customer's data.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyPostgresCredentials}, ops: []string{
		"REST GET /v1/postgres/{id}/processes", "REST GET /v1/postgres/{id}/query/processes", "GQL Query.databaseProcesses", "MCP list_postgres_processes",
	}},
	// The console query runs arbitrary SQL, so all three forms are sensitive and need the
	// credentials view (w6/m732).
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyPostgresCredentials}, ops: []string{
		"REST POST /v1/postgres/{id}/query", "GQL Mutation.executeDatabaseQuery", "MCP query_render_postgres",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{
		"REST GET /v1/postgres/{id}/query/sizes", "REST GET /v1/postgres/{id}/sizes", "GQL Query.databaseSizes", "MCP get_postgres_sizes",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{
		"REST GET /v1/postgres/{id}/query/table-scans", "REST GET /v1/postgres/{id}/table-scans", "GQL Query.databaseTableScans", "MCP list_postgres_table_scans",
	}},
	// So can the text of a top query.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyPostgresCredentials}, ops: []string{
		"REST GET /v1/postgres/{id}/query/top-queries", "REST GET /v1/postgres/{id}/top-queries", "GQL Query.databaseTopQueries", "MCP list_postgres_top_queries",
	}},
	// postgres.Service.Recover also asks for core.KeyProjectsMove when environmentId is
	// set (w34-routine/061).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{
		"REST POST /v1/postgres/{id}/recover", "REST POST /v1/postgres/{id}/recovery", "GQL Mutation.recoverDatabase", "MCP recover_postgres",
	}},
	// Recovery info is a pure read; the bex-native POST alias, which has no body, reads as
	// its GET, GraphQL and MCP twins do.
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{
		"REST GET /v1/postgres/{id}/recovery", "REST POST /v1/postgres/{id}/recovery-info", "GQL Query.databaseRecoveryInfo", "MCP get_postgres_recovery_info",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"REST POST /v1/postgres/{id}/restart", "GQL Mutation.restartDatabase", "MCP restart_postgres"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"REST POST /v1/postgres/{id}/resume", "GQL Mutation.resumeDatabase", "MCP resume_postgres"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"REST POST /v1/postgres/{id}/suspend", "GQL Mutation.suspendDatabase", "MCP suspend_postgres"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresCredentials}, ops: []string{"REST GET /v1/postgres/{id}/users", "GQL Query.databaseUsers", "MCP list_postgres_users"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyPostgresCredentialsManage, core.KeyPostgresCredentials}, ops: []string{
		"REST POST /v1/postgres/{id}/users", "GQL Mutation.createDatabaseUser", "MCP create_postgres_user",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyPostgresCredentialsManage}, ops: []string{
		"REST DELETE /v1/postgres/{id}/users/{user}", "GQL Mutation.deleteDatabaseUser", "MCP delete_postgres_user",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"GQL Mutation.acknowledgeDatabaseUpgrade"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{"GQL Query.databaseActions"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringEvents}, ops: []string{"GQL Query.databaseEvents"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView}, ops: []string{"GQL Query.databaseExtensions"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"GQL Query.databaseInstanceTypes"}},
	// Deploying a database's admin app hands the new service the database's credential
	// (w4/m551): sensitive here, and the create inside it is can_create at the verb.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyServicesManage, core.KeyServicesEnvSet, core.KeyPostgresCredentials}, ops: []string{"GQL Mutation.deployPostgresAdminApp"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyPostgresView, core.KeyServicesView}, ops: []string{"GQL Query.postgresAdminApps"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyPostgresManage}, ops: []string{"GQL Mutation.updateDatabaseVersion", "GQL Mutation.upgradeDatabase"}},

	// --- Key Value ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyKeyValueView}, ops: []string{"REST GET /v1/key-value", "REST GET /v1/redis", "GQL Query.keyValues", "MCP list_key_value"}},
	// keyvalue.Service.CreateKeyValue also asks for core.KeyProjectsMove when
	// environmentId is set (w34-routine/061).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyKeyValueManage}, ops: []string{
		"REST POST /v1/key-value", "REST POST /v1/redis", "GQL Mutation.createKeyValue", "MCP create_key_value",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyKeyValueView}, ops: []string{"REST GET /v1/key-value/{id}", "REST GET /v1/redis/{id}", "GQL Query.keyValue", "MCP get_key_value"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyKeyValueManage}, ops: []string{
		"REST PATCH /v1/key-value/{id}", "REST PATCH /v1/redis/{id}",
		"GQL Mutation.renameKeyValue", "GQL Mutation.setKeyValueMaxmemoryPolicy", "GQL Mutation.setKeyValuePersistenceMode",
		"GQL Mutation.setKeyValuePublic", "GQL Mutation.updateKeyValuePlan",
		"MCP update_key_value",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyKeyValueManage}, ops: []string{"REST DELETE /v1/key-value/{id}", "REST DELETE /v1/redis/{id}", "GQL Mutation.deleteKeyValue"}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyKeyValueConnection}, ops: []string{
		"REST GET /v1/key-value/{id}/connection-info", "REST GET /v1/redis/{id}/connection-info", "GQL Query.keyValueConnectionInfo",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyKeyValueManage}, ops: []string{
		"REST POST /v1/key-value/{id}/internal-auth", "GQL Mutation.enableKeyValueInternalAuth", "MCP enable_keyvalue_internal_auth",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyKeyValueView}, ops: []string{"REST GET /v1/key-value/{id}/ip-allow-list", "GQL Query.keyValueIpAllowList"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyKeyValueManage}, ops: []string{"REST PUT /v1/key-value/{id}/ip-allow-list", "GQL Mutation.setKeyValueIpAllowList"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringLogs}, ops: []string{"REST GET /v1/key-value/{id}/logs", "GQL Query.keyValueLogs", "MCP get_key_value_logs"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyKeyValueManage}, ops: []string{
		"REST POST /v1/key-value/{id}/resume", "REST POST /v1/redis/{id}/resume", "GQL Mutation.resumeKeyValue", "MCP resume_keyvalue",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyKeyValueManage}, ops: []string{
		"REST POST /v1/key-value/{id}/suspend", "REST POST /v1/redis/{id}/suspend", "GQL Mutation.suspendKeyValue", "MCP suspend_keyvalue",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyKeyValueView}, ops: []string{"GQL Query.keyValueActions"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"GQL Query.keyValueInstanceTypes"}},

	// --- Object storage ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyObjectsView}, ops: []string{"REST GET /v1/object-storage/{ownerId}/access-keys", "GQL Query.objectAccessKeys"}},
	// An S3 access key is a durable credential (ADR112 D3, ADR012 § 7): creating and
	// revoking one are human-only, with the mint class.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/object-storage/{ownerId}/access-keys", "GQL Mutation.createObjectAccessKey"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST DELETE /v1/object-storage/{ownerId}/access-keys/{id}", "GQL Mutation.revokeObjectAccessKey"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyObjectsView}, ops: []string{
		"REST GET /v1/object-storage/{ownerId}/buckets/{bucket}", "REST GET /v1/object-storage/{ownerId}/buckets/{bucket}/public", "GQL Query.objectBucket",
	}},
	// Publishing a bucket serves its objects to anyone, and is Admin-only: a token needs
	// bex.sensitive, and a key needs objects.view and an Admin's action beside
	// objects.manage (w33/m975). The verb takes the export class on that branch alone, so
	// the class here stays the one unpublishing needs too (ADR012 § 7).
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyObjectsView, core.KeyObjectsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public", "GQL Mutation.setObjectBucketPublic",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyObjectsView}, ops: []string{"REST GET /v1/objects/{ownerId}/{region}"}},
	// A presigned URL for an object hands over customer bytes the way a dump URL does
	// (ADR112 D6); a plain read would let a bex.read-only human token read every object of
	// its workspace. Listing keys stays a read.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyObjectsView}, ops: []string{"REST GET /v1/objects/{ownerId}/{region}/{key...}"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyObjectsManage}, ops: []string{"REST PUT /v1/objects/{ownerId}/{region}/{key...}"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyObjectsManage}, ops: []string{"REST DELETE /v1/objects/{ownerId}/{region}/{key...}"}},

	// --- Projects and environments ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyProjectsView}, ops: []string{"REST GET /v1/environments", "GQL Query.environments", "MCP list_environments"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsManage}, ops: []string{"REST POST /v1/environments", "GQL Mutation.createEnvironment", "MCP create_environment"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyProjectsView}, ops: []string{"REST GET /v1/environments/{id}", "GQL Query.environment", "MCP get_environment"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsManage}, ops: []string{
		"REST PATCH /v1/environments/{id}", "GQL Mutation.renameEnvironment", "GQL Mutation.updateEnvironment", "MCP update_environment",
	}, differs: difference{from: "GQL Mutation.setEnvironmentServices", why: "update_environment also moves resources in and out; the one key level that grants projects.manage grants projects.move too (core.KeyPermissionCatalog)"}},
	// An empty delete, of an environment or a project, works with projects: read_write
	// alone. When the target holds services, Postgres databases, Key Value stores or
	// project-scoped build sources, projects.Service.deleteProject and
	// environments.Service.deleteEnvironment ask for core.KeyServicesManage,
	// core.KeyPostgresManage, core.KeyKeyValueManage and core.KeyBuildSourcesManage ahead
	// of the first write (w31/059).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsManage}, ops: []string{"REST DELETE /v1/environments/{id}", "GQL Mutation.deleteEnvironment", "MCP delete_environment"}},
	// An environment's ACL arms or disarms protected-environment Admin guards, network
	// isolation and inbound IP allow-lists (w31/276).
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyProjectsProtect}, ops: []string{"REST PATCH /v1/environments/{id}/acl", "GQL Mutation.setEnvironmentACL"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsMove}, ops: []string{
		"REST PUT /v1/environments/{id}/database-links", "REST PUT /v1/environments/{id}/env-group-links",
		"REST PUT /v1/environments/{id}/keyvalue-links", "REST PUT /v1/environments/{id}/service-links",
		"GQL Mutation.setEnvironmentDatabases", "GQL Mutation.setEnvironmentEnvGroups", "GQL Mutation.setEnvironmentKeyValues", "GQL Mutation.setEnvironmentServices",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsMove}, ops: []string{
		"REST POST /v1/environments/{id}/resources", "REST DELETE /v1/environments/{id}/resources", "GQL Mutation.moveEnvironmentResources",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyProjectsView}, ops: []string{"REST GET /v1/projects", "GQL Query.projects", "MCP list_projects"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsManage}, ops: []string{"REST POST /v1/projects", "GQL Mutation.createProject", "MCP create_project"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyProjectsView}, ops: []string{"REST GET /v1/projects/{id}", "GQL Query.project", "MCP get_project"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsManage}, ops: []string{
		"REST PATCH /v1/projects/{id}", "GQL Mutation.renameProject", "MCP update_project",
	}, differs: difference{from: "GQL Mutation.setProjectServices", why: "update_project also drops resources from the project; the one key level that grants projects.manage grants projects.move too (core.KeyPermissionCatalog)"}},
	// A project that holds resources asks for more, as deleteEnvironment above does.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsManage}, ops: []string{"REST DELETE /v1/projects/{id}", "GQL Mutation.deleteProject", "MCP delete_project"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsMove}, ops: []string{
		"REST PUT /v1/projects/{id}/database-links", "REST PUT /v1/projects/{id}/keyvalue-links", "REST PUT /v1/projects/{id}/service-links",
		"GQL Mutation.setProjectDatabases", "GQL Mutation.setProjectKeyValues", "GQL Mutation.setProjectServices",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsManage}, ops: []string{
		"GQL Mutation.createSavedSearch", "GQL Mutation.deleteSavedSearch", "GQL Mutation.duplicateSavedSearch", "GQL Mutation.updateSavedSearch",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyProjectsView}, ops: []string{"GQL Query.savedSearch", "GQL Query.savedSearches"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyProjectsView}, ops: []string{"GQL Query.workspaceEnvironments"}},

	// --- Blueprints ---

	// Applying a Blueprint needs the write of every resource kind it can create or change,
	// so POST /v1/blueprints, deploy, sync and approve ask for the eight grants outside
	// build sources, and keys that apply service-only Blueprints keep working. The service
	// asks for the rest before the first write: core.KeyBuildSourcesManage and, for
	// build-source env vars or secret files, core.KeyBuildSourcesEnvSet when a manifest
	// declares or links buildSources (requireBlueprintBuildSourceKeyGrants, w36/m837);
	// core.KeyEnvGroupsValues when it links env groups via fromGroup
	// (preflightBlueprintEnv, w34-routine/083); core.KeyPostgresCredentials or
	// core.KeyKeyValueConnection, with the datastore's can_view_sensitive and, in a
	// protected environment, the Admin role, when it wires a fromDatabase or Key Value
	// fromService reference to a datastore the Blueprint does not manage, or, in a
	// file the caller supplies, to one it manages from a service that does not read
	// it yet (requireReadableDatastoreRefs, w33/m976); core.KeyServicesEnv when it copies a
	// variable of an existing service (fromService.envVarKey,
	// requireReadableCopies, w4/m742). A push's auto-sync has no key and is held
	// to what its Blueprint manages or uses (apps.Service.requireStackReach).
	//
	// Planning changes no managed resource, so it never needs those eight
	// (w34-routine/052), but it reads from Git and compares with the workspace's live
	// state: core.KeyGitView here, and the *.view of each family inside
	// requireBlueprintValidationKeyGrants (w34-routine/066).

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBlueprintsView}, ops: []string{"REST GET /v1/blueprints", "GQL Query.blueprints", "MCP list_blueprints"}},
	{class: core.OpClassWrite, key: blueprintApplyKey, ops: []string{"REST POST /v1/blueprints", "GQL Mutation.createBlueprint"}},
	{class: core.OpClassWrite, key: blueprintApplyKey, ops: []string{
		"REST POST /v1/blueprints/deploy", "MCP deploy",
	}, differs: difference{from: "GQL Query.deploy", why: "they share only the name: the query reads one deploy, which is get_deploy here, and bex's deploy tool applies a Blueprint"}},
	// Blueprint preview and generate can include env values, so both are sensitive. A key
	// that exports a subset of resource families needs no grant for the others:
	// apps.Service.requireGenerateBlueprintKeyGrants asks for core.KeyServicesView and
	// core.KeyServicesEnv (serviceIds), core.KeyPostgresView, core.KeyKeyValueView and
	// core.KeyEnvGroupsView ahead of the lookups. For what the selected services link to,
	// GenerateBlueprint asks for core.KeyBuildSourcesView and core.KeyBuildSourcesEnv,
	// buildSourceProjectName for core.KeyProjectsView and resolveEnvGroupExport for
	// core.KeyEnvGroupsView, each before it reads one (w34-routine/064).
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyBlueprintsView, core.KeyServicesEnv}, ops: []string{
		"REST POST /v1/blueprints/generate", "GQL Query.generateBlueprint", "MCP generate_blueprint",
	}},
	// It reads the workspace's inventory after per-family *.view grants.
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyBlueprintsView, core.KeyServicesEnv, core.KeyGitView}, ops: []string{
		"REST POST /v1/blueprints/preview", "GQL Query.blueprintPreview", "MCP preview_blueprint",
	}},
	// Validation is a read-only dry run (can_view, readOnlyHint: true); REST uses POST for
	// the manifest body, and MCP a validate_ name (w34/012). A key that validates a subset
	// of resource families needs no grant for the others:
	// apps.Service.requireBlueprintValidationKeyGrants asks per family.
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBlueprintsView}, ops: []string{"REST POST /v1/blueprints/validate", "GQL Query.validateBlueprint", "MCP validate_bex_yml"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBlueprintsView}, ops: []string{"REST GET /v1/blueprints/{id}", "GQL Query.blueprint", "MCP get_blueprint"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBlueprintsManage}, ops: []string{
		"REST PATCH /v1/blueprints/{id}", "GQL Mutation.updateBlueprint", "MCP update_blueprint",
	}, differs: difference{from: "MCP plan_blueprint", why: "update_blueprint plans only when the branch or path changes, and apps.Service.updateLoadedBlueprint asks for git.view then, so a rename needs none"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBlueprintsManage}, ops: []string{
		"REST DELETE /v1/blueprints/{id}", "GQL Mutation.disconnectBlueprint", "MCP disconnect_blueprint",
	}},
	{class: core.OpClassWrite, key: blueprintApplyKey, ops: []string{"REST POST /v1/blueprints/{id}/approve", "GQL Mutation.approveBlueprint", "MCP approve_blueprint"}},
	{class: core.OpClassWrite, key: blueprintApplyKey, ops: []string{"REST POST /v1/blueprints/{id}/sync", "GQL Mutation.syncBlueprint", "MCP sync_blueprint"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBlueprintsView}, ops: []string{
		"REST GET /v1/blueprints/{id}/syncs", "REST GET /v1/blueprints/{id}/syncs/subscribe",
		"GQL Query.blueprintSync", "GQL Query.blueprintSyncs",
		"MCP list_blueprint_syncs",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBlueprintsManage, core.KeyGitView}, ops: []string{
		"REST POST /v1/blueprints/{id}/syncs", "GQL Mutation.planBlueprintSync", "MCP plan_blueprint",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBlueprintsView}, ops: []string{"GQL Query.blueprintNameExists"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyBlueprintsView}, ops: []string{"GQL Query.blueprintPlannedSync"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyBlueprintsManage, core.KeyGitView}, ops: []string{
		"GQL Mutation.createPlannedBlueprint", "MCP create_blueprint",
	}, differs: difference{from: "GQL Mutation.createBlueprint", why: "Render's create_blueprint tool only plans, as GraphQL's createPlannedBlueprint does; GraphQL's createBlueprint applies the plan (w34-routine/052)"}},

	// --- Logs, metrics and events ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringEvents}, ops: []string{"REST GET /v1/events/{eventId}", "GQL Query.serviceEvent", "MCP get_service_event"}},
	// A logs read of a sandbox group (w1/m757) also needs View execution history and
	// credential settings (core.KeySandboxesHistory): a sandbox's output is its command
	// history, so a key with only monitoring actions never reads it. One operation reads
	// services, datastores and sandbox groups alike, so the row cannot say it; the logs
	// service checks both actions before it resolves the group (logs.sandboxTarget and the
	// tail's watchdog), and the refusal reads the same for any group, real or not. The
	// same holds for the label values below.
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringLogs}, ops: []string{
		"REST GET /v1/logs", "REST GET /v1/logs/subscribe", "GQL Query.logRetention", "GQL Query.logs", "MCP list_logs",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringLogs}, ops: []string{"REST GET /v1/logs/values", "GQL Query.logLabelValues", "MCP list_log_label_values"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringMetrics}, ops: []string{
		"REST GET /v1/metrics/active-connections", "REST GET /v1/metrics/bandwidth", "REST GET /v1/metrics/bandwidth-sources",
		"REST GET /v1/metrics/cpu", "REST GET /v1/metrics/cpu-limit", "REST GET /v1/metrics/cpu-target", "REST GET /v1/metrics/db-connections",
		"REST GET /v1/metrics/disk", "REST GET /v1/metrics/disk-activity", "REST GET /v1/metrics/disk-capacity",
		"REST GET /v1/metrics/disk-operations", "REST GET /v1/metrics/disk-usage", "REST GET /v1/metrics/http-latency",
		"REST GET /v1/metrics/http-requests", "REST GET /v1/metrics/instance-count", "REST GET /v1/metrics/kv-connections",
		"REST GET /v1/metrics/kv-memory", "REST GET /v1/metrics/lock-delayed-queries", "REST GET /v1/metrics/lock-delayed-seconds",
		"REST GET /v1/metrics/memory", "REST GET /v1/metrics/memory-cache", "REST GET /v1/metrics/memory-limit", "REST GET /v1/metrics/memory-rss",
		"REST GET /v1/metrics/memory-target", "REST GET /v1/metrics/network-activity", "REST GET /v1/metrics/postgres-database-size",
		"REST GET /v1/metrics/postgres-load", "REST GET /v1/metrics/postgres-replication-slot-active",
		"REST GET /v1/metrics/postgres-replication-slot-lag", "REST GET /v1/metrics/postgres-replication-slot-retained-wal",
		"REST GET /v1/metrics/postgres-transaction-id-exhaustion", "REST GET /v1/metrics/postgres-transaction-id-exhaustion-limit",
		"REST GET /v1/metrics/replication-apply-lag", "REST GET /v1/metrics/replication-lag", "REST GET /v1/metrics/transaction-volume",
		"GQL Query.metrics", "GQL Query.metricsRetention",
		"MCP get_metrics",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringMetrics}, ops: []string{
		"REST GET /v1/metrics/filters/application", "REST GET /v1/metrics/filters/http", "REST GET /v1/metrics/filters/path",
		"GQL Query.metricsFilters", "GQL Query.metricsPathFilterSuggestions",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringEvents}, ops: []string{
		"REST GET /v1/services/{id}/events", "GQL Query.serviceEvents", "MCP list_events",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringMetrics}, ops: []string{"GQL Query.datastoreMetrics", "MCP get_datastore_metrics"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringMetrics}, ops: []string{"GQL Query.monthToDateBandwidth"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyMonitoringMetrics, core.KeyProjectsView}, ops: []string{"GQL Query.projectMetrics"}},

	// --- Log and metrics streams ---

	// Render's table lists "View log forwarding and metrics stream settings" at Monitoring
	// Read and "View log and metric stream settings" at Workspaces Read: either permission
	// reads the settings, and only Workspaces Read & write updates them (w2/m1063).
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceStreams}, orKey: [][]core.KeyAction{{core.KeyMonitoringStreams}}, ops: []string{
		"REST GET /v1/logs/streams/owner/{ownerId}", "REST GET /v1/logs/streams/resource", "REST GET /v1/logs/streams/resource/{resourceId}",
		"GQL Query.logStreamSettings", "GQL Query.ownerLogStreamEligability",
	}},
	// Where a workspace's logs and metrics are sent outlives a delegated client's consent
	// (ADR012 § 7, w33/m975): mint, behind the export gate at the verb.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceStreamsManage}, ops: []string{
		"REST PUT /v1/logs/streams/owner/{ownerId}", "REST PUT /v1/logs/streams/resource/{resourceId}", "GQL Mutation.updateLogStream",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceStreamsManage}, ops: []string{
		"REST DELETE /v1/logs/streams/owner/{ownerId}", "REST DELETE /v1/logs/streams/resource/{resourceId}", "GQL Mutation.deleteLogStreamSetting",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceStreams}, orKey: [][]core.KeyAction{{core.KeyMonitoringStreams}}, ops: []string{
		"REST GET /v1/metrics-stream/{ownerId}", "GQL Query.otelIntegrationForOwner",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceStreamsManage}, ops: []string{
		"REST PUT /v1/metrics-stream/{ownerId}", "GQL Mutation.createOtelIntegration", "GQL Mutation.updateOtelIntegration",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceStreamsManage}, ops: []string{"REST DELETE /v1/metrics-stream/{ownerId}", "GQL Mutation.deleteOtelIntegration"}},

	// --- Cloud agents ---

	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{"REST POST /v1/agent-attachments", "MCP upload_agent_attachment"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-attachments/{id}", "REST GET /v1/agent-attachments/{id}/content", "GQL Query.agentAttachment", "MCP get_agent_attachment",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST DELETE /v1/agent-attachments/{id}", "GQL Mutation.deleteAgentAttachment", "MCP delete_agent_attachment",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-automations", "GQL Query.agentAutomations", "MCP list_agent_automations"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-automations", "GQL Mutation.createAgentAutomation", "MCP create_agent_automation",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-automations/{id}", "GQL Query.agentAutomation", "MCP get_agent_automation"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST PATCH /v1/agent-automations/{id}", "GQL Mutation.updateAgentAutomation", "MCP update_agent_automation",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST DELETE /v1/agent-automations/{id}", "GQL Mutation.deleteAgentAutomation", "MCP delete_agent_automation",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-automations/{id}/pause", "GQL Mutation.pauseAgentAutomation", "MCP pause_agent_automation",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-automations/{id}/resume", "GQL Mutation.resumeAgentAutomation", "MCP resume_agent_automation",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-automations/{id}/run", "GQL Mutation.runAgentAutomation", "MCP run_agent_automation",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-automations/{id}/runs", "GQL Query.agentAutomationRuns", "MCP list_agent_automation_runs",
	}},
	// Admin-only (w34-routine/069).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST POST /v1/agent-automations/{id}/take-over", "GQL Mutation.takeOverAgentAutomation", "MCP take_over_agent_automation",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-environment", "GQL Query.agentEnvironment", "MCP get_agent_environment"}},
	// An Admin-only workspace setting covering network egress, model and agent
	// availability and monthly spend caps, so it needs what every other one does. When the
	// update sets or clears the workspace's own modelApiKey,
	// agentsessions.Service.UpdateEnvironment also asks for core.KeyAgentsSecretsSet ahead
	// of the audits, validation and writes (w34-routine/063).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST PATCH /v1/agent-environment", "GQL Mutation.updateAgentEnvironment", "MCP update_agent_environment",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-repo-environment-builds/{buildId}", "GQL Query.agentRepoEnvironmentBuild", "MCP get_agent_repo_environment_build",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-repo-environments", "GQL Query.agentRepoEnvironments", "MCP list_agent_repo_environments",
	}},
	// Writing a repository environment is Admin-only, so it needs an action only an Admin
	// can grant (w33/m974); so do its delete and build below.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST PUT /v1/agent-repo-environments/{owner}/{repo}", "GQL Mutation.setAgentRepoEnvironment", "MCP set_agent_repo_environment",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST DELETE /v1/agent-repo-environments/{owner}/{repo}", "GQL Mutation.deleteAgentRepoEnvironment", "MCP delete_agent_repo_environment",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-repo-environments/{owner}/{repo}/builds", "GQL Query.agentRepoEnvironmentBuilds", "MCP list_agent_repo_environment_builds",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST POST /v1/agent-repo-environments/{owner}/{repo}/builds", "GQL Mutation.buildAgentRepoEnvironment", "MCP build_agent_repo_environment",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-secrets", "GQL Query.agentSecrets", "MCP list_agent_secrets"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsSecretsSet}, ops: []string{"REST PUT /v1/agent-secrets/{name}", "GQL Mutation.setAgentSecret", "MCP set_agent_secret"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsSecretsSet}, ops: []string{
		"REST DELETE /v1/agent-secrets/{name}", "GQL Mutation.deleteAgentSecret", "MCP delete_agent_secret",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-sessions", "GQL Query.agentSessions", "MCP list_agent_sessions"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions", "GQL Mutation.createAgentSession", "MCP create_agent_session", "MCP spawn_agent_session",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-sessions/capabilities", "GQL Query.agentSessionCapabilities", "MCP get_agent_session_capabilities",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-sessions/{id}", "GQL Query.agentSession", "MCP get_agent_session"}},
	// An update of a session's security profile, as an Admin's take-over of an automation,
	// needs both, so neither an agents: read_write key nor a workspaces: read_write key can
	// make it alone. Creating a session, and creating or updating an automation, stay
	// ordinary Developer writes; setting an explicit githubCli binding, or managing another
	// member's automation, asks for core.KeyWorkspaceSettingsManage inside
	// agentsessions.Service (w34-routine/069).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST PATCH /v1/agent-sessions/{id}", "GQL Mutation.updateAgentSession", "MCP update_agent_session",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{"REST DELETE /v1/agent-sessions/{id}", "GQL Mutation.deleteAgentSession", "MCP delete_agent_session"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/archive", "GQL Mutation.archiveAgentSession", "MCP archive_agent_session",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/attach-ticket", "GQL Mutation.attachAgentSession", "MCP attach_agent_session",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-sessions/{id}/attachments", "GQL Query.agentSessionAttachments", "MCP list_agent_session_attachments",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/cancel", "GQL Mutation.cancelAgentSession", "MCP cancel_agent_session",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/interrupt", "GQL Mutation.interruptAgentSession", "MCP interrupt_agent_session",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-sessions/{id}/model-cost", "GQL Query.agentSessionModelCost", "MCP get_agent_session_model_cost",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-sessions/{id}/queued-messages", "MCP list_agent_session_queued_messages"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST PATCH /v1/agent-sessions/{id}/queued-messages/{messageId}", "GQL Mutation.editQueuedAgentSessionMessage", "MCP edit_agent_session_queued_message",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST DELETE /v1/agent-sessions/{id}/queued-messages/{messageId}", "GQL Mutation.deleteQueuedAgentSessionMessage", "MCP delete_agent_session_queued_message",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/queued-messages/{messageId}/move", "GQL Mutation.moveQueuedAgentSessionMessage", "MCP move_agent_session_queued_message",
	}},
	// A session's Terminal ticket (w10/m615) is a service's shell ticket into its sandbox,
	// with the same class. Its mint may start the sandbox, through Resume's own checks.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyAgentsManage, core.KeySandboxesExec}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/shell-ticket", "GQL Mutation.createAgentSessionShellSession",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/steer", "GQL Mutation.steerAgentSession", "MCP send_agent_session_message", "MCP steer_agent_session",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST PUT /v1/agent-sessions/{id}/tags", "GQL Mutation.setAgentSessionTags", "MCP set_agent_session_tags",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-sessions/{id}/tool-outputs/{toolCallId}", "GQL Query.agentSessionToolOutput", "MCP get_agent_session_tool_output",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-sessions/{id}/transcript", "GQL Query.agentSessionTranscript", "MCP get_agent_session_transcript",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-sessions/{id}/tree", "GQL Query.agentSessionTree", "MCP get_agent_session_tree"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{
		"REST POST /v1/agent-sessions/{id}/unarchive", "GQL Mutation.unarchiveAgentSession", "MCP unarchive_agent_session",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-skills", "GQL Query.agentSkills", "MCP list_agent_skills"}},
	// Writing an agent skill is Admin-only, so it needs an action only an Admin can grant
	// (w33/m974); so do its update and delete below.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST POST /v1/agent-skills", "GQL Mutation.createAgentSkill", "MCP create_agent_skill",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"REST GET /v1/agent-skills/{ref}", "GQL Query.agentSkill", "MCP get_agent_skill"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST PATCH /v1/agent-skills/{ref}", "GQL Mutation.updateAgentSkill", "MCP update_agent_skill",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST DELETE /v1/agent-skills/{ref}", "GQL Mutation.deleteAgentSkill", "MCP delete_agent_skill",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-skills/{ref}/versions", "GQL Query.agentSkillVersions", "MCP list_agent_skill_versions",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{
		"REST GET /v1/agent-skills/{ref}/versions/{version}", "GQL Query.agentSkillVersion", "MCP get_agent_skill_version",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAgentsManage}, ops: []string{"GQL Mutation.resumeAgentSession", "MCP resume_agent_session"}},
	// wait_ blocks on state but writes nothing (ADR094 D6).
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAgentsView}, ops: []string{"MCP wait_agent_sessions"}},

	// --- Sandboxes ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{"REST GET /v1/sandbox-groups", "GQL Query.sandboxGroups", "MCP list_sandbox_groups"}},
	// sandbox.Service.CreateGroup also asks for core.KeyProjectsMove when environmentId is
	// set (w34-routine/061).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesGroups}, ops: []string{"REST POST /v1/sandbox-groups", "GQL Mutation.createSandboxGroup", "MCP create_sandbox_group"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{"REST GET /v1/sandbox-groups/{sandboxGroupId}", "GQL Query.sandboxGroup", "MCP get_sandbox_group"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesGroups}, ops: []string{
		"REST PATCH /v1/sandbox-groups/{sandboxGroupId}", "GQL Mutation.updateSandboxGroup", "MCP update_sandbox_group",
	}},
	// Deleting an unprotected group with no credentials works with sandboxes: read_write
	// alone. When it holds credentials, sandbox.Service.DeleteGroup asks for
	// core.KeySandboxesCredentials and workspace Admin (core.RelCanManage) ahead of
	// MarkSandboxGroupDeleting, and again under the group's FOR UPDATE lock, as
	// delete_sandbox_group_credential does; in a protected environment it answers
	// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED (w34-routine/082).
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesGroups}, ops: []string{
		"REST DELETE /v1/sandbox-groups/{sandboxGroupId}", "GQL Mutation.deleteSandboxGroup", "MCP delete_sandbox_group",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{
		"REST GET /v1/sandbox-groups/{sandboxGroupId}/builds", "GQL Query.sandboxBuildSources", "GQL Query.sandboxImages", "MCP list_sandbox_images",
	}},
	// An app a person connected over OAuth imports no image, as on Render: the verb
	// takes the export class (ADR012 § 7). An API key needs what Render's does.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeySandboxesGroups}, ops: []string{
		"REST POST /v1/sandbox-groups/{sandboxGroupId}/builds", "GQL Mutation.importSandboxImage", "MCP import_sandbox_image",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{
		"REST GET /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId}", "GQL Query.sandboxImage", "MCP get_sandbox_image",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesGroups}, ops: []string{
		"REST DELETE /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId}", "GQL Mutation.deleteSandboxImage", "MCP delete_sandbox_image",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesHistory}, ops: []string{
		"REST GET /v1/sandbox-groups/{sandboxGroupId}/credentials", "GQL Query.sandboxGroupCredentials", "MCP list_sandbox_group_credentials",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesCredentials}, ops: []string{
		"REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials", "GQL Mutation.createSandboxGroupCredential", "MCP create_sandbox_group_credential",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesHistory}, ops: []string{
		"REST GET /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}", "GQL Query.sandboxGroupCredential", "MCP get_sandbox_group_credential",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesCredentials}, ops: []string{
		"REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}", "GQL Mutation.updateSandboxGroupCredential", "MCP update_sandbox_group_credential",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesCredentials}, ops: []string{
		"REST DELETE /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}", "GQL Mutation.deleteSandboxGroupCredential", "MCP delete_sandbox_group_credential",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesCredentials}, ops: []string{
		"REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/restore",
		"GQL Mutation.restoreSandboxGroupCredential",
		"MCP restore_sandbox_group_credential",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesHistory}, ops: []string{
		"REST GET /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/versions",
		"GQL Query.sandboxGroupCredentialVersions",
		"MCP list_sandbox_group_credential_versions",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesGroups}, ops: []string{
		"REST POST /v1/sandbox-groups/{sandboxGroupId}/set-default", "GQL Mutation.setDefaultSandboxGroup", "MCP set_default_sandbox_group",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{
		"REST GET /v1/sandbox-groups/{sandboxGroupId}/snapshots", "GQL Query.sandboxSnapshots", "GQL Query.sandboxSnapshotsForGroup", "MCP list_sandbox_snapshots",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{
		"REST GET /v1/sandbox-groups/{sandboxGroupId}/snapshots/{snapshotId}", "GQL Query.sandboxSnapshot", "MCP get_sandbox_snapshot",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesSnapshots}, ops: []string{
		"REST DELETE /v1/sandbox-groups/{sandboxGroupId}/snapshots/{snapshotId}", "GQL Mutation.deleteSandboxSnapshot", "MCP delete_sandbox_snapshot",
	}},
	// A sandbox's cost (Sandbox.cost, w1/m759) answers null, not a refusal, for a key
	// without View workspace settings, plan, and usage (core.KeyWorkspaceSettings, what
	// the usage read needs), for a member without can_view_billing and for an app a
	// person connected over OAuth; the rest of the read is this row's
	// (sandbox.Service.costFor).
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{
		"REST GET /v1/sandboxes", "REST GET /v1/sandboxes/{id}",
		"GQL Query.sandbox", "GQL Query.sandboxEvents", "GQL Query.sandboxGroupRuns", "GQL Query.sandboxes", "GQL Query.sandboxesForGroup",
		"MCP list_sandboxes",
	}},
	// A create that mounts a shared filesystem (REST sharedFilesystems, the only
	// surface that takes mounts) also asks Shared filesystems Read & write
	// (core.KeySharedFilesystemsCreate), as Render's create() does, "Only
	// required if you provide sharedFilesystems" (w2/142, ADR104 § Shared
	// filesystems): sandbox.Service.create asks it, since it depends on the body.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesManage}, ops: []string{"REST POST /v1/sandboxes", "GQL Mutation.createSandbox", "MCP spawn_sandbox"}},
	// Command execution, file transfer, stopping an execution and capturing a snapshot are
	// arbitrary code, file access and the root filesystem: sensitive, and not mint
	// (w33/m1061).
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeySandboxesExec}, ops: []string{
		"REST POST /v1/sandboxes/{id}/exec", "REST POST /v1/sandboxes/{id}/runs/{operation}/token", "MCP sandbox_exec",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesHistory}, ops: []string{
		"REST GET /v1/sandboxes/{id}/execs", "REST GET /v1/sandboxes/{id}/execs/{execId}",
		"GQL Query.sandboxExecution", "GQL Query.sandboxExecutions",
		"MCP list_sandbox_executions",
	}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeySandboxesExec}, ops: []string{
		"REST POST /v1/sandboxes/{id}/execs/{execId}/stop", "GQL Mutation.stopSandboxExecution", "MCP stop_sandbox_execution",
	}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeySandboxesFiles}, ops: []string{"REST POST /v1/sandboxes/{id}/files/{operation}/token"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySandboxesView}, ops: []string{
		"REST GET /v1/sandboxes/{id}/ports", "REST GET /v1/sandboxes/{id}/ports/{port}", "MCP list_sandbox_ports",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesManage}, ops: []string{
		"REST PUT /v1/sandboxes/{id}/ports/{port}", "GQL Mutation.exposeSandboxPort", "MCP expose_sandbox_port",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesManage}, ops: []string{
		"REST DELETE /v1/sandboxes/{id}/ports/{port}", "GQL Mutation.hideSandboxPort", "MCP hide_sandbox_port",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesManage}, ops: []string{"REST POST /v1/sandboxes/{id}/resume"}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeySandboxesSnapshots}, ops: []string{
		"REST POST /v1/sandboxes/{id}/snapshots", "GQL Mutation.createSandboxSnapshot", "MCP create_sandbox_snapshot",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesManage}, ops: []string{"REST POST /v1/sandboxes/{id}/suspend", "GQL Mutation.suspendSandbox", "MCP suspend_sandbox"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySandboxesManage}, ops: []string{"REST POST /v1/sandboxes/{id}/terminate", "GQL Mutation.terminateSandbox", "MCP stop_sandbox"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeySharedFilesystemsView}, ops: []string{"REST GET /v1/shared-filesystems"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySharedFilesystemsCreate}, ops: []string{"REST POST /v1/shared-filesystems"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeySharedFilesystemsDelete}, ops: []string{"REST DELETE /v1/shared-filesystems/{sharedFilesystemId}"}},
	// A shell runs commands in the sandbox, as its exec does (w8-routine/m991), and takes
	// the class of a service's shell ticket.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeySandboxesExec}, ops: []string{"GQL Mutation.createSandboxShellSession"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyProjectsMove}, ops: []string{"GQL Mutation.setSandboxGroupEnvironment", "MCP set_sandbox_group_environment"}},

	// --- Git ---

	// An OAuth connect's callback, here and for Slack, is a GET only because the provider
	// sends the browser back with one; it stores a connection, so it is a write.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/git/callback", "REST POST /v1/git/connect", "GQL Mutation.connectGit"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/git/claim", "GQL Mutation.claimGit"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/git/claim/selections/{id}", "GQL Query.gitClaimSelection"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/git/claim/selections/{id}", "GQL Mutation.selectGitClaim"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyGitManage}, ops: []string{
		"REST DELETE /v1/git/connections/{installationId}", "GQL Mutation.disconnectGit",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyGitView}, ops: []string{"REST GET /v1/git/connections", "GQL Query.gitConnections", "MCP list_git_connections"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyGitView}, ops: []string{"REST GET /v1/repos", "GQL Query.repos", "MCP list_repos"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyGitView}, ops: []string{"GQL Query.repoBranches", "GQL Query.repoBranchesNamed"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyGitView}, ops: []string{"GQL Query.repoRuntimeDetection"}},

	// --- Registry credentials ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceRegistry}, ops: []string{
		"REST GET /v1/registrycredentials", "GQL Query.registryCredentials", "MCP list_registry_credentials",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceRegistryManage}, ops: []string{
		"REST POST /v1/registrycredentials", "GQL Mutation.createRegistryCredential", "MCP create_registry_credential",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceRegistry}, ops: []string{
		"REST GET /v1/registrycredentials/{id}", "GQL Query.registryCredential", "MCP get_registry_credential",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceRegistryManage}, ops: []string{
		"REST PATCH /v1/registrycredentials/{id}", "GQL Mutation.updateRegistryCredential", "MCP update_registry_credential",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceRegistryManage}, ops: []string{
		"REST DELETE /v1/registrycredentials/{id}", "GQL Mutation.deleteRegistryCredential", "MCP delete_registry_credential",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceRegistry}, ops: []string{"GQL Query.isDeployableImage"}},
	// Replacing a workspace credential also reads or changes the services bound to it.
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyWorkspaceRegistryManage, core.KeyServicesView}, ops: []string{
		"GQL Query.servicesForRegistryCredential", "GQL Query.validateRegistryCredentialUpdate",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceRegistryManage, core.KeyServicesManage}, ops: []string{"GQL Mutation.updateRegistryCredentialOnServices"}},

	// --- Webhooks ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceWebhooks}, ops: []string{"REST GET /v1/webhooks", "GQL Query.webhookEndpoints", "MCP list_webhook_endpoints"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceWebhooksManage}, ops: []string{
		"REST POST /v1/webhooks", "GQL Mutation.createWebhookEndpoint", "MCP create_webhook_endpoint",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"REST GET /v1/webhooks/event-types", "GQL Query.webhookEventTypes"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceWebhooks}, ops: []string{"REST GET /v1/webhooks/{id}", "GQL Query.webhookEndpoint"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceWebhooksManage}, ops: []string{
		"REST PATCH /v1/webhooks/{id}", "GQL Mutation.setWebhookEndpointEnabled", "GQL Mutation.updateWebhookEndpoint", "MCP update_webhook_endpoint",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceWebhooksManage}, ops: []string{
		"REST DELETE /v1/webhooks/{id}", "GQL Mutation.deleteWebhookEndpoint", "MCP delete_webhook_endpoint",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceWebhooks}, ops: []string{
		"REST GET /v1/webhooks/{id}/events", "GQL Query.webhookDeliveries", "MCP list_webhook_deliveries",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceWebhooksManage}, ops: []string{
		"REST POST /v1/webhooks/{id}/events/{attemptId}/resend", "GQL Mutation.resendWebhookDelivery", "MCP resend_webhook_delivery",
	}},

	// --- Notifications ---

	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/notification-device-subscriptions", "GQL Query.notificationDeviceSubscriptions"}},
	// Which devices and browsers receive the caller's notifications outlives the token
	// that registered them (ADR012 § 7, w33/m975).
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/notification-device-subscriptions", "GQL Mutation.registerNotificationDeviceSubscription"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST DELETE /v1/notification-device-subscriptions", "GQL Mutation.revokeNotificationDeviceSubscriptions"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST DELETE /v1/notification-device-subscriptions/{deviceId}", "GQL Mutation.unregisterNotificationDeviceSubscription",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST DELETE /v1/notification-device-subscriptions/{deviceId}/sessions/{id}", "GQL Mutation.revokeNotificationDeviceSession",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceNotifications}, ops: []string{
		"REST GET /v1/notification-settings", "GQL Query.notificationSettings", "MCP get_notification_settings",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceNotificationsManage}, ops: []string{
		"REST PATCH /v1/notification-settings", "GQL Mutation.updateNotificationSettings", "MCP update_notification_settings",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceNotifications}, ops: []string{
		"REST GET /v1/notification-settings/owners/{ownerId}", "GQL Query.ownerNotificationSettings", "MCP get_owner_notification_settings",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceNotificationsManage}, ops: []string{
		"REST PATCH /v1/notification-settings/owners/{ownerId}", "GQL Mutation.updateOwnerNotificationSettings", "MCP update_owner_notification_settings",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST POST /v1/notification-settings/owners/{ownerId}/slack", "REST GET /v1/notification-settings/slack/callback", "GQL Mutation.slackAuth",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceNotificationsManage}, ops: []string{
		"REST DELETE /v1/notification-settings/owners/{ownerId}/slack", "GQL Mutation.removeSlackAuth", "MCP disconnect_slack_notifications",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/notification-settings/push", "GQL Query.pushNotificationSettings"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST PATCH /v1/notification-settings/push", "GQL Mutation.updatePushNotificationSettings"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, keyWithAll: true, ops: []string{
		"REST GET /v1/notification-settings/push/availability", "GQL Query.pushNotificationsAvailable", "GQL Query.webPushAvailable", "GQL Query.webPushVapidPublicKey",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, keyWithAll: true, ops: []string{
		"REST GET /v1/notification-settings/push/event-urgencies", "GQL Query.pushEventUrgencies",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/notification-webpush-subscriptions", "GQL Query.notificationWebPushSubscriptions"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/notification-webpush-subscriptions", "GQL Mutation.registerNotificationWebPushSubscription"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST DELETE /v1/notification-webpush-subscriptions/{browserId}", "GQL Mutation.unregisterNotificationWebPushSubscription",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/notifications", "GQL Query.notificationInbox", "GQL Query.unreadPushNotificationCount"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/notifications/{id}/read", "GQL Mutation.markPushNotificationRead"}},

	// --- Audit logs ---

	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, organizationKey: true, ops: []string{
		"REST GET /v1/organizations/{orgId}/audit-logs",
	}, differs: difference{from: "GQL Query.organizationAuditLogs", why: "Render's organization audit-log key reads its two REST endpoints and nothing else (render.com/docs/api-keys)"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAuditLogsView}, organizationKey: true, ops: []string{
		"REST GET /v1/owners/{ownerId}/audit-logs",
	}, differs: difference{from: "GQL Query.auditLogs", why: "Render's organization audit-log key reads its two REST endpoints and nothing else (render.com/docs/api-keys)"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyAuditLogsView}, ops: []string{"GQL Query.auditLogs"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.organizationAuditLogs"}},

	// --- Workspaces and billing ---

	// Membership issuance and redemption (an invite, its resend, its redemption, a role
	// change) are mint: each establishes a durable membership that outlives the caller's
	// credential (round 24 H-1, w34-routine/044). So is ending one: removing a member,
	// leaving, and revoking an invite are not a connected app's, as on Render
	// (w34-routine/264, 269). A role change, a removal and an invite's revoke pass the
	// export gate, so an attributed key with workspace.members.manage keeps them.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/invites/accept", "GQL Mutation.acceptWorkspaceInvite", "MCP accept_workspace_invite"}},
	// Read-only: the preview uses a POST body to keep the bearer capability out of URLs.
	// MCP's preview_ tools read too.
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/invites/preview", "GQL Query.workspaceInvitePreview", "MCP preview_workspace_invite"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{
		"REST GET /v1/owners", "REST GET /v1/owners/{ownerId}", "GQL Query.workspace", "GQL Query.workspaces", "MCP list_workspaces",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{"REST GET /v1/owners/{ownerId}/limits", "GQL Query.workspaceLimits", "MCP get_workspace_limits"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceMembers}, ops: []string{
		"REST GET /v1/owners/{ownerId}/members", "REST GET /v1/workspaces/{workspaceId}/members", "GQL Query.workspaceMembers", "MCP list_workspace_members",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceMembersManage}, ops: []string{
		"REST PATCH /v1/owners/{ownerId}/members/{userId}", "REST PATCH /v1/workspaces/{workspaceId}/members/{userId}",
		"GQL Mutation.changeWorkspaceMemberRole",
		"MCP change_workspace_member_role",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceMembersManage}, ops: []string{
		"REST DELETE /v1/owners/{ownerId}/members/{userId}", "REST DELETE /v1/workspaces/{workspaceId}/members/{userId}",
		"GQL Mutation.removeWorkspaceMember",
		"MCP remove_workspace_member",
	}},
	// No billing call is a connected app's, as on Render, whose OAuth reaches only an MCP
	// server with no billing tool. The billing reads (usage, readiness, the billing email
	// and info, pipelineSettings) refuse it at the verb (core.Base.RefuseConnectedApp) and
	// stay read, so a client bex provisioned and an API key with View workspace settings
	// keep them; the billing writes are mint, behind the export gate. classGateCensus pins
	// both.
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{"REST GET /v1/usage", "GQL Query.usage", "MCP get_usage"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/viewer/invites", "GQL Query.viewerWorkspaceInvites", "MCP list_viewer_workspace_invites"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{
		"REST GET /v1/workspaces/{workspaceId}/billing", "GQL Query.workspaceBillingReadiness", "MCP get_billing_readiness",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST POST /v1/workspaces/{workspaceId}/billing/checkout-session", "GQL Mutation.createBillingCheckoutSession", "MCP create_billing_checkout_session",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{
		"REST GET /v1/workspaces/{workspaceId}/billing/email", "GQL Query.workspaceBillingEmail", "MCP get_billing_email",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST PUT /v1/workspaces/{workspaceId}/billing/email", "GQL Mutation.setWorkspaceBillingEmail", "MCP update_billing_email",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{
		"REST GET /v1/workspaces/{workspaceId}/billing/info", "GQL Query.workspaceBillingInfo", "MCP get_billing_info",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST PUT /v1/workspaces/{workspaceId}/billing/info", "GQL Mutation.setWorkspaceBillingInfo", "MCP update_billing_info",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST DELETE /v1/workspaces/{workspaceId}/billing/payment-method", "GQL Mutation.removeWorkspacePaymentMethod", "MCP remove_payment_method",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{
		"REST POST /v1/workspaces/{workspaceId}/billing/portal-session", "GQL Mutation.createBillingPortalSession", "MCP create_billing_portal_session",
	}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyWorkspaceMembers}, ops: []string{
		"REST GET /v1/workspaces/{workspaceId}/invites", "GQL Query.workspaceInvites", "MCP list_workspace_invites",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceMembersManage}, ops: []string{
		"REST DELETE /v1/workspaces/{workspaceId}/invites/{inviteId}", "GQL Mutation.revokeWorkspaceInvite", "MCP revoke_workspace_invite",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend", "GQL Mutation.resendWorkspaceInvite", "MCP resend_workspace_invite",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST POST /v1/workspaces/{workspaceId}/members",
		"GQL Mutation.inviteWorkspaceMember", "GQL Mutation.inviteWorkspaceMembers",
		"MCP invite_workspace_member", "MCP invite_workspace_members",
	}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST DELETE /v1/workspaces/{workspaceId}/members/me", "GQL Mutation.leaveWorkspace", "MCP leave_workspace",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{
		"REST GET /v1/workspaces/{workspaceId}/seat-usage", "GQL Query.workspaceSeatUsage", "MCP get_workspace_seat_usage",
	}},
	// Render's avatarPresignedUpload is a query that mints a one-time upload URL, which
	// the browser then writes the account's or workspace's avatar through (w1/m648): a
	// write.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Query.avatarPresignedUpload"}},
	// Creating a workspace makes its creator a durable admin, and has taken the mint gate
	// since round 24; its two reads ask can_create too, so they are mint, not read
	// (w34-routine/210).
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"GQL Mutation.cancelWorkspaceCreation", "GQL Mutation.createWorkspace", "GQL Mutation.finalizeWorkspaceCreation",
		"GQL Mutation.prepareWorkspaceCreation", "GQL Query.workspaceCreationAttempt", "GQL Query.workspaceCreationPolicy",
	}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.deleteAvatar"}},
	// Verbs whose effect outlives a delegated client's consent where the person would not
	// see it are mint (ADR012 § 7, w33/m975). Each takes its class gate at the verb, and
	// classGateCensus pins the pair: deleting a workspace, and an org's sign-in rules,
	// name and audit-log key revocation, the mint gate; a workspace's sign-in rules, name,
	// IP rules, billing email, pipeline spend limit, privacy and plan, the export gate, so
	// an attributed key with workspace.settings.manage keeps them.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.changeWorkspacePlan"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.deleteWorkspace"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{"GQL Query.firstServiceCreationCompleted"}},
	// Selecting a workspace for an MCP session writes only the session's own state, and
	// needs no more than the read it does of the workspace, as list_workspaces does
	// (w37/m946).
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"MCP get_selected_workspace", "MCP select_workspace"}},
	// A self-join writes a durable membership, an administrator's for the second, even for
	// the caller's own subject.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.joinWorkspace", "MCP join_workspace"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.joinWorkspaceAsAdmin", "MCP join_workspace_as_admin"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyWorkspaceSettings}, ops: []string{"GQL Query.pipelineSettings"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.renameWorkspace"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.sendWorkspaceTwoFactorReminders"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.setPipelineSpendLimit"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.setWorkspaceEmail"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.setWorkspaceIPAllowList"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.setWorkspaceOverlappingDeployPolicy"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.setWorkspacePrivacy", "MCP set_workspace_privacy"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Mutation.setWorkspaceRequireGoogleLogin", "GQL Mutation.setWorkspaceRequireTwoFactor"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Query.workspaceLoginRequirementImpact", "GQL Query.workspaceNonCompliantMembers"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyWorkspaceSettingsManage}, ops: []string{"GQL Query.workspacePlanChangeBlockers", "GQL Query.workspacePlanChangeEffects"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"GQL Query.workspacePlans"}},
	// The Compliance and Documents page is the dashboard's alone, so its verbs take a
	// browser session and no key or token (documents.Service, w4/m1211). Render has no
	// documents in its REST API or MCP server.
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.documents"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.documentDownloadURL"}},

	// --- Organizations ---

	// An org invite, its redemption and an org role change are membership issuance too
	// (w7/m464, ADR115 D4, w34-routine/044). Removing a member takes the same mint gate at
	// the verb: it ends memberships in every workspace of the org past the caller's consent.
	// Revoking an org invite takes it too (w34-routine/264).
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.acceptOrganizationInvite", "MCP accept_organization_invite"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.changeOrganizationMemberRole", "MCP change_organization_member_role"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.createOrganizationWorkspace", "MCP create_organization_workspace"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"GQL Mutation.inviteOrganizationMember", "GQL Mutation.inviteOrganizationMembers", "MCP invite_organization_member", "MCP invite_organization_members",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.organization", "MCP get_organization"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.organizationInvitePreview", "MCP preview_organization_invite"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.organizationInvites", "MCP list_organization_invites"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.organizationLoginRequirementImpact"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.organizationMembers", "MCP list_organization_members"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.organizations", "MCP list_organizations"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.provisionOrganizationAuditLogToken"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.removeOrganizationMember", "MCP remove_organization_member"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.renameOrganization"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.revokeOrganizationAPIToken"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.revokeOrganizationInvite", "MCP revoke_organization_invite"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"GQL Mutation.setOrganizationRequireGoogleLogin", "GQL Mutation.setOrganizationRequireTwoFactor", "GQL Mutation.updateIs2FARequiredForOrg",
		"GQL Mutation.updateOrgAllowedLoginMethods",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.viewerOrganizationInvites", "MCP list_viewer_organization_invites"}},

	// --- API keys, SSH keys and the router ---

	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, keyWithAll: true, ops: []string{"REST GET /v1/api-keys", "GQL Query.apiKeys", "MCP list_api_keys"}},
	// AuthorizeMintClass runs again at the verb.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/api-keys", "GQL Mutation.createApiKey", "MCP create_api_key"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, keyWithAll: true, ops: []string{
		"REST GET /v1/api-keys/permissions", "GQL Query.apiKeyPermissionCatalog", "MCP list_api_key_permissions",
	}},
	// Changing a key's grant widens what a durable credential may do, so only a person may
	// (w9/m496, I8).
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST PATCH /v1/api-keys/{id}", "GQL Mutation.updateApiKeyPermissions", "MCP update_api_key_permissions"}},
	// Revoking one is a person's too (w34-routine/258); a key still revokes itself.
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST DELETE /v1/api-keys/{id}", "GQL Mutation.revokeApiKey", "MCP revoke_api_key"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/ssh-keys", "GQL Query.sshKeys", "MCP list_ssh_keys"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/ssh-keys", "GQL Mutation.createSSHKey", "MCP add_ssh_key"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST DELETE /v1/ssh-keys/{id}", "GQL Mutation.deleteSSHKey", "MCP delete_ssh_key"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.accountApiKeys"}},
	{class: core.OpClassMint, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.createRouterKey"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Mutation.deleteRouterKey", "GQL Mutation.updateRouterKey"}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.routerAccessKey"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, keyWithAll: true, ops: []string{"GQL Query.routerAvailable"}},
	{class: core.OpClassSensitive, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.routerOverview"}},

	// --- The caller, and what names nobody ---

	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"REST POST /v1/cli-telemetry-events"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"REST POST /v1/oauth/revoke"}},
	// A member's own decisions about an agent, from the dashboard's session only.
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/oauth/grants"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST POST /v1/oauth/revocations"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"REST GET /v1/users"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST DELETE /v1/users", "GQL Mutation.deleteAccount"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/users/deletion-preview", "GQL Query.accountDeletionPreview"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"REST GET /v1/users/theme-settings", "GQL Query.session", "GQL Query.user"}},
	{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{
		"REST PATCH /v1/users/theme-settings", "GQL Mutation.updateUserLogThemeSetting", "GQL Mutation.updateUserThemeSetting",
	}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"REST GET /v1/viewer/capabilities", "GQL Query.viewerCapabilities", "MCP get_viewer_capabilities"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"REST GET /v1/workflows"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.accountTwoFactorRequirements", "GQL Query.orgUserAuthStatus"}},
	{class: core.OpClassRead, writeScope: true, key: []core.KeyAction{core.KeyNoGrant}, ops: []string{"GQL Query.enforcedLoginCheck"}},
	{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{"GQL Query.managedOidcRecommendedProviders"}},
}

// keyFor is what a scoped key must hold when the target is a build source, or is
// not.
func (a apiAction) keyFor(buildSource bool) []core.KeyAction {
	if buildSource && a.buildSourceKey != nil {
		return a.buildSourceKey
	}
	return a.key
}

// actionsByOp is apiActions by operation.
var actionsByOp = expandActions(apiActions)

// expandActions is rows by operation, each operation with the key actions its
// own surface asks for. It panics on an operation listed twice: which row held
// would depend on their order.
func expandActions(rows []apiAction) map[string]apiAction {
	out := map[string]apiAction{}
	for _, row := range rows {
		for _, op := range row.ops {
			if _, twice := out[op]; twice {
				panic("apiActions lists " + op + " twice")
			}
			action := row
			if strings.HasPrefix(op, "REST ") { // its path says which target it has
				action.key, action.buildSourceKey = row.keyFor(isBuildSourceRoute(op)), nil
			}
			out[op] = action
		}
	}
	return out
}

// isBuildSourceRoute reports whether op is a REST route under a build source.
func isBuildSourceRoute(op string) bool {
	return strings.HasPrefix(op, "REST ") && strings.Contains(op, " /v1/build-sources")
}

// actionOf is what op requires, and whether a row lists it. An operation no row
// lists fails closed: a write for a token, and only for a key with All.
func actionOf(op string) (action apiAction, listed bool) {
	if action, listed = actionsByOp[op]; listed {
		return action, true
	}
	return apiAction{class: core.OpClassWrite, key: []core.KeyAction{core.KeyNoGrant}, keyWithAll: true}, false
}
