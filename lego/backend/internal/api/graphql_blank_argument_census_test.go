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
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/graphql-go/graphql"
)

// graphQLBlankArguments is blankArguments for GraphQL: every optional String
// argument of a mutation, and every optional String field of an input object
// one takes, by what a blank one does there, one mutation a line. graphql-go
// hands a resolver "" for an argument sent blank, and gqlutil.Str reads it as
// one left out, so a script whose variable is empty ran the default and was
// told it succeeded, as on MCP (w34-routine/572 and the rest, ADR006). A new
// argument that names something, picks a moment or guards the write is
// refused, with core.BlankArgument, once the caller is authorized. One that is
// read as left out says why.
//
// An argument answers as its MCP twin does (graphQLBlankTwin), or
// graphQLBlankDiffers says why it does not.
var graphQLBlankArguments = []struct{ does, why, args string }{
	{does: blankRefused, args: `
		approveBlueprint syncId
		attachAgentSession action
		changeOrganizationMemberRole userId
		changeWorkspaceMemberRole userId
		cloneEnvGroup environmentId ownerId
		createAgentAutomation input.name input.overlapPolicy input.template.outputSchema input.template.repo input.triggers[].schedule.at input.triggers[].schedule.cron input.triggers[].schedule.endsAt input.triggers[].schedule.runAt
		createAgentSession idempotencyKey parentSessionId
		createAgentSkill input.body input.content input.description input.name
		createBlueprint branch existingResources name path
		createBuildSource git.branch git.repoUrl git.runtime image.imageUrl projectId
		createDatabase connectionPool environmentId plan region version
		createEnvGroup environmentId
		createEnvironment protectedStatus
		createKeyValue environmentId maxmemoryPolicy persistenceMode plan region
		createOrganizationWorkspace privacy
		createOtelIntegration provider url
		createPlannedBlueprint branch existingResources path
		createRegistryCredential registry
		createSandbox buildId buildName networkPolicy.default networkPolicy.type sandboxGroupId snapshotId snapshotName
		createSandboxGroup environmentId
		createSandboxGroupCredential input.injection.name
		createSandboxSnapshot expiresAt kind name
		createService autoDeployTrigger branch environmentId healthCheckPath plan publishPath region rootDir runtime schedule startCommand type
		createWebhookEndpoint name
		deleteLogStreamSetting resourceId
		linkBuildSource startCommand
		patchEnvGroupEnvironment expectedRevision
		patchServiceEnvironment expectedEnvRevision
		recoverDatabase environmentId targetTime
		removeOrganizationMember userId
		removeWorkspaceMember userId
		setAgentSecret repo scope value
		setPipelineSpendLimit spendLimitUsd
		setRepo publishPath runtime
		setRootDir publishPath
		setSandboxGroupEnvironment environmentId
		steerAgentSession idempotencyKey
		syncBlueprint bexYaml commitId path repo
		triggerBuild clearCache commitId
		triggerDeploy buildId clearCache commitId deployMode imageUrl
		updateAgentAutomation input.name input.overlapPolicy input.template.outputSchema input.template.repo input.triggers[].schedule.at input.triggers[].schedule.cron input.triggers[].schedule.endsAt input.triggers[].schedule.runAt
		updateAgentEnvironment input.modelApiKey
		updateAgentSkill input.body input.content input.description input.name
		updateBlueprint branch name path
		updateBuildSource git.region git.repoUrl git.runtime name
		updateDisk mountPath name
		updateEnvironment name protectedStatus
		updateLogStream preview resourceId setting
		updateOtelIntegration provider url
		updateOwnerNotificationSettings input.notificationsToSend
		updateRegistryCredential authToken name username
		updateSandboxGroup patch.name
		updateSandboxGroupCredential input.domain input.injection.name
		updateSavedSearch name
		updateWebhookEndpoint name url
	`},
	{does: blankClears, why: "an empty value or file is a real one", args: `
		approveBlueprint manualEnvVars[].value
		createBuildSource envVars[].value
		createEnvGroup envVars[].value
		createSandbox env[].value
		createService envVars[].value
		patchEnvGroupEnvironment envVars[].value secretFiles[].content
		patchServiceEnvironment envVars[].value secretFiles[].content
		setEnvGroupSecretFile content
		setEnvGroupVar value
		setEnvGroupVars envVars[].value
		setEnvVar value
		setEnvVars envVars[].value
		setSecretFile content
		updateSandboxGroupCredential input.value
	`},
	{does: blankClears, why: "an entry's description is free text, and an empty one is none", args: `
		createDatabase ipAllowListEntries[].description
		createEnvironment ipAllowList[].description
		createKeyValue ipAllowListEntries[].description
		createService ipAllowListEntries[].description
		setDatabaseIpAllowList entries[].description
		setEnvironmentACL ipAllowListEntries[].description
		setKeyValueIpAllowList entries[].description
		setServiceIpAllowList entries[].description
		updateEnvironment ipAllowListEntries[].description
	`},
	{does: blankClears, why: "the setting is removed or returns to its default", args: `
		recoverDatabase datadogAPIKey datadogApiKey datadogSite
		setImage registryCredentialId
		setMaintenanceMode maintenanceMode.uri
		setRepo branch buildCommand command startCommand
		setRootDir buildCommand command dockerCommand dockerContext dockerfilePath startCommand
		setRuntime buildCommand startCommand
		setWorkspaceBillingInfo address.city address.line1 address.line2 address.postalCode address.state companyName
		setWorkspaceIPAllowList ipAllowList[].description
		updateAgentEnvironment input.defaultModel input.defaultTemplate
		updateBuildSource git.branch git.buildCommand git.dockerContext git.dockerfilePath git.registryCredentialId git.rootDir image.registryCredentialId
		updateCronJob command
		updateDatabaseDatadogAPIKey datadogAPIKey datadogSite
		updateLogStream endpoint
		updateRegistryCredential expiresAt
		updateSandboxGroupCredential input.injection.template
	`},
	{does: blankLeftOut, why: "the create mints a suffix, which the answer shows", args: `
		createBlueprint resourceSuffix
	`},
	{does: blankLeftOut, why: "a blank opens the shell in any running instance, as with instanceId left out (w7/114)", args: `
		createShellSession instanceId
	`},
	{does: blankLeftOut, why: "a blank starts another attempt, as with attemptId left out (w7/114)", args: `
		prepareWorkspaceCreation attemptId
	`},
	{does: blankLeftOut, why: "a blank token is none sent: the stored one is kept or dropped as with it left out", args: `
		createOtelIntegration token
		updateLogStream token
		updateOtelIntegration token
	`},
	{does: blankLeftOut, why: "a call that needs the phrase is refused without it", args: `
		createBlueprint confirm
		setKeyValueIpAllowList confirm
		setKeyValuePublic confirm
		syncBlueprint confirm
	`},
	{does: blankLeftOut, why: "a check of what the disk id already names", args: `
		restoreDiskSnapshot instanceId
	`},
	{does: blankLeftOut, why: "a registry login of blanks is none: the pull is anonymous, as with both left out", args: `
		importSandboxImage registryPassword registryUsername
	`},
	{does: blankLeftOut, why: "a value no service is named for is the bare key every service that declares it reads, as with serviceName left out", args: `
		createBlueprint envVarValues[].serviceName
	`},
	{does: blankLeftOut, why: "an image source keeps its image, as with imageUrl left out; a git source switching to an image is refused without one", args: `
		updateBuildSource image.imageUrl
	`},
	{does: blankLeftOut, why: "it has no effect: kept for older clients, or for Render's", args: `
		createSandbox region
	`},
	{does: blankLeftOut, why: "it has no effect: no verb reads the phrase", args: `
		addCustomDomain confirm
		createDatabaseUser confirm
		deleteDatabase confirm
		deleteKeyValue confirm
		deleteService confirm
		executeDatabaseQuery confirm
		failoverDatabase confirm
		moveEnvGroup confirm
		purgeServiceCache confirm
		renameDatabase confirm
		renameEnvGroup confirm
		renameEnvironment confirm
		renameKeyValue confirm
		renameProject confirm
		renameWorkspace confirm
		rollbackService confirm
		setBranch confirm
		setBuildCommand confirm
		setCacheProfile confirm
		setDatabaseReadReplicas confirm
		setDisplayName confirm
		setDockerContext confirm
		setDockerfilePath confirm
		setHealthCheckPath confirm
		setImage confirm
		setKeyValueMaxmemoryPolicy confirm
		setKeyValuePersistenceMode confirm
		setMaintenanceMode confirm
		setNotificationsToSend confirm
		setNotifyOnFail confirm
		setPreDeployCommand confirm
		setPreviewNotificationsEnabled confirm
		setPublishPath confirm
		setRegistryCredential confirm
		setRepo confirm
		setRootDir confirm
		setRuntime confirm
		setStartCommand confirm
		setSubdomainPolicy confirm
		suspendDatabase confirm
		suspendKeyValue confirm
		suspendService confirm
		triggerDeploy confirm
		updateCronJob confirm
		updateDatabaseConnectionPool confirm
		updateDatabaseDiskSize confirm
		updateDatabaseHighAvailability confirm
		updateDatabasePasswordEncryption confirm
		updateDatabasePlan confirm
		updateDatabaseVersion confirm
		updateKeyValuePlan confirm
		updateServicePlan confirm
		upgradeDatabase confirm
		verifyCustomDomain confirm
	`},
	{does: blankLeftOut, why: "one argument of several has to say it: with every one blank the call is refused", args: `
		acceptOrganizationInvite inviteId token
		acceptWorkspaceInvite inviteId token
		createRegistryCredential host
		createService buildSourceId image repo
		patchEnvGroupEnvironment envVars[].fromKey secretFiles[].fromName
		patchServiceEnvironment envVars[].fromKey secretFiles[].fromName
	`},
	{does: blankLeftOut, why: "only one value is taken, and it is the default", args: `
		createAgentSession agentConfig.modelEndpoint
		createBuildSource git.region image.ownerId
		createSandbox exposedPorts[].protocol networkPolicy.rules[].protocol
		createSandboxGroup region
		inviteOrganizationMember role
		inviteOrganizationMembers role
		updateBuildSource image.ownerId
	`},
	{does: blankLeftOut, why: "the caller's default workspace, or the one the resource is in, as with ownerId left out, where MCP's workspaceId refuses a blank (w7/114)", args: `
		approveBlueprint ownerId
		buildAgentRepoEnvironment ownerId
		claimGit ownerId
		connectGit ownerId
		createAgentAutomation ownerId
		createAgentSession ownerId
		createAgentSkill ownerId
		createApiKey ownerId
		createBlueprint ownerId
		createDatabase ownerId
		createEnvGroup ownerId
		createKeyValue ownerId
		createObjectAccessKey ownerId
		createOtelIntegration ownerId
		createPlannedBlueprint ownerId
		createRegistryCredential ownerId
		createSandbox ownerId
		createSandboxGroup ownerId
		createSandboxGroupCredential ownerId
		createSandboxSnapshot ownerId
		createService ownerId
		createWebhookEndpoint ownerId
		deleteAgentAutomation ownerId
		deleteAgentRepoEnvironment ownerId
		deleteAgentSecret ownerId
		deleteAgentSkill ownerId
		deleteLogStreamSetting ownerId
		deleteOtelIntegration ownerId
		deleteRegistryCredential ownerId
		deleteSandboxGroup ownerId
		deleteSandboxGroupCredential ownerId
		deleteSandboxImage ownerId
		deleteSandboxSnapshot ownerId
		deleteWebhookEndpoint ownerId
		disconnectBlueprint ownerId
		disconnectGit ownerId
		exposeSandboxPort ownerId
		hideSandboxPort ownerId
		importSandboxImage ownerId
		markPushNotificationRead ownerId
		pauseAgentAutomation ownerId
		planBlueprintSync ownerId
		registerNotificationDeviceSubscription ownerId
		registerNotificationWebPushSubscription ownerId
		removeSlackAuth ownerId
		resendWebhookDelivery ownerId
		restoreSandboxGroupCredential ownerId
		resumeAgentAutomation ownerId
		revokeApiKey ownerId
		revokeNotificationDeviceSubscriptions ownerId
		revokeObjectAccessKey ownerId
		runAgentAutomation ownerId
		selectGitClaim ownerId
		setAgentRepoEnvironment ownerId
		setAgentSecret ownerId
		setDefaultSandboxGroup ownerId
		setObjectBucketPublic ownerId
		setSandboxGroupEnvironment ownerId
		setWebhookEndpointEnabled ownerId
		slackAuth ownerId
		stopSandboxExecution ownerId
		suspendSandbox ownerId
		syncBlueprint ownerId
		takeOverAgentAutomation ownerId
		terminateSandbox ownerId
		unregisterNotificationDeviceSubscription ownerId
		unregisterNotificationWebPushSubscription ownerId
		updateAgentAutomation ownerId
		updateAgentEnvironment ownerId
		updateAgentSkill ownerId
		updateApiKeyPermissions ownerId
		updateBlueprint ownerId
		updateLogStream ownerId
		updateNotificationSettings ownerId
		updateOtelIntegration ownerId
		updateOwnerNotificationSettings ownerId
		updatePushNotificationSettings ownerId
		updateRegistryCredential ownerId
		updateSandboxGroup ownerId
		updateSandboxGroupCredential ownerId
		updateWebhookEndpoint ownerId
	`},
	{does: blankLeftOut, why: "the documented default, which the answer or the resource shows", args: `
		createAgentAutomation input.template.agentConfig.model input.template.agentConfig.template input.template.branch input.template.title
		createAgentSession agentConfig.model agentConfig.template branch outputSchema title
		createBuildSource git.buildCommand git.dockerContext git.dockerfilePath git.registryCredentialId git.rootDir image.registryCredentialId
		createDatabase databaseName databaseUser datadogAPIKey datadogSite
		createJob planId
		createRegistryCredential expiresAt name
		createSandbox name plan template
		createSandboxGroupCredential input.injection.template
		createService buildCommand builder command dockerCommand dockerContext dockerfilePath maintenanceMode.uri notifyOnFail preDeployCommand registryCredentialId
		createWorkspace plan
		deployPostgresAdminApp password username
		recoverDatabase plan version
		steerAgentSession model outputSchema
		updateAgentAutomation input.template.agentConfig.model input.template.agentConfig.template input.template.branch input.template.title
	`},
	{does: blankLeftOut, why: "the skill is given no arguments", args: `
		createAgentAutomation input.template.skills[].arguments
		createAgentSession skills[].arguments
		steerAgentSession skills[].arguments
		updateAgentAutomation input.template.skills[].arguments
	`},
}

