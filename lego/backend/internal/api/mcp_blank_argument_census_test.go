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
	"maps"
	"slices"
	"testing"
)

// What a write tool does with an optional text argument sent as "".
const (
	// blankRefused: the call is refused and does nothing, wherever the argument
	// applies (a native service's startCommand, a daily trigger's time).
	blankRefused = "refused"
	// blankClears: an empty text is a value. It is stored as sent, or returns
	// the setting to its default.
	blankClears = "clears"
	// blankLeftOut: the call does what it does without the argument.
	blankLeftOut = "left out"
)

// blankArguments is every optional text argument of an MCP write tool, by what
// a blank one does there, one tool a line. An agent whose variable is empty
// sends one, and is told the call succeeded: read as left out, "cancel this
// run" stopped another one (w34-routine/619), and "deploy this commit" shipped
// the newest (w34-routine/581). So a new argument that names something, picks a
// moment or guards the write is refused, with core.BlankArgument. One that is
// read as left out says why: it is harmless, or Render's own tool reads it so.
//
// Not listed: an argument with an enum, whose schema refuses "", and
// workspaceId, which mcpBindCallWorkspace refuses. An mcpForwardedEnums
// argument is listed: tools/list shows its enum, but the schema the go-sdk
// checks declares none, so a blank one reaches the handler.
var blankArguments = []struct{ does, why, args string }{
	{does: blankRefused, args: `
		approve_blueprint syncId
		cancel_cron_job_run runId
		change_organization_member_role userId
		change_workspace_member_role userId
		clone_env_group environmentId targetWorkspaceId
		create_agent_automation name overlapPolicy template.repo triggers[].schedule.at triggers[].schedule.cron triggers[].schedule.endsAt triggers[].schedule.runAt
		create_agent_session idempotencyKey parentSessionId repo resumeSessionId
		create_agent_skill body content description name
		create_blueprint branch name path
		create_build_source git.branch git.repoUrl git.runtime image.imageUrl projectId
		create_cron_job autoDeploy environmentId region repo rootDir runtime startCommand
		create_env_group environmentId
		create_environment protectedStatus
		create_key_value environmentId maxmemoryPolicy persistenceMode region
		create_postgres connectionPool environmentId region version
		create_sandbox_group environmentId
		create_sandbox_group_credential injection.name
		create_sandbox_snapshot expiresAt kind name
		create_static_site autoDeploy environmentId repo rootDir
		create_web_service autoDeploy environmentId healthCheckPath region repo rootDir runtime startCommand
		deploy branch repo
		link_service_to_build_source startCommand
		move_env_group environmentId
		patch_env_group_environment expectedRevision
		patch_service_environment expectedEnvRevision
		recover_postgres environmentId targetTime
		remove_organization_member userId
		remove_workspace_member userId
		send_agent_session_message idempotencyKey
		set_agent_secret repo scope value
		set_sandbox_group_environment environmentId
		spawn_agent_session idempotencyKey parentSessionId repo resumeSessionId
		spawn_sandbox buildId buildName networkPolicy.default networkPolicy.type sandboxGroupId snapshotId snapshotName
		steer_agent_session idempotencyKey
		sync_blueprint bexYaml commitId path repo
		trigger_build_source_build clearCache commitId
		trigger_deploy buildId clearCache commitId deployMode imageUrl
		update_agent_automation name overlapPolicy template.repo triggers[].schedule.at triggers[].schedule.cron triggers[].schedule.endsAt triggers[].schedule.runAt
		update_agent_environment modelApiKey networkTier
		update_agent_skill body content description name
		update_blueprint branch name path
		update_build_source git.region git.repoUrl git.runtime name
		update_disk mountPath name
		update_environment name protectedStatus
		update_key_value name
		update_owner_notification_settings notificationsToSend
		update_postgres connectionPool name passwordEncryption plan version
		update_project name
		update_registry_credential authToken name username
		update_sandbox_group_credential domain injection.name
		update_service autoDeployTrigger image plan publishPath repo runtime schedule
		update_webhook_endpoint name url
	`},
	{does: blankClears, why: "an empty value or file is a real one", args: `
		create_build_source envVars[].value
		create_cron_job envVars[].value
		create_env_group envVars[].value secretFiles[].content
		create_static_site envVars[].value
		create_web_service envVars[].value
		patch_env_group_environment envVars[].value secretFiles[].content
		patch_service_environment envVars[].value secretFiles[].content
		set_env_group_var value
		set_env_var value
		update_env_group_vars envVars[].value
		update_env_vars envVars[].value
		update_sandbox_group_credential value
	`},
	{does: blankClears, why: "the setting is removed or returns to its default", args: `
		recover_postgres datadogApiKey datadogSite
		update_agent_environment defaultModel defaultTemplate
		update_billing_info address.city address.line1 address.line2 address.postalCode address.state companyName
		update_build_source git.branch git.buildCommand git.dockerContext git.dockerfilePath git.registryCredentialId git.rootDir image.registryCredentialId
		update_postgres datadogAPIKey datadogSite
		update_registry_credential expiresAt
		update_sandbox_group_credential injection.template
		update_service branch buildCommand command displayName dockerContext dockerfilePath healthCheckPath maintenanceMode.uri preDeployCommand registryCredentialId rootDir startCommand
	`},
	{does: blankLeftOut, why: "Render's own tool says \"If left empty, this will fall back to the default branch of the repository\" (render-mcp-server@7466ded pkg/service/tools.go), and the answer shows the branch", args: `
		create_cron_job branch
		create_static_site branch
		create_web_service branch
	`},
	{does: blankLeftOut, why: "it has no effect: kept for older clients, or for Render's", args: `
		delete_service confirm
		deploy confirm
		failover_postgres confirm
		rollback_deploy confirm
		spawn_sandbox region
		suspend_keyvalue confirm
		suspend_postgres confirm
		suspend_service confirm
		trigger_deploy confirm
		update_postgres confirm
		update_service confirm
	`},
	{does: blankLeftOut, why: "only one value is taken, and it is the default", args: `
		create_agent_session agentConfig.modelEndpoint
		create_build_source git.region image.ownerId
		create_sandbox_group region
		invite_organization_member role
		invite_organization_members role
		spawn_agent_session agentConfig.modelEndpoint
		spawn_sandbox networkPolicy.rules[].protocol
		update_build_source image.ownerId
	`},
	{does: blankLeftOut, why: "an image source keeps its image, as with imageUrl left out; a git source switching to an image is refused without one", args: `
		update_build_source image.imageUrl
	`},
	{does: blankLeftOut, why: "a call that needs the phrase is refused without it", args: `
		sync_blueprint confirm
		update_key_value confirm
	`},
	{does: blankLeftOut, why: "one argument of several has to say it: with every one blank the call is refused", args: `
		accept_organization_invite inviteId token
		accept_workspace_invite inviteId token
		create_cron_job buildSourceId image
		create_web_service buildSourceId image
		patch_env_group_environment envVars[].fromKey secretFiles[].fromName
		patch_service_environment envVars[].fromKey secretFiles[].fromName
	`},
	{does: blankLeftOut, why: "a check of what the disk id already names", args: `
		restore_disk_snapshot instanceId
	`},
	{does: blankLeftOut, why: "the documented default, which the answer or the resource shows", args: `
		create_agent_automation template.agentConfig.model template.agentConfig.template template.branch template.title
		create_agent_session agentConfig.model agentConfig.template branch title
		create_build_source git.buildCommand git.dockerContext git.dockerfilePath git.registryCredentialId git.rootDir image.registryCredentialId
		create_cron_job buildCommand builder command dockerCommand dockerContext dockerfilePath notifyOnFail registryCredentialId
		create_job planId
		create_postgres databaseName databaseUser datadogAPIKey datadogSite
		create_registry_credential expiresAt host name
		create_sandbox_group_credential injection.template
		create_static_site publishPath
		create_web_service buildCommand builder dockerCommand dockerContext dockerfilePath maintenanceMode.uri notifyOnFail preDeployCommand registryCredentialId
		recover_postgres plan version
		send_agent_session_message model
		spawn_agent_session agentConfig.model agentConfig.template branch title
		spawn_sandbox name plan template
		steer_agent_session model
		update_agent_automation template.agentConfig.model template.agentConfig.template template.branch template.title
	`},
	{does: blankLeftOut, why: "the skill is given no arguments", args: `
		create_agent_automation template.skills[].arguments
		create_agent_session skills[].arguments
		send_agent_session_message skills[].arguments
		spawn_agent_session skills[].arguments
		steer_agent_session skills[].arguments
		update_agent_automation template.skills[].arguments
	`},
}

