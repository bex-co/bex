import routerMessages from "@/features/router/locales/en";
import enCommon from "@/common/locales/en";
import enAuth from "@/features/auth/locales/en";
import enLogs from "@/features/logs/locales/en";
import enMetrics from "@/features/metrics/locales/en";
import enServices from "@/features/services/locales/en";
import enDatabases from "@/features/databases/locales/en";
import enKeyValue from "@/features/keyvalue/locales/en";
import enApiKeys from "@/features/api-keys/locales/en";
import enWorkspaces from "@/features/workspaces/locales/en";
import enAvatars from "@/features/avatars/locales/en";
import enTeam from "@/features/team/locales/en";
import enUsage from "@/features/usage/locales/en";
import enAudit from "@/features/audit/locales/en";
import enGit from "@/features/git/locales/en";
import enNotifications from "@/features/notifications/locales/en";
import enProjects from "@/features/projects/locales/en";
import enEnvironments from "@/features/environments/locales/en";
import enObservability from "@/features/observability/locales/en";
import enDocuments from "@/features/documents/locales/en";
import enRegistryCredentials from "@/features/registry-credentials/locales/en";
import enConnectedAgents from "@/features/connected-agents/locales/en";
import enSessions from "@/features/sessions/locales/en";
import enBlueprints from "@/features/blueprints/locales/en";
import enEnvGroups from "@/features/env-groups/locales/en";
import enWebhooks from "@/features/webhooks/locales/en";
import enDeploys from "@/features/deploys/locales/en";
import enSSHKeys from "@/features/ssh-keys/locales/en";
import enInvites from "@/features/invites/locales/en";
import enAgentSessions from "@/features/agent-sessions/locales/en";
import enCapabilities from "@/features/capabilities/locales/en";
import enOnboarding from "@/features/onboarding/locales/en";
import enAgentEnvironment from "@/features/agent-environment/locales/en";
import enAgentAutomations from "@/features/agent-automations/locales/en";
import enSandboxGroups from "@/features/sandbox-groups/locales/en";
import enSandboxGroupPages from "@/features/sandbox-group-pages/locales/en";
import enBuildSources from "@/features/build-sources/locales/en";
import enLegal from "@/features/legal/locales/en";
import enOrganizations from "@/features/organizations/locales/en";
// Ory's own words for the loading frames of its cards, not the dashboard's
// (features/auth/ory-copy/keys.ts).
import enOryCopy from "@/features/auth/ory-copy/en";
import { extractMessages } from "./extract-messages";

/**
 * The flattened `en` `{ key: message }` catalog, the source of truth for what
 * keys exist. Like every language's it is its own client chunk, which the
 * document preloads and hydration waits for (`hydrate-language.ts`), so a
 * reader of another language never downloads it (w39/m5). Client code may
 * import only its type; the server's instances import it statically
 * (`server-instances.ts`).
 */
const en: Record<string, string> = {
  ...extractMessages(enCommon),
  ...extractMessages(routerMessages),
  ...extractMessages(enAuth),
  ...extractMessages(enLogs),
  ...extractMessages(enMetrics),
  ...extractMessages(enServices),
  ...extractMessages(enDatabases),
  ...extractMessages(enKeyValue),
  ...extractMessages(enApiKeys),
  ...extractMessages(enWorkspaces),
  ...extractMessages(enAvatars),
  ...extractMessages(enTeam),
  ...extractMessages(enUsage),
  ...extractMessages(enAudit),
  ...extractMessages(enGit),
  ...extractMessages(enNotifications),
  ...extractMessages(enProjects),
  ...extractMessages(enEnvironments),
  ...extractMessages(enObservability),
  ...extractMessages(enDocuments),
  ...extractMessages(enRegistryCredentials),
  ...extractMessages(enConnectedAgents),
  ...extractMessages(enSessions),
  ...extractMessages(enBlueprints),
  ...extractMessages(enEnvGroups),
  ...extractMessages(enWebhooks),
  ...extractMessages(enDeploys),
  ...extractMessages(enSSHKeys),
  ...extractMessages(enInvites),
  ...extractMessages(enAgentSessions),
  ...extractMessages(enCapabilities),
  ...extractMessages(enOnboarding),
  ...extractMessages(enAgentEnvironment),
  ...extractMessages(enAgentAutomations),
  ...extractMessages(enSandboxGroups),
  ...extractMessages(enSandboxGroupPages),
  ...extractMessages(enBuildSources),
  ...extractMessages(enLegal),
  ...extractMessages(enOrganizations),
  ...enOryCopy,
};

export default en;