// graphQLBlankTwins names the MCP tools whose blankArguments rows a
// mutation's arguments are held to, where the mutation's own name in snake
// case names none: an argument's twin is the tool's row of the same name, an
// input object's `input.` left off.
var graphQLBlankTwins = map[string][]string{
	"createDatabase":              {"create_postgres"},
	"createPlannedBlueprint":      {"create_blueprint"},
	"createSandbox":               {"spawn_sandbox"},
	"createService":               {"create_web_service", "create_static_site", "create_cron_job"},
	"failoverDatabase":            {"failover_postgres"},
	"linkBuildSource":             {"link_service_to_build_source"},
	"recoverDatabase":             {"recover_postgres"},
	"setEnvGroupVars":             {"update_env_group_vars"},
	"setEnvVars":                  {"update_env_vars"},
	"setImage":                    {"update_service"},
	"setMaintenanceMode":          {"update_service"},
	"setRepo":                     {"update_service"},
	"setRootDir":                  {"update_service"},
	"setRuntime":                  {"update_service"},
	"setWorkspaceBillingInfo":     {"update_billing_info"},
	"suspendDatabase":             {"suspend_postgres"},
	"suspendKeyValue":             {"suspend_keyvalue"},
	"triggerBuild":                {"trigger_build_source_build"},
	"updateCronJob":               {"update_service"},
	"updateDatabaseDatadogAPIKey": {"update_postgres"},
}