// sdkCheckedSchema is the input schema the go-sdk checks a call to tool
// against: listed, the schema tools/list shows, less the enum it shows on each
// mcpForwardedEnums argument (withForwardedEnums), which the registered schema
// does not declare. A blank one reaches the handler, so the census classifies it.
func sdkCheckedSchema(tool string, listed map[string]any) map[string]any {
	forwarded := mcpForwardedEnums()[tool]
	properties, _ := listed["properties"].(map[string]any)
	if len(forwarded) == 0 || properties == nil {
		return listed
	}
	checked := maps.Clone(listed)
	checked["properties"] = maps.Clone(properties)
	for arg := range forwarded {
		if property, ok := properties[arg].(map[string]any); ok {
			property = maps.Clone(property)
			delete(property, "enum")
			checked["properties"].(map[string]any)[arg] = property
		}
	}
	return checked
}

// optionalTexts adds the optional text arguments schema declares to found,
// under path: those of its objects and of its lists' items too. Each is true
// when a blank one reaches the tool, false when the schema's enum refuses it.
func optionalTexts(schema map[string]any, path string, found map[string]bool) {
	required, _ := schema["required"].([]any)
	properties, _ := schema["properties"].(map[string]any)
	for name, raw := range properties {
		property, _ := raw.(map[string]any)
		encoded, _ := json.Marshal(property)
		enum := jsonSchemaEnum(encoded)
		if slices.Contains(jsonSchemaTypes(encoded), "string") && !slices.Contains(required, any(name)) {
			found[path+name] = len(enum) == 0 || slices.Contains(enum, "")
		}
		optionalTexts(property, path+name+".", found)
		if items, ok := property["items"].(map[string]any); ok {
			optionalTexts(items, path+name+"[].", found)
		}
	}
}

