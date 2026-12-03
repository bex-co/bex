import type { InMemoryCacheConfig } from "@apollo/client";

// Shared InMemoryCache configuration for both CSR and SSR Apollo clients.
// Types without a standard `id` field use keyFields: false so Apollo stores
// them inline under their parent field rather than attempting normalization.
export const apolloCacheConfig: InMemoryCacheConfig = {
  typePolicies: {
    UsageSummary: { keyFields: false },
    ServiceUsage: { keyFields: false },
    UsageRow: { keyFields: false },
    // A log entry's id is a record identity for the reader's dedupe (w4/m217),
    // not a cache identity: entries stay embedded in their query's result, as
    // they were before the id was selected.
    LogEntry: { keyFields: false },
    // A project chart's resource (w3/m508) carries what that one chart did
    // with it (CHARTED, NOT_CHARTED, FAILED): normalized by id, the CPU
    // read's status overwrote the request chart's for the same resource.
    ProjectMetricResource: { keyFields: false },
    // The API key permission catalog (w9/m496) says, per level, whether the
    // viewer may grant it, which differs by workspace. Kept inline under each
    // workspace's `apiKeyPermissionCatalog(ownerId)` instead of normalized by
    // id, so one workspace's answer never overwrites another's.
    ApiKeyPermissionArea: { keyFields: false },
    ApiKeyPermission: { keyFields: false },
    // One agent environment per workspace (w10/m17): keyed by its owner so
    // updateAgentEnvironment's result refreshes the settings query in place.
    AgentEnvironment: { keyFields: ["ownerId"] },
    // One notification policy per workspace (w3/m271): keyed by its owner so a
    // save refreshes the settings card and every service page's default label.
    OwnerNotificationSettings: { keyFields: ["ownerId"] },
    // setPipelineSpendLimit's result refreshes the settings query in place
    // (w6/m309).
    PipelineSettings: { keyFields: ["workspaceId"] },
    // setWorkspaceBillingEmail's result refreshes the Billing page's billing
    // email in place (w6/m627).
    WorkspaceBillingEmail: { keyFields: ["workspaceId"] },
    // setWorkspaceBillingInfo's result refreshes the Billing page's billing
    // info in place (w6/m628).
    WorkspaceBillingInfo: { keyFields: ["workspaceId"] },
    // A replica's hosts have no id: the database page reads two of them and
    // the Environment editor's External URL check four (w1/m699), so the two
    // reads merge instead of each replacing the other's.
    ReadReplicaConnectionInfo: { merge: true },
    // setWorkspaceIPAllowList full-replaces the workspace's inbound IP rules
    // (w9/m388), so its result replaces the cached list outright.
    Workspace: { fields: { ipAllowList: { merge: false } } },
    AgentSession: {
      fields: { outcome: { merge: mergeAgentSessionOutcome } },
    },
  },
};

type OutcomeRecord = Record<string, unknown> | null | undefined;

// Only a single-session read fills an outcome's costly fields (ADR094: the
// final summary, shared files, structured result and cost). A list poll of the
// same session then writes them as null, which would blank a detail page that
// already showed them. While the turn and state are unchanged those fields
// cannot have been cleared server-side, so a null incoming value keeps the
// existing one; any change of turn or state takes the incoming outcome whole.
const outcomeDetailFields = ["summary", "files", "result", "cost"] as const;

export function mergeAgentSessionOutcome(
  existing: OutcomeRecord,
  incoming: OutcomeRecord,
): OutcomeRecord {
  if (
    !existing ||
    !incoming ||
    existing.turn !== incoming.turn ||
    existing.state !== incoming.state
  ) {
    return incoming;
  }
  const merged = { ...incoming };
  for (const field of outcomeDetailFields) {
    if (merged[field] == null && existing[field] != null) {
      merged[field] = existing[field];
    }
  }
  return merged;
}