// graphQLBlankDiffers says, for each GraphQL argument whose blank answers
// otherwise than its MCP twin's, why.
var graphQLBlankDiffers = map[string]string{
	"createService branch":      "MCP's create tools read an empty branch as the repository's default, because Render's own tools promise it (ADR006, render-mcp-server@7466ded); GraphQL's createService refuses it since w34-routine/622",
	"createService publishPath": "createService requires a static site's publishPath, so a blank one is refused as one left out is; MCP's create_static_site serves public when it is left out or blank, as Render's tool and REST do (w5/201)",
	"createService repo":        "createService takes repo, image or buildSourceId for every type, so a blank repo beside another source is one left out, and with none it is refused; create_static_site builds from a repo alone",
}

// snakeCase is a mutation's name as an MCP tool spells it: createKeyValue is
// create_key_value.
func snakeCase(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsUpper(r) {
			b.WriteByte('_')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// graphQLBlankTwin is the MCP census row each of row's twins has, and what a
// blank does there.
func graphQLBlankTwin(row string, mcp map[string]string) map[string]string {
	mutation, argument, _ := strings.Cut(row, " ")
	tools := graphQLBlankTwins[mutation]
	if tools == nil {
		tools = []string{snakeCase(mutation)}
	}
	twins := map[string]string{}
	for _, tool := range tools {
		twin := tool + " " + strings.TrimPrefix(argument, "input.")
		if does, ok := mcp[twin]; ok {
			twins[twin] = does
		}
	}
	return twins
}

// mcpBlankAnswers is what a blank does to each optional text argument of an
// MCP write tool: its blankArguments row, or refused where the input schema
// the go-sdk checks gives it an enum without "". named is every tool listed.
func mcpBlankAnswers(t *testing.T) (answers map[string]string, named map[string]bool) {
	t.Helper()
	answers, _ = listedBlankRows(blankArguments)
	texts, named := writeToolTexts(t)
	for row, reaches := range texts {
		if !reaches {
			answers[row] = blankRefused
		}
	}
	return answers, named
}

// optionalStrings adds to found, under path, the optional String arguments
// or input fields t declares, and those of the input objects it takes. A
// list's String items are its value, not arguments of their own.
func optionalStrings(t graphql.Input, path string, found map[string]bool) {
	optional := true
	if nonNull, ok := t.(*graphql.NonNull); ok {
		optional, t = false, nonNull.OfType
	}
	switch x := t.(type) {
	case *graphql.Scalar:
		if optional && x.Name() == "String" {
			found[path] = true
		}
	case *graphql.List:
		if object, ok := graphql.GetNullable(x.OfType).(*graphql.InputObject); ok {
			optionalStrings(object, path+"[]", found)
		}
	case *graphql.InputObject:
		for name, field := range x.Fields() {
			optionalStrings(field.Type, path+"."+name, found)
		}
	}
}

// listedBlankRows is every row census lists, and what is wrong with it for
// the test that holds census to report: a row listed twice, a blank read as
// left out with no reason.
func listedBlankRows(census []struct{ does, why, args string }) (listed map[string]string, wrong []string) {
	listed = map[string]string{}
	for _, group := range census {
		if group.does != blankRefused && group.why == "" {
			wrong = append(wrong, fmt.Sprintf("a blank argument is read as %q with no reason: %s", group.does, group.args))
		}
		for line := range strings.Lines(group.args) {
			fields := strings.Fields(line)
			for i := 1; i < len(fields); i++ {
				row := fields[0] + " " + fields[i]
				if _, ok := listed[row]; ok {
					wrong = append(wrong, row+" is listed twice")
				}
				listed[row] = group.does
			}
		}
	}
	return listed, wrong
}

// TestEveryGraphQLOptionalStringSaysWhatABlankOneDoes is
// TestEveryOptionalTextArgumentSaysWhatABlankOneDoes for GraphQL (w7/m1092):
// a mutation's new String argument fails here until graphQLBlankArguments
// says what a blank one does, and one that answers otherwise than its MCP
// twin fails until graphQLBlankDiffers says why.
func TestEveryGraphQLOptionalStringSaysWhatABlankOneDoes(t *testing.T) {
	listed, wrong := listedBlankRows(graphQLBlankArguments)
	for _, w := range wrong {
		t.Error(w)
	}
	mcp, tools := mcpBlankAnswers(t)

	schema := servedSchema(t)
	mutations := schema.MutationType().Fields()
	live := map[string]bool{}
	for name, field := range mutations {
		found := map[string]bool{}
		for _, arg := range field.Args {
			optionalStrings(arg.Type, arg.PrivateName, found)
		}
		for argument := range found {
			live[name+" "+argument] = true
		}
	}
	if len(live) == 0 {
		t.Fatal("no mutation takes an optional String; the census would be vacuous")
	}
	for _, row := range slices.Sorted(maps.Keys(live)) {
		if _, ok := listed[row]; !ok {
			t.Errorf("%s: say in graphQLBlankArguments what a blank one does. If it names something, refuse it with core.BlankArgument once the caller is authorized", row)
		}
	}
	for _, row := range slices.Sorted(maps.Keys(listed)) {
		if !live[row] {
			t.Errorf("%s is in graphQLBlankArguments, and no mutation takes it", row)
		}
	}

	for _, row := range slices.Sorted(maps.Keys(listed)) {
		var differs []string
		for twin, does := range graphQLBlankTwin(row, mcp) {
			if does != listed[row] {
				differs = append(differs, twin+" is "+does)
			}
		}
		slices.Sort(differs)
		_, reason := graphQLBlankDiffers[row]
		switch {
		case len(differs) > 0 && !reason:
			t.Errorf("%s is %s and %s: answer as the twin does, or say in graphQLBlankDiffers why not", row, listed[row], strings.Join(differs, ", "))
		case len(differs) == 0 && reason:
			t.Errorf("%s is in graphQLBlankDiffers and answers as its MCP twin does, or has none", row)
		}
	}
	for row := range graphQLBlankDiffers {
		if _, ok := listed[row]; !ok {
			t.Errorf("%s is in graphQLBlankDiffers and not in graphQLBlankArguments", row)
		}
	}
	for mutation, twins := range graphQLBlankTwins {
		if mutations[mutation] == nil {
			t.Errorf("graphQLBlankTwins names %s, which is no mutation", mutation)
		}
		for _, tool := range twins {
			if !tools[tool] {
				t.Errorf("graphQLBlankTwins gives %s the twin %s, which is no MCP tool", mutation, tool)
			}
		}
	}
}
