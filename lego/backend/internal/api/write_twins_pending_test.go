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
// not drive yet: it has no row in serviceWriteFields and no test named in
// writeCoveredElsewhere. The list is the census's worklist, owned by w2/114 and
// the follow-up notes that split it; a write that is in none of the three fails
// TestEveryWriteOperationHasATwinEntry, and an entry that gains a row or goes
// away fails it too, so the list only shrinks.
const writeTwinPending = `
GQL Mutation.acceptOrganizationInvite
GQL Mutation.acceptWorkspaceInvite
GQL Mutation.acknowledgeDatabaseUpgrade
GQL Mutation.addCustomDomain
GQL Mutation.addDisk
GQL Mutation.approveBlueprint
GQL Mutation.archiveAgentSession
GQL Mutation.attachAgentSession
GQL Mutation.buildAgentRepoEnvironment
GQL Mutation.cancelAgentSession
GQL Mutation.cancelCronJobRun
GQL Mutation.cancelDeploy
GQL Mutation.cancelJob
GQL Mutation.cancelWorkspaceCreation
GQL Mutation.changeOrganizationMemberRole
GQL Mutation.changeWorkspaceMemberRole
GQL Mutation.changeWorkspacePlan
GQL Mutation.claimGit
GQL Mutation.cloneEnvGroup
GQL Mutation.connectGit
GQL Mutation.createAgentAutomation
GQL Mutation.createAgentSession
GQL Mutation.createAgentSessionShellSession
GQL Mutation.createAgentSkill
GQL Mutation.createApiKey
GQL Mutation.createBillingCheckoutSession
GQL Mutation.createBillingPortalSession
GQL Mutation.createBlueprint
GQL Mutation.createBuildSource
GQL Mutation.createDatabase
GQL Mutation.createDatabaseCredential
GQL Mutation.createDatabaseExport
GQL Mutation.createDatabaseUser
GQL Mutation.createEnvGroup
GQL Mutation.createEnvironment
GQL Mutation.createJob
GQL Mutation.createKeyValue
GQL Mutation.createObjectAccessKey
GQL Mutation.createOrganizationWorkspace
GQL Mutation.createOtelIntegration
GQL Mutation.createPlannedBlueprint
GQL Mutation.createProject
GQL Mutation.createRegistryCredential
GQL Mutation.createRouterKey
GQL Mutation.createSSHKey
GQL Mutation.createSandbox
GQL Mutation.createSandboxGroup
GQL Mutation.createSandboxGroupCredential
GQL Mutation.createSandboxSnapshot
GQL Mutation.createSavedSearch
GQL Mutation.createService
GQL Mutation.createShellSession
GQL Mutation.createWebhookEndpoint
GQL Mutation.createWorkspace
GQL Mutation.deleteAccount
GQL Mutation.deleteAgentAttachment
GQL Mutation.deleteAgentAutomation
GQL Mutation.deleteAgentRepoEnvironment
GQL Mutation.deleteAgentSecret
GQL Mutation.deleteAgentSession
GQL Mutation.deleteAgentSkill
GQL Mutation.deleteAvatar
GQL Mutation.deleteBuildSource
GQL Mutation.deleteCustomDomain
GQL Mutation.deleteDatabase
GQL Mutation.deleteDatabaseCredential
GQL Mutation.deleteDatabaseUser
GQL Mutation.deleteDisk
GQL Mutation.deleteEnvGroup
GQL Mutation.deleteEnvGroupSecretFile
GQL Mutation.deleteEnvGroupVar
GQL Mutation.deleteEnvVar
GQL Mutation.deleteEnvironment
GQL Mutation.deleteKeyValue
GQL Mutation.deleteLogStreamSetting
GQL Mutation.deleteOtelIntegration
GQL Mutation.deleteProject
GQL Mutation.deleteQueuedAgentSessionMessage
GQL Mutation.deleteRegistryCredential
GQL Mutation.deleteRouterKey
GQL Mutation.deleteSSHKey
GQL Mutation.deleteSandboxGroup
GQL Mutation.deleteSandboxGroupCredential
GQL Mutation.deleteSandboxImage
GQL Mutation.deleteSandboxSnapshot
GQL Mutation.deleteSavedSearch
GQL Mutation.deleteSecretFile
GQL Mutation.deleteService
GQL Mutation.deleteWebhookEndpoint
GQL Mutation.deleteWorkspace
GQL Mutation.deployPostgresAdminApp
GQL Mutation.disableAutoscaling
GQL Mutation.disconnectBlueprint
GQL Mutation.disconnectGit
GQL Mutation.duplicateSavedSearch
GQL Mutation.editQueuedAgentSessionMessage
GQL Mutation.enableKeyValueInternalAuth
GQL Mutation.executeDatabaseQuery
GQL Mutation.exposeSandboxPort
GQL Mutation.failoverDatabase
GQL Mutation.finalizeWorkspaceCreation
GQL Mutation.hideSandboxPort
GQL Mutation.importSandboxImage
GQL Mutation.interruptAgentSession
GQL Mutation.inviteOrganizationMember
GQL Mutation.inviteWorkspaceMember
GQL Mutation.joinWorkspace
GQL Mutation.joinWorkspaceAsAdmin
GQL Mutation.leaveWorkspace
GQL Mutation.linkBuildSource
GQL Mutation.linkEnvGroup
GQL Mutation.linkServicesToBuildSource
GQL Mutation.markPushNotificationRead
GQL Mutation.moveEnvGroup
GQL Mutation.moveEnvironmentResources
GQL Mutation.moveQueuedAgentSessionMessage
GQL Mutation.pauseAgentAutomation
GQL Mutation.planBlueprintSync
GQL Mutation.prepareWorkspaceCreation
GQL Mutation.provisionOrganizationAuditLogToken
GQL Mutation.purgeServiceCache
GQL Mutation.recoverDatabase
GQL Mutation.regenerateDeployHook
GQL Mutation.registerNotificationDeviceSubscription
GQL Mutation.registerNotificationWebPushSubscription
GQL Mutation.removeOrganizationMember
GQL Mutation.removeSlackAuth
GQL Mutation.removeWorkspaceMember
GQL Mutation.renameDatabase
GQL Mutation.renameEnvGroup
GQL Mutation.renameEnvironment
GQL Mutation.renameKeyValue
GQL Mutation.renameOrganization
GQL Mutation.renameProject
GQL Mutation.renameWorkspace
GQL Mutation.resendWebhookDelivery
GQL Mutation.resendWorkspaceInvite
GQL Mutation.restartDatabase
GQL Mutation.restartServer
GQL Mutation.restoreDiskSnapshot
GQL Mutation.restoreSandboxGroupCredential
GQL Mutation.resumeAgentAutomation
GQL Mutation.resumeAgentSession
GQL Mutation.resumeDatabase
GQL Mutation.resumeKeyValue
GQL Mutation.resumeService
GQL Mutation.revokeApiKey
GQL Mutation.revokeNotificationDeviceSubscriptions
GQL Mutation.revokeObjectAccessKey
GQL Mutation.revokeOrganizationAPIToken
GQL Mutation.revokeOrganizationInvite
GQL Mutation.revokeWorkspaceInvite
GQL Mutation.rollbackService
GQL Mutation.runAgentAutomation
GQL Mutation.runCronJob
GQL Mutation.scaleService
GQL Mutation.selectGitClaim
GQL Mutation.sendWorkspaceTwoFactorReminders
GQL Mutation.setAgentRepoEnvironment
GQL Mutation.setAgentSecret
GQL Mutation.setAgentSessionTags
GQL Mutation.setAutoDeploy
GQL Mutation.setAutoDeployTrigger
GQL Mutation.setAutoscaling
GQL Mutation.setBranch
GQL Mutation.setBuildCommand
GQL Mutation.setBuildFilter
GQL Mutation.setCacheProfile
GQL Mutation.setDatabaseIpAllowList
GQL Mutation.setDatabasePublic
GQL Mutation.setDatabaseReadReplicas
GQL Mutation.setDefaultSandboxGroup
GQL Mutation.setDisplayName
GQL Mutation.setDockerContext
GQL Mutation.setDockerfilePath
GQL Mutation.setEnvironmentACL
GQL Mutation.setEnvironmentDatabases
GQL Mutation.setEnvironmentEnvGroups
GQL Mutation.setEnvironmentKeyValues
GQL Mutation.setEnvironmentServices
GQL Mutation.setHealthCheckPath
GQL Mutation.setIdleTimeout
GQL Mutation.setImage
GQL Mutation.setKeyValueIpAllowList
GQL Mutation.setKeyValueMaxmemoryPolicy
GQL Mutation.setKeyValuePersistenceMode
GQL Mutation.setKeyValuePublic
GQL Mutation.setMaintenanceMode
GQL Mutation.setMaxShutdownDelay
GQL Mutation.setNotificationsToSend
GQL Mutation.setObjectBucketPublic
GQL Mutation.setOrganizationRequireGoogleLogin
GQL Mutation.setOrganizationRequireTwoFactor
GQL Mutation.setPipelineSpendLimit
GQL Mutation.setPort
GQL Mutation.setPreDeployCommand
GQL Mutation.setPreviewNotificationsEnabled
GQL Mutation.setProjectDatabases
GQL Mutation.setProjectKeyValues
GQL Mutation.setProjectServices
GQL Mutation.setPublishPath
GQL Mutation.setRegistryCredential
GQL Mutation.setRepo
GQL Mutation.setRootDir
GQL Mutation.setRuntime
GQL Mutation.setSandboxGroupEnvironment
GQL Mutation.setServiceIpAllowList
GQL Mutation.setStartCommand
GQL Mutation.setStaticHeaders
GQL Mutation.setStaticRoutes
GQL Mutation.setWebhookEndpointEnabled
GQL Mutation.setWorkspaceBillingEmail
GQL Mutation.setWorkspaceBillingInfo
GQL Mutation.setWorkspaceIPAllowList
GQL Mutation.setWorkspaceOverlappingDeployPolicy
GQL Mutation.setWorkspacePrivacy
GQL Mutation.setWorkspaceRequireGoogleLogin
GQL Mutation.setWorkspaceRequireTwoFactor
GQL Mutation.slackAuth
GQL Mutation.steerAgentSession
GQL Mutation.stopSandboxExecution
GQL Mutation.suspendDatabase
GQL Mutation.suspendKeyValue
GQL Mutation.suspendSandbox
GQL Mutation.suspendService
GQL Mutation.syncBlueprint
GQL Mutation.takeOverAgentAutomation
GQL Mutation.terminateSandbox
GQL Mutation.triggerBuild
GQL Mutation.triggerDeploy
GQL Mutation.unarchiveAgentSession
GQL Mutation.unlinkEnvGroup
GQL Mutation.unregisterNotificationDeviceSubscription
GQL Mutation.unregisterNotificationWebPushSubscription
GQL Mutation.updateAgentAutomation
GQL Mutation.updateAgentEnvironment
GQL Mutation.updateAgentSession
GQL Mutation.updateAgentSkill
GQL Mutation.updateApiKeyPermissions
GQL Mutation.updateBlueprint
GQL Mutation.updateBuildSource
GQL Mutation.updateCronJob
GQL Mutation.updateDatabaseConnectionPool
GQL Mutation.updateDatabaseDiskAutoscaling
GQL Mutation.updateDatabaseDiskSize
GQL Mutation.updateDatabaseHighAvailability
GQL Mutation.updateDatabasePasswordEncryption
GQL Mutation.updateDatabasePlan
GQL Mutation.updateDatabaseVersion
GQL Mutation.updateDisk
GQL Mutation.updateEnvironment
GQL Mutation.updateIs2FARequiredForOrg
GQL Mutation.updateKeyValuePlan
GQL Mutation.updateLogStream
GQL Mutation.updateNotificationSettings
GQL Mutation.updateOrgAllowedLoginMethods
GQL Mutation.updateOtelIntegration
GQL Mutation.updateOwnerNotificationSettings
GQL Mutation.updatePushNotificationSettings
GQL Mutation.updateRegistryCredential
GQL Mutation.updateRegistryCredentialOnServices
GQL Mutation.updateRouterKey
GQL Mutation.updateSandboxGroup
GQL Mutation.updateSandboxGroupCredential
GQL Mutation.updateSavedSearch
GQL Mutation.updateUserLogThemeSetting
GQL Mutation.updateUserThemeSetting
GQL Mutation.updateWebhookEndpoint
GQL Mutation.upgradeDatabase
GQL Mutation.verifyCustomDomain
MCP accept_organization_invite
MCP accept_workspace_invite
MCP add_custom_domain
MCP add_disk
MCP add_ssh_key
MCP approve_blueprint
MCP archive_agent_session
MCP attach_agent_session
MCP build_agent_repo_environment
MCP cancel_agent_session
MCP cancel_cron_job_run
MCP cancel_deploy
MCP cancel_job
MCP change_organization_member_role
MCP change_workspace_member_role
MCP clone_env_group
MCP create_agent_automation
MCP create_agent_session
MCP create_agent_skill
MCP create_api_key
MCP create_billing_checkout_session
MCP create_billing_portal_session
MCP create_blueprint
MCP create_build_source
MCP create_cron_job
MCP create_env_group
MCP create_environment
MCP create_job
MCP create_key_value
MCP create_organization_workspace
MCP create_postgres
MCP create_postgres_credential
MCP create_postgres_export
MCP create_postgres_user
MCP create_project
MCP create_registry_credential
MCP create_sandbox_group
MCP create_sandbox_group_credential
MCP create_sandbox_snapshot
MCP create_static_site
MCP create_web_service
MCP create_webhook_endpoint
MCP delete_agent_attachment
MCP delete_agent_automation
MCP delete_agent_repo_environment
MCP delete_agent_secret
MCP delete_agent_session
MCP delete_agent_session_queued_message
MCP delete_agent_skill
MCP delete_build_source
MCP delete_custom_domain
MCP delete_disk
MCP delete_env_group
MCP delete_env_group_secret_file
MCP delete_env_group_var
MCP delete_env_var
MCP delete_environment
MCP delete_postgres_credential
MCP delete_postgres_user
MCP delete_project
MCP delete_registry_credential
MCP delete_sandbox_group
MCP delete_sandbox_group_credential
MCP delete_sandbox_image
MCP delete_sandbox_snapshot
MCP delete_secret_file
MCP delete_service
MCP delete_ssh_key
MCP delete_webhook_endpoint
MCP deploy
MCP disable_autoscaling
MCP disconnect_blueprint
MCP disconnect_slack_notifications
MCP edit_agent_session_queued_message
MCP enable_keyvalue_internal_auth
MCP expose_sandbox_port
MCP failover_postgres
MCP get_deploy_hook
MCP hide_sandbox_port
MCP import_sandbox_image
MCP interrupt_agent_session
MCP invite_organization_member
MCP invite_workspace_member
MCP join_workspace
MCP join_workspace_as_admin
MCP leave_workspace
MCP link_env_group
MCP link_service_to_build_source
MCP list_workspaces
MCP move_agent_session_queued_message
MCP move_env_group
MCP pause_agent_automation
MCP plan_blueprint
MCP recover_postgres
MCP regenerate_deploy_hook
MCP remove_organization_member
MCP remove_workspace_member
MCP rename_env_group
MCP resend_webhook_delivery
MCP resend_workspace_invite
MCP restart_postgres
MCP restart_service
MCP restore_disk_snapshot
MCP restore_sandbox_group_credential
MCP resume_agent_automation
MCP resume_agent_session
MCP resume_keyvalue
MCP resume_postgres
MCP resume_service
MCP revoke_api_key
MCP revoke_organization_invite
MCP revoke_workspace_invite
MCP rollback_deploy
MCP run_agent_automation
MCP run_cron_job
MCP sandbox_exec
MCP scale_service
MCP select_workspace
MCP send_agent_session_message
MCP set_agent_repo_environment
MCP set_agent_secret
MCP set_agent_session_tags
MCP set_default_sandbox_group
MCP set_sandbox_group_environment
MCP set_workspace_privacy
MCP spawn_agent_session
MCP spawn_sandbox
MCP steer_agent_session
MCP stop_sandbox
MCP stop_sandbox_execution
MCP suspend_keyvalue
MCP suspend_postgres
MCP suspend_sandbox
MCP suspend_service
MCP sync_blueprint
MCP take_over_agent_automation
MCP trigger_build_source_build
MCP trigger_deploy
MCP unarchive_agent_session
MCP unlink_env_group
MCP update_agent_automation
MCP update_agent_environment
MCP update_agent_session
MCP update_agent_skill
MCP update_api_key_permissions
MCP update_billing_email
MCP update_billing_info
MCP update_blueprint
MCP update_build_source
MCP update_disk
MCP update_environment
MCP update_environment_variables
MCP update_key_value
MCP update_notification_settings
MCP update_owner_notification_settings
MCP update_postgres
MCP update_project
MCP update_registry_credential
MCP update_sandbox_group
MCP update_sandbox_group_credential
MCP update_static_headers
MCP update_static_routes
MCP update_webhook_endpoint
MCP upload_agent_attachment
MCP verify_custom_domain
REST DELETE /v1/agent-attachments/{id}
REST DELETE /v1/agent-automations/{id}
REST DELETE /v1/agent-repo-environments/{owner}/{repo}
REST DELETE /v1/agent-secrets/{name}
REST DELETE /v1/agent-sessions/{id}
REST DELETE /v1/agent-sessions/{id}/queued-messages/{messageId}
REST DELETE /v1/agent-skills/{ref}
REST DELETE /v1/api-keys/{id}
REST DELETE /v1/blueprints/{id}
REST DELETE /v1/build-sources/{buildSourceId}
REST DELETE /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}
REST DELETE /v1/build-sources/{buildSourceId}/env-vars/{envVarKey}
REST DELETE /v1/build-sources/{buildSourceId}/secret-files/{envVarKey}
REST DELETE /v1/cron-jobs/{id}/runs
REST DELETE /v1/disks/{diskId}
REST DELETE /v1/env-groups/{id}
REST DELETE /v1/env-groups/{id}/env-vars/{key}
REST DELETE /v1/env-groups/{id}/secret-files/{name}
REST DELETE /v1/env-groups/{id}/services/{serviceId}
REST DELETE /v1/environments/{id}
REST DELETE /v1/environments/{id}/resources
REST DELETE /v1/git/connection
REST DELETE /v1/git/connections/{installationId}
REST DELETE /v1/key-value/{id}
REST DELETE /v1/logs/streams/owner/{ownerId}
REST DELETE /v1/logs/streams/resource/{resourceId}
REST DELETE /v1/metrics-stream/{ownerId}
REST DELETE /v1/notification-device-subscriptions
REST DELETE /v1/notification-device-subscriptions/{deviceId}
REST DELETE /v1/notification-settings/owners/{ownerId}/slack
REST DELETE /v1/notification-webpush-subscriptions/{browserId}
REST DELETE /v1/object-storage/{ownerId}/access-keys/{id}
REST DELETE /v1/objects/{ownerId}/{region}/{key...}
REST DELETE /v1/owners/{ownerId}/members/{userId}
REST DELETE /v1/postgres/{id}
REST DELETE /v1/postgres/{id}/credentials/{user}
REST DELETE /v1/postgres/{id}/users/{user}
REST DELETE /v1/projects/{id}
REST DELETE /v1/redis/{id}
REST DELETE /v1/registrycredentials/{id}
REST DELETE /v1/sandbox-groups/{sandboxGroupId}
REST DELETE /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId}
REST DELETE /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}
REST DELETE /v1/sandbox-groups/{sandboxGroupId}/snapshots/{snapshotId}
REST DELETE /v1/sandboxes/{id}/ports/{port}
REST DELETE /v1/services/{id}
REST DELETE /v1/services/{id}/autoscaling
REST DELETE /v1/services/{id}/custom-domains/{name}
REST DELETE /v1/services/{id}/env-vars/{key}
REST DELETE /v1/services/{id}/headers/{headerId}
REST DELETE /v1/services/{id}/routes/{routeId}
REST DELETE /v1/services/{id}/runs
REST DELETE /v1/services/{id}/secret-files/{name}
REST DELETE /v1/ssh-keys/{id}
REST DELETE /v1/users
REST DELETE /v1/webhooks/{id}
REST DELETE /v1/workspaces/{workspaceId}/invites/{inviteId}
REST DELETE /v1/workspaces/{workspaceId}/members/me
REST DELETE /v1/workspaces/{workspaceId}/members/{userId}
REST PATCH /v1/agent-automations/{id}
REST PATCH /v1/agent-environment
REST PATCH /v1/agent-sessions/{id}
REST PATCH /v1/agent-sessions/{id}/queued-messages/{messageId}
REST PATCH /v1/agent-skills/{ref}
REST PATCH /v1/api-keys/{id}
REST PATCH /v1/blueprints/{id}
REST PATCH /v1/build-sources/{buildSourceId}
REST PATCH /v1/disks/{diskId}
REST PATCH /v1/env-groups/{id}
REST PATCH /v1/environments/{id}
REST PATCH /v1/environments/{id}/acl
REST PATCH /v1/key-value/{id}
REST PATCH /v1/notification-settings
REST PATCH /v1/notification-settings/overrides/services/{id}
REST PATCH /v1/notification-settings/owners/{ownerId}
REST PATCH /v1/notification-settings/push
REST PATCH /v1/owners/{ownerId}/members/{userId}
REST PATCH /v1/postgres/{id}
REST PATCH /v1/projects/{id}
REST PATCH /v1/redis/{id}
REST PATCH /v1/registrycredentials/{id}
REST PATCH /v1/sandbox-groups/{sandboxGroupId}
REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}
REST PATCH /v1/services/{id}/routes/{routeId}
REST PATCH /v1/users/theme-settings
REST PATCH /v1/webhooks/{id}
REST PATCH /v1/workspaces/{workspaceId}/members/{userId}
REST POST /v1/agent-attachments
REST POST /v1/agent-automations
REST POST /v1/agent-automations/{id}/pause
REST POST /v1/agent-automations/{id}/resume
REST POST /v1/agent-automations/{id}/run
REST POST /v1/agent-automations/{id}/take-over
REST POST /v1/agent-repo-environments/{owner}/{repo}/builds
REST POST /v1/agent-sessions
REST POST /v1/agent-sessions/{id}/archive
REST POST /v1/agent-sessions/{id}/attach-ticket
REST POST /v1/agent-sessions/{id}/cancel
REST POST /v1/agent-sessions/{id}/interrupt
REST POST /v1/agent-sessions/{id}/queued-messages/{messageId}/move
REST POST /v1/agent-sessions/{id}/shell-ticket
REST POST /v1/agent-sessions/{id}/steer
REST POST /v1/agent-sessions/{id}/unarchive
REST POST /v1/agent-skills
REST POST /v1/api-keys
REST POST /v1/blueprints
REST POST /v1/blueprints/deploy
REST POST /v1/blueprints/generate
REST POST /v1/blueprints/preview
REST POST /v1/blueprints/validate
REST POST /v1/blueprints/{id}/approve
REST POST /v1/blueprints/{id}/sync
REST POST /v1/blueprints/{id}/syncs
REST POST /v1/build-sources
REST POST /v1/build-sources/{buildSourceId}/builds
REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}
REST POST /v1/build-sources/{buildSourceId}/services
REST POST /v1/cli-telemetry-events
REST POST /v1/cron-jobs/{id}/runs
REST POST /v1/cron-jobs/{id}/runs/{runId}/cancel
REST POST /v1/disks
REST POST /v1/disks/{diskId}/snapshots/restore
REST POST /v1/env-groups
REST POST /v1/env-groups/{id}/clone
REST POST /v1/env-groups/{id}/services/{serviceId}
REST POST /v1/environments
REST POST /v1/environments/{id}/resources
REST POST /v1/git/claim
REST POST /v1/git/claim/selections/{id}
REST POST /v1/git/connect
REST POST /v1/invites/accept
REST POST /v1/invites/preview
REST POST /v1/key-value
REST POST /v1/key-value/{id}/internal-auth
REST POST /v1/key-value/{id}/resume
REST POST /v1/key-value/{id}/suspend
REST POST /v1/notification-device-subscriptions
REST POST /v1/notification-settings/owners/{ownerId}/slack
REST POST /v1/notification-webpush-subscriptions
REST POST /v1/notifications/{id}/read
REST POST /v1/oauth/revoke
REST POST /v1/object-storage/{ownerId}/access-keys
REST POST /v1/postgres
REST POST /v1/postgres/{id}/credentials
REST POST /v1/postgres/{id}/export
REST POST /v1/postgres/{id}/failover
REST POST /v1/postgres/{id}/query
REST POST /v1/postgres/{id}/recover
REST POST /v1/postgres/{id}/recovery
REST POST /v1/postgres/{id}/recovery-info
REST POST /v1/postgres/{id}/restart
REST POST /v1/postgres/{id}/resume
REST POST /v1/postgres/{id}/suspend
REST POST /v1/postgres/{id}/users
REST POST /v1/projects
REST POST /v1/redis
REST POST /v1/redis/{id}/resume
REST POST /v1/redis/{id}/suspend
REST POST /v1/registrycredentials
REST POST /v1/sandbox-groups
REST POST /v1/sandbox-groups/{sandboxGroupId}/builds
REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials
REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/restore
REST POST /v1/sandbox-groups/{sandboxGroupId}/set-default
REST POST /v1/sandboxes
REST POST /v1/sandboxes/{id}/exec
REST POST /v1/sandboxes/{id}/execs/{execId}/stop
REST POST /v1/sandboxes/{id}/files/{operation}/token
REST POST /v1/sandboxes/{id}/resume
REST POST /v1/sandboxes/{id}/runs/{operation}/token
REST POST /v1/sandboxes/{id}/snapshots
REST POST /v1/sandboxes/{id}/suspend
REST POST /v1/sandboxes/{id}/terminate
REST POST /v1/services
REST POST /v1/services/{id}/cache/purge
REST POST /v1/services/{id}/custom-domains
REST POST /v1/services/{id}/custom-domains/{name}/verify
REST POST /v1/services/{id}/deploy-hook/regenerate
REST POST /v1/services/{id}/deploys
REST POST /v1/services/{id}/deploys/{deployId}/cancel
REST POST /v1/services/{id}/ephemeral-shell
REST POST /v1/services/{id}/headers
REST POST /v1/services/{id}/jobs
REST POST /v1/services/{id}/jobs/{jobId}/cancel
REST POST /v1/services/{id}/restart
REST POST /v1/services/{id}/resume
REST POST /v1/services/{id}/rollback
REST POST /v1/services/{id}/routes
REST POST /v1/services/{id}/runs
REST POST /v1/services/{id}/runs/{runId}/cancel
REST POST /v1/services/{id}/scale
REST POST /v1/services/{id}/shell-ticket
REST POST /v1/services/{id}/suspend
REST POST /v1/shared-filesystems
REST POST /v1/ssh-keys
REST POST /v1/webhooks
REST POST /v1/webhooks/{id}/events/{attemptId}/resend
REST POST /v1/workspaces/{workspaceId}/billing/checkout-session
REST POST /v1/workspaces/{workspaceId}/billing/portal-session
REST POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend
REST POST /v1/workspaces/{workspaceId}/members
REST PUT /v1/agent-repo-environments/{owner}/{repo}
REST PUT /v1/agent-secrets/{name}
REST PUT /v1/agent-sessions/{id}/tags
REST PUT /v1/environments/{id}/database-links
REST PUT /v1/environments/{id}/env-group-links
REST PUT /v1/environments/{id}/keyvalue-links
REST PUT /v1/environments/{id}/service-links
REST PUT /v1/key-value/{id}/ip-allow-list
REST PUT /v1/logs/streams/owner/{ownerId}
REST PUT /v1/logs/streams/resource/{resourceId}
REST PUT /v1/metrics-stream/{ownerId}
REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public
REST PUT /v1/objects/{ownerId}/{region}/{key...}
REST PUT /v1/postgres/{id}/ip-allow-list
REST PUT /v1/projects/{id}/database-links
REST PUT /v1/projects/{id}/keyvalue-links
REST PUT /v1/projects/{id}/service-links
REST PUT /v1/sandboxes/{id}/ports/{port}
REST PUT /v1/services/{id}/autoscaling
REST PUT /v1/services/{id}/headers
REST PUT /v1/services/{id}/routes
REST PUT /v1/workspaces/{workspaceId}/billing/email
REST PUT /v1/workspaces/{workspaceId}/billing/info
`
