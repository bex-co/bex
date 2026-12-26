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

// writeTwinPending is every write operation the write census (w2/m1040) does
// not drive yet: it has no row in the alias table (genRows) and no test named in
// writeCoveredElsewhere. Each line is "<operation> | <reason>", and the reason
// is one of five: delete or revoke, lifecycle or action verb, create (all three
// take no stored field to compare an omission or a refusal with, or need a
// create-and-clean-up fixture), or an update whose fields are comparable but
// whose resource has no fixture on contractHarness yet. w2/123 generated the
// rows of the first slice and left the rest here; a write that is in none of the
// three lists fails TestEveryWriteOperationHasATwinEntry, an entry without a
// reason fails it too, and so does an entry that gains a row or goes away, so
// the list only shrinks.
const writeTwinPending = `
GQL Mutation.acceptOrganizationInvite | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.acceptWorkspaceInvite | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.acknowledgeDatabaseUpgrade | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.addDisk | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.approveBlueprint | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.archiveAgentSession | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.attachAgentSession | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.buildAgentRepoEnvironment | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.cancelAgentSession | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.cancelCronJobRun | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.cancelDeploy | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.cancelJob | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.cancelWorkspaceCreation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.changeOrganizationMemberRole | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.changeWorkspaceMemberRole | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.changeWorkspacePlan | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.claimGit | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.cloneEnvGroup | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.connectGit | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.createAgentAutomation | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createAgentSession | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createAgentSessionShellSession | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createAgentSkill | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createApiKey | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createBillingCheckoutSession | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.removeWorkspacePaymentMethod | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.createBillingPortalSession | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createBlueprint | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createBuildSource | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createDatabase | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createDatabaseCredential | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createDatabaseExport | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createDatabaseUser | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createEnvGroup | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createEnvironment | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createJob | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createKeyValue | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createObjectAccessKey | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createOrganizationWorkspace | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createOtelIntegration | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createPlannedBlueprint | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createProject | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createRegistryCredential | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createRouterKey | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createSSHKey | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createSandbox | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createSandboxGroup | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createSandboxGroupCredential | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createSandboxShellSession | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createSandboxSnapshot | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createSavedSearch | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createService | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createShellSession | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createWebhookEndpoint | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.createWorkspace | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.deleteAccount | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteAgentAttachment | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteAgentAutomation | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteAgentRepoEnvironment | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteAgentSecret | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteAgentSession | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteAgentSkill | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteAvatar | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteBuildSource | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteCustomDomain | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteDatabase | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteDatabaseCredential | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteDatabaseUser | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteDisk | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteEnvGroup | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteEnvGroupSecretFile | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteEnvGroupVar | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteEnvVar | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteEnvironment | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteKeyValue | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteLogStreamSetting | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteOtelIntegration | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteProject | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteQueuedAgentSessionMessage | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteRegistryCredential | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteRouterKey | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteSSHKey | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteSandboxGroup | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteSandboxGroupCredential | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteSandboxImage | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteSandboxSnapshot | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteSavedSearch | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteSecretFile | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteService | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteWebhookEndpoint | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deleteWorkspace | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.deployPostgresAdminApp | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.disableAutoscaling | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.disconnectBlueprint | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.disconnectGit | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.duplicateSavedSearch | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.editQueuedAgentSessionMessage | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.enableKeyValueInternalAuth | update with comparable fields, not yet aliased: datastore settings (PUT ip-allow-list, read replicas, high availability) with no row yet
GQL Mutation.executeDatabaseQuery | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.exposeSandboxPort | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.failoverDatabase | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.finalizeWorkspaceCreation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.hideSandboxPort | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.importSandboxImage | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.interruptAgentSession | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.inviteOrganizationMember | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.inviteOrganizationMembers | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.inviteWorkspaceMember | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.inviteWorkspaceMembers | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.joinWorkspace | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.joinWorkspaceAsAdmin | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.leaveWorkspace | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.linkBuildSource | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.linkEnvGroup | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.linkServicesToBuildSource | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.markPushNotificationRead | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.moveEnvGroup | update with comparable fields, not yet aliased: other settings with no fixture on contractHarness yet
GQL Mutation.moveEnvironmentResources | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.moveQueuedAgentSessionMessage | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.pauseAgentAutomation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.planBlueprintSync | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.prepareWorkspaceCreation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.provisionOrganizationAuditLogToken | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.purgeServiceCache | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.recoverDatabase | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.regenerateDeployHook | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.registerNotificationDeviceSubscription | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.registerNotificationWebPushSubscription | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
GQL Mutation.removeOrganizationMember | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.removeSlackAuth | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.removeWorkspaceMember | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.renameOrganization | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.renameWorkspace | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setWorkspaceEmail | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.resendWebhookDelivery | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.resendWorkspaceInvite | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.restartDatabase | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.restartServer | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.restoreDiskSnapshot | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.restoreSandboxGroupCredential | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.resumeAgentAutomation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.resumeAgentSession | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.resumeDatabase | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.resumeKeyValue | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.resumeService | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.revokeApiKey | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.revokeNotificationDeviceSession | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.revokeNotificationDeviceSubscriptions | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.revokeObjectAccessKey | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.revokeOrganizationAPIToken | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.revokeOrganizationInvite | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.revokeWorkspaceInvite | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.rollbackService | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.runAgentAutomation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.runCronJob | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.scaleService | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.selectGitClaim | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.sendWorkspaceTwoFactorReminders | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.setAgentRepoEnvironment | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.setAgentSecret | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.setAgentSessionTags | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.setAutoDeploy | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setAutoscaling | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setBranch | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setBuildCommand | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setBuildFilter | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setDatabaseReadReplicas | update with comparable fields, not yet aliased: datastore settings (PUT ip-allow-list, read replicas, high availability) with no row yet
GQL Mutation.setDefaultSandboxGroup | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.setDockerContext | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setDockerfilePath | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setEnvironmentACL | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setEnvironmentDatabases | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setEnvironmentEnvGroups | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setEnvironmentKeyValues | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setEnvironmentServices | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setIdleTimeout | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setImage | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setObjectBucketPublic | update with comparable fields, not yet aliased: sandbox and object storage settings
GQL Mutation.setOrganizationRequireGoogleLogin | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setOrganizationRequireTwoFactor | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setPipelineSpendLimit | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setProjectDatabases | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setProjectKeyValues | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setProjectServices | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
GQL Mutation.setPublishPath | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setRegistryCredential | update with comparable fields, not yet aliased: registry credential service rebinding
GQL Mutation.setRepo | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setRootDir | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setRuntime | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setSandboxGroupEnvironment | update with comparable fields, not yet aliased: sandbox and object storage settings
GQL Mutation.setStartCommand | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setStaticHeaders | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setStaticRoutes | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
GQL Mutation.setWorkspaceIPAllowList | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setWorkspaceOverlappingDeployPolicy | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setWorkspacePrivacy | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setWorkspaceRequireGoogleLogin | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.setWorkspaceRequireTwoFactor | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.slackAuth | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.steerAgentSession | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.stopSandboxExecution | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.suspendDatabase | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.suspendKeyValue | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.suspendSandbox | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.suspendService | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.syncBlueprint | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.takeOverAgentAutomation | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.terminateSandbox | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.triggerBuild | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.triggerDeploy | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
GQL Mutation.unarchiveAgentSession | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.unlinkEnvGroup | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.unregisterNotificationDeviceSubscription | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.unregisterNotificationWebPushSubscription | delete or revoke: removes a resource and takes no field to compare
GQL Mutation.updateAgentAutomation | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.updateAgentEnvironment | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.updateAgentSession | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.updateAgentSkill | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
GQL Mutation.updateApiKeyPermissions | update with comparable fields, not yet aliased: API key permissions (needs a KeyBinder and grant store fixture)
GQL Mutation.updateBlueprint | update with comparable fields, not yet aliased: blueprints
GQL Mutation.updateCronJob | update with comparable fields, not yet aliased: other settings with no fixture on contractHarness yet
GQL Mutation.updateDatabaseDatadogAPIKey | update with comparable fields, not yet aliased: datastore settings (PUT ip-allow-list, read replicas, high availability) with no row yet; the key is write-only, so no read shows what was sent
GQL Mutation.updateDatabaseHighAvailability | update with comparable fields, not yet aliased: datastore settings (PUT ip-allow-list, read replicas, high availability) with no row yet
GQL Mutation.updateIs2FARequiredForOrg | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.updateLogStream | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
GQL Mutation.updateOrgAllowedLoginMethods | update with comparable fields, not yet aliased: workspace and organization settings
GQL Mutation.updateOtelIntegration | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
GQL Mutation.updatePushNotificationSettings | update with comparable fields, not yet aliased: user notification settings
GQL Mutation.updateRegistryCredentialOnServices | update with comparable fields, not yet aliased: registry credential service rebinding
GQL Mutation.updateRouterKey | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
GQL Mutation.updateSavedSearch | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
GQL Mutation.updateUserLogThemeSetting | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
GQL Mutation.updateUserThemeSetting | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
GQL Mutation.verifyCustomDomain | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP accept_organization_invite | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP accept_workspace_invite | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP add_disk | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP add_ssh_key | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP approve_blueprint | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP archive_agent_session | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP attach_agent_session | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP build_agent_repo_environment | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP cancel_agent_session | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP cancel_cron_job_run | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP cancel_deploy | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP cancel_job | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP change_organization_member_role | update with comparable fields, not yet aliased: workspace and organization settings
MCP change_workspace_member_role | update with comparable fields, not yet aliased: workspace and organization settings
MCP clone_env_group | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_agent_automation | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_agent_session | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_agent_skill | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_api_key | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_billing_checkout_session | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP remove_payment_method | delete or revoke: removes a resource and takes no field to compare
MCP create_billing_portal_session | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_blueprint | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_build_source | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_cron_job | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_env_group | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_environment | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_job | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_key_value | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_organization_workspace | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_postgres | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_postgres_credential | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_postgres_export | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_postgres_user | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_project | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_registry_credential | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_sandbox_group | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_sandbox_group_credential | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_sandbox_snapshot | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_static_site | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_web_service | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP create_webhook_endpoint | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP delete_agent_attachment | delete or revoke: removes a resource and takes no field to compare
MCP delete_agent_automation | delete or revoke: removes a resource and takes no field to compare
MCP delete_agent_repo_environment | delete or revoke: removes a resource and takes no field to compare
MCP delete_agent_secret | delete or revoke: removes a resource and takes no field to compare
MCP delete_agent_session | delete or revoke: removes a resource and takes no field to compare
MCP delete_agent_session_queued_message | delete or revoke: removes a resource and takes no field to compare
MCP delete_agent_skill | delete or revoke: removes a resource and takes no field to compare
MCP delete_build_source | delete or revoke: removes a resource and takes no field to compare
MCP delete_custom_domain | delete or revoke: removes a resource and takes no field to compare
MCP delete_disk | delete or revoke: removes a resource and takes no field to compare
MCP delete_env_group | delete or revoke: removes a resource and takes no field to compare
MCP delete_env_group_secret_file | delete or revoke: removes a resource and takes no field to compare
MCP delete_env_group_var | delete or revoke: removes a resource and takes no field to compare
MCP delete_env_var | delete or revoke: removes a resource and takes no field to compare
MCP delete_environment | delete or revoke: removes a resource and takes no field to compare
MCP delete_postgres_credential | delete or revoke: removes a resource and takes no field to compare
MCP delete_postgres_user | delete or revoke: removes a resource and takes no field to compare
MCP delete_project | delete or revoke: removes a resource and takes no field to compare
MCP delete_registry_credential | delete or revoke: removes a resource and takes no field to compare
MCP delete_sandbox_group | delete or revoke: removes a resource and takes no field to compare
MCP delete_sandbox_group_credential | delete or revoke: removes a resource and takes no field to compare
MCP delete_sandbox_image | delete or revoke: removes a resource and takes no field to compare
MCP delete_sandbox_snapshot | delete or revoke: removes a resource and takes no field to compare
MCP delete_secret_file | delete or revoke: removes a resource and takes no field to compare
MCP delete_service | delete or revoke: removes a resource and takes no field to compare
MCP delete_ssh_key | delete or revoke: removes a resource and takes no field to compare
MCP delete_webhook_endpoint | delete or revoke: removes a resource and takes no field to compare
MCP deploy | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP disable_autoscaling | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP disconnect_blueprint | delete or revoke: removes a resource and takes no field to compare
MCP disconnect_slack_notifications | delete or revoke: removes a resource and takes no field to compare
MCP edit_agent_session_queued_message | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP enable_keyvalue_internal_auth | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP expose_sandbox_port | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP failover_postgres | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP get_deploy_hook | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP hide_sandbox_port | delete or revoke: removes a resource and takes no field to compare
MCP import_sandbox_image | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP interrupt_agent_session | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP invite_organization_member | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP invite_organization_members | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP invite_workspace_member | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP invite_workspace_members | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP join_workspace | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP join_workspace_as_admin | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP leave_workspace | delete or revoke: removes a resource and takes no field to compare
MCP link_env_group | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
MCP link_service_to_build_source | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
MCP list_workspaces | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP move_agent_session_queued_message | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP move_env_group | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
MCP pause_agent_automation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP plan_blueprint | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP recover_postgres | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP regenerate_deploy_hook | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP remove_organization_member | delete or revoke: removes a resource and takes no field to compare
MCP remove_workspace_member | delete or revoke: removes a resource and takes no field to compare
MCP resend_webhook_delivery | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP resend_workspace_invite | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP restart_postgres | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP restart_service | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP restore_disk_snapshot | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP restore_sandbox_group_credential | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP resume_agent_automation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP resume_agent_session | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP resume_keyvalue | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP resume_postgres | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP resume_service | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP revoke_api_key | delete or revoke: removes a resource and takes no field to compare
MCP revoke_organization_invite | delete or revoke: removes a resource and takes no field to compare
MCP revoke_workspace_invite | delete or revoke: removes a resource and takes no field to compare
MCP rollback_deploy | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP run_agent_automation | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP run_cron_job | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP sandbox_exec | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP scale_service | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP select_workspace | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP send_agent_session_message | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP set_agent_repo_environment | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP set_agent_secret | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP set_agent_session_tags | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP set_default_sandbox_group | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP set_sandbox_group_environment | update with comparable fields, not yet aliased: sandbox and object storage settings
MCP set_workspace_privacy | update with comparable fields, not yet aliased: workspace and organization settings
MCP spawn_agent_session | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP spawn_sandbox | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
MCP steer_agent_session | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP stop_sandbox | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP stop_sandbox_execution | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP suspend_keyvalue | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP suspend_postgres | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP suspend_sandbox | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP suspend_service | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP sync_blueprint | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP take_over_agent_automation | delete or revoke: removes a resource and takes no field to compare
MCP trigger_build_source_build | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP trigger_deploy | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP unarchive_agent_session | delete or revoke: removes a resource and takes no field to compare
MCP unlink_env_group | delete or revoke: removes a resource and takes no field to compare
MCP update_agent_automation | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP update_agent_environment | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP update_agent_session | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP update_agent_skill | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
MCP update_api_key_permissions | update with comparable fields, not yet aliased: API key permissions (needs a KeyBinder and grant store fixture)
MCP update_blueprint | update with comparable fields, not yet aliased: blueprints
MCP update_environment_variables | update with comparable fields, not yet aliased: other settings with no fixture on contractHarness yet
MCP update_static_headers | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
MCP update_static_routes | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
MCP upload_agent_attachment | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
MCP verify_custom_domain | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST DELETE /v1/agent-attachments/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/agent-automations/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/agent-repo-environments/{owner}/{repo} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/agent-secrets/{name} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/agent-sessions/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/agent-sessions/{id}/queued-messages/{messageId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/agent-skills/{ref} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/api-keys/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/blueprints/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/build-sources/{buildSourceId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/build-sources/{buildSourceId}/env-groups/{envGroupId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/build-sources/{buildSourceId}/env-vars/{envVarKey} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/build-sources/{buildSourceId}/secret-files/{envVarKey} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/cron-jobs/{id}/runs | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/disks/{diskId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/env-groups/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/env-groups/{id}/env-vars/{key} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/env-groups/{id}/secret-files/{name} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/env-groups/{id}/services/{serviceId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/environments/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/environments/{id}/resources | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/git/connection | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/git/connections/{installationId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/key-value/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/logs/streams/owner/{ownerId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/logs/streams/resource/{resourceId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/metrics-stream/{ownerId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/notification-device-subscriptions | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/notification-device-subscriptions/{deviceId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/notification-device-subscriptions/{deviceId}/sessions/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/notification-settings/owners/{ownerId}/slack | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/notification-webpush-subscriptions/{browserId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/object-storage/{ownerId}/access-keys/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/objects/{ownerId}/{region}/{key...} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/owners/{ownerId}/members/{userId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/postgres/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/postgres/{id}/credentials/{user} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/postgres/{id}/users/{user} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/projects/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/redis/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/registrycredentials/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/sandbox-groups/{sandboxGroupId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/sandbox-groups/{sandboxGroupId}/snapshots/{snapshotId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/sandboxes/{id}/ports/{port} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id}/autoscaling | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id}/custom-domains/{name} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id}/env-vars/{key} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id}/headers/{headerId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id}/routes/{routeId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id}/runs | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/services/{id}/secret-files/{name} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/shared-filesystems/{sharedFilesystemId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/ssh-keys/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/users | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/webhooks/{id} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/workspaces/{workspaceId}/billing/payment-method | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/workspaces/{workspaceId}/invites/{inviteId} | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/workspaces/{workspaceId}/members/me | delete or revoke: removes a resource and takes no field to compare
REST DELETE /v1/workspaces/{workspaceId}/members/{userId} | delete or revoke: removes a resource and takes no field to compare
REST PATCH /v1/agent-automations/{id} | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PATCH /v1/agent-environment | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PATCH /v1/agent-sessions/{id} | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PATCH /v1/agent-sessions/{id}/queued-messages/{messageId} | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PATCH /v1/agent-skills/{ref} | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PATCH /v1/api-keys/{id} | update with comparable fields, not yet aliased: API key permissions (needs a KeyBinder and grant store fixture)
REST PATCH /v1/blueprints/{id} | update with comparable fields, not yet aliased: blueprints
REST PATCH /v1/environments/{id}/acl | update with comparable fields, not yet aliased: other settings with no fixture on contractHarness yet
REST PATCH /v1/notification-settings/push | update with comparable fields, not yet aliased: user notification settings
REST PATCH /v1/owners/{ownerId}/members/{userId} | update with comparable fields, not yet aliased: workspace and organization settings
REST PATCH /v1/services/{id}/routes/{routeId} | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
REST PATCH /v1/users/theme-settings | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
REST PATCH /v1/workspaces/{workspaceId}/members/{userId} | update with comparable fields, not yet aliased: workspace and organization settings
REST POST /v1/agent-attachments | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-automations | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/agent-automations/{id}/pause | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-automations/{id}/resume | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-automations/{id}/run | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-automations/{id}/take-over | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-repo-environments/{owner}/{repo}/builds | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/agent-sessions/{id}/archive | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions/{id}/attach-ticket | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions/{id}/cancel | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions/{id}/interrupt | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions/{id}/queued-messages/{messageId}/move | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions/{id}/shell-ticket | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions/{id}/steer | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-sessions/{id}/unarchive | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/agent-skills | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/api-keys | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/blueprints | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/blueprints/deploy | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/blueprints/generate | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/blueprints/preview | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/blueprints/validate | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/blueprints/{id}/approve | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/blueprints/{id}/sync | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/blueprints/{id}/syncs | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/build-sources | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/build-sources/{buildSourceId}/builds | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId} | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/build-sources/{buildSourceId}/services | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/cli-telemetry-events | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/cron-jobs/{id}/runs | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/cron-jobs/{id}/runs/{runId}/cancel | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/disks | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/disks/{diskId}/snapshots/restore | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/env-groups | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/env-groups/{id}/clone | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/env-groups/{id}/services/{serviceId} | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/environments | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/environments/{id}/resources | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/git/claim | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/git/claim/selections/{id} | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/git/connect | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/invites/accept | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/invites/preview | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/key-value | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/key-value/{id}/internal-auth | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/key-value/{id}/resume | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/key-value/{id}/suspend | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/notification-device-subscriptions | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/notification-settings/owners/{ownerId}/slack | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/notification-webpush-subscriptions | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/notifications/{id}/read | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/oauth/grants | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/oauth/revocations | delete or revoke: removes a resource and takes no field to compare
REST POST /v1/oauth/revoke | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/object-storage/{ownerId}/access-keys | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/postgres | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/postgres/{id}/credentials | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/postgres/{id}/export | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/failover | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/query | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/recover | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/recovery | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/recovery-info | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/restart | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/resume | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/suspend | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/postgres/{id}/users | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/projects | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/redis | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/redis/{id}/resume | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/redis/{id}/suspend | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/registrycredentials | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/sandbox-groups | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/sandbox-groups/{sandboxGroupId}/builds | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/restore | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandbox-groups/{sandboxGroupId}/set-default | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/sandboxes/{id}/exec | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes/{id}/execs/{execId}/stop | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes/{id}/files/{operation}/token | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes/{id}/resume | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes/{id}/runs/{operation}/token | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes/{id}/snapshots | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes/{id}/suspend | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/sandboxes/{id}/terminate | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/services/{id}/cache/purge | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/custom-domains/{name}/verify | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/deploy-hook/regenerate | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/deploys | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/deploys/{deployId}/cancel | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/ephemeral-shell | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/headers | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/services/{id}/jobs | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/jobs/{jobId}/cancel | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/restart | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/resume | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/rollback | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/routes | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/services/{id}/runs | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/runs/{runId}/cancel | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/scale | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/shell-ticket | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/services/{id}/suspend | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/shared-filesystems | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/ssh-keys | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/webhooks | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/webhooks/{id}/events/{attemptId}/resend | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/workspaces/{workspaceId}/billing/checkout-session | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/workspaces/{workspaceId}/billing/portal-session | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend | lifecycle or action verb (suspend, resume, restart, cancel, deploy, run, sync, token or session mint): takes no stored field to compare
REST POST /v1/workspaces/{workspaceId}/members | create: the fields exist but have no earlier value to compare, and a create needs its own create-and-clean-up fixture, not yet written
REST PUT /v1/agent-repo-environments/{owner}/{repo} | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PUT /v1/agent-secrets/{name} | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PUT /v1/agent-sessions/{id}/tags | update with comparable fields, not yet aliased: agent sessions, skills, automations and secrets
REST PUT /v1/environments/{id}/database-links | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
REST PUT /v1/environments/{id}/env-group-links | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
REST PUT /v1/environments/{id}/keyvalue-links | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
REST PUT /v1/environments/{id}/service-links | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
REST PUT /v1/logs/streams/owner/{ownerId} | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
REST PUT /v1/logs/streams/resource/{resourceId} | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
REST PUT /v1/metrics-stream/{ownerId} | update with comparable fields, not yet aliased: log streams, metrics streams, router keys, saved searches and themes
REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public | update with comparable fields, not yet aliased: sandbox and object storage settings
REST PUT /v1/objects/{ownerId}/{region}/{key...} | update with comparable fields, not yet aliased: sandbox and object storage settings
REST PUT /v1/projects/{id}/database-links | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
REST PUT /v1/projects/{id}/keyvalue-links | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
REST PUT /v1/projects/{id}/service-links | update with comparable fields, not yet aliased: link sets (an array of ids) of environments, projects and build sources
REST PUT /v1/sandboxes/{id}/ports/{port} | update with comparable fields, not yet aliased: sandbox and object storage settings
REST PUT /v1/services/{id}/autoscaling | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
REST PUT /v1/services/{id}/headers | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
REST PUT /v1/services/{id}/routes | update with comparable fields, not yet aliased: service settings that PATCH /v1/services/{id} rows would also cover
`