// writeToolTexts is each optional text argument of every MCP write tool but
// workspaceId, which the session fills, as "tool argument": true where a
// blank one reaches the tool, false where the input schema the go-sdk checks
// refuses it (optionalTexts). named is every tool listed.
func writeToolTexts(t *testing.T) (texts, named map[string]bool) {
	t.Helper()
	texts, named = map[string]bool{}, map[string]bool{}
	for _, tools := range listedTools(t) {
		for _, tool := range tools {
			named[tool.Name] = true
			if tool.Annotations != nil && tool.Annotations.ReadOnlyHint {
				continue
			}
			schema, _ := tool.InputSchema.(map[string]any)
			found := map[string]bool{}
			optionalTexts(sdkCheckedSchema(tool.Name, schema), "", found)
			delete(found, "workspaceId")
			for argument, reaches := range found {
				texts[tool.Name+" "+argument] = reaches
			}
		}
	}
	return texts, named
}

// TestEveryOptionalTextArgumentSaysWhatABlankOneDoes is w34-routine/619: five
// rounds of QA each found another argument whose blank value was read as left
// out. A write tool's new text argument fails here until blankArguments says
// what a blank one does.
func TestEveryOptionalTextArgumentSaysWhatABlankOneDoes(t *testing.T) {
	listed, wrong := listedBlankRows(blankArguments)
	for _, w := range wrong {
		t.Error(w)
	}

	texts, _ := writeToolTexts(t)
	live := map[string]bool{}
	for row, reaches := range texts {
		if reaches {
			live[row] = true
		}
	}
	if len(live) == 0 {
		t.Fatal("no write tool has an optional text argument; the census would be vacuous")
	}
	for _, row := range slices.Sorted(maps.Keys(live)) {
		if _, ok := listed[row]; !ok {
			t.Errorf("%s: say in blankArguments what a blank one does. If it names something, refuse it with core.BlankArgument", row)
		}
	}
	for _, row := range slices.Sorted(maps.Keys(listed)) {
		if !live[row] {
			t.Errorf("%s is in blankArguments, and no write tool has it", row)
		}
	}
}
